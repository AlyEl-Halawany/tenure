-- Append-only audit trail with a hash chain.
--
-- Every state change appends one row. Each row's hash covers its predecessor's
-- hash, so removing or editing a row breaks verification of every later row.
-- The chain head is kept in a single-row table and advanced inside the same
-- transaction as the insert, which serialises audit writes. That cost is
-- acceptable here (bookings are low-volume) and is documented in
-- docs/adr/0003-hash-chained-audit-log.md.

CREATE TABLE audit_events (
    seq         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    actor_kind  text NOT NULL,
    actor_id    uuid,
    action      text NOT NULL,
    subject_type text NOT NULL,
    subject_id  uuid,
    detail      jsonb NOT NULL DEFAULT '{}'::jsonb,
    prev_hash   bytea NOT NULL,
    hash        bytea NOT NULL,
    CONSTRAINT audit_events_actor_kind_known CHECK (actor_kind IN ('user', 'worker', 'system'))
);

CREATE INDEX audit_events_subject_idx ON audit_events (subject_type, subject_id, seq DESC);

CREATE TABLE audit_head (
    id   integer PRIMARY KEY DEFAULT 1,
    seq  bigint NOT NULL,
    hash bytea NOT NULL,
    CONSTRAINT audit_head_singleton CHECK (id = 1)
);

INSERT INTO audit_head (id, seq, hash) VALUES (1, 0, decode(repeat('00', 32), 'hex'));

CREATE FUNCTION audit_events_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only';
END;
$$;

CREATE TRIGGER audit_events_no_mutation
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();
