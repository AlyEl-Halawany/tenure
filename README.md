# Tenure

Resource booking for rooms, equipment and technicians, with expiring holds, a
self-promoting waitlist and cancellation windows.

The point of the project is one invariant: **two people can never hold the same
resource for overlapping time.** It is enforced by PostgreSQL, not by the
application.

```sql
ALTER TABLE bookings
    ADD CONSTRAINT bookings_no_overlapping_holds
    EXCLUDE USING gist (resource_id WITH =, during WITH &&)
    WHERE (status IN ('pending', 'confirmed'));
```

An `EXCLUDE` constraint with `&&` over a `tstzrange`, backed by `btree_gist`,
makes overlapping inserts for the same resource impossible at the storage
layer. Two requests that race for a slot both reach the database; the second
insert blocks on the first and then fails. There is no application lock, no
"check then insert" window, and no advisory-lock choreography to get wrong.
Cancelled and expired bookings fall outside the partial predicate, so history
never blocks a new booking.

`internal/app/booking_concurrency_test.go` proves it: twelve goroutines request
the same slot at once against a real PostgreSQL, exactly one commits, and the
test then counts the live rows in the database rather than trusting the service
layer's report.

## Layout

```
backend/
  cmd/tenured        HTTP API server
  cmd/worker         hold expiry, waitlist promotion, notification delivery
  internal/domain    entities and the rules that do not need a database
  internal/app       use cases; depends on interfaces, not on pgx or net/http
  internal/infra     PostgreSQL repositories, migrations, push senders
  internal/transport HTTP handlers, middleware, error mapping
  internal/worker    the job loop
  migrations         schema, applied in order by the binary at start-up
```

## Running it

PostgreSQL 16 with the `btree_gist` extension is required.

```
createdb tenure
export TENURE_DATABASE_URL='postgres://localhost:5432/tenure?sslmode=disable'
export TENURE_TOKEN_SECRET='at-least-32-characters-long-secret'
make run-api     # applies migrations, then serves on :8080
make run-worker  # in a second shell
```

## Tests

```
make test             # unit tests; integration tests skip without a database
make race             # everything, with the race detector
```

Integration tests create and drop their own database. Point
`TENURE_TEST_DATABASE_URL` at a server where the role may `CREATE DATABASE`.

## Status

The backend is implemented: schema, domain rules, PostgreSQL repositories, HTTP
API, and the background worker. Documentation, the API specification and the
mobile client are in progress.
