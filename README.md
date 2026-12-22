# KAFA Digital License Platform

A centralized, multi-product licensing platform for KAFA software and future third-party products.

## Goals

- One licensing service for multiple independent software products.
- Product-scoped license keys and signed activation tokens.
- Configurable plans, entitlements, expiry, device limits, and offline grace per product.
- Preserve the existing GOWA Blast licensing contract during migration.
- Support manual payment verification first; payment gateway integration can be added later.
- Provide an admin console and customer/member area as separate application surfaces.

## Repository layout

```text
.
├── apps/
│   ├── admin/             # Read-only admin dashboard (MVP)
│   └── member/            # Customer/member area (planned)
├── services/
│   └── license-api/       # License API service
├── packages/
│   ├── license-sdk-go/    # Go client SDK (planned)
│   └── license-contracts/ # API schemas and shared contracts
├── deploy/                # Deployment and infrastructure config
├── docs/                  # Architecture, API, operations, migration notes
└── .github/workflows/     # CI
```

## GOWA Blast compatibility baseline

The first product configuration must remain:

| Setting | Value |
|---|---|
| Product | GOWA Blast |
| Plan | Lifetime |
| Device limit | 1 computer |
| Offline grace | 30 days |
| Expiration | None |
| Payment verification | Manual before license issuance |

Existing GOWA Blast license keys and activation records must not be invalidated during migration.

## Development status

The License API MVP and first read-only admin dashboard are available on `feature/port-license-api`. The dashboard reads protected summary, product, plan, and license endpoints. It is not yet production-ready: CI, compatibility testing against a real anonymized legacy database, signing-key management, and deployment review must pass before production clients are moved.

See [docs/architecture.md](docs/architecture.md) for the target architecture and [docs/migration.md](docs/migration.md) for the migration approach.
