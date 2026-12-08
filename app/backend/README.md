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

Add `$(go env GOPATH)/bin` to your `PATH`. The Makefile manages the sqlc version.

## Getting Started

Copy the environment file and generate an OTP secret:

```sh
cp .env.example .env
openssl rand -hex 32
```

Set `AUTH_OTP_SECRET` and the database credentials in `.env`, then run:

```sh
make up
make logs
```

In development, API documentation is available at [localhost:8080/docs](http://localhost:8080/docs).
Set `API_DOCS_ENABLED=true` or `false` to override the environment default.
If unset or empty, documentation is enabled in development and disabled in production.
When disabled, the UI, OpenAPI JSON/YAML (both versions) and schemas are not served.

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

Run unit tests with `make test`. For integration tests:

```sh
docker run --rm -d \
  --name cardwise-test-db \
  -e POSTGRES_DB=cardwise_test \
  -e POSTGRES_USER=cardwise \
  -e POSTGRES_PASSWORD=test-only \
  -p 127.0.0.1:5433:5432 \
  postgres:18.6-alpine
# Once PostgreSQL is ready:
export TEST_DATABASE_URL="postgres://cardwise:test-only@localhost:5433/cardwise_test?sslmode=disable"
make test-integration
make test-race
docker stop cardwise-test-db
```

Integration tests manage isolated schemas and migrations. CI checks generated code, formatting, dependencies, linting, tests, and compilation.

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
├── compose.dev.yaml
├── traefik/                # Routing and certificate provisioning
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

Set these identity policies in `.env` for Docker Compose or in the backend process environment. Empty values use the defaults below. The backend validates the settings on startup.

| Variable | Default | Policy |
| --- | --- | --- |
| `AUTH_OTP_TTL` | `10m` | Code lifetime, from 1 to 15 whole minutes |
| `AUTH_RESEND_COOLDOWN` | `1m` | Minimum time between sends, in positive whole seconds below the OTP lifetime |
| `AUTH_MAX_ATTEMPTS` | `5` | Verification attempts per challenge, from 1 to 10 |
| `AUTH_RATE_WINDOW` | `1h` | Rolling rate-limit window, from the OTP lifetime up to 24 hours |
| `AUTH_MAX_REQUESTS_PER_EMAIL` | `5` | Challenges per email per window, at least 1 |
| `AUTH_MAX_REQUESTS_GLOBAL` | `1000` | Challenges across all email addresses per window, at least the per-email request limit |
| `AUTH_MAX_FAILURES_PER_EMAIL` | `15` | Failed verifications per email per window, at least the per-challenge attempt limit |
| `AUTH_EMAIL_CHANGE_TTL` | `30m` | Time to complete both email-change steps, from twice the OTP lifetime up to 1 hour |
| `AUTH_REFRESH_TTL` | `720h` | Refresh session lifetime, a positive duration |

Use Go duration strings such as `30s`, `10m`, or `2h` and decimal integers for counts. Existing deployments can keep using `REFRESH_TOKEN_TTL` when `AUTH_REFRESH_TTL` is unset or empty.

PostgreSQL transactions, row locks, and advisory locks protect concurrent authentication operations. The global budget counts issued challenges, including failed email deliveries, rather than actual SMTP deliveries.

Revoking refresh sessions does not invalidate previously issued access tokens before their expiration.

## Deployment

Production uses Traefik and Certbot for publicly trusted HTTPS on a static public IPv4 address. No domain or custom client CA is required.

Set production credentials and SMTP settings in `.env`, including:

```dotenv
APP_ENV=production
API_IP=YOUR_PUBLIC_IPV4
ACME_EMAIL=admin@example.com
ACME_STAGING=false
```

Allow inbound TCP 80 (HTTP-01 validation) and 443 (HTTPS), plus outbound HTTPS.

```sh
docker compose --profile production up --build -d
docker compose logs -f certbot traefik
curl -i https://YOUR_PUBLIC_IPV4/healthz
```

Wait for certificate issuance before testing from outside the server network. Use `https://YOUR_PUBLIC_IPV4` as the mobile API base URL. Keep TLS verification enabled; do not use `curl -k`.

### Edge policy

| Policy | Default |
| --- | --- |
| API rate limit | 120 requests/min/IP, burst 30 |
| Auth and email-change rate limit | Additional 30 requests/min/IP, burst 10 |
| Request body | 2 MiB |
| TLS | 1.2 minimum |
| HTTP | HTTPS redirect except ACME challenges |
| Headers | HSTS, nosniff, frame denial, no-referrer |

Rate limits use token buckets and the direct peer IP. Configure trusted forwarded headers and the IP strategy if deploying behind another proxy. Application-level authentication limits remain active.

Only Traefik publishes production ports. PostgreSQL uses an internal network; Certbot shares a separate network with Traefik. Never use the development override in production.

### Certificates and configuration

Certbot checks renewal every six hours. IP certificates last 160 hours and are published atomically for Traefik to reload without restarting. Monitor renewal logs and certificate expiry; keep port 80 reachable.

Traefik's `pre_start` hook copies routing configuration into the shared volume. After modifying `traefik/dynamic.yaml`, recreate Traefik:

```sh
docker compose --profile production up -d --force-recreate traefik
```

Use `ACME_STAGING=true` only in an isolated project with separate volumes and no simultaneous port conflicts. Staging certificates are untrusted.

Preserve and securely back up the database, JWT keys and certificate volumes. Never run `docker compose down -v` in production or commit secrets.

## Catalog

Compose pre-start runs `migrate`, `init`, then `bootstrap`. First bootstrap
imports every set and full card in the configured TCGdex locales into the
persistent PostgreSQL volume, including initial marketplace price snapshots.
No SQL data seed is required. Subsequent bootstraps skip completed metadata
imports and retry missing SeaweedFS images. First boot can take hours at the
default request rate, particularly with multiple locales and two image sizes.
Image failures are logged and do not prevent the metadata import from completing.
Missing images are skipped. A persistent upstream failure or storage upload failure
defers the rest of the locale’s pending images until the next sync.

The server periodically performs a full refresh (metadata, latest pricing,
missing assets). Previous snapshots are preserved. A database advisory lock
prevents overlapping imports. This is intentionally a simple full scan, not
incremental synchronization. The scheduler runs at a fixed daily wall-clock time
and checks the most recent scheduled slot on startup. If PostgreSQL records a
successful metadata/price import for a locale at or after that slot, it skips that
locale; otherwise it performs one catch-up refresh, not one import for each missed
day. The initial bootstrap still runs immediately regardless of schedule.
A successful initial or manual import after the daily cutoff satisfies that slot.
If it completes before the cutoff, the scheduled import remains due.

All catalog tables, indexes, views and sync timestamps are in
`migrations/catalog/00001_create_catalog.sql`. This is a fresh database schema,
not an upgrade migration. If the earlier catalog migration was already applied,
Goose will not re-run it. Use a new isolated database for this version, or write
a separate data-preserving upgrade before deploying against existing data.
Metadata/price errors retry after the configured delay; a
successful locale is not repeated. Assets are optional and are attempted after
all due metadata imports; unavailable images remain pending for the next bootstrap
or daily refresh. Restarting does not reset the daily cutoff, but a failed
attempt's in-memory retry delay resets on restart. Times are UTC by default;
IANA zones such as Europe/Berlin are supported.

| Environment | Default | Description |
|---|---|---|
| CATALOG_LOCALES | de | Comma-separated API locales; add en, fr etc. as required |
| CATALOG_SYNC_ENABLED | true | Enable automatic scheduled refresh; bootstrap/manual sync unaffected |
| CATALOG_SYNC_TIME | 04:00 | Daily scheduled time, HH:MM (24-hour clock) |
| CATALOG_SYNC_TIMEZONE | UTC | IANA timezone for the daily schedule |
| CATALOG_SYNC_RETRY_INTERVAL | 15m | Positive Go duration before retrying failed metadata refreshes |
| CATALOG_REQUESTS_PER_SECOND | 5 | Upper bound for sequential upstream fetches (1–50); includes retries and assets |
| SEAWEEDFS_IMAGE | chrislusf/seaweedfs:latest | Pin a tested release for deployment |
| SEAWEEDFS_FILER_URL | http://seaweedfs:8888 | Internal filer HTTP endpoint |

The old CATALOG_SYNC_INTERVAL is superseded. A legacy value of 0s still disables
scheduling if CATALOG_SYNC_ENABLED is unset; other interval values no longer
control the schedule.

Manually refresh with `docker compose exec backend /cardwise catalog-sync`.
The same lock protects scheduled and manual imports. Existing cards are never
deleted when absent upstream. Each locale is imported separately; the default
is the complete German catalog, not all translations. No other TCGdex games
or unrelated endpoints are mirrored.

Authenticated endpoints:

* GET /v1/catalog/cards?q=pikachu&locale=de&limit=30&offset=0
  * Optional filters: `setId` (TCGdex set ID), `type`, `rarity`.
  * Sort: `name` (default), `newest` (set release date), `price_asc`, `price_desc`.
  * Missing prices sort last. Use the exact locale-specific filter values.
* GET /v1/catalog/filters?locale=de — distinct types, rarities and sets, with sets ordered by release date descending (undated sets last).
* GET /v1/catalog/cards/{uuid}
* GET /v1/catalog/cards/{uuid}/prices?provider=cardmarket&limit=100&offset=0
Public image endpoints:

* GET /v1/catalog/cards/{uuid}/image/low
* GET /v1/catalog/cards/{uuid}/image/high
* GET /v1/catalog/sets/{uuid}/logo

Responses include the internal UUID, locale, selected metadata under `data`,
latest EUR Cardmarket pricing under `pricing.cardmarket`, and local low/high
image URLs when available. The nested set contains its TCGdex ID, internal UUID,
name, release date, logo URL, and series ID/name. Use the local image URLs for
rendering. The stored upstream image base URL is retained for synchronization.
Only card images and set logos are downloaded. When a non-English card has no
image URL, the client attempts to obtain the English image URL using the same
TCGdex ID, without replacing localized text or pricing. Missing artwork stays
optional; a URL that exists but returns 404 is not replaced by this fallback.

The HTTP responses use concrete Go models, including the nested card metadata,
set/series, variants, attacks, abilities, price snapshots and filters. Huma
generates their OpenAPI schemas automatically. Attack damage is consistently
returned as display text (including values such as "20+" and numeric "20");
existing numeric and string JSONB records remain readable. Optional metadata
may be omitted; unavailable price metrics and image URLs remain null.

Only trend and avg30 are stored per Cardmarket observation. If the normal trend
is missing and a holo trend is available, use the holo pair; if only avg30
exists, prefer the normal pair when available. `isHolo` identifies which pair
was selected. Never mix metrics across variants. Snapshots with the same
upstream update timestamp are deduplicated; without a timestamp, at most one
snapshot per card per UTC day is inserted. Missing prices remain null, not zero.
Historical prices accumulate in catalog_card_prices. TCGdex moving averages
are not historical daily price points; avg30 is not the exact price 30 days ago,
so a percentage against avg30 is a comparison to that average, not a 30-day return.
No complete source payload, USD pricing, catalog lookup endpoints, or unused
set/card/series fields are stored. The filter endpoint derives options locally.

Image URLs are public and cacheable; metadata and pricing require a bearer
token. SeaweedFS is reachable only through the internal storage network; no
public filer port is exposed. Object keys are relative filer paths.
Only missing or changed-URL assets are downloaded.
Catalog SQL lives in internal/database/queries/catalog/catalog.sql and is registered
in sqlc.yaml. The store uses the shared db.Queries package and WithinTx helper.
The checked-in catalog bindings are a temporary matching implementation; run
make generate with the project sqlc version before deployment.

This is a single-node storage configuration, not a replicated production
SeaweedFS cluster. Back up both PostgreSQL and the SeaweedFS data volume.

### Catalog implementation

Catalog follows the same dependency direction as Identity: HTTP handlers call the
service, the service owns domain models and dependency contracts, and the store
implements those contracts using the shared sqlc queries. The store is split by
responsibility, with card upserts and price snapshot insertion in one transaction.
The existing migrations and query bindings are unchanged.

The shared `internal/httpclient` client provides `Get`, `Post`, `PostData`,
`PostJSON`, and `GetStream`. Buffered operations take an explicit response limit;
callers close successful streaming responses. It rejects redirects and non-2xx
responses. TCGdex owns request pacing, retries, JSON validation and image download
validation. SeaweedFS only uploads and opens storage objects; it is not coupled to
TCGdex. Both adapters share the same outbound client.
