# Data model

```mermaid
erDiagram
    users ||--o{ bookings : holds
    users ||--o{ waitlist_entries : queues
    users ||--o{ device_tokens : registers
    users ||--o{ notifications : receives
    resources ||--o{ bookings : "is booked by"
    resources ||--o{ waitlist_entries : "is queued for"
    bookings ||--o| waitlist_entries : "fulfils"

    users {
        uuid id PK
        text email UK
        text display_name
        text password_hash
    }
    resources {
        uuid id PK
        text name UK
        resource_kind kind
        interval hold_ttl
        interval cancellation_window
        interval max_booking
        boolean active
    }
    bookings {
        uuid id PK
        uuid resource_id FK
        uuid user_id FK
        tstzrange during
        booking_status status
        timestamptz hold_expires_at
    }
    waitlist_entries {
        uuid id PK
        uuid resource_id FK
        uuid user_id FK
        tstzrange desired
        waitlist_status status
        uuid promoted_booking_id FK
    }
    audit_events {
        bigint seq PK
        text action
        text subject_type
        uuid subject_id
        bytea prev_hash
        bytea hash
    }
```

## The invariant

`bookings.during` is a `tstzrange` with half-open bounds, `[start, end)`. The
constraint

```sql
EXCLUDE USING gist (resource_id WITH =, during WITH &&)
WHERE (status IN ('pending', 'confirmed'))
```

is the only place overlap is prevented. See
[ADR 0001](adr/0001-overlap-prevention-in-postgres.md).

## Booking states

```mermaid
stateDiagram-v2
    [*] --> pending: create hold
    pending --> confirmed: confirm before the hold expires
    pending --> cancelled: cancel
    pending --> expired: hold lapses
    confirmed --> cancelled: cancel before the window closes
    cancelled --> [*]
    expired --> [*]
```

`pending` and `confirmed` are live: they occupy the slot and are covered by the
exclusion constraint. `cancelled` and `expired` are terminal and free.

Two check constraints keep the shape honest:

- `during` is non-empty and half-open.
- `hold_expires_at IS NOT NULL` exactly when the status is `pending`, so a
  confirmed booking cannot carry a stale expiry and a pending one cannot lack
  one.

## Waitlist

Entries are ordered by `created_at` per resource. A partial unique index
(`waitlist_one_live_entry`) prevents the same user queueing twice for the same
resource and window, while allowing them to queue for a different window and to
re-queue after cancelling.

A promoted entry carries `promoted_booking_id`, so the slot it won is traceable
from the queue and the queue is traceable from the slot.

## Notifications

`notifications` is both the delivery outbox and the in-app inbox. `dedupe_key`
is unique, so a retried worker run cannot enqueue the same promotion twice.
Delivery is at-least-once: a crash between sending and committing re-sends, and
clients dedupe on `id`.

## Audit trail

`audit_events` is append-only (a trigger refuses `UPDATE` and `DELETE`). Each row
stores `prev_hash` and `hash`, forming a chain from the first event to the last.
The head is kept in `audit_head` and advanced in the same transaction. See
[ADR 0003](adr/0003-hash-chained-audit-log.md).

`subject_type` and `subject_id` are a polymorphic reference, not a foreign key:
an event names the kind of thing it is about (`booking`, `waitlist_entry`) and
its id. There is no FK by design, so the log is not tied to the lifetime of the
rows it describes.

Resource names are unique on `lower(name)`, so "Studio B" and "studio b" cannot
both exist.

## Indexes

| Index | Serves |
| --- | --- |
| `bookings_no_overlapping_holds` | the invariant: every overlapping write is refused by it |
| `bookings_pending_hold_idx` | the expiry sweep (`status = 'pending'` partial index) |
| `bookings_user_idx` | a user's upcoming bookings |
| `waitlist_queue_idx` | the promotion scan in queue order |
| `notifications_due_idx` | the delivery scan (`delivered_at IS NULL` partial index) |
| `audit_events_subject_idx` | one booking's history |

## Migrations

`backend/migrations/*.sql`, embedded in the binary, applied in lexical order at
start-up under an advisory lock, each in its own transaction and recorded in
`schema_migrations`. A failed migration leaves the database at the last complete
one.
