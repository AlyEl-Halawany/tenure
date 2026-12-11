package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// User is an account that can hold bookings.
type User struct {
	ID           uuid.UUID
	Email        string
	DisplayName  string
	PasswordHash string
	CreatedAt    time.Time
}

// NormaliseEmail lower-cases and trims an address so uniqueness in the
// database matches what people expect.
func NormaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateEmail performs the structural checks that matter for storage. It
// deliberately does not try to be an RFC 5322 parser.
func ValidateEmail(email string) error {
	if email == "" {
		return Invalid("email", "email is required")
	}
	if len(email) > 254 {
		return Invalid("email", "email is too long")
	}
	at := strings.LastIndex(email, "@")
	if at < 1 || at == len(email)-1 {
		return Invalid("email", "email is not a valid address")
	}
	if !strings.Contains(email[at+1:], ".") {
		return Invalid("email", "email is not a valid address")
	}
	if strings.ContainsAny(email, " \t\r\n") {
		return Invalid("email", "email must not contain whitespace")
	}
	return nil
}
