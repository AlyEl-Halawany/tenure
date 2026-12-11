package worker_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres/pgtest"
	"github.com/AlyEl-Halawany/tenure/backend/internal/push"
	"github.com/AlyEl-Halawany/tenure/backend/internal/worker"
)

// testClock is a clock the test moves forward by hand.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type fixture struct {
	db       *postgres.DB
	store    app.Store
	clock    *testClock
	resource *domain.Resource
	users    []domain.User
}

func newFixture(t *testing.T, users int) *fixture {
	t.Helper()
	db := pgtest.Setup(t)
	store := db.Store()

	now := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	clk := &testClock{t: now}

	ctx := context.Background()
	resource := &domain.Resource{
		ID:                 uuid.New(),
		Name:               "Projector A",
		Kind:               domain.KindEquipment,
		Capacity:           1,
		HoldTTL:            15 * time.Minute,
		CancellationWindow: time.Hour,
		MaxBooking:         8 * time.Hour,
		Active:             true,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := store.CreateResource(ctx, resource); err != nil {
		t.Fatalf("create resource: %v", err)
	}

	people := make([]domain.User, 0, users)
	for i := 0; i < users; i++ {
		user := domain.User{
			ID:           uuid.New(),
			Email:        uuid.NewString()[:8] + "@example.com",
			DisplayName:  "Person",
			PasswordHash: "x",
			CreatedAt:    now,
		}
		if err := store.CreateUser(ctx, &user); err != nil {
			t.Fatalf("create user: %v", err)
		}
		people = append(people, user)
	}

	return &fixture{db: db, store: store, clock: clk, resource: resource, users: people}
}

func (f *fixture) newWorker(t *testing.T, batch int) *worker.Worker {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return worker.New(f.db, f.store, f.clock, push.NoopSender{}, logger, worker.Config{
		Interval:    time.Second,
		Batch:       batch,
		MaxAttempts: 1,
		BaseBackoff: time.Millisecond,
	})
}

func (f *fixture) hold(t *testing.T, user domain.User, start, end time.Time) *domain.Booking {
	t.Helper()
	during, err := domain.NewTimeRange(start, end)
	if err != nil {
		t.Fatalf("build range: %v", err)
	}
	booking, err := domain.NewHold(f.resource.ID, user.ID, during, f.resource.HoldTTL, f.clock.Now())
	if err != nil {
		t.Fatalf("build hold: %v", err)
	}
	if err := f.store.CreateBooking(context.Background(), booking); err != nil {
		t.Fatalf("create hold: %v", err)
	}
	return booking
}

func TestExpireHoldsReleasesLapsedHold(t *testing.T) {
	f := newFixture(t, 1)
	start := f.clock.Now().Add(24 * time.Hour)
	hold := f.hold(t, f.users[0], start, start.Add(time.Hour))

	w := f.newWorker(t, 10)
	if n, err := w.ExpireHolds(context.Background()); err != nil || n != 0 {
		t.Fatalf("expire before TTL: n=%d err=%v", n, err)
	}

	f.clock.Advance(16 * time.Minute)
	n, err := w.ExpireHolds(context.Background())
	if err != nil {
		t.Fatalf("expire: %v", err)
	}
	if n != 1 {
		t.Fatalf("expired %d holds, want 1", n)
	}

	stored, err := f.store.GetBooking(context.Background(), hold.ID)
	if err != nil {
		t.Fatalf("get booking: %v", err)
	}
	if stored.Status != domain.StatusExpired {
		t.Fatalf("status = %s, want expired", stored.Status)
	}
	if stored.HoldExpiresAt != nil {
		t.Fatalf("expired booking still carries a hold expiry")
	}

	events, err := f.store.ListAuditForSubject(context.Background(), "booking", hold.ID)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(events) != 1 || events[0].Action != "booking.expired" {
		t.Fatalf("audit = %+v, want one booking.expired", events)
	}

	// The slot is free again: a new hold for the same window is accepted.
	f.hold(t, f.users[0], start, start.Add(time.Hour))
}

func TestPromoteWaitlistOffersFreedSlotToQueueHead(t *testing.T) {
	f := newFixture(t, 2)
	start := f.clock.Now().Add(24 * time.Hour)
	window, err := domain.NewTimeRange(start, start.Add(time.Hour))
	if err != nil {
		t.Fatalf("build range: %v", err)
	}

	first := f.hold(t, f.users[0], start, start.Add(time.Hour))
	entry, err := domain.NewWaitlistEntry(f.resource.ID, f.users[1].ID, window, f.clock.Now(), nil)
	if err != nil {
		t.Fatalf("build entry: %v", err)
	}
	if err := f.store.CreateWaitlistEntry(context.Background(), entry); err != nil {
		t.Fatalf("create entry: %v", err)
	}

	w := f.newWorker(t, 10)
	// While the slot is held the queue must not move.
	if n, err := w.PromoteWaitlist(context.Background()); err != nil || n != 0 {
		t.Fatalf("promote while taken: n=%d err=%v", n, err)
	}

	first.Status = domain.StatusCancelled
	now := f.clock.Now()
	first.CancelledAt = &now
	first.HoldExpiresAt = nil
	if err := f.store.UpdateBooking(context.Background(), first); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	f.clock.Advance(time.Minute)
	n, err := w.PromoteWaitlist(context.Background())
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if n != 1 {
		t.Fatalf("promoted %d entries, want 1", n)
	}

	stored, err := f.store.GetWaitlistEntry(context.Background(), entry.ID)
	if err != nil {
		t.Fatalf("get entry: %v", err)
	}
	if stored.Status != domain.WaitlistPromoted || stored.PromotedBookingID == nil {
		t.Fatalf("entry = %+v, want promoted with a booking", stored)
	}

	booking, err := f.store.GetBooking(context.Background(), *stored.PromotedBookingID)
	if err != nil {
		t.Fatalf("get promoted booking: %v", err)
	}
	if booking.UserID != f.users[1].ID || booking.Status != domain.StatusPending {
		t.Fatalf("promoted booking = %+v, want a pending hold for the queued user", booking)
	}

	notifications, err := f.store.ListNotifications(context.Background(), f.users[1].ID, 10)
	if err != nil {
		t.Fatalf("list notifications: %v", err)
	}
	if len(notifications) != 1 || notifications[0].Kind != domain.NotificationWaitlistPromoted {
		t.Fatalf("notifications = %+v, want one promotion", notifications)
	}
}

func TestPromoteWaitlistIsIdempotentWithinTheSameRunKey(t *testing.T) {
	f := newFixture(t, 2)
	start := f.clock.Now().Add(24 * time.Hour)
	window, err := domain.NewTimeRange(start, start.Add(time.Hour))
	if err != nil {
		t.Fatalf("build range: %v", err)
	}
	entry, err := domain.NewWaitlistEntry(f.resource.ID, f.users[1].ID, window, f.clock.Now(), nil)
	if err != nil {
		t.Fatalf("build entry: %v", err)
	}
	if err := f.store.CreateWaitlistEntry(context.Background(), entry); err != nil {
		t.Fatalf("create entry: %v", err)
	}

	w := f.newWorker(t, 10)
	if n, err := w.PromoteWaitlist(context.Background()); err != nil || n != 1 {
		t.Fatalf("first pass: n=%d err=%v", n, err)
	}
	// Same minute, same run key: the job is already recorded as succeeded.
	if n, err := w.PromoteWaitlist(context.Background()); err != nil || n != 0 {
		t.Fatalf("second pass: n=%d err=%v", n, err)
	}

	notifications, err := f.store.ListNotifications(context.Background(), f.users[1].ID, 10)
	if err != nil {
		t.Fatalf("list notifications: %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("%d notifications, want 1: a retried run must not notify twice", len(notifications))
	}

	var bookings int
	if err := f.db.Pool().QueryRow(context.Background(),
		`SELECT count(*) FROM bookings WHERE resource_id = $1`, f.resource.ID).Scan(&bookings); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if bookings != 1 {
		t.Fatalf("%d bookings, want 1", bookings)
	}
}

// TestTwoWorkersClaimDisjointEntries runs two workers against the same queue at
// the same time, with different run keys so both are allowed to work. The rows
// each claims are disjoint because claims use FOR UPDATE SKIP LOCKED, and the
// exclusion constraint still guarantees one booking per window.
func TestTwoWorkersClaimDisjointEntries(t *testing.T) {
	const entries = 20
	f := newFixture(t, 1)

	ctx := context.Background()
	base := f.clock.Now().Add(24 * time.Hour)
	for i := 0; i < entries; i++ {
		start := base.Add(time.Duration(i) * 2 * time.Hour)
		window, err := domain.NewTimeRange(start, start.Add(time.Hour))
		if err != nil {
			t.Fatalf("build range: %v", err)
		}
		entry, err := domain.NewWaitlistEntry(f.resource.ID, f.users[0].ID, window, f.clock.Now(), nil)
		if err != nil {
			t.Fatalf("build entry: %v", err)
		}
		if err := f.store.CreateWaitlistEntry(ctx, entry); err != nil {
			t.Fatalf("create entry: %v", err)
		}
	}

	first := f.newWorker(t, entries)
	second := f.newWorker(t, entries)
	// Give the second worker a different minute so its run key differs.
	secondClock := &testClock{t: f.clock.Now().Add(time.Minute)}
	second = worker.New(f.db, f.store, secondClock, push.NoopSender{},
		slog.New(slog.NewTextHandler(io.Discard, nil)), worker.Config{
			Interval: time.Second, Batch: entries, MaxAttempts: 1, BaseBackoff: time.Millisecond,
		})

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		total   int
		failure error
	)
	for _, w := range []*worker.Worker{first, second} {
		wg.Add(1)
		go func(w *worker.Worker) {
			defer wg.Done()
			n, err := w.PromoteWaitlist(ctx)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failure = err
				return
			}
			total += n
		}(w)
	}
	wg.Wait()

	if failure != nil {
		t.Fatalf("promote: %v", failure)
	}
	if total != entries {
		t.Fatalf("%d promotions across both workers, want %d", total, entries)
	}

	var promoted int
	if err := f.db.Pool().QueryRow(ctx,
		`SELECT count(*) FROM waitlist_entries WHERE resource_id = $1 AND status = 'promoted'`,
		f.resource.ID).Scan(&promoted); err != nil {
		t.Fatalf("count promoted entries: %v", err)
	}
	if promoted != entries {
		t.Fatalf("%d entries promoted, want %d", promoted, entries)
	}

	var bookings int
	if err := f.db.Pool().QueryRow(ctx,
		`SELECT count(*) FROM bookings WHERE resource_id = $1`, f.resource.ID).Scan(&bookings); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if bookings != entries {
		t.Fatalf("%d bookings, want %d (one per entry, none duplicated)", bookings, entries)
	}
}
