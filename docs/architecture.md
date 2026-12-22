# Architecture

## Components

1. **License API** — product catalog, plans, license issuance, activation, refresh, status, revocation, and device management.
2. **Admin dashboard** — manage products/plans, verify manual payments, issue/revoke licenses, and inspect activations.
3. **Member area** — customer license retrieval, activation instructions, device list, and support requests.
4. **Go SDK** — shared client implementation for Go-based desktop applications; product-specific configuration is supplied by each app.
5. **Database** — relational storage for products, plans, entitlements, customers, orders, licenses, activations, and audit events.

## Trust boundaries

- Every license belongs to exactly one product.
- Every activation token is signed and includes the product identity.
- A client must pin the platform's Ed25519 public key and validate token signature, product identity, expiry, and offline-grace policy.
- Device limits are enforced by the API, not trusted to client-side checks alone.
- The private signing key must be stored outside source control in a managed secret store.
- Admin endpoints require authentication and role-based authorization; payment verification must be audited.

## License lifecycle

1. An order is created in pending-payment state.
2. An administrator verifies payment (manual MVP).
3. The platform issues a product-scoped license key and stores only its secure hash.
4. The customer enters the key in the desktop application.
5. The application activates against the product-specific endpoint.
6. The API enforces plan/device policy and returns a signed activation token and entitlements.
7. The client periodically refreshes online; the signed token supports the configured offline grace.
8. Admins can revoke licenses or deactivate devices according to policy.

## GOWA Blast initial policy

- Plan code: `lifetime`
- Billing type: `lifetime`
- Device limit: `1`
- Offline grace: `30 days`
- Expiration: `null`

## Delivery sequence

1. Migrate and test the existing License Server MVP into `services/license-api`.
2. Add database migrations and compatibility tests for existing GOWA Blast keys/activations.
3. Harden authentication, authorization, rate limits, audit logging, key rotation, and backup/restore.
4. Build admin dashboard and member area.
5. Publish and integrate the Go SDK into GOWA Blast.
6. Deploy staging, run end-to-end tests, then production rollout.
