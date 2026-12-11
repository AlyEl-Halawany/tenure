# 0002. Expire holds and promote the waitlist in a worker using SKIP LOCKED

- Status: accepted
- Date: 2026-05-12

## Context

A hold is a slot reserved while someone completes a booking. It must be
released when the person walks away, or the resource is lost for the whole
window. The release can be triggered by the expiry itself or by the next person
who wants the slot; doing it lazily on read means a lapsed hold blocks a
legitimate booking until someone happens to look, and it puts a write on the
read path.

The same question applies to the waitlist: when a slot frees up, who gets it,
and how does the system avoid offering one slot to two people?

## Decision

One worker process runs three jobs on a fixed interval:

1. `expire_holds` marks pending bookings whose `hold_expires_at` has passed as
   `expired`.
2. `promote_waitlist` walks queued entries in creation order and attempts a
   hold for the earliest one that still fits.
3. `deliver_notifications` drains the notification outbox.

Both queue-walking jobs claim their rows with `FOR UPDATE SKIP LOCKED`:

```sql
SELECT id
  FROM bookings
 WHERE status = 'pending' AND hold_expires_at <= $1
 ORDER BY hold_expires_at
 FOR UPDATE SKIP LOCKED
 LIMIT $2;
```

`SKIP LOCKED` means a second worker takes the next rows instead of waiting for
the first worker's batch. Two workers therefore process disjoint sets, neither
blocks the other, and neither needs to know the other exists. No lease table, no
leader election, no cron.

Each run is recorded in `job_runs` under `(name, run_key)`, where `run_key` is
the job name plus the current tick window: the configured interval, measured
from the epoch. A second worker ticking inside the same window is a no-op, and
the unique key is what makes that safe: the second inserter blocks on the first
transaction's row lock and then sees `succeeded`. The window follows the
interval on purpose. An earlier version bucketed by the minute, which quietly
turned a five second interval into a one minute one and made the latency below
untrue.

The whole run is one transaction, so a failure rolls back both the work and the
claim. The jobs are also individually idempotent: expiry is guarded by
`status = 'pending'`, and a promotion writes `promoted_booking_id` on the entry
it moved.

## Consequences

- Latency between a hold lapsing and the slot being offered is at most one
  worker interval (five seconds by default). That is a tunable, not a design
  constraint.
- A crashed worker leaves its rows locked only until the connection drops; the
  next pass picks them up.
- Promotion can attempt a slot that another request took a millisecond earlier.
  That attempt fails on the exclusion constraint, and it is isolated in a
  savepoint so the batch continues to the next entry instead of aborting.
- Waiting on `FOR UPDATE SKIP LOCKED` is not a substitute for the exclusion
  constraint. The lock orders the work; the constraint is what makes a
  duplicate booking impossible.
- Delivery holds its transaction open across the call to the push provider. A
  slow provider therefore holds one connection and its claimed rows for the
  length of a batch. The fix is an in-flight state: claim and commit, send,
  then mark the result. It is not done here because the development sender is
  the log, and it is the first thing to change before pointing this at a real
  push service with a large batch.

## Alternatives considered

- **Lazy expiry on read.** Puts a write on every read path, and a lapsed hold
  stays blocking until someone looks.
- **A scheduled function in PostgreSQL (`pg_cron`).** Fewer moving parts, but
  it puts delivery and retry logic inside the database and needs an extension
  the deployment may not have.
- **A message queue with delayed delivery.** The right answer at a much larger
  scale. At this scale it adds a broker, a delivery guarantee to reason about
  and a second source of truth about what is pending.
