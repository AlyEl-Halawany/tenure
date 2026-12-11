package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

// maxBodyBytes caps request bodies. Nothing this API accepts is large.
const maxBodyBytes = 1 << 20

// errorBody is the single error shape the API returns.
type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Field   string `json:"field,omitempty"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Default().Error("write response", "error", err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, code, message, field string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	body.Error.Field = field
	writeJSON(w, status, body)
}

// writeDomainError maps a domain or application error onto the HTTP contract.
// Unknown errors become a 500 with no internal detail in the response body.
func writeDomainError(w http.ResponseWriter, r *http.Request, err error) {
	var validation *domain.ValidationError
	switch {
	case errors.As(err, &validation):
		writeError(w, http.StatusUnprocessableEntity, "invalid_request", validation.Message, validation.Field)
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "The requested item does not exist.", "")
	case errors.Is(err, domain.ErrSlotTaken):
		writeError(w, http.StatusConflict, "slot_taken",
			"Another booking holds this slot. Join the waitlist to be offered it when it frees up.", "")
	case errors.Is(err, domain.ErrSlotAvailable):
		writeError(w, http.StatusConflict, "slot_available",
			"This slot is free; book it directly instead of joining the waitlist.", "")
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "You do not have access to this item.", "")
	case errors.Is(err, domain.ErrResourceInactive):
		writeError(w, http.StatusConflict, "resource_inactive", "This resource is not bookable.", "")
	case errors.Is(err, domain.ErrHoldExpired):
		writeError(w, http.StatusConflict, "hold_expired",
			"The hold on this slot expired. Start a new booking.", "")
	case errors.Is(err, domain.ErrCancellationClosed):
		writeError(w, http.StatusConflict, "cancellation_closed",
			"This booking can no longer be cancelled; the cancellation window has closed.", "")
	case errors.Is(err, domain.ErrDuplicateWaitlistEntry):
		writeError(w, http.StatusConflict, "waitlist_duplicate",
			"You are already queued for this slot.", "")
	case errors.Is(err, domain.ErrEmailTaken):
		writeError(w, http.StatusConflict, "email_taken", "That email is already registered.", "email")
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.", "")
	case errors.Is(err, domain.ErrTokenInvalid):
		writeError(w, http.StatusUnauthorized, "invalid_token", "The token is not valid.", "")
	case errors.Is(err, app.ErrSessionExpired):
		writeError(w, http.StatusUnauthorized, "session_expired", "The session has expired. Sign in again.", "")
	case errors.Is(err, app.ErrSessionNotFound):
		writeError(w, http.StatusUnauthorized, "invalid_token", "The token is not valid.", "")
	case errors.Is(err, app.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Authentication is required.", "")
	case errors.Is(err, domain.ErrIllegalTransition):
		writeError(w, http.StatusConflict, "illegal_transition", err.Error(), "")
	default:
		slog.Default().ErrorContext(r.Context(), "unhandled error", "error", err.Error(), "path", r.URL.Path)
		writeError(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", "")
	}
}

// decodeJSON reads a JSON body into dst, rejecting unknown fields so typos do
// not pass silently.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.Is(err, io.EOF):
			return domain.Invalid("body", "a JSON body is required")
		case errors.As(err, &syntaxErr):
			return domain.Invalid("body", "the JSON body is malformed")
		case errors.As(err, &typeErr):
			return domain.Invalid(typeErr.Field, "the value has the wrong type")
		default:
			return domain.Invalid("body", err.Error())
		}
	}
	// A second value in the body means the client sent something we did not
	// expect; refuse it rather than ignore it.
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return domain.Invalid("body", "the request body must contain exactly one JSON object")
	}
	return nil
}
