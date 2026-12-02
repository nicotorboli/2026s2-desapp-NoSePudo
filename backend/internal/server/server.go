package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/middleware"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/server/docs"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/server/ops"
)

type Server struct {
	httpServer  *http.Server
	router      *http.ServeMux
	logger      *slog.Logger
	controllers *controller.Container
	middleware  *middleware.Container
}

func NewServer(
	addr string,
	logger *slog.Logger,
	controllers *controller.Container,
	middlewareContainer *middleware.Container,
	contractPath string,
	metrics *middleware.Metrics,
	healthCheck ops.HealthCheck,
	metricsHandler http.Handler,
) *Server {
	s := &Server{
		logger:      logger,
		controllers: controllers,
		middleware:  middlewareContainer,
	}

	// El router no existe hasta que buildMux corre sobre la descripción que
	// devuelve routes(). Mientras tanto no hay ningún mux en alcance al que
	// registrarle una ruta por fuera de la tabla.
	s.router = buildMux(s.routes(), s.logger, s.middleware)

	// metrics envuelve el mux entero (no cada ruta) para contar también los
	// 404/405. ops.Mount y docs.Mount se antepone después, así que health,
	// /metrics y los docs quedan fuera de la instrumentación.
	instrumented := metrics.Observe(s.router)
	combined := ops.Mount(healthCheck, metricsHandler, docs.Mount(contractPath, instrumented))

	handler := middleware.Chain(
		combined,
		middleware.CorrelationID,
		middleware.CORS,
		middleware.RequestLogger(s.logger),
	)

	s.httpServer = &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.httpServer.Handler.ServeHTTP(w, r)
}

func (s *Server) Run(ctx context.Context) error {
	serverErr := make(chan error, 1)

	go func() {
		s.logger.Info(fmt.Sprintf("HTTP server listening at %s", s.httpServer.Addr))
		if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- fmt.Errorf("listen and serve: %w", err)
		}
		close(serverErr)
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		s.logger.Info("Shutting down HTTP server gracefully")
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("server shutdown: %w", err)
		}
		return nil
	}
}
