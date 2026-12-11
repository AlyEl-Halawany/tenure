package http

import (
	"net/http"
	"time"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

type resourceDTO struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Kind               string `json:"kind"`
	Location           string `json:"location"`
	Capacity           int    `json:"capacity"`
	HoldTTLSeconds     int    `json:"hold_ttl_seconds"`
	CancellationWindow int    `json:"cancellation_window_seconds"`
	MaxBookingSeconds  int    `json:"max_booking_seconds"`
	Active             bool   `json:"active"`
	CreatedAt          string `json:"created_at"`
}

func newResourceDTO(r domain.Resource) resourceDTO {
	return resourceDTO{
		ID:                 r.ID.String(),
		Name:               r.Name,
		Kind:               string(r.Kind),
		Location:           r.Location,
		Capacity:           r.Capacity,
		HoldTTLSeconds:     int(r.HoldTTL.Seconds()),
		CancellationWindow: int(r.CancellationWindow.Seconds()),
		MaxBookingSeconds:  int(r.MaxBooking.Seconds()),
		Active:             r.Active,
		CreatedAt:          r.CreatedAt.Format(time.RFC3339),
	}
}

func (s *Server) handleListResources(w http.ResponseWriter, r *http.Request) {
	filter := app.ResourceFilter{
		ActiveOnly: r.URL.Query().Get("include_inactive") != "true",
	}
	if kind := r.URL.Query().Get("kind"); kind != "" {
		parsed, err := domain.ParseResourceKind(kind)
		if err != nil {
			writeDomainError(w, r, err)
			return
		}
		filter.Kind = parsed
	}
	resources, err := s.services.Resources.List(r.Context(), filter)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	out := make([]resourceDTO, 0, len(resources))
	for _, resource := range resources {
		out = append(out, newResourceDTO(resource))
	}
	writeJSON(w, http.StatusOK, map[string]any{"resources": out})
}

func (s *Server) handleGetResource(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	resource, err := s.services.Resources.Get(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newResourceDTO(*resource))
}

func (s *Server) handleCreateResource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name                     string `json:"name"`
		Kind                     string `json:"kind"`
		Location                 string `json:"location"`
		Capacity                 int    `json:"capacity"`
		HoldTTLSeconds           int    `json:"hold_ttl_seconds"`
		CancellationWindowSecond int    `json:"cancellation_window_seconds"`
		MaxBookingSeconds        int    `json:"max_booking_seconds"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	userID, _ := UserID(r.Context())
	kind, err := domain.ParseResourceKind(req.Kind)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	resource, err := s.services.Resources.Create(r.Context(), app.CreateResourceCommand{
		ActorID:            userID,
		Name:               req.Name,
		Kind:               kind,
		Location:           req.Location,
		Capacity:           req.Capacity,
		HoldTTL:            seconds(req.HoldTTLSeconds),
		CancellationWindow: seconds(req.CancellationWindowSecond),
		MaxBooking:         seconds(req.MaxBookingSeconds),
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newResourceDTO(*resource))
}

func seconds(n int) time.Duration {
	if n <= 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}
