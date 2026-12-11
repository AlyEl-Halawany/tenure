# 0004. Go for the API and the worker

- Status: accepted
- Date: 2026-05-12

## Context

The service is a small, I/O-bound API over PostgreSQL plus one background
worker. The interesting parts are the transaction boundaries and the
concurrency, not the language.

## Decision

Go, with the standard library's HTTP router, `pgx` for PostgreSQL, `log/slog`
for structured logs, and hand-written SQL.

No web framework, no ORM, no dependency injection container. The layering is
ordinary Go: `domain` holds rules, `app` holds use cases behind interfaces,
`infra` holds PostgreSQL, `transport` holds HTTP. Wiring happens once, in
`main`.

## Consequences

- The API and the worker build from one module into two small static binaries.
  The worker scales separately from the request path, and the API can be
  restarted without interrupting job progress.
- One binary per process, no runtime to install, a container image that is a
  single file on a distroless base.
- `database/sql`-style plumbing is replaced by `pgx` directly, so savepoints,
  `FOR UPDATE SKIP LOCKED` and `SQLSTATE` codes are all available without
  escape hatches. The exclusion-constraint handling depends on reading
  `23P01` precisely.
- More code than a framework would produce for CRUD, and the team has to own
  request decoding, error mapping and middleware. For a service this size that
  is a few hundred lines and it is all code we would have had to understand
  anyway.
- Go's type system will not model the domain as tightly as a language with
  sum types. The state machine is enforced with explicit transition methods and
  tests rather than the compiler.

## Alternatives considered

- **C# / ASP.NET**, which the author already uses on another project. Equally
  suitable; Go was chosen for the smaller runtime footprint and because the
  worker is trivial to write as a goroutine loop.
- **TypeScript / Node.** Shares a language with the client. Gives up static
  binaries and predictable memory under load.
- **Rust.** Better fit for the constraint-checking taste, more work for a
  service whose bottleneck is PostgreSQL.
