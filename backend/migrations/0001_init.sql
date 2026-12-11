-- Core schema: accounts, bookable resources, and bookings.
--
-- The central invariant of the system lives in this file: the
-- bookings_no_overlapping_holds exclusion constraint. It is enforced by
-- PostgreSQL on every insert and every status change, not by the application.
-- See docs/adr/0001-overlap-prevention-in-postgres.md.

CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TYPE resource_kind AS ENUM ('room', 'equipment', 'technician');
CREATE TYPE booking_status AS ENUM ('pending', 'confirmed', 'cancelled', 'expired');

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL,
    display_name  text NOT NULL,
    password_hash text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_is_normalised CHECK (email = lower(email))
);

CREATE UNIQUE INDEX users_email_key ON users (email);

CREATE TABLE resources (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name                text NOT NULL,
    kind                resource_kind NOT NULL,
    location            text NOT NULL DEFAULT '',
    capacity            integer NOT NULL DEFAULT 1,
    hold_ttl            interval NOT NULL DEFAULT interval '15 minutes',
    cancellation_window interval NOT NULL DEFAULT interval '2 hours',
    max_booking         interval NOT NULL DEFAULT interval '8 hours',
    active              boolean NOT NULL DEFAULT true,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT resources_capacity_positive CHECK (capacity > 0),
    CONSTRAINT resources_hold_ttl_positive CHECK (hold_ttl > interval '0'),
    CONSTRAINT resources_cancellation_window_non_negative CHECK (cancellation_window >= interval '0'),
    CONSTRAINT resources_max_booking_positive CHECK (max_booking > interval '0')
);

CREATE UNIQUE INDEX resources_name_key ON resources (lower(name));

CREATE TABLE bookings (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    resource_id         uuid NOT NULL REFERENCES resources (id) ON DELETE RESTRICT,
    user_id             uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    during              tstzrange NOT NULL,
    status              booking_status NOT NULL DEFAULT 'pending',
    hold_expires_at     timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    confirmed_at        timestamptz,
    cancelled_at        timestamptz,
    cancellation_reason text,
    CONSTRAINT bookings_during_non_empty CHECK (NOT isempty(during)),
    CONSTRAINT bookings_during_half_open CHECK (lower_inc(during) AND NOT upper_inc(during)),
    -- A booking holds a slot only while it is pending; confirming it releases
    -- the expiry, and every other state must carry no expiry at all.
    CONSTRAINT bookings_hold_expiry_matches_status CHECK (
        (status = 'pending') = (hold_expires_at IS NOT NULL)
    )
);

-- Two rows for the same resource may not overlap in time while either of them
-- is live. Cancelled and expired rows fall out of the constraint through the
-- partial predicate, so history never blocks a new booking.
ALTER TABLE bookings
    ADD CONSTRAINT bookings_no_overlapping_holds
    EXCLUDE USING gist (resource_id WITH =, during WITH &&)
    WHERE (status IN ('pending', 'confirmed'));

CREATE INDEX bookings_pending_hold_idx ON bookings (hold_expires_at) WHERE status = 'pending';
CREATE INDEX bookings_user_idx ON bookings (user_id, during DESC);
