# Cardwise backend

A modular Go monolith using Chi, Huma, PostgreSQL, pgx, sqlc, Goose and Zap.

## Commands

- `cardwise serve`: validate configuration and start the HTTP API.
- `cardwise migrate`: apply embedded Goose migrations.
- `cardwise init`: create or validate the persistent Ed25519 signing key.

## Development

Copy `.env.example` to `.env` and set your credentials and a random 32-byte OTP secret (`openssl rand -hex 32`). Development simulates emails in logs; production uses SMTP. Do not expose development logs publicly.

Run `make up` with Docker Compose 5.3.0 or later. Provisioning uses `pre_start`, and the application mounts its signing key read-only. Traefik is managed externally. The default published port is loopback-only; keep the backend inaccessible from the public internet except through the configured reverse proxy. Configure IP rate limits and request-body limits there.

The committed sqlc output is used directly by builds. Run `make generate` after changing query or schema definitions, and `make tidy` when dependencies change. CI checks generated output for drift. `make build`, `make fmt-check`, `make vet` and `make test` are independent commands. Set `TEST_DATABASE_URL` to a disposable PostgreSQL database for `make test-integration` or `make test-race`. Integration tests create and drop isolated schemas.

## Organization

- `cmd/cardwise`: lifecycle and dependency wiring.
- `internal/api`: HTTP router, middleware, server and shared response errors.
- `internal/identity`: authentication, onboarding, sessions, email changes, mailer and persistence.
- `internal/example`: small reference domain using generated queries directly.
- `internal/database`: connection pool, transaction helper, queries and committed sqlc output.
- `internal/integration`: real database and HTTP tests, with captured email and targeted failure injection.
- `internal/token`, `internal/config`, `internal/logging`: shared infrastructure.
- `migrations`: embedded Goose SQL and sqlc schema inputs.

Identity enforces per-email issuance and failure limits plus a global limit of 120 OTP challenges per rolling hour. The latter counts challenge records (including failed sends), using a transaction advisory lock; it is an application-level admission limit, not a provider quota or a limit on notification emails. Its two SQL statements are kept in the persistence adapter. Existing access tokens remain valid until expiry after session revocation.

## Verification

The supplied generated SQL code and dependency checksums are retained. The unused generated query interface has been removed and the generator option disabled. The packaging environment cannot execute Go 1.27 or download dependencies; full compilation, sqlc regeneration and PostgreSQL integration tests must be confirmed by CI. No private `.env` is included.

Local checks passed: configuration, OTP, private-key provisioning and email rendering tests with the race detector; Go formatting; YAML parsing; local package dependency graph; and preservation of existing migrations, SQL definitions and route paths. The global challenge cap can be exhausted by distributed abuse, denying legitimate sign-ins until capacity returns; configure appropriate edge limits and monitor usage. Notification emails are not counted in the cap.
