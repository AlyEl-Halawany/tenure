package domain

import (
	"errors"
	"fmt"
)

// Sentinel errors the transport layer maps to HTTP status codes. Callers test
// them with errors.Is; the wrappers below add context without hiding the
// sentinel.
var (
	ErrNotFound               = errors.New("not found")
	ErrSlotTaken              = errors.New("slot is already held")
	ErrSlotAvailable          = errors.New("slot is available; book it instead of queueing")
	ErrForbidden              = errors.New("not permitted")
	ErrResourceInactive       = errors.New("resource is inactive")
	ErrHoldExpired            = errors.New("hold has expired")
	ErrCancellationClosed     = errors.New("cancellation window has closed")
	ErrDuplicateWaitlistEntry = errors.New("waitlist entry already exists")
	ErrEmailTaken             = errors.New("email is already registered")
	ErrInvalidCredentials     = errors.New("invalid credentials")
	ErrTokenInvalid           = errors.New("token is invalid")
	ErrIllegalTransition      = errors.New("illegal state transition")
)

// ValidationError reports a request that is well-formed but not acceptable.
// Field names the offending input so the client can highlight it.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// Invalid is a shorthand for returning a validation error from a domain rule.
func Invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}
