package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"device-registry/internal/domain"
	"device-registry/internal/httpserver"
	"device-registry/internal/repository"
	"device-registry/internal/webui"
)

type config struct {
	addr      string
	panelAddr string
	seed      bool
	demoPanic bool
}

func main() {
	log.SetFlags(0)

	cfg := config{
		addr:      envOr("REGISTRY_ADDR", ":8080"),
		panelAddr: envOr("REGISTRY_PANEL_ADDR", ":8081"),
	}
	flag.StringVar(&cfg.addr, "addr", cfg.addr, "адреса REST API, наприклад :8080")
	flag.StringVar(&cfg.panelAddr, "panel", cfg.panelAddr, "адреса веб-панелі моніторингу; порожнє значення вимикає її")
	flag.BoolVar(&cfg.seed, "seed", false, "заповнити сховище демонстраційними пристроями")
	flag.BoolVar(&cfg.demoPanic, "demo-panic", false, "увімкнути службовий маршрут /api/v1/_demo/panic")
	flag.Parse()

	repo := repository.NewMemoryRepository()
	if cfg.seed {
		repo.Seed(seedDevices())
	}

	apiServer := &http.Server{
		Addr:              cfg.addr,
		Handler:           httpserver.NewRouter(repo, httpserver.Options{DemoPanic: cfg.demoPanic}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	var panelServer *http.Server
	if cfg.panelAddr != "" {
		panelServer = &http.Server{
			Addr:              cfg.panelAddr,
			Handler:           webui.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
	}

	log.Println("=== Мережевий реєстр пристроїв (Device Registry API) ===")
	log.Println("[СЕРВЕР] Ініціалізація сховища даних (sync.RWMutex: active)")
	log.Println("[СЕРВЕР] Конвеєр Middleware підключено: RequestID, RealIP, Logger, Recoverer, CORS")
	log.Println("[СЕРВЕР] Маршрути Chi змонтовано на префіксі /api/v1/devices")
	if cfg.seed {
		log.Printf("[СЕРВЕР] Сховище заповнено демонстраційними даними: %d пристроїв", repo.Count())
	}

	errCh := make(chan error, 2)
	go func() {
		log.Printf("[СЕРВЕР] HTTP-сервер запущено на порту %s...", cfg.addr)
		if err := apiServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	if panelServer != nil {
		go func() {
			log.Printf("[СЕРВЕР] Веб-панель моніторингу: http://localhost%s", cfg.panelAddr)
			if err := panelServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case <-ctx.Done():
		log.Println("[СЕРВЕР] Отримано сигнал завершення. Запуск Graceful Shutdown...")
	case err := <-errCh:
		log.Printf("[СЕРВЕР] Помилка запуску: %v", err)
		os.Exit(1)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := apiServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("[СЕРВЕР] Помилка зупинки API: %v", err)
		}
	}()
	if panelServer != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := panelServer.Shutdown(shutdownCtx); err != nil {
				log.Printf("[СЕРВЕР] Помилка зупинки панелі: %v", err)
			}
		}()
	}
	wg.Wait()
	log.Println("[СЕРВЕР] Сервер коректно завершив роботу")
}

func seedDevices() []domain.Device {
	now := time.Now().UTC().Truncate(time.Second)
	return []domain.Device{
		{ID: "dev-001", Name: "Main Thermal Sensor", IPAddress: "192.168.1.50", Type: "sensor", Status: domain.StatusOnline, UpdatedAt: now.Add(-12 * time.Minute)},
		{ID: "dev-002", Name: "North Gate", IPAddress: "192.168.1.1", Type: "gateway", Status: domain.StatusOnline, UpdatedAt: now.Add(-6 * time.Minute)},
		{ID: "dev-003", Name: "Pump Relay", IPAddress: "192.168.1.77", Type: "controller", Status: domain.StatusOffline, UpdatedAt: now.Add(-38 * time.Minute)},
		{ID: "dev-004", Name: "Archive Node", IPAddress: "10.0.0.14", Type: "server", Status: domain.StatusOffline, UpdatedAt: now.Add(-2 * time.Hour)},
		{ID: "dev-005", Name: "Humidity Sensor", IPAddress: "192.168.1.51", Type: "sensor", Status: domain.StatusOnline, UpdatedAt: now.Add(-3 * time.Minute)},
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
