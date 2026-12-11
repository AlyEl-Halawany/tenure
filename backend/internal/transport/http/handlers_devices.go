package http

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

func (s *Server) handleRegisterDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	if req.Token == "" {
		writeDomainError(w, r, domain.Invalid("token", "token is required"))
		return
	}
	if req.Platform != "ios" && req.Platform != "android" {
		writeDomainError(w, r, domain.Invalid("platform", "platform must be ios or android"))
		return
	}
	userID, _ := UserID(r.Context())
	now := s.clock.Now().UTC()
	err := s.tx.InTx(r.Context(), func(ctx context.Context, st app.Store) error {
		return st.UpsertDeviceToken(ctx, &domain.DeviceToken{
			ID:         uuid.New(),
			UserID:     userID,
			Token:      req.Token,
			Platform:   req.Platform,
			CreatedAt:  now,
			LastSeenAt: now,
		})
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	userID, _ := UserID(r.Context())
	if err := s.store.DeleteDeviceToken(r.Context(), userID, req.Token); err != nil {
		writeDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	userID, _ := UserID(r.Context())
	notifications, err := s.store.ListNotifications(r.Context(), userID, 50)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	type notificationDTO struct {
		ID        string         `json:"id"`
		Kind      string         `json:"kind"`
		Payload   map[string]any `json:"payload"`
		CreatedAt string         `json:"created_at"`
		Read      bool           `json:"read"`
	}
	out := make([]notificationDTO, 0, len(notifications))
	for _, n := range notifications {
		out = append(out, notificationDTO{
			ID:        n.ID.String(),
			Kind:      n.Kind,
			Payload:   n.Payload,
			CreatedAt: n.CreatedAt.Format(time.RFC3339),
			Read:      n.DeliveredAt != nil,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": out})
}
