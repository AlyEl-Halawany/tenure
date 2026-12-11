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

With Docker:

```
docker compose up --build
```

That brings up PostgreSQL, the API on :8080 and the worker. The API applies
migrations at start-up, so there is no separate migration step.

Without Docker, with PostgreSQL 16 and the `btree_gist` extension available:

```
createdb tenure
export TENURE_DATABASE_URL='postgres://localhost:5432/tenure?sslmode=disable'
export TENURE_TOKEN_SECRET='at-least-32-characters-long-secret'
make run-api     # applies migrations, then serves on :8080
make run-worker  # in a second shell
```

Configuration is environment-only; `.env.example` lists every variable.

## Tests

```
make test             # unit tests; integration tests skip without a database
make race             # everything, with the race detector
```

Integration tests create and drop their own database. Point
`TENURE_TEST_DATABASE_URL` at a server where the role may `CREATE DATABASE`.

## Client

A React Native app (Expo, TypeScript, React Navigation, Redux Toolkit) with a
typed API client generated from the OpenAPI document. See
[client/README.md](client/README.md).

```
cd client
npm install
EXPO_PUBLIC_API_URL=http://<your-machine>:8080 npm start
```

## Screens

The screens below are the app's own components with real state: the client
built for the web (`expo export --platform web`, react-native-web), driving a
running API and a seeded PostgreSQL database. Nothing is mocked.
`client/scripts/capture-screens.mjs` reproduces them.

They are web rendering, not device captures. Navigation transitions are
browser transitions, there is no system status bar, and type falls back to web
fonts instead of the platform's system font. Push notifications are not
supported on the web target at all, so no screen here shows one; that path is
covered by the worker and outbox tests.

| | |
| --- | --- |
| ![Sign in](docs/images/01-sign-in.png) | ![Resources](docs/images/03-resources.png) |
| Sign in against the API. | Resources, with each resource's hold and cancellation policy. |
| ![Slot picker](docs/images/04-resource.png) | ![Slot taken](docs/images/05-slot-taken.png) |
| Slot picker for one resource. | A second hold on an occupied slot is refused by the database; the screen offers the waitlist. |
| ![Pending hold](docs/images/06-booking.png) | ![My bookings](docs/images/07-bookings.png) |
| A pending hold with the server's expiry counting down. | The user's bookings. |

## Documentation

- [Architecture](docs/architecture.md): layering, request path, concurrency, failure behaviour.
- [Data model](docs/data-model.md): tables, states, indexes, the constraint.
- [ADR 0001](docs/adr/0001-overlap-prevention-in-postgres.md): the exclusion constraint.
- [ADR 0002](docs/adr/0002-holds-expire-in-a-worker.md): the expiry and promotion worker.
- [ADR 0003](docs/adr/0003-hash-chained-audit-log.md): the audit chain.
- [ADR 0004](docs/adr/0004-go-for-the-backend.md): Go for the backend.
- [OpenAPI specification](api/openapi.yaml).

## Status

The backend is complete: schema and migrations, domain rules, PostgreSQL
repositories, HTTP API, background worker, unit and integration tests, container
image and CI.

The client is implemented, typechecks, and has tests over its API client and
time formatting. It runs on the web target and on device targets; the screens
above come from the web build. It has not been run on a phone or simulator from
this repository, so the mobile rendering is unverified here.
