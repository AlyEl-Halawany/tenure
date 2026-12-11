# Architecture

Tenure is one Go module that builds two binaries, a PostgreSQL database, and a
React Native client. The API is stateless; the worker is the only component
that acts on time.

```mermaid
flowchart LR
    subgraph client
        RN[React Native app]
    end

    subgraph server
        API[tenured<br/>HTTP API]
        W[worker<br/>expiry, promotion, delivery]
    end

    subgraph data
        PG[(PostgreSQL 16)]
        PUSH[Expo push service]
    end

    RN -- HTTPS, bearer token --> API
    API -- pgx --> PG
    W -- pgx, SKIP LOCKED --> PG
    W -- HTTPS --> PUSH
    PUSH -- notification --> RN
    RN -- polls inbox --> API
```

## Layers

| Layer | Package | Knows about | Does not know about |
| --- | --- | --- | --- |
| Domain | `internal/domain` | its own rules, `time`, `uuid` | SQL, HTTP, JSON |
| Application | `internal/app` | domain, repository interfaces, token issuance | pgx, `net/http` |
| Infrastructure | `internal/infra` | pgx, migrations, push APIs | HTTP handlers |
| Transport | `internal/transport/http` | `net/http`, the application services | SQL |
| Worker | `internal/worker` | the application's `Transactor` and `Store`, domain events, the push sender | HTTP |

The dependency arrows point inwards. The application layer declares the
interfaces it needs (`app.Store`, `app.Transactor`); PostgreSQL implements them.
Swapping the storage layer means implementing those interfaces, not editing the
use cases.

## Request path

```mermaid
sequenceDiagram
    participant C as Client
    participant M as Middleware
    participant H as Handler
    participant S as BookingService
    participant DB as PostgreSQL

    C->>M: POST /v1/bookings
    M->>M: request id, recover, bearer token
    M->>H: authenticated request
    H->>S: CreateHold(user, resource, window)
    S->>DB: BEGIN
    S->>DB: SELECT resource
    S->>DB: INSERT booking
    Note over DB: exclusion constraint<br/>refuses an overlap
    S->>DB: INSERT audit event
    S->>DB: COMMIT
    S-->>H: booking or slot_taken
    H-->>C: 201 or 409
```

Every write is one transaction containing the change, its audit event and any
notification row. There is no path that writes a booking without its audit row.

## Availability

The API does not pre-compute free slots. The client offers candidate start
times, and `POST /v1/bookings` is the authority on whether one is free: the
exclusion constraint decides, and a refusal comes back as `409 slot_taken` with
the waitlist as the next step. An availability endpoint would be a convenience
over the same index, not a second source of truth.

## Time

Nothing in the request path computes an expiry by reading the wall clock twice.
`app.Clock` is injected: `clock.System` in production, `clock.Fixed` in tests.
The worker is the only component that advances time-driven state.

## Concurrency

Three mechanisms, each doing one job:

1. **The exclusion constraint** makes an overlapping live booking impossible.
   This is the correctness guarantee, and it holds regardless of how many API
   instances run.
2. **`FOR UPDATE`** on a booking row makes confirm and cancel linearisable: the
   row is read, checked against its state machine and written inside one
   transaction.
3. **`FOR UPDATE SKIP LOCKED`** lets several workers take disjoint batches of
   pending work without coordinating.

Savepoints appear in one place: `Store.TryCreateBooking` isolates a refused
insert so the waitlist promotion batch can continue.

## Failure behaviour

| Failure | Behaviour |
| --- | --- |
| Two requests for one slot | One commits, the other gets `409 slot_taken`. Nothing retries automatically. |
| API instance dies mid-request | The transaction rolls back. No partial booking, no orphan audit row. |
| Worker dies mid-batch | Its locks release with the connection; the next pass claims the rows. |
| Push provider is down | The notification stays in the outbox with a backoff. The in-app inbox already has it. |
| Hold lapses while nobody looks | The next worker pass expires it; the slot is free within one interval. |
| Database is unreachable | `/readyz` fails, the API returns 500s, the process does not restart itself. |

## Configuration

Everything comes from the environment, validated once at start-up, with a
documented default per value except `TENURE_DATABASE_URL` and
`TENURE_TOKEN_SECRET`, which have no safe default. See `.env.example`.
