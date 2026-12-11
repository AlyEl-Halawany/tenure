package app

import "errors"

// Errors raised by the application layer that are not domain rule violations.
var (
	// ErrSessionNotFound means the refresh token is unknown, already revoked,
	// or has been replaced by a newer one.
	ErrSessionNotFound = errors.New("session not found")
	// ErrSessionExpired means the refresh token exists but is past its expiry.
	ErrSessionExpired = errors.New("session expired")
	// ErrUnauthenticated means no usable access token was presented.
	ErrUnauthenticated = errors.New("unauthenticated")
)
