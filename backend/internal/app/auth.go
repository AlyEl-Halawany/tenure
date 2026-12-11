package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
	"github.com/AlyEl-Halawany/tenure/backend/internal/token"
)

// Session is what a client gets back from register, login and refresh.
type Session struct {
	User             domain.User
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

type AuthService struct {
	tx     Transactor
	store  Store
	clock  Clock
	tokens *token.Issuer
	opts   Options
}

// dummyHash is compared against when the email is unknown, so that a failed
// login costs the same time whether or not the account exists.
var dummyHash = []byte("$2a$12$C6UzMDM.H6dfI/f/IKcEeO1j0iZ6cM9J0i6xT8r3Jm2H0wX8YQ5Uu")

const minPasswordLength = 10

// Register creates an account and signs the new user in.
func (s *AuthService) Register(ctx context.Context, email, displayName, password string) (*Session, error) {
	email = domain.NormaliseEmail(email)
	if err := domain.ValidateEmail(email); err != nil {
		return nil, err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return nil, domain.Invalid("display_name", "display name is required")
	}
	if len(displayName) > 120 {
		return nil, domain.Invalid("display_name", "display name must be 120 characters or fewer")
	}
	if len(password) < minPasswordLength {
		return nil, domain.Invalid("password", fmt.Sprintf("password must be at least %d characters", minPasswordLength))
	}

	cost := s.opts.BcryptCost
	if cost == 0 {
		cost = bcrypt.DefaultCost
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	now := s.clock.Now().UTC()
	user := &domain.User{
		ID:           uuid.New(),
		Email:        email,
		DisplayName:  displayName,
		PasswordHash: string(hash),
		CreatedAt:    now,
	}

	var session *Session
	err = s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		if err := st.CreateUser(ctx, user); err != nil {
			return err
		}
		if err := recordAudit(ctx, st, now, domain.ActorUser, &user.ID, "user.registered",
			"user", user.ID, map[string]any{"email": user.Email}); err != nil {
			return err
		}
		var id uuid.UUID
		session, id, err = s.issueSession(ctx, st, *user, now)
		_ = id
		return err
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

// Login verifies a password and starts a session.
func (s *AuthService) Login(ctx context.Context, email, password string) (*Session, error) {
	email = domain.NormaliseEmail(email)

	user, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Spend the same time as a real comparison, then fail identically.
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, domain.ErrInvalidCredentials
	}

	now := s.clock.Now().UTC()
	var session *Session
	err = s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		var err error
		var id uuid.UUID
		session, id, err = s.issueSession(ctx, st, *user, now)
		_ = id
		return err
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

// Refresh rotates a refresh token: the presented token is revoked and a new
// pair is issued. A token that has already been rotated cannot be replayed.
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (*Session, error) {
	now := s.clock.Now().UTC()
	hash := hashRefreshToken(refreshToken)

	var session *Session
	err := s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		stored, err := st.LockSession(ctx, hash)
		if err != nil {
			if errors.Is(err, ErrSessionNotFound) {
				return domain.ErrTokenInvalid
			}
			return err
		}
		if stored.RevokedAt != nil {
			return domain.ErrTokenInvalid
		}
		if !now.Before(stored.ExpiresAt) {
			return ErrSessionExpired
		}
		user, err := st.GetUser(ctx, stored.UserID)
		if err != nil {
			return err
		}

		var replacementID uuid.UUID
		session, replacementID, err = s.issueSession(ctx, st, *user, now)
		if err != nil {
			return err
		}
		return st.RevokeSession(ctx, stored.ID, &replacementID, now)
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

// Logout revokes a refresh token. Access tokens are short-lived and are not
// tracked, so they simply expire.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	now := s.clock.Now().UTC()
	hash := hashRefreshToken(refreshToken)
	return s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		stored, err := st.LockSession(ctx, hash)
		if err != nil {
			if errors.Is(err, ErrSessionNotFound) {
				return nil // logging out twice is not an error
			}
			return err
		}
		if stored.RevokedAt != nil {
			return nil
		}
		return st.RevokeSession(ctx, stored.ID, nil, now)
	})
}

// VerifyAccessToken is used by the transport layer's authentication
// middleware.
func (s *AuthService) VerifyAccessToken(raw string) (uuid.UUID, error) {
	claims, err := s.tokens.Verify(raw)
	if err != nil {
		if errors.Is(err, token.ErrExpired) {
			return uuid.Nil, ErrSessionExpired
		}
		return uuid.Nil, domain.ErrTokenInvalid
	}
	return claims.Subject, nil
}

// issueSession mints an access token and a stored refresh token, returning the
// session and the id of the row written. It runs inside the caller's
// transaction so a failed write cannot leave a usable refresh token behind.
func (s *AuthService) issueSession(ctx context.Context, st Store, user domain.User, now time.Time) (*Session, uuid.UUID, error) {
	access, claims, err := s.tokens.Issue(user.ID)
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("issue access token: %w", err)
	}

	refreshTTL := s.opts.RefreshTokenTTL
	if refreshTTL <= 0 {
		refreshTTL = 30 * 24 * time.Hour
	}
	refresh, err := newRefreshToken()
	if err != nil {
		return nil, uuid.Nil, err
	}
	sessionID := uuid.New()
	session := &Session{
		User:             user,
		AccessToken:      access,
		AccessExpiresAt:  claims.ExpiresAt,
		RefreshToken:     refresh,
		RefreshExpiresAt: now.Add(refreshTTL),
	}
	if err := st.CreateSession(ctx, &SessionRecord{
		ID:        sessionID,
		UserID:    user.ID,
		TokenHash: hashRefreshToken(refresh),
		IssuedAt:  now,
		ExpiresAt: session.RefreshExpiresAt,
	}); err != nil {
		return nil, uuid.Nil, err
	}
	return session, sessionID, nil
}

func newRefreshToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
