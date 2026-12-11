package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/clock"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres/pgtest"
	"github.com/AlyEl-Halawany/tenure/backend/internal/token"
)

type fixture struct {
	db       *postgres.DB
	services *app.Services
	now      time.Time
	resource *domain.Resource
	users    []domain.User
}

func newFixture(t *testing.T, users int) *fixture {
	t.Helper()
	db := pgtest.Setup(t)

	now := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	clk := clock.Fixed{T: now}
	services := app.NewServices(app.Deps{
		Tx:     db,
		Store:  db.Store(),
		Clock:  clk,
		Tokens: token.NewIssuer([]byte("test-secret-test-secret-test-secret"), time.Hour, clk.Now),
		Options: app.Options{
			AccessTokenTTL:  time.Hour,
			RefreshTokenTTL: 24 * time.Hour,
		},
	})

	ctx := context.Background()
	resource := &domain.Resource{
		ID:                 uuid.New(),
		Name:               "Room 1",
		Kind:               domain.KindRoom,
		Location:           "Floor 2",
		Capacity:           4,
		HoldTTL:            15 * time.Minute,
		CancellationWindow: 2 * time.Hour,
		MaxBooking:         8 * time.Hour,
		Active:             true,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := db.Store().CreateResource(ctx, resource); err != nil {
		t.Fatalf("create resource: %v", err)
	}

	people := make([]domain.User, 0, users)
	for i := 0; i < users; i++ {
		user := domain.User{
			ID:           uuid.New(),
			Email:        "user" + uuid.NewString()[:8] + "@example.com",
			DisplayName:  "User",
			PasswordHash: "x",
			CreatedAt:    now,
		}
		if err := db.Store().CreateUser(ctx, &user); err != nil {
			t.Fatalf("create user: %v", err)
		}
		people = append(people, user)
	}

	return &fixture{db: db, services: services, now: now, resource: resource, users: people}
}

// TestConcurrentOverlappingHoldsOnlyOneWins is the test the project is built
// around. Twelve goroutines ask for the same slot at the same moment. The
// application layer performs no locking of its own: every request reaches the
// database, and the exclusion constraint on bookings allows exactly one of
// them to commit.
func TestConcurrentOverlappingHoldsOnlyOneWins(t *testing.T) {
	f := newFixture(t, 12)

	during, err := domain.NewTimeRange(
		f.now.Add(24*time.Hour),
		f.now.Add(25*time.Hour),
	)
	if err != nil {
		t.Fatalf("build range: %v", err)
	}

	const contenders = 12
	var (
		wg        sync.WaitGroup
		start     = make(chan struct{})
		mu        sync.Mutex
		succeeded []uuid.UUID
		refused   int
		other     []error
	)

	for i := 0; i < contenders; i++ {
		wg.Add(1)
		user := f.users[i]
		go func() {
			defer wg.Done()
			<-start
			booking, err := f.services.Bookings.CreateHold(context.Background(), app.CreateHoldCommand{
				UserID:     user.ID,
				ResourceID: f.resource.ID,
				During:     during,
			})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				succeeded = append(succeeded, booking.ID)
			case errors.Is(err, domain.ErrSlotTaken):
				refused++
			default:
				other = append(other, err)
			}
		}()
	}

	close(start)
	wg.Wait()

	for _, err := range other {
		t.Errorf("unexpected error from a contender: %v", err)
	}
	if len(succeeded) != 1 {
		t.Fatalf("%d bookings succeeded, want exactly 1", len(succeeded))
	}
	if refused != contenders-1 {
		t.Fatalf("%d contenders were refused, want %d", refused, contenders-1)
	}

	// The database, not the application, is the authority: confirm the row
	// count independently of what the service layer reported.
	var live int
	err = f.db.Pool().QueryRow(context.Background(), `
		SELECT count(*) FROM bookings
		 WHERE resource_id = $1 AND status IN ('pending', 'confirmed')`, f.resource.ID).Scan(&live)
	if err != nil {
		t.Fatalf("count live bookings: %v", err)
	}
	if live != 1 {
		t.Fatalf("%d live bookings in the database, want 1", live)
	}
}

// TestAdjacentBookingsBothSucceed pins down the half-open interval semantics:
// a booking that ends at 10:00 and one that starts at 10:00 do not overlap.
func TestAdjacentBookingsBothSucceed(t *testing.T) {
	f := newFixture(t, 2)

	first, err := domain.NewTimeRange(f.now.Add(24*time.Hour), f.now.Add(25*time.Hour))
	if err != nil {
		t.Fatalf("build range: %v", err)
	}
	second, err := domain.NewTimeRange(f.now.Add(25*time.Hour), f.now.Add(26*time.Hour))
	if err != nil {
		t.Fatalf("build range: %v", err)
	}

	for i, during := range []domain.TimeRange{first, second} {
		if _, err := f.services.Bookings.CreateHold(context.Background(), app.CreateHoldCommand{
			UserID:     f.users[i].ID,
			ResourceID: f.resource.ID,
			During:     during,
		}); err != nil {
			t.Fatalf("booking %d: %v", i, err)
		}
	}
}

// TestCancelledSlotCanBeRebooked proves that cancelling releases the slot:
// history rows do not block new bookings.
func TestCancelledSlotCanBeRebooked(t *testing.T) {
	f := newFixture(t, 2)

	during, err := domain.NewTimeRange(f.now.Add(24*time.Hour), f.now.Add(25*time.Hour))
	if err != nil {
		t.Fatalf("build range: %v", err)
	}
	first, err := f.services.Bookings.CreateHold(context.Background(), app.CreateHoldCommand{
		UserID:     f.users[0].ID,
		ResourceID: f.resource.ID,
		During:     during,
	})
	if err != nil {
		t.Fatalf("first hold: %v", err)
	}
	if _, err := f.services.Bookings.Cancel(context.Background(), f.users[0].ID, first.ID, "changed plans"); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	if _, err := f.services.Bookings.CreateHold(context.Background(), app.CreateHoldCommand{
		UserID:     f.users[1].ID,
		ResourceID: f.resource.ID,
		During:     during,
	}); err != nil {
		t.Fatalf("rebook after cancel: %v", err)
	}
}

// TestCancellationWindowIsEnforced checks that a confirmed booking cannot be
// cancelled inside the resource's cancellation window.
func TestCancellationWindowIsEnforced(t *testing.T) {
	f := newFixture(t, 1)

	during, err := domain.NewTimeRange(f.now.Add(90*time.Minute), f.now.Add(150*time.Minute))
	if err != nil {
		t.Fatalf("build range: %v", err)
	}
	booking, err := f.services.Bookings.CreateHold(context.Background(), app.CreateHoldCommand{
		UserID:     f.users[0].ID,
		ResourceID: f.resource.ID,
		During:     during,
	})
	if err != nil {
		t.Fatalf("hold: %v", err)
	}
	if _, err := f.services.Bookings.Confirm(context.Background(), f.users[0].ID, booking.ID); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	// The resource's window is two hours and the booking starts in 90 minutes,
	// so cancelling now must be refused.
	_, err = f.services.Bookings.Cancel(context.Background(), f.users[0].ID, booking.ID, "")
	if !errors.Is(err, domain.ErrCancellationClosed) {
		t.Fatalf("err = %v, want ErrCancellationClosed", err)
	}
}
