// Package httpserver збирає маршрути, middleware та HTTP-обробники.
package httpserver

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"device-registry/internal/handler"
	"device-registry/internal/repository"
)

// Options керує додатковими можливостями маршрутизатора.
type Options struct {
	// DemoPanic відкриває службовий маршрут, який навмисно панікує,
	// щоб продемонструвати роботу Recoverer. У звичайному режимі вимкнений.
	DemoPanic bool
}

// NewRouter створює кореневий chi.Router з повним конвеєром middleware.
func NewRouter(repo repository.DeviceRepository, opts Options) http.Handler {
	r := chi.NewRouter()

	// Порядок важливий: логер зовні, щоб зафіксувати статус 500 після recover.
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(handler.LoggingMiddleware)
	r.Use(handler.RecovererMiddleware)
	r.Use(handler.CORSMiddleware)

	r.NotFound(handler.NotFoundHandler)
	r.MethodNotAllowed(handler.MethodNotAllowedHandler)

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		handler.WriteJSON(w, http.StatusOK, map[string]any{
			"service": "Device Registry API",
			"version": "v1",
			"docs":    "/api/v1/devices",
			"health":  "/healthz",
			"time":    time.Now().UTC().Truncate(time.Second),
		})
	})
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		handler.WriteJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"devices": repo.Count(),
			"time":    time.Now().UTC().Truncate(time.Second),
		})
	})

	devices := handler.NewDeviceHandler(repo)
	r.Route("/api/v1/devices", func(r chi.Router) {
		r.Get("/", devices.List)
		r.Post("/", devices.Create)

		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", devices.Get)
			r.Put("/", devices.Update)
			r.Delete("/", devices.Delete)
		})
	})

	if opts.DemoPanic {
		r.Get("/api/v1/_demo/panic", func(w http.ResponseWriter, r *http.Request) {
			panic("навмисна паніка для перевірки Recoverer")
		})
	}

	return r
}
