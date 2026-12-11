// Package token issues and verifies the bearer tokens the API hands out. It
// implements HS256 JWTs directly on the standard library rather than pulling a
// JWT dependency for one algorithm.
package token

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrMalformed = errors.New("token is malformed")
	ErrSignature = errors.New("token signature does not verify")
	ErrExpired   = errors.New("token has expired")
)

// Claims is the payload of an access token.
type Claims struct {
	Subject   uuid.UUID
	IssuedAt  time.Time
	ExpiresAt time.Time
	ID        uuid.UUID
}

type header struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type payload struct {
	Sub string `json:"sub"`
	Iat int64  `json:"iat"`
	Exp int64  `json:"exp"`
	Jti string `json:"jti"`
}

// Issuer signs and verifies tokens with a shared secret.
type Issuer struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewIssuer(secret []byte, ttl time.Duration, now func() time.Time) *Issuer {
	if now == nil {
		now = time.Now
	}
	return &Issuer{secret: secret, ttl: ttl, now: now}
}

// Issue returns a signed token for a user and the claims it encodes.
func (i *Issuer) Issue(userID uuid.UUID) (string, Claims, error) {
	now := i.now().UTC()
	claims := Claims{
		Subject:   userID,
		IssuedAt:  now,
		ExpiresAt: now.Add(i.ttl),
		ID:        uuid.New(),
	}
	head, err := json.Marshal(header{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", Claims{}, err
	}
	body, err := json.Marshal(payload{
		Sub: userID.String(),
		Iat: claims.IssuedAt.Unix(),
		Exp: claims.ExpiresAt.Unix(),
		Jti: claims.ID.String(),
	})
	if err != nil {
		return "", Claims{}, err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	signature := i.sign(signingInput)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), claims, nil
}

// Verify checks the signature and expiry of a token and returns its claims.
func (i *Issuer) Verify(raw string) (Claims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return Claims{}, ErrMalformed
	}
	headJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrMalformed
	}
	var head header
	if err := json.Unmarshal(headJSON, &head); err != nil {
		return Claims{}, ErrMalformed
	}
	// Only HS256 is accepted. The algorithm is checked before the signature so
	// that "none" and public-key algorithms are rejected outright rather than
	// compared as if they were HMACs.
	if head.Alg != "HS256" {
		return Claims{}, fmt.Errorf("%w: unsupported alg %q", ErrMalformed, head.Alg)
	}

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Claims{}, ErrMalformed
	}
	if !hmac.Equal(signature, i.sign(parts[0]+"."+parts[1])) {
		return Claims{}, ErrSignature
	}

	bodyJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrMalformed
	}
	var body payload
	if err := json.Unmarshal(bodyJSON, &body); err != nil {
		return Claims{}, ErrMalformed
	}

	subject, err := uuid.Parse(body.Sub)
	if err != nil {
		return Claims{}, ErrMalformed
	}
	id, err := uuid.Parse(body.Jti)
	if err != nil {
		return Claims{}, ErrMalformed
	}
	claims := Claims{
		Subject:   subject,
		IssuedAt:  time.Unix(body.Iat, 0).UTC(),
		ExpiresAt: time.Unix(body.Exp, 0).UTC(),
		ID:        id,
	}
	if !i.now().Before(claims.ExpiresAt) {
		return Claims{}, ErrExpired
	}
	return claims, nil
}

func (i *Issuer) sign(input string) []byte {
	mac := hmac.New(sha256.New, i.secret)
	mac.Write([]byte(input))
	return mac.Sum(nil)
}
