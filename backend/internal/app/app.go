package app

import (
	"time"

	"github.com/AlyEl-Halawany/tenure/backend/internal/token"
)

// Clock is the single source of "now" in the application layer. Tests supply a
// fixed clock; production supplies SystemClock.
type Clock interface {
	Now() time.Time
}

// Options carries the tunables the use cases need.
type Options struct {
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	BcryptCost      int
}

// Deps is everything the use cases need from the outside world.
type Deps struct {
	Tx      Transactor
	Store   Store
	Clock   Clock
	Tokens  *token.Issuer
	Options Options
}

// Services groups the use cases the transport layer exposes.
type Services struct {
	Auth      *AuthService
	Resources *ResourceService
	Bookings  *BookingService
	Waitlist  *WaitlistService
}

func NewServices(d Deps) *Services {
	return &Services{
		Auth:      &AuthService{tx: d.Tx, store: d.Store, clock: d.Clock, tokens: d.Tokens, opts: d.Options},
		Resources: &ResourceService{tx: d.Tx, store: d.Store, clock: d.Clock},
		Bookings:  &BookingService{tx: d.Tx, store: d.Store, clock: d.Clock},
		Waitlist:  &WaitlistService{tx: d.Tx, store: d.Store, clock: d.Clock},
	}
}
