# Migration from the GOWA Blast repository

The source MVP is `ekoaipro/go-whatsapp-web-multidevice/license-server/`. A first port now exists at `ekoaipro/kafadigital/services/license-api/` on branch `feature/port-license-api`.

## Rules

- Keep the GOWA Blast MVP operational during migration.
- Do not delete or rewrite existing license rows, activation rows, or key hashes.
- Use additive/schema-safe migrations and verify them against a copy of the existing database.
- Preserve the GOWA Blast contract: lifetime, one computer, 30-day offline grace.
- Keep old endpoints available until the Windows client has migrated and compatibility tests pass.
- Never copy production private signing keys into Git history.

## Planned migration

1. Freeze the source MVP at a reviewed commit and record its schema/API contract.
2. Port the service into `services/license-api` with module/package boundaries cleaned up. **Initial port completed on `feature/port-license-api`.**
3. Add migration tests using a fixture database from the old schema (with anonymized data).
4. Add API contract and cross-product isolation tests. Product isolation and plan/device policy tests were ported.
5. Run CI and security review in this repository. A GitHub Actions workflow has been added; its first run is pending.
6. Integrate a versioned SDK into GOWA Blast and test staged rollout.
7. Only after production verification, mark the old in-repo server as deprecated.

## Current status

Initial code port completed on `feature/port-license-api`. This is not a production migration: no production database or signing key has been moved, and the legacy Windows client has not been switched. Next gates are green CI, schema-compatibility testing with a sanitized legacy database fixture, and security review.
