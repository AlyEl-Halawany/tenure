# 0003. Hash-chain the audit log and serialise its writes

- Status: accepted
- Date: 2026-05-12

## Context

Bookings change hands: a hold is created, confirmed, cancelled, expired, or
promoted from the waitlist. Whoever is shown a booking later needs to be able to
answer "who changed this, when, and what exactly changed" without trusting the
application that wrote it.

An ordinary audit table records those events but does not resist a quiet edit:
whoever can write to the database can also rewrite history.

## Decision

Each audit row carries `prev_hash` and `hash`. The hash is SHA-256 over a
length-prefixed canonical encoding of the row's fields plus the previous hash,
so changing any field of any row breaks verification of that row and every row
after it. The chain head lives in a single-row `audit_head` table, locked
`FOR UPDATE` inside the transaction that appends the event. A trigger refuses
`UPDATE` and `DELETE` on `audit_events` outright.

Events are written in the same transaction as the change they describe. There
is no path that writes a booking without its audit row, and no path that writes
an audit row for a booking change that rolls back.

## Consequences

- Audit writes serialise. Two bookings for different resources, in different
  transactions, take turns on the chain head. At booking volumes this is
  microseconds; it would not be at advertising-scale write rates.
- Verification is a single pass over `audit_events` in `seq` order. Any gap or
  edit is detectable without a trusted copy of the data.
- The chain proves the log has not been edited since it was written, not that
  the events were true when written. Tamper evidence and truthfulness are
  different claims.
- A future move to per-subject chains would remove the serialisation point at
  the cost of a head row per subject.

## Alternatives considered

- **Append-only table without a chain.** Simpler, and the trigger still blocks
  edits through SQL. It does not detect an edit made by someone who can drop the
  trigger, restore a backup, or write to the WAL.
- **Ship the log to an append-only external store.** Better at scale, adds an
  external dependency to the write path of every booking.
- **Database-level `pgaudit`.** Audits statements, not domain events, and does
  not help the API answer questions about a single booking.

## Verifying the chain

`tenured -verify-audit` walks `audit_events` in sequence order, recomputes each
hash from the stored fields and compares it with the stored hash, then checks
that the last hash matches `audit_head`. It exits non-zero on the first broken
link and says which event and why. The same walk is available as
`Store.VerifyAuditChain` for tests and for a scheduled job.

Two details make the walk reproducible:

- The hash covers the timestamp truncated to microseconds, because that is the
  precision PostgreSQL keeps. Hashing nanoseconds made every event fail
  verification the moment it was read back.
- The hash covers the detail document after `json.Marshal` of a decoded map,
  because `jsonb` normalises what was stored. The append path hashes the same
  canonical bytes.

The walk catches an edited row (its own hash fails), a deleted row (the
sequence jumps), and a truncated tail (the head row still names the event that
went missing). Tests cover all three by disabling the append-only trigger the
way someone with write access to the database would.
