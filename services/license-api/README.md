# KAFA Digital License Platform — License API

A Go-based licensing service for multiple KAFA Digital software products. This branch evolves the original GOWA Blast MVP through additive SQLite migrations so existing GOWA Blast license rows remain assigned to the original policy.

## Preserved GOWA Blast policy

- Product ID: `gowa-blast`
- Plan: `lifetime`
- Expiration: none
- Device limit: 1 computer per license
- Offline grace: 30 days
- Payment: manual verification required before issuing a license
- Activation token: Ed25519 signed; the private key remains server-side

The migration seeds the GOWA Blast product and lifetime plan and assigns existing license records to them. Existing license keys and activation rows are not regenerated.

## Multi-product catalog

New tables:

- `products`: product identity and status.
- `plans`: product-specific billing type, duration, device limit, and offline grace.
- `plan_entitlements`: JSON-valued feature entitlements associated with a plan.
- `licenses.product_id` and `licenses.plan_id`: additive product/plan ownership columns.

New endpoints:

- `GET /v1/products` — list active products.
- `POST /v1/admin/products` — create a product.
- `POST /v1/admin/products/{id}/plans` — create a plan and its entitlements.
- `POST /v1/admin/products/{id}/licenses` — issue a license for a product plan after manual payment verification.
- `POST /v1/products/{id}/activations` — activate a key only within its owning product.
- `POST /v1/products/{id}/activations/refresh` — refresh a product-bound signed token.
- `GET /v1/products/{id}/licenses/status` — check product-bound license status.

Admin endpoints require `Authorization: Bearer $LICENSE_ADMIN_TOKEN`.

Read-only admin dashboard endpoints:

- `GET /v1/admin/dashboard` — product, active/revoked license, and unverified-payment totals.
- `GET /v1/admin/products` — product catalog with plan/license counts.
- `GET /v1/admin/products/{id}/plans` — plans and entitlements for a product.
- `GET /v1/admin/licenses?limit=50&product_id=gowa-blast&status=active` — recent license metadata; license keys and key hashes are never returned.

A lightweight static dashboard is in `apps/admin/`. Serve it on the same origin as the API (or proxy these paths) and use HTTPS. The current shared bearer token is MVP authentication only.

### Create a product

```sh
curl -X POST http://127.0.0.1:8091/v1/admin/products \
  -H "Authorization: Bearer $LICENSE_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"id":"kafa-crm","name":"KAFA CRM","description":"Customer relationship management"}'
```

### Create a plan

```sh
curl -X POST http://127.0.0.1:8091/v1/admin/products/kafa-crm/plans \
  -H "Authorization: Bearer $LICENSE_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"code":"pro-annual","name":"Pro Annual","billing_type":"recurring","duration_days":365,"device_limit":3,"offline_grace_days":14,"entitlements":{"contacts.import":true,"campaigns.max":100}}'
```

A lifetime plan uses `billing_type: "lifetime"` and `duration_days: 0`. The product-scoped issue/activation endpoints apply the plan device limit and offline grace, enforce term expiry, include entitlements in the activation response, and bind `product_id` into the signed token. A token for one product is rejected by another product route.

## Run locally

Requires Go 1.27.5 or newer.

```sh
cd services/license-api
go mod tidy
export LICENSE_ADMIN_TOKEN="$(openssl rand -hex 32)"
export LICENSE_SIGNING_PRIVATE_KEY="$(go run . -generate-signing-key)"
go run .
```

Persist the signing key securely across restarts. Do not regenerate it after deployment. Put the service behind HTTPS and configure backups, monitoring, and rate limiting before public use.

## Existing GOWA Blast endpoints

- `GET /healthz`
- `GET /v1/meta`
- `POST /v1/activations`
- `POST /v1/activations/refresh`
- `GET /v1/licenses/status`
- `POST /v1/admin/licenses`
- `POST /v1/admin/licenses/{id}/revoke`

The original GOWA Blast routes remain available for backward compatibility with the MVP client. New products should use the product-scoped routes above. GOWA Blast is seeded with a `lifetime` plan configured for one device and 30-day offline grace; its existing license and activation rows are preserved by the additive migration.


## Member Area foundation (in progress)

The API startup now applies an additive member-auth schema migration. It creates:

- `customers` for verified customer identities and password verifiers.
- `customer_sessions` for hashed opaque session tokens and revocation/expiry metadata.
- `customer_email_tokens` for hashed, single-use verification/recovery tokens.
- `license_customer_links` for explicit license ownership associations.
- `device_reset_requests` for auditable, manually reviewed device reset requests.

The initial security primitives in `member_auth.go` provide PBKDF2-HMAC-SHA256 password hashing, constant-time password verification, cryptographically random member tokens with SHA-256 digests, and basic email normalization. Tests cover these primitives and verify that the additive migrations preserve a legacy GOWA Blast license.

**Not implemented yet:** member HTTP routes, email delivery, cookie/session middleware, CSRF protection, rate limiting, account registration/login, password recovery, customer license endpoints, and device-reset review handlers. The schema alone does not constitute a usable or production-ready member portal. The full implementation plan is in [docs/member-area-mvp.md](../../docs/member-area-mvp.md).

## Security and production readiness

- Never commit `LICENSE_ADMIN_TOKEN` or `LICENSE_SIGNING_PRIVATE_KEY`.
- Keep signing private keys server-side; clients only pin the public key.
- Use HTTPS, request rate limiting, durable backups, monitoring, and restricted admin access.
- Replace the single admin bearer token with admin users, roles, MFA, and session management before production.
- Client applications must pin the Ed25519 public key and enforce returned entitlements locally; client SDKs are not included yet.
- Admin/member web UI, payment webhooks, customer self-service device reset, and deployment hardening are not included yet.
- Add database migration tests and integration tests against the deployment database before production.
