# Migration from the GOWA Blast repository

The current MVP is located in `ekoaipro/go-whatsapp-web-multidevice`, under `license-server/`.

## Rules

- Keep the GOWA Blast MVP operational during migration.
- Do not delete or rewrite existing license rows, activation rows, or key hashes.
- Use additive/schema-safe migrations and verify them against a copy of the existing database.
- Preserve the GOWA Blast contract: lifetime, one computer, 30-day offline grace.
- Keep old endpoints available until the Windows client has migrated and compatibility tests pass.
- Never copy production private signing keys into Git history.

## Planned migration

1. Freeze the source MVP at a reviewed commit and record its schema/API contract.
2. Port the service into `services/license-api` with module/package boundaries cleaned up.
3. Add migration tests using a fixture database from the old schema (with anonymized data).
4. Add API contract and cross-product isolation tests.
5. Run CI and security review in this repository.
6. Integrate a versioned SDK into GOWA Blast and test staged rollout.
7. Only after production verification, mark the old in-repo server as deprecated.

## Current status

Scaffolding only. The service code has not yet been copied into this repository.
