-- Waitlist entries and the notification outbox that carries promotions to
-- devices. Entries are ordered by insertion time; the queue index supports the
-- promotion worker's ordered scan.

CREATE TYPE waitlist_status AS ENUM ('waiting', 'promoted', 'expired', 'cancelled');

CREATE TABLE waitlist_entries (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    resource_id         uuid NOT NULL REFERENCES resources (id) ON DELETE CASCADE,
    user_id             uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    desired             tstzrange NOT NULL,
    status              waitlist_status NOT NULL DEFAULT 'waiting',
    created_at          timestamptz NOT NULL DEFAULT now(),
    expires_at          timestamptz,
    promoted_booking_id uuid REFERENCES bookings (id) ON DELETE SET NULL,
    promoted_at         timestamptz,
    cancelled_at        timestamptz,
    CONSTRAINT waitlist_desired_non_empty CHECK (NOT isempty(desired)),
    CONSTRAINT waitlist_desired_half_open CHECK (lower_inc(desired) AND NOT upper_inc(desired)),
    CONSTRAINT waitlist_promotion_consistent CHECK (
        (status = 'promoted') = (promoted_booking_id IS NOT NULL)
    )
);

-- One live request per user per resource per window. A user may queue for
-- several different windows on the same resource, and may re-queue after
-- cancelling an earlier entry.
CREATE UNIQUE INDEX waitlist_one_live_entry
    ON waitlist_entries (resource_id, user_id, desired)
    WHERE status = 'waiting';

CREATE INDEX waitlist_queue_idx
    ON waitlist_entries (resource_id, created_at)
    WHERE status = 'waiting';

CREATE INDEX waitlist_user_idx ON waitlist_entries (user_id, created_at DESC);

CREATE TABLE notifications (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind            text NOT NULL,
    dedupe_key      text NOT NULL,
    payload         jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    delivered_at    timestamptz,
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text
);

-- A notification is enqueued at most once for a given cause, so a retried
-- worker run cannot notify the same user twice for the same promotion.
CREATE UNIQUE INDEX notifications_dedupe_key ON notifications (dedupe_key);

CREATE INDEX notifications_due_idx
    ON notifications (next_attempt_at)
    WHERE delivered_at IS NULL;

CREATE TABLE device_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token        text NOT NULL,
    platform     text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX device_tokens_token_key ON device_tokens (token);
CREATE INDEX device_tokens_user_idx ON device_tokens (user_id);
