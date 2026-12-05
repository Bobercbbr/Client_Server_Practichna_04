// Package repository містить потокобезпечне сховище пристроїв у пам'яті.
package repository

import (
	"errors"
	"sort"
	"sync"

	"device-registry/internal/domain"
)

// ErrAlreadyExists повертається, коли пристрій із таким ID уже зареєстрований.
var ErrAlreadyExists = errors.New("device already exists")

// DeviceRepository описує контракт сховища, незалежний від його реалізації.
type DeviceRepository interface {
	GetAll(filter domain.DeviceFilter) []domain.Device
	GetByID(id string) (domain.Device, bool)
	Create(device domain.Device) error
	Update(id string, device domain.Device) (domain.Device, bool)
	Delete(id string) bool
	Count() int
}

// MemoryRepository зберігає пристрої в map під захистом sync.RWMutex.
type MemoryRepository struct {
	mu      sync.RWMutex
	storage map[string]domain.Device
}

// NewMemoryRepository створює порожнє сховище.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{storage: make(map[string]domain.Device)}
}

// GetAll повертає відфільтрований список, відсортований за ID.
func (r *MemoryRepository) GetAll(filter domain.DeviceFilter) []domain.Device {
	r.mu.RLock()
	devices := make([]domain.Device, 0, len(r.storage))
	for _, device := range r.storage {
		if filter.Matches(device) {
			devices = append(devices, device)
		}
	}
	r.mu.RUnlock()

	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices
}

// GetByID шукає пристрій за ідентифікатором.
func (r *MemoryRepository) GetByID(id string) (domain.Device, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	device, exists := r.storage[id]
	return device, exists
}

// Create додає новий пристрій. Повторний ID вважається конфліктом.
func (r *MemoryRepository) Create(device domain.Device) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.storage[device.ID]; exists {
		return ErrAlreadyExists
	}
	r.storage[device.ID] = device
	return nil
}

// Update повністю замінює пристрій за ID та повертає збережене значення.
func (r *MemoryRepository) Update(id string, device domain.Device) (domain.Device, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.storage[id]; !exists {
		return domain.Device{}, false
	}
	device.ID = id
	r.storage[id] = device
	return device, true
}

// Delete видаляє пристрій за ID та повідомляє, чи існував запис.
func (r *MemoryRepository) Delete(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.storage[id]; !exists {
		return false
	}
	delete(r.storage, id)
	return true
}

// Count повертає кількість зареєстрованих пристроїв.
func (r *MemoryRepository) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.storage)
}

// Seed додає початковий набір пристроїв, якщо сховище порожнє.
func (r *MemoryRepository) Seed(devices []domain.Device) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, device := range devices {
		if _, exists := r.storage[device.ID]; !exists {
			r.storage[device.ID] = device
		}
	}
}
