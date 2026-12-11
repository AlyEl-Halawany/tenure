package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/clock"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres/pgtest"
	"github.com/AlyEl-Halawany/tenure/backend/internal/token"
	tenurehttp "github.com/AlyEl-Halawany/tenure/backend/internal/transport/http"
)

// The handler tests drive the real router over HTTP against a real database.
// They exist to pin the contract the client is generated from: status codes,
// error codes and who is allowed to touch which row.

type harness struct {
	srv *httptest.Server
	db  *postgres.DB
	now time.Time
}

func newHarness(t *testing.T) *harness {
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

	srv := httptest.NewServer(tenurehttp.NewServer(tenurehttp.Deps{
		Services: services,
		Store:    db.Store(),
		Tx:       db,
		Clock:    clk,
	}).Handler())
	t.Cleanup(srv.Close)

	return &harness{srv: srv, db: db, now: now}
}

func (h *harness) do(t *testing.T, method, path, accessToken string, body any) (int, map[string]any) {
	t.Helper()

	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode body: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(context.Background(), method, h.srv.URL+path, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	var payload map[string]any
	if resp.ContentLength != 0 {
		_ = json.NewDecoder(resp.Body).Decode(&payload)
	}
	return resp.StatusCode, payload
}

func (h *harness) register(t *testing.T, email string) string {
	t.Helper()
	status, body := h.do(t, http.MethodPost, "/v1/auth/register", "", map[string]any{
		"email":        email,
		"display_name": "Test User",
		"password":     "correct-horse-battery",
	})
	if status != http.StatusCreated {
		t.Fatalf("register %s: status %d, body %v", email, status, body)
	}
	token, _ := body["access_token"].(string)
	if token == "" {
		t.Fatalf("register %s returned no access token", email)
	}
	return token
}

func (h *harness) createResource(t *testing.T, accessToken string) string {
	t.Helper()
	status, body := h.do(t, http.MethodPost, "/v1/resources", accessToken, map[string]any{
		"name":     "Studio B",
		"kind":     "room",
		"location": "Floor 3",
		"capacity": 6,
	})
	if status != http.StatusCreated {
		t.Fatalf("create resource: status %d, body %v", status, body)
	}
	id, _ := body["id"].(string)
	if id == "" {
		t.Fatalf("create resource returned no id: %v", body)
	}
	return id
}

func (h *harness) hold(t *testing.T, accessToken, resourceID string, from, to time.Time) (int, map[string]any) {
	t.Helper()
	return h.do(t, http.MethodPost, "/v1/bookings", accessToken, map[string]any{
		"resource_id": resourceID,
		"starts_at":   from.Format(time.RFC3339),
		"ends_at":     to.Format(time.RFC3339),
	})
}

func errorCode(t *testing.T, body map[string]any) string {
	t.Helper()
	errBody, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected an error body, got %v", body)
	}
	code, _ := errBody["code"].(string)
	return code
}

