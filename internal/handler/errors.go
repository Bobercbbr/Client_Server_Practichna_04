package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// APIError - єдиний формат помилкової відповіді сервісу.
type APIError struct {
	Error     string    `json:"error"`
	Message   string    `json:"message"`
	Status    int       `json:"status"`
	Timestamp time.Time `json:"timestamp"`
}

// WriteJSON серіалізує довільне значення у JSON із заданим статусом.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("[HTTP] не вдалося серіалізувати відповідь: %v", err)
	}
}

// WriteError формує стандартизовану помилку у форматі Problem Details.
func WriteError(w http.ResponseWriter, status int, title, message string) {
	WriteJSON(w, status, APIError{
		Error:     title,
		Message:   message,
		Status:    status,
		Timestamp: time.Now().UTC().Truncate(time.Second),
	})
}

// NotFoundHandler відповідає на невідомі маршрути.
func NotFoundHandler(w http.ResponseWriter, r *http.Request) {
	WriteError(w, http.StatusNotFound, "Resource Not Found",
		"Маршрут "+r.Method+" "+r.URL.Path+" не зареєстрований у сервісі")
}

// MethodNotAllowedHandler відповідає на непідтримувані HTTP-методи.
func MethodNotAllowedHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", "GET, POST, PUT, DELETE, OPTIONS")
	WriteError(w, http.StatusMethodNotAllowed, "Method Not Allowed",
		"Метод "+r.Method+" не підтримується для ресурсу "+r.URL.Path)
}
