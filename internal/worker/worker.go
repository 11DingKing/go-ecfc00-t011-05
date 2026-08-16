package worker

import (
	"context"
	"log/slog"
	"time"

	"reserve-patrol/internal/service"
)

type Worker struct {
	service  *service.Service
	interval time.Duration
	logger   *slog.Logger
}

func New(svc *service.Service, interval time.Duration, logger *slog.Logger) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		service:  svc,
		interval: interval,
		logger:   logger,
	}
}

func (w *Worker) Start(ctx context.Context) {
	w.logger.Info("background worker started", "interval", w.interval)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			w.logger.Info("background worker stopped")
			return
		case <-ticker.C:
			w.runOnce()
		}
	}
}

func (w *Worker) runOnce() {
	pending := w.service.ListPendingEscalations()
	for _, e := range pending {
		if _, err := w.service.EscalateEvent(e.ID); err != nil {
			w.logger.Warn("failed to escalate event", "event_id", e.ID, "error", err)
		} else {
			w.logger.Info("event auto-escalated to bureau", "event_id", e.ID, "type", e.Type)
		}
	}

	processed := w.service.ProcessTrajectoryQueue()
	if processed > 0 {
		w.logger.Info("trajectory batches retried successfully", "count", processed)
	}
}

func (w *Worker) RunOnce() {
	w.runOnce()
}
