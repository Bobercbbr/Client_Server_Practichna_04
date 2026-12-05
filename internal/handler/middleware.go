package handler

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

// LoggingMiddleware вимірює тривалість запиту та друкує структурований журнал.
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r)

		client := r.RemoteAddr
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			client = host
		}
		log.Printf("[HTTP] %s - %s %s -> %d %s (%s)",
			client,
			r.Method,
			r.URL.RequestURI(),
			recorder.status,
			http.StatusText(recorder.status),
			time.Since(start).Round(time.Microsecond),
		)
	})
}

// RecovererMiddleware перехоплює паніку в хендлері та не дає серверу впасти.
func RecovererMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("[PANIC] %s %s: %v\n%s", r.Method, r.URL.Path, recovered, debug.Stack())
				if recorder, ok := w.(*statusRecorder); ok && recorder.wroteHeader {
					return
				}
				WriteError(w, http.StatusInternalServerError, "Internal Server Error",
					"Внутрішня помилка сервера. Запит не виконано.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// CORSMiddleware дозволяє міждоменні запити з браузерних панелей.
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Max-Age", "86400")
		w.Header().Add("Vary", "Origin")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// statusRecorder зберігає статус і розмір відповіді для журналу.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.status = status
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(data)
	r.bytes += n
	return n, err
}

func (r *statusRecorder) String() string {
	return fmt.Sprintf("status=%d bytes=%d", r.status, r.bytes)
}

// NormalizeFilter приводить query-параметри до нижнього регістру.
func NormalizeFilter(raw map[string][]string) (status, deviceType string) {
	if values, ok := raw["status"]; ok && len(values) > 0 {
		status = strings.ToLower(strings.TrimSpace(values[0]))
	}
	if values, ok := raw["type"]; ok && len(values) > 0 {
		deviceType = strings.ToLower(strings.TrimSpace(values[0]))
	}
	return status, deviceType
}
