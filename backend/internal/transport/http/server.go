package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
)

// Deps is what the HTTP layer needs from the rest of the program.
type Deps struct {
	Services  *app.Services
	Store     app.Store
	Tx        app.Transactor
	Clock     app.Clock
	Logger    *slog.Logger
	Readiness func(context.Context) error
	// AllowedOrigins enables CORS for browser clients. Empty disables it.
	AllowedOrigins []string
}

type Server struct {
	services *app.Services
	store    app.Store
	tx       app.Transactor
	clock    app.Clock
	logger   *slog.Logger
	handler  http.Handler
}

func NewServer(d Deps) *Server {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		services: d.Services,
		store:    d.Store,
		tx:       d.Tx,
		clock:    d.Clock,
		logger:   logger,
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if d.Readiness != nil {
			if err := d.Readiness(r.Context()); err != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	mux.HandleFunc("POST /v1/auth/register", s.handleRegister)
	mux.HandleFunc("POST /v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /v1/auth/refresh", s.handleRefresh)
	mux.HandleFunc("POST /v1/auth/logout", s.handleLogout)

	protected := func(pattern string, handler http.HandlerFunc) {
		mux.Handle(pattern, withAuth(s.services.Auth, handler))
	}
	protected("GET /v1/me", s.handleMe)
	protected("GET /v1/resources", s.handleListResources)
	protected("POST /v1/resources", s.handleCreateResource)
	protected("GET /v1/resources/{id}", s.handleGetResource)
	protected("POST /v1/bookings", s.handleCreateBooking)
	protected("GET /v1/bookings", s.handleListBookings)
	protected("GET /v1/bookings/{id}", s.handleGetBooking)
	protected("POST /v1/bookings/{id}/confirm", s.handleConfirmBooking)
	protected("POST /v1/bookings/{id}/cancel", s.handleCancelBooking)
	protected("GET /v1/bookings/{id}/audit", s.handleBookingAudit)
	protected("POST /v1/waitlist", s.handleJoinWaitlist)
	protected("GET /v1/waitlist", s.handleListWaitlist)
	protected("DELETE /v1/waitlist/{id}", s.handleCancelWaitlist)
	protected("POST /v1/devices", s.handleRegisterDevice)
	protected("DELETE /v1/devices", s.handleDeleteDevice)
	protected("GET /v1/notifications", s.handleListNotifications)

	s.handler = withRequestContext(logger, withRecovery(withCORS(d.AllowedOrigins, mux)))
	return s
}

func (s *Server) Handler() http.Handler { return s.handler }

// Run serves until the context is cancelled, then drains connections for the
// grace period before returning.
func (s *Server) Run(ctx context.Context, addr string, grace time.Duration) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(s.logger.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.InfoContext(ctx, "http server listening", "addr", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	s.logger.Info("http server shutting down", "grace", grace.String())
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	return <-errCh
}
