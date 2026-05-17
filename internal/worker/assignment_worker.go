package worker

import (
	"context"
	"time"

	assignmentUC "github.com/truck-delivery/platform/internal/usecase/assignment"
	"github.com/truck-delivery/platform/pkg/logger"
	"go.uber.org/zap"
)

// AssignmentWorker каждые N секунд проверяет просроченные pending-assignments
// и запускает повторный поиск водителя
type AssignmentWorker struct {
	uc       assignmentUC.UseCase
	interval time.Duration
}

func NewAssignmentWorker(uc assignmentUC.UseCase) *AssignmentWorker {
	return &AssignmentWorker{
		uc:       uc,
		interval: 15 * time.Second,
	}
}

func (w *AssignmentWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	logger.Info("assignment worker started", zap.Duration("interval", w.interval))

	for {
		select {
		case <-ctx.Done():
			logger.Info("assignment worker stopped")
			return
		case <-ticker.C:
			if err := w.uc.ExpireAndReassign(ctx); err != nil {
				logger.Error("assignment worker tick", zap.Error(err))
			}
		}
	}
}
