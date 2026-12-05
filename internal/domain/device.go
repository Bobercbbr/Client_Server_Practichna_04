// Package domain містить доменні моделі реєстру пристроїв.
package domain

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// Статуси життєвого циклу пристрою.
const (
	StatusOnline  = "online"
	StatusOffline = "offline"
)

// Допустимі типи вузлів мережі.
var allowedTypes = map[string]bool{
	"sensor":     true,
	"gateway":    true,
	"controller": true,
	"server":     true,
}

// Device описує фізичний або віртуальний вузол реєстру.
type Device struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	IPAddress string    `json:"ip_address"`
	Type      string    `json:"type"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Validate перевіряє обов'язкові поля та формат значень.
func (d *Device) Validate() error {
	d.Name = strings.TrimSpace(d.Name)
	d.IPAddress = strings.TrimSpace(d.IPAddress)
	d.Type = strings.ToLower(strings.TrimSpace(d.Type))
	d.Status = strings.ToLower(strings.TrimSpace(d.Status))

	if d.Name == "" {
		return NewValidationError("name", "поле name є обов'язковим")
	}
	if len(d.Name) > 120 {
		return NewValidationError("name", "довжина name не може перевищувати 120 символів")
	}
	if d.IPAddress == "" {
		return NewValidationError("ip_address", "поле ip_address є обов'язковим")
	}
	if net.ParseIP(d.IPAddress) == nil {
		return NewValidationError("ip_address", fmt.Sprintf("значення %q не є коректною IP-адресою", d.IPAddress))
	}
	if d.Type == "" {
		return NewValidationError("type", "поле type є обов'язковим")
	}
	if !allowedTypes[d.Type] {
		return NewValidationError("type", "допустимі типи: sensor, gateway, controller, server")
	}
	if d.Status == "" {
		d.Status = StatusOffline
	}
	if d.Status != StatusOnline && d.Status != StatusOffline {
		return NewValidationError("status", "статус має бути online або offline")
	}
	return nil
}

// ValidationError описує помилку перевірки одного поля.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// NewValidationError створює помилку валідації для вказаного поля.
func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}
