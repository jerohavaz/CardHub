# Cardwise Backend

A modular Go monolith using Chi, Huma, PostgreSQL, pgx, sqlc, Goose, and Zap.

## Requirements

- Go 1.27+
- Docker with Docker Compose 5.3.0+
- GNU Make
- golangci-lint v2.14.0

Install golangci-lint:

```sh
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0
```

Ensure `$(go env GOPATH)/bin` is available in your `PATH`.

sqlc is version-pinned in the Makefile and does not require a separate installation.

## Getting Started

Copy the environment configuration:

```sh
cp .env.example .env
```

Generate the required OTP secret:

```sh
openssl rand -hex 32
```

Set `AUTH_OTP_SECRET` in `.env` to the generated value and configure the remaining credentials.

Start the backend:

```sh
make up
make logs
```

The API documentation is available at [localhost:8080/docs](http://localhost:8080/docs).

Development mode simulates email delivery by logging verification codes. Production uses SMTP. Never expose development logs publicly.

## Application Commands

| Command | Description |
|---|---|
| `cardwise serve` | Validate configuration and start the HTTP API |
| `cardwise migrate` | Apply embedded Goose migrations |
| `cardwise init` | Create or validate the persistent Ed25519 signing key |

Docker Compose executes provisioning through `pre_start` hooks before starting the application.

## Development Commands

| Command | Description |
|---|---|
| `make generate` | Generate the type-safe database API using sqlc |
| `make tidy` | Resolve and clean Go dependencies |
| `make fmt` | Format Go source files |
| `make fmt-check` | Check formatting |
| `make lint` | Run linters and static analysis |
| `make vet` | Run Go static analysis |
| `make test` | Run unit tests |
| `make test-integration` | Run PostgreSQL integration tests |
| `make test-race` | Run tests with race detection |
| `make build` | Compile the backend executable |
| `make up` | Build and start Docker containers |
| `make down` | Stop Docker containers |
| `make logs` | Follow backend logs |

Generated sqlc files are committed to version control. Run `make generate` whenever SQL queries or database schemas change.

Formatting uses gofumpt, goimports, and golines with a target line length of 100 columns. Generated files are excluded from formatting and linting.

## Testing

Run unit tests:

```sh
make test
```

Start a temporary PostgreSQL database for integration testing:

```sh
docker run --rm -d \
  --name cardwise-test-db \
  -e POSTGRES_DB=cardwise_test \
  -e POSTGRES_USER=cardwise \
  -e POSTGRES_PASSWORD=test-only \
  -p 127.0.0.1:5433:5432 \
  postgres:18.6-alpine
```

Configure the test database connection:

```sh
export TEST_DATABASE_URL="postgres://cardwise:test-only@localhost:5433/cardwise_test?sslmode=disable"
```

Once PostgreSQL is ready, run:

```sh
make test-integration
make test-race
```

Integration tests automatically apply migrations and create and remove isolated database schemas.

Stop and remove the temporary database:

```sh
docker stop cardwise-test-db
```

CI verifies generated code, formatting, dependency integrity, linting, unit tests, PostgreSQL integration tests, and compilation.

## Project Structure

```text
backend/
├── cmd/cardwise/           # Lifecycle commands and dependency wiring
├── internal/
│   ├── api/                # HTTP routing, middleware, and responses
│   ├── config/             # Environment configuration
│   ├── database/           # Connection pool, transactions, and sqlc
│   ├── identity/           # Authentication, accounts, and sessions
│   ├── example/            # Reference domain
│   ├── integration/        # PostgreSQL and HTTP integration tests
│   ├── token/              # JWT signing, verification, and keys
│   └── logging/            # Structured logging
├── migrations/             # Embedded Goose migrations
├── .golangci.yaml
├── .env.example
├── compose.yaml
├── Dockerfile
├── Makefile
├── sqlc.yaml
├── go.mod
└── go.sum
```

## Database

Database access uses pgx and sqlc-generated queries. SQL definitions are organized by domain under `internal/database/queries`.

Domain models and generated database models use consistent Go types:

- `uuid.UUID` and `*uuid.UUID` for identifiers.
- `time.Time` and `*time.Time` for timestamps.
- `*string` for nullable strings.

External identifiers are parsed at the HTTP boundary. JWT subjects remain strings.

## Authentication

Identity provides passwordless email authentication, username onboarding, rotating refresh sessions, and two-step email changes.

OTP issuance is protected by resend cooldowns, verification attempt limits, per-email rate limits, and a global budget of 120 challenges per rolling hour.

PostgreSQL transactions, row locks, and advisory locks protect concurrent authentication operations. The global budget counts issued challenges, including failed email deliveries, rather than actual SMTP deliveries.

Revoking refresh sessions does not invalidate previously issued access tokens before their expiration.

## Deployment

The backend runs as a single non-root application container with a read-only filesystem and persistent Ed25519 signing-key storage.

Traefik is managed externally and is responsible for:

- TLS termination
- Reverse proxying
- IP-based rate limiting
- Request-body limits

Keep the backend inaccessible from the public internet except through the configured reverse proxy.

Never commit `.env`, private signing keys, or production credentials.