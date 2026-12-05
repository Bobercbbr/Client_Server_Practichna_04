package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"device-registry/internal/domain"
	"device-registry/internal/repository"
)

const maxBodySize = 1 << 20 // 1 МБ

// DeviceHandler містить HTTP-обробники ресурсу /api/v1/devices.
type DeviceHandler struct {
	repo repository.DeviceRepository
	ids  atomic.Uint64
}

// NewDeviceHandler створює обробники поверх сховища.
func NewDeviceHandler(repo repository.DeviceRepository) *DeviceHandler {
	return &DeviceHandler{repo: repo}
}

// List повертає колекцію пристроїв із підтримкою ?status= та ?type=.
func (h *DeviceHandler) List(w http.ResponseWriter, r *http.Request) {
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	deviceType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))

	if status != "" && status != domain.StatusOnline && status != domain.StatusOffline {
		WriteError(w, http.StatusBadRequest, "Validation Error",
			"Параметр status має бути online або offline")
		return
	}
	if deviceType != "" && !isKnownType(deviceType) {
		WriteError(w, http.StatusBadRequest, "Validation Error",
			"Параметр type має бути sensor, gateway, controller або server")
		return
	}

	devices := h.repo.GetAll(domain.DeviceFilter{Status: status, Type: deviceType})
	WriteJSON(w, http.StatusOK, devices)
}

// Get повертає один пристрій за ідентифікатором.
func (h *DeviceHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	device, exists := h.repo.GetByID(id)
	if !exists {
		WriteError(w, http.StatusNotFound, "Resource Not Found",
			fmt.Sprintf("Пристрій з ID '%s' відсутній у реєстрі", id))
		return
	}
	WriteJSON(w, http.StatusOK, device)
}

// Create реєструє новий пристрій та повертає його зі статусом 201.
func (h *DeviceHandler) Create(w http.ResponseWriter, r *http.Request) {
	device, ok := decodeDevice(w, r)
	if !ok {
		return
	}
	if err := device.Validate(); err != nil {
		writeValidationError(w, err)
		return
	}

	device.ID = h.nextID()
	device.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	if err := h.repo.Create(device); err != nil {
		WriteError(w, http.StatusInternalServerError, "Internal Server Error",
			"Не вдалося зберегти пристрій у сховищі")
		return
	}

	w.Header().Set("Location", "/api/v1/devices/"+device.ID)
	WriteJSON(w, http.StatusCreated, device)
}

// Update повністю замінює пристрій за ідентифікатором.
func (h *DeviceHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	device, ok := decodeDevice(w, r)
	if !ok {
		return
	}
	if err := device.Validate(); err != nil {
		writeValidationError(w, err)
		return
	}

	device.ID = id
	device.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	updated, exists := h.repo.Update(id, device)
	if !exists {
		WriteError(w, http.StatusNotFound, "Resource Not Found",
			fmt.Sprintf("Пристрій з ID '%s' відсутній у реєстрі", id))
		return
	}
	WriteJSON(w, http.StatusOK, updated)
}

// Delete видаляє пристрій та повертає 204 No Content без тіла відповіді.
func (h *DeviceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !h.repo.Delete(id) {
		WriteError(w, http.StatusNotFound, "Resource Not Found",
			fmt.Sprintf("Пристрій з ID '%s' відсутній у реєстрі", id))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// nextID генерує унікальний ідентифікатор формату dev-001.
func (h *DeviceHandler) nextID() string {
	for {
		next := h.ids.Add(1)
		id := fmt.Sprintf("dev-%03d", next)
		if _, exists := h.repo.GetByID(id); !exists {
			return id
		}
	}
}

func decodeDevice(w http.ResponseWriter, r *http.Request) (domain.Device, bool) {
	var device domain.Device
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&device); err != nil {
		if errors.Is(err, io.EOF) {
			WriteError(w, http.StatusBadRequest, "Validation Error", "Тіло запиту не може бути порожнім")
			return domain.Device{}, false
		}
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &syntaxErr):
			WriteError(w, http.StatusBadRequest, "Malformed JSON",
				fmt.Sprintf("Синтаксична помилка JSON у позиції %d", syntaxErr.Offset))
		case errors.As(err, &typeErr):
			WriteError(w, http.StatusBadRequest, "Malformed JSON",
				fmt.Sprintf("Поле %s має некоректний тип значення", typeErr.Field))
		default:
			WriteError(w, http.StatusBadRequest, "Malformed JSON", "Не вдалося розібрати тіло запиту: "+err.Error())
		}
		return domain.Device{}, false
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		WriteError(w, http.StatusBadRequest, "Malformed JSON", "Тіло запиту має містити рівно один JSON-об'єкт")
		return domain.Device{}, false
	}
	return device, true
}

func writeValidationError(w http.ResponseWriter, err error) {
	var validation *domain.ValidationError
	if errors.As(err, &validation) {
		WriteError(w, http.StatusBadRequest, "Validation Error", validation.Error())
		return
	}
	WriteError(w, http.StatusBadRequest, "Validation Error", err.Error())
}

func isKnownType(deviceType string) bool {
	switch deviceType {
	case "sensor", "gateway", "controller", "server":
		return true
	default:
		return false
	}
}
