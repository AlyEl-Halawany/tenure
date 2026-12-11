package token

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func fixedClock(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func TestIssueAndVerifyRoundTrip(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	issuer := NewIssuer([]byte("secret"), 15*time.Minute, fixedClock(now))
	userID := uuid.New()

	raw, issued, err := issuer.Issue(userID)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !issued.ExpiresAt.Equal(now.Add(15 * time.Minute)) {
		t.Fatalf("unexpected expiry: %s", issued.ExpiresAt)
	}

	claims, err := issuer.Verify(raw)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.Subject != userID {
		t.Fatalf("subject = %s, want %s", claims.Subject, userID)
	}
}

func TestVerifyRejectsExpiredToken(t *testing.T) {
	issuedAt := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	issuer := NewIssuer([]byte("secret"), time.Minute, fixedClock(issuedAt))
	raw, _, err := issuer.Issue(uuid.New())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	later := NewIssuer([]byte("secret"), time.Minute, fixedClock(issuedAt.Add(2*time.Minute)))
	if _, err := later.Verify(raw); !errors.Is(err, ErrExpired) {
		t.Fatalf("err = %v, want ErrExpired", err)
	}
}

func TestVerifyRejectsTamperedPayload(t *testing.T) {
	issuer := NewIssuer([]byte("secret"), time.Minute, nil)
	raw, _, err := issuer.Issue(uuid.New())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected token shape")
	}
	// Flip a character in the payload segment.
	body := []byte(parts[1])
	if body[0] == 'e' {
		body[0] = 'f'
	} else {
		body[0] = 'e'
	}
	if _, err := issuer.Verify(parts[0] + "." + string(body) + "." + parts[2]); !errors.Is(err, ErrSignature) {
		t.Fatalf("err = %v, want ErrSignature", err)
	}
}

func TestVerifyRejectsWrongSecret(t *testing.T) {
	issuer := NewIssuer([]byte("secret"), time.Minute, nil)
	raw, _, err := issuer.Issue(uuid.New())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	other := NewIssuer([]byte("different"), time.Minute, nil)
	if _, err := other.Verify(raw); !errors.Is(err, ErrSignature) {
		t.Fatalf("err = %v, want ErrSignature", err)
	}
}

func TestVerifyRejectsAlgNone(t *testing.T) {
	issuer := NewIssuer([]byte("secret"), time.Minute, nil)
	// header {"alg":"none","typ":"JWT"} and an empty signature.
	raw := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOiJ4In0."
	if _, err := issuer.Verify(raw); !errors.Is(err, ErrMalformed) {
		t.Fatalf("err = %v, want ErrMalformed", err)
	}
}
