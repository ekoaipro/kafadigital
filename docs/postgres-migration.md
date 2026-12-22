# Neon PostgreSQL migration plan

## Status

This document is the implementation gate for moving the License API from its current SQLite-only runtime to Neon PostgreSQL. The Neon integration is connected to the Vercel project, but the Go service does **not** yet read DATABASE_URL. No data has been copied and no production endpoint is active.

## Compatibility requirements

The migration must preserve:
- Existing license IDs and key hashes (keys cannot be recovered from hashes).
- Existing activation IDs and installation IDs.
- GOWA Blast product ID `gowa-blast` and plan ID `gowa-blast-lifetime`.
- Lifetime / no expiry, one computer, 30-day offline grace.
- Existing unscoped GOWA Blast endpoints and response contract.
- Ed25519 signing key continuity. Never generate a replacement key during a database migration.

## PostgreSQL schema

`schema.sql` defines the PostgreSQL counterpart of the current SQLite tables. It intentionally keeps timestamps as BIGINT Unix seconds and boolean-like legacy flags as INTEGER to minimize changes to existing Go scan/serialization behavior.

Apply schema changes inside a transaction. Run the schema against a disposable Neon branch/database first, then verify foreign keys, unique constraints, indexes, and the seeded GOWA Blast catalog.

## Required code changes before using Neon

1. Add a PostgreSQL driver and explicit database selection. SQLite remains available for local development and legacy fixture tests.
2. Replace SQLite-only startup behavior (`PRAGMA`, `unixepoch()`, `INSERT OR IGNORE`, `PRAGMA table_info`) with dialect-aware migrations.
3. Introduce safe positional parameter rebinding for PostgreSQL (`$1`, `$2`, ...) or use a query builder; never interpolate user values into SQL.
4. Make migrations transactional and versioned. SQLite schema inspection must remain SQLite-specific.
5. Fix race-sensitive device activation: enforce the one-device limit under a transaction/locking strategy and test concurrent activation attempts.
6. Add PostgreSQL integration tests using a dedicated disposable database URL. Tests must not run against production data.
7. Verify old GOWA Blast activation/refresh/status routes and product-scoped routes against both database engines.
8. Add a sanitized legacy SQLite import tool with row counts and hash/activation equality checks. It must be dry-run by default and must never print license keys, hashes, connection strings, or signing secrets.
9. Only then configure the deployed Go service to use Neon. Keep the signing private key stable and store it only in the hosting provider's secret manager.

## Rollout and rollback

- Back up the source SQLite database and signing key securely before any copy.
- Import into a separate Neon database/branch, not over an existing dataset.
- Compare counts for licenses, activations, products, plans, entitlements, customers, sessions, email tokens, ownership links, reset requests, and audit logs.
- Verify every imported license retains the same key hash and every activation retains its original identity.
- Run activation tests with the same pinned Ed25519 public key.
- Keep the old API and database available during staging. Rollback means switching the API back to the old SQLite-backed service; do not dual-write until reconciliation and idempotency are designed.
- Production cutover requires explicit approval after staging acceptance.

## Latest verification

- GitHub Actions run #64 completed successfully for the PostgreSQL foundation branch.
- The Go test job passed, including `go test -race -count=1 ./...` and `go vet ./...`.
- The disposable PostgreSQL 17 job successfully applied the baseline schema and verified the GOWA Blast policy tuple: lifetime, no expiry, one device, and 30-day offline grace.
- These checks validate the current Go tests and schema file separately. They do **not** validate the Go API against PostgreSQL because the API still opens SQLite directly and `rebindPostgres` is not connected to database calls.

## Current boundary

Connecting Neon in Vercel only provisions environment variables for Vercel deployments. It does not automatically make this Go service serverless-compatible, migrate SQLite data, or deploy a backend. The current service uses a persistent SQLite file and SQLite-specific SQL, so it must not be deployed against Neon until the code and tests above are complete.