func TestAuthFlow(t *testing.T) {
	h := newHarness(t)

	accessToken := h.register(t, "first@example.test")

	status, body := h.do(t, http.MethodGet, "/v1/me", accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("me: status %d, body %v", status, body)
	}
	if email, _ := body["email"].(string); email != "first@example.test" {
		t.Fatalf("me returned %v", body)
	}

	status, body = h.do(t, http.MethodPost, "/v1/auth/login", "", map[string]any{
		"email":    "first@example.test",
		"password": "wrong-password",
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("login with the wrong password: status %d, body %v", status, body)
	}

	status, _ = h.do(t, http.MethodGet, "/v1/me", "", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("me without a token: status %d", status)
	}

	status, _ = h.do(t, http.MethodGet, "/v1/me", "not-a-token", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("me with a bad token: status %d", status)
	}

	status, body = h.do(t, http.MethodPost, "/v1/auth/register", "", map[string]any{
		"email":        "first@example.test",
		"display_name": "Again",
		"password":     "correct-horse-battery",
	})
	if status != http.StatusConflict {
		t.Fatalf("registering the same email twice: status %d, body %v", status, body)
	}
}

func TestOverlappingHoldIsRejected(t *testing.T) {
	h := newHarness(t)

	owner := h.register(t, "owner@example.test")
	other := h.register(t, "other@example.test")
	resourceID := h.createResource(t, owner)

	start := h.now.Add(2 * time.Hour)
	end := start.Add(time.Hour)

	status, body := h.hold(t, owner, resourceID, start, end)
	if status != http.StatusCreated {
		t.Fatalf("first hold: status %d, body %v", status, body)
	}

	// Same window, different user: the database refuses it and the API turns
	// that into the code the client renders as "join the waitlist".
	status, body = h.hold(t, other, resourceID, start.Add(15*time.Minute), end)
	if status != http.StatusConflict {
		t.Fatalf("overlapping hold: status %d, body %v", status, body)
	}
	if code := errorCode(t, body); code != "slot_taken" {
		t.Fatalf("overlapping hold returned code %q, want slot_taken", code)
	}

	// A window that only touches the end of the first booking is free.
	status, body = h.hold(t, other, resourceID, end, end.Add(time.Hour))
	if status != http.StatusCreated {
		t.Fatalf("adjacent hold: status %d, body %v", status, body)
	}
}

func TestAnotherUsersBookingIsInvisible(t *testing.T) {
	h := newHarness(t)

	owner := h.register(t, "owner@example.test")
	other := h.register(t, "other@example.test")
	resourceID := h.createResource(t, owner)

	start := h.now.Add(2 * time.Hour)
	status, body := h.hold(t, owner, resourceID, start, start.Add(time.Hour))
	if status != http.StatusCreated {
		t.Fatalf("hold: status %d, body %v", status, body)
	}
	bookingID, _ := body["id"].(string)

	status, _ = h.do(t, http.MethodGet, "/v1/bookings/"+bookingID, owner, nil)
	if status != http.StatusOK {
		t.Fatalf("owner reading their own booking: status %d", status)
	}

	// Reads are scoped in SQL, so a foreign booking simply does not exist and
	// comes back as 404. Mutations load the row and check the owner, which is
	// a 403. Both leak nothing about the booking; the split is deliberate and
	// pinned here so it does not drift by accident.
	for _, call := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/v1/bookings/" + bookingID, http.StatusNotFound},
		{http.MethodGet, "/v1/bookings/" + bookingID + "/audit", http.StatusNotFound},
		{http.MethodPost, "/v1/bookings/" + bookingID + "/confirm", http.StatusForbidden},
		{http.MethodPost, "/v1/bookings/" + bookingID + "/cancel", http.StatusForbidden},
	} {
		status, body := h.do(t, call.method, call.path, other, map[string]any{"reason": "not mine"})
		if status != call.want {
			t.Fatalf("%s %s as another user: status %d, want %d, body %v", call.method, call.path, status, call.want, body)
		}
	}

	// The owner's booking is untouched by the attempts above.
	status, body = h.do(t, http.MethodGet, "/v1/bookings/"+bookingID, owner, nil)
	if status != http.StatusOK {
		t.Fatalf("owner reading after foreign attempts: status %d, body %v", status, body)
	}
	if state, _ := body["status"].(string); state != "pending" {
		t.Fatalf("booking status changed to %q", state)
	}
}

func TestValidationErrors(t *testing.T) {
	h := newHarness(t)

	accessToken := h.register(t, "owner@example.test")
	resourceID := h.createResource(t, accessToken)

	cases := []struct {
		name      string
		from, to  time.Time
		wantField string
	}{
		{
			name:      "starts in the past",
			from:      h.now.Add(-2 * time.Hour),
			to:        h.now.Add(time.Hour),
			wantField: "during",
		},
		{
			name:      "ends before it starts",
			from:      h.now.Add(3 * time.Hour),
			to:        h.now.Add(2 * time.Hour),
			wantField: "during",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := h.hold(t, accessToken, resourceID, tc.from, tc.to)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("status %d, body %v", status, body)
			}
			errBody, _ := body["error"].(map[string]any)
			if field, _ := errBody["field"].(string); field != tc.wantField {
				t.Fatalf("error field %q, want %q (body %v)", field, tc.wantField, body)
			}
		})
	}

	status, body := h.do(t, http.MethodPost, "/v1/bookings", accessToken, map[string]any{
		"resource_id": "not-a-uuid",
		"starts_at":   h.now.Add(time.Hour).Format(time.RFC3339),
		"ends_at":     h.now.Add(2 * time.Hour).Format(time.RFC3339),
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("bad resource id: status %d, body %v", status, body)
	}
}

func TestHealthEndpoints(t *testing.T) {
	h := newHarness(t)
	for _, path := range []string{"/healthz", "/readyz"} {
		status, body := h.do(t, http.MethodGet, path, "", nil)
		if status != http.StatusOK {
			t.Fatalf("%s: status %d, body %v", path, status, body)
		}
	}
	if h.db == nil {
		t.Fatal("the harness did not open a database handle")
	}
}
