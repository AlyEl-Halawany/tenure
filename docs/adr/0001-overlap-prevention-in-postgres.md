# 0001. Prevent overlapping bookings with a PostgreSQL exclusion constraint

- Status: accepted
- Date: 2026-05-12

## Context

A booking system's core promise is that a slot belongs to one person at a time.
Every implementation of that promise in application code has the same shape: read
the bookings that overlap the requested window, decide whether the window is
free, then insert. Between the read and the insert another request can do the
same thing, and both inserts succeed. The window is as wide as a network round
trip and a database round trip, which is plenty.

The usual defences each have a cost:

- A serialisable transaction or an explicit table lock makes every booking wait
  behind every other booking, including ones for other resources.
- `SELECT ... FOR UPDATE` over a range locks rows that exist. A booking that is
  about to be inserted has no row to lock, so two inserts of the same new
  window do not see each other.
- An advisory lock keyed on the resource serialises per resource, but the
  correctness argument now lives in the application, and a second writer that
  forgets the lock (a migration script, a console session, a future service)
  breaks it silently.

## Decision

Store the booking window as a `tstzrange` and let the database refuse overlaps:

```sql
ALTER TABLE bookings
    ADD CONSTRAINT bookings_no_overlapping_holds
    EXCLUDE USING gist (resource_id WITH =, during WITH &&)
    WHERE (status IN ('pending', 'confirmed'));
```

`btree_gist` supplies the GiST equality operator class for `uuid`, so one index
covers both the resource and the time range. The constraint is partial: rows
whose status is `cancelled` or `expired` are outside the predicate and cannot
block a future booking.

Bounds are half-open, `[start, end)`. A booking ending at 10:00 and one starting
at 10:00 do not overlap, which is the behaviour a calendar implies.

## Consequences

- Correctness does not depend on every writer remembering a rule. Any insert or
  status change that would create an overlap fails with SQLSTATE `23P01`,
  including ones issued by hand in `psql`.
- Two requests for the same slot both reach the database. One commits; the
  other waits for the first transaction to finish, then fails. The conflict is
  resolved by the index, not by retry logic in the API.
- A refused insert inside an explicit transaction aborts that transaction. Code
  that needs to continue after a refusal has to isolate the attempt in a
  savepoint; `Store.TryCreateBooking` does exactly that, and it exists because
  the waitlist promotion worker needs to try several candidates in one
  transaction.
- The GiST index is updated on every live insert, which is the write cost of
  the guarantee. At booking volumes this is negligible next to the network.
- Deferred constraints are not used. A constraint violation surfaces at the
  statement, which is what callers want: the request fails immediately with a
  clear `slot_taken` response.

## Alternatives considered

- **Application-level check inside a serialisable transaction.** Correct, but
  it serialises contention across the whole table and pushes a retry loop into
  every caller.
- **Per-resource advisory lock.** Correct if every writer takes the lock.
  That "if" is the problem.
- **Separate `slots` table with a unique index per slot.** Forces a fixed slot
  granularity and multiplies rows by the number of slots per day.
