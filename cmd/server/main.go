package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"reserve-patrol/internal/notify"
	"reserve-patrol/internal/service"
	"reserve-patrol/internal/store"
	"reserve-patrol/internal/transport"
	"reserve-patrol/internal/worker"
)

type Config struct {
	Port                     int     `json:"port"`
	DataPath                 string  `json:"data_path"`
	EscalationTimeoutMinutes int     `json:"escalation_timeout_minutes"`
	MinCoveragePercent       float64 `json:"min_coverage_percent"`
	WorkerIntervalSeconds    int     `json:"worker_interval_seconds"`
}

func defaultConfig() Config {
	return Config{
		Port:                     56713,
		DataPath:                 "",
		EscalationTimeoutMinutes: 120,
		MinCoveragePercent:       80.0,
		WorkerIntervalSeconds:    30,
	}
}

func loadConfig() Config {
	cfg := defaultConfig()
	if data, err := os.ReadFile("config.json"); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	if v := os.Getenv("PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Port = p
		}
	}
	if v := os.Getenv("DATA_PATH"); v != "" {
		cfg.DataPath = v
	}
	if v := os.Getenv("ESCALATION_TIMEOUT_MINUTES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.EscalationTimeoutMinutes = n
		}
	}
	if v := os.Getenv("MIN_COVERAGE_PERCENT"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.MinCoveragePercent = f
		}
	}
	if v := os.Getenv("WORKER_INTERVAL_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.WorkerIntervalSeconds = n
		}
	}
	return cfg
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := loadConfig()

	st := store.New(cfg.DataPath)
	notifier := notify.NewInMemory()
	svc := service.New(st, notifier,
		service.WithEscalationTimeout(time.Duration(cfg.EscalationTimeoutMinutes)*time.Minute),
		service.WithMinCoverage(cfg.MinCoveragePercent),
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st.StartSnapshotter(ctx, 5*time.Minute)

	wrk := worker.New(svc, time.Duration(cfg.WorkerIntervalSeconds)*time.Second, logger)
	go wrk.Start(ctx)

	handler := transport.NewHandler(svc, logger)
	server := &http.Server{
		Addr:         ":" + strconv.Itoa(cfg.Port),
		Handler:      handler.Routes(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("server starting", "port", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	logger.Info("shutting down server")
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = server.Shutdown(shutdownCtx)
	_ = st.Snapshot()

	logger.Info("server stopped")
}
