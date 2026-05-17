package http

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/truck-delivery/platform/pkg/logger"
	"go.uber.org/zap"
)

type Server struct {
	httpServer *http.Server
}

func NewServer(port int, router *Router) *Server {
	return &Server{
		httpServer: &http.Server{
			Addr:         fmt.Sprintf(":%d", port),
			Handler:      router.Setup(),
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
	}
}

func (s *Server) Run() error {
	logger.Info("server starting", zap.String("addr", s.httpServer.Addr))
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("server run: %w", err)
	}
	return nil
}

// Shutdown выполняет graceful shutdown с таймаутом 10 сек
func (s *Server) Shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		logger.Error("server shutdown", zap.Error(err))
	}
	logger.Info("server stopped")
}
