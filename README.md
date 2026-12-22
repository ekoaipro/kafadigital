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
│   ├── admin/             # Admin dashboard: product/plan/license operations (MVP)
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

The License API MVP and operational admin dashboard are available on `feature/port-license-api`. The dashboard supports product and plan creation, manual-confirmation license issuance, license listing, and revocation. Payment gateway verification and customer self-service are not implemented.

This branch is not production-ready. Compatibility testing against an anonymized legacy database, security review, signing-key management, and staging validation are required before production clients are moved. No production database, customer data, signing private key, or client endpoint has been migrated.

The Member Area MVP security and API design is documented in [docs/member-area-mvp.md](docs/member-area-mvp.md). It is a design specification, not a live customer portal. See also [apps/admin/README.md](apps/admin/README.md), [docs/architecture.md](docs/architecture.md), and [docs/migration.md](docs/migration.md).
