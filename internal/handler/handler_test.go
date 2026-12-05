package handler_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"device-registry/internal/domain"
	"device-registry/internal/handler"
	"device-registry/internal/httpserver"
	"device-registry/internal/repository"
)

type testEnv struct {
	server *httptest.Server
	repo   *repository.MemoryRepository
}

func newEnv(t *testing.T, opts httpserver.Options) *testEnv {
	t.Helper()
	repo := repository.NewMemoryRepository()
	server := httptest.NewServer(httpserver.NewRouter(repo, opts))
	t.Cleanup(server.Close)
	return &testEnv{server: server, repo: repo}
}

func (e *testEnv) request(t *testing.T, method, path string, body string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	var value T
	if err := json.NewDecoder(resp.Body).Decode(&value); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return value
}

const validDevice = `{"name":"Main Thermal Sensor","ip_address":"192.168.1.50","type":"sensor","status":"online"}`

func TestDeviceLifecycle(t *testing.T) {
	env := newEnv(t, httpserver.Options{})

	created := env.request(t, http.MethodPost, "/api/v1/devices", validDevice)
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("POST: статус %d, тіло %s", created.StatusCode, readAll(created))
	}
	if loc := created.Header.Get("Location"); loc != "/api/v1/devices/dev-001" {
		t.Fatalf("Location = %q", loc)
	}
	device := decode[domain.Device](t, created)
	if device.ID != "dev-001" || device.Name != "Main Thermal Sensor" || device.UpdatedAt.IsZero() {
		t.Fatalf("POST: %+v", device)
	}

	list := env.request(t, http.MethodGet, "/api/v1/devices", "")
	if list.StatusCode != http.StatusOK {
		t.Fatalf("GET list: %d", list.StatusCode)
	}
	devices := decode[[]domain.Device](t, list)
	if len(devices) != 1 || devices[0].ID != "dev-001" {
		t.Fatalf("GET list: %+v", devices)
	}

	single := env.request(t, http.MethodGet, "/api/v1/devices/dev-001", "")
	if single.StatusCode != http.StatusOK {
		t.Fatalf("GET by id: %d", single.StatusCode)
	}
	if got := decode[domain.Device](t, single); got.ID != "dev-001" {
		t.Fatalf("GET by id: %+v", got)
	}

	updated := env.request(t, http.MethodPut, "/api/v1/devices/dev-001",
		`{"name":"Main Thermal Sensor v2","ip_address":"192.168.1.60","type":"sensor","status":"offline"}`)
	if updated.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d, %s", updated.StatusCode, readAll(updated))
	}
	if got := decode[domain.Device](t, updated); got.Name != "Main Thermal Sensor v2" || got.Status != domain.StatusOffline {
		t.Fatalf("PUT: %+v", got)
	}

	deleted := env.request(t, http.MethodDelete, "/api/v1/devices/dev-001", "")
	if deleted.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE: %d", deleted.StatusCode)
	}
	if body := readAll(deleted); body != "" {
		t.Fatalf("DELETE: тіло відповіді не порожнє: %q", body)
	}

	missing := env.request(t, http.MethodGet, "/api/v1/devices/dev-001", "")
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("GET після DELETE: %d, очікували 404", missing.StatusCode)
	}
}

func TestQueryFiltering(t *testing.T) {
	env := newEnv(t, httpserver.Options{})
	for _, body := range []string{
		`{"name":"Thermal","ip_address":"192.168.1.50","type":"sensor","status":"online"}`,
		`{"name":"Gate","ip_address":"192.168.1.1","type":"gateway","status":"online"}`,
		`{"name":"Relay","ip_address":"192.168.1.77","type":"controller","status":"offline"}`,
		`{"name":"Humidity","ip_address":"192.168.1.51","type":"sensor","status":"offline"}`,
	} {
		resp := env.request(t, http.MethodPost, "/api/v1/devices", body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("seed POST: %d", resp.StatusCode)
		}
		resp.Body.Close()
	}

	cases := []struct {
		query string
		want  int
	}{
		{"", 4},
		{"?status=online", 2},
		{"?type=sensor", 2},
		{"?status=online&type=sensor", 1},
		{"?status=offline&type=gateway", 0},
	}
	for _, tc := range cases {
		resp := env.request(t, http.MethodGet, "/api/v1/devices"+tc.query, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: статус %d", tc.query, resp.StatusCode)
		}
		if got := len(decode[[]domain.Device](t, resp)); got != tc.want {
			t.Fatalf("%s: отримано %d, очікували %d", tc.query, got, tc.want)
		}
	}
}

func TestValidationAndMalformedJSON(t *testing.T) {
	env := newEnv(t, httpserver.Options{})
	cases := []struct {
		name string
		body string
	}{
		{"порожнє тіло", ""},
		{"невалідний JSON", `{"name":`},
		{"відсутнє name", `{"ip_address":"192.168.1.50","type":"sensor"}`},
		{"відсутнє ip_address", `{"name":"Sensor","type":"sensor"}`},
		{"некоректна IP", `{"name":"Sensor","ip_address":"999.1.1.1","type":"sensor"}`},
		{"невідомий тип", `{"name":"Sensor","ip_address":"192.168.1.50","type":"camera"}`},
		{"невідомий статус", `{"name":"Sensor","ip_address":"192.168.1.50","type":"sensor","status":"broken"}`},
		{"зайве поле", `{"name":"Sensor","ip_address":"192.168.1.50","type":"sensor","vendor":"ACME"}`},
		{"два об'єкти", validDevice + validDevice},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := env.request(t, http.MethodPost, "/api/v1/devices", tc.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("статус %d, очікували 400; тіло %s", resp.StatusCode, readAll(resp))
			}
			if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Fatalf("Content-Type = %q", ct)
			}
			apiErr := decode[handler.APIError](t, resp)
			if apiErr.Status != http.StatusBadRequest || apiErr.Error == "" || apiErr.Message == "" || apiErr.Timestamp.IsZero() {
				t.Fatalf("неповна помилка: %+v", apiErr)
			}
		})
	}
}

