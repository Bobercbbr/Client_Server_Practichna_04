package repository

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"device-registry/internal/domain"
)

func sampleDevice(id string) domain.Device {
	return domain.Device{
		ID:        id,
		Name:      "Sensor " + id,
		IPAddress: "192.168.1.10",
		Type:      "sensor",
		Status:    domain.StatusOnline,
		UpdatedAt: time.Now().UTC(),
	}
}

func TestMemoryRepositoryCRUD(t *testing.T) {
	repo := NewMemoryRepository()
	device := sampleDevice("dev-001")

	if err := repo.Create(device); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Create(device); err != ErrAlreadyExists {
		t.Fatalf("повторний Create: отримано %v, очікували ErrAlreadyExists", err)
	}

	got, ok := repo.GetByID("dev-001")
	if !ok || got.Name != device.Name {
		t.Fatalf("GetByID: %+v, exists=%v", got, ok)
	}
	if _, ok := repo.GetByID("dev-404"); ok {
		t.Fatal("GetByID для відсутнього ID повернув true")
	}

	list := repo.GetAll(domain.DeviceFilter{})
	if len(list) != 1 || list[0].ID != "dev-001" {
		t.Fatalf("GetAll: %+v", list)
	}

	updated := sampleDevice("dev-001")
	updated.Name = "Updated Sensor"
	updated.Status = domain.StatusOffline
	stored, ok := repo.Update("dev-001", updated)
	if !ok || stored.Name != "Updated Sensor" {
		t.Fatalf("Update: %+v, exists=%v", stored, ok)
	}
	if _, ok := repo.Update("dev-404", updated); ok {
		t.Fatal("Update для відсутнього ID повернув true")
	}

	if !repo.Delete("dev-001") {
		t.Fatal("Delete повернув false для наявного пристрою")
	}
	if repo.Delete("dev-001") {
		t.Fatal("повторний Delete повернув true")
	}
	if repo.Count() != 0 {
		t.Fatalf("Count після видалення = %d", repo.Count())
	}
}

func TestMemoryRepositoryFilter(t *testing.T) {
	repo := NewMemoryRepository()
	devices := []domain.Device{
		{ID: "dev-001", Name: "Thermal", IPAddress: "192.168.1.50", Type: "sensor", Status: domain.StatusOnline},
		{ID: "dev-002", Name: "Gate", IPAddress: "192.168.1.1", Type: "gateway", Status: domain.StatusOnline},
		{ID: "dev-003", Name: "Relay", IPAddress: "192.168.1.77", Type: "controller", Status: domain.StatusOffline},
		{ID: "dev-004", Name: "Humidity", IPAddress: "192.168.1.51", Type: "sensor", Status: domain.StatusOffline},
	}
	for _, device := range devices {
		if err := repo.Create(device); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name   string
		filter domain.DeviceFilter
		want   int
	}{
		{"без фільтра", domain.DeviceFilter{}, 4},
		{"лише online", domain.DeviceFilter{Status: domain.StatusOnline}, 2},
		{"лише sensor", domain.DeviceFilter{Type: "sensor"}, 2},
		{"online sensor", domain.DeviceFilter{Status: domain.StatusOnline, Type: "sensor"}, 1},
		{"немає збігів", domain.DeviceFilter{Status: domain.StatusOffline, Type: "gateway"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(repo.GetAll(tc.filter)); got != tc.want {
				t.Fatalf("отримано %d, очікували %d", got, tc.want)
			}
		})
	}
}

func TestMemoryRepositoryConcurrentAccess(t *testing.T) {
	repo := NewMemoryRepository()
	var wg sync.WaitGroup

	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := fmt.Sprintf("dev-%03d", n)
			device := sampleDevice(id)
			if err := repo.Create(device); err != nil {
				t.Errorf("Create %s: %v", id, err)
			}
			repo.GetByID(id)
			repo.GetAll(domain.DeviceFilter{Status: domain.StatusOnline})
			repo.Update(id, device)
			repo.Count()
		}(i)
	}
	wg.Wait()

	if repo.Count() != 50 {
		t.Fatalf("Count = %d, очікували 50", repo.Count())
	}
}