func TestStandardizedErrors(t *testing.T) {
	env := newEnv(t, httpserver.Options{})

	notFound := env.request(t, http.MethodGet, "/api/v1/devices/dev-999", "")
	if notFound.StatusCode != http.StatusNotFound {
		t.Fatalf("404: статус %d", notFound.StatusCode)
	}
	errBody := decode[handler.APIError](t, notFound)
	if errBody.Error != "Resource Not Found" || !strings.Contains(errBody.Message, "dev-999") {
		t.Fatalf("404: %+v", errBody)
	}

	updateMissing := env.request(t, http.MethodPut, "/api/v1/devices/dev-999", validDevice)
	if updateMissing.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT missing: статус %d", updateMissing.StatusCode)
	}
	updateMissing.Body.Close()

	deleteMissing := env.request(t, http.MethodDelete, "/api/v1/devices/dev-999", "")
	if deleteMissing.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE missing: статус %d", deleteMissing.StatusCode)
	}
	deleteMissing.Body.Close()

	unknownRoute := env.request(t, http.MethodGet, "/api/v1/unknown", "")
	if unknownRoute.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown route: статус %d", unknownRoute.StatusCode)
	}
	unknownRoute.Body.Close()

	wrongMethod := env.request(t, http.MethodPatch, "/api/v1/devices", "")
	if wrongMethod.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("PATCH: статус %d", wrongMethod.StatusCode)
	}
	if allow := wrongMethod.Header.Get("Allow"); !strings.Contains(allow, "GET") {
		t.Fatalf("Allow = %q", allow)
	}
	wrongMethod.Body.Close()
}

func TestCORSHeadersAndPreflight(t *testing.T) {
	env := newEnv(t, httpserver.Options{})

	preflight, err := http.NewRequest(http.MethodOptions, env.server.URL+"/api/v1/devices", nil)
	if err != nil {
		t.Fatal(err)
	}
	preflight.Header.Set("Origin", "http://localhost:8081")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	preflight.Header.Set("Access-Control-Request-Headers", "Content-Type")
	resp, err := http.DefaultClient.Do(preflight)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("preflight: статус %d", resp.StatusCode)
	}
	if origin := resp.Header.Get("Access-Control-Allow-Origin"); origin != "*" {
		t.Fatalf("Allow-Origin = %q", origin)
	}
	if methods := resp.Header.Get("Access-Control-Allow-Methods"); !strings.Contains(methods, "DELETE") {
		t.Fatalf("Allow-Methods = %q", methods)
	}
	if headers := resp.Header.Get("Access-Control-Allow-Headers"); !strings.Contains(headers, "Authorization") {
		t.Fatalf("Allow-Headers = %q", headers)
	}

	regular := env.request(t, http.MethodGet, "/healthz", "")
	regular.Body.Close()
	if origin := regular.Header.Get("Access-Control-Allow-Origin"); origin != "*" {
		t.Fatalf("звичайний запит без Allow-Origin: %q", origin)
	}
}

func TestPanicRecovery(t *testing.T) {
	env := newEnv(t, httpserver.Options{DemoPanic: true})

	resp := env.request(t, http.MethodGet, "/api/v1/_demo/panic", "")
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("panic: статус %d, очікували 500", resp.StatusCode)
	}
	apiErr := decode[handler.APIError](t, resp)
	if apiErr.Error != "Internal Server Error" || apiErr.Status != 500 {
		t.Fatalf("panic: %+v", apiErr)
	}

	alive := env.request(t, http.MethodGet, "/healthz", "")
	defer alive.Body.Close()
	if alive.StatusCode != http.StatusOK {
		t.Fatalf("сервер не вижив після паніки: %d", alive.StatusCode)
	}
}

func TestConcurrentCreatesGetUniqueIDs(t *testing.T) {
	env := newEnv(t, httpserver.Options{})
	const workers = 25
	results := make(chan string, workers)

	for i := 0; i < workers; i++ {
		go func() {
			resp, err := http.Post(env.server.URL+"/api/v1/devices", "application/json", bytes.NewBufferString(validDevice))
			if err != nil {
				results <- "error: " + err.Error()
				return
			}
			defer resp.Body.Close()
			var device domain.Device
			if err := json.NewDecoder(resp.Body).Decode(&device); err != nil {
				results <- "decode: " + err.Error()
				return
			}
			results <- device.ID
		}()
	}

	seen := map[string]bool{}
	for i := 0; i < workers; i++ {
		id := <-results
		if strings.HasPrefix(id, "error") || strings.HasPrefix(id, "decode") {
			t.Fatal(id)
		}
		if seen[id] {
			t.Fatalf("дубльований ID: %s", id)
		}
		seen[id] = true
	}
	if len(seen) != workers {
		t.Fatalf("отримано %d унікальних ID, очікували %d", len(seen), workers)
	}
}

func readAll(resp *http.Response) string {
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return string(data)
}
