# KAFA Digital Admin Dashboard

A dependency-free static admin dashboard for the KAFA Digital License API.

## Features

- Dashboard totals: products, active/revoked licenses, and unverified payments.
- Product catalog with plan and license counts.
- Create products and configure plans (billing type, duration, device limit, offline grace, and JSON entitlements).
- Issue product licenses only after an administrator confirms manual payment verification.
- Display a newly issued license key once, with a copy action; the API stores only its hash.
- Latest license list with product filtering and license revocation.
- Admin bearer token is held in browser session storage only and sent over HTTPS.

## Serve

Serve this directory from the same origin as the License API, or configure a reverse proxy so these API paths resolve on the same origin:

- `GET /v1/admin/dashboard`
- `GET /v1/admin/products`
- `POST /v1/admin/products`
- `GET /v1/admin/products/{id}/plans`
- `POST /v1/admin/products/{id}/plans`
- `GET /v1/admin/licenses?limit=50`
- `POST /v1/admin/products/{id}/licenses`
- `POST /v1/admin/licenses/{id}/revoke`

The API must be configured with `LICENSE_ADMIN_TOKEN`. Do not expose this dashboard over public plain HTTP. Restrict access using HTTPS, an allowlist/VPN, and appropriate reverse-proxy authentication. The current shared bearer token is an MVP control, not a substitute for user accounts, roles, MFA, or audit attribution.

## Important operational notes

- Payment is still verified manually outside this dashboard. The issuance form requires the administrator to affirm that verification has happened; it does not independently confirm a payment gateway transaction.
- A license key is shown only in the successful issuance response. Copy and securely deliver it immediately; the API cannot recover the plaintext key.
- Revocation is immediate for online API checks and blocks token refresh. An already issued offline token can remain valid until its signed expiry (up to the plan's offline grace period).
- Keep GOWA Blast's existing Lifetime / 1 device / 30-day offline grace plan unchanged unless there is an explicit product decision to alter it.

Member self-service, payment gateway webhooks, per-admin accounts/roles/MFA, and automated payment reconciliation remain future work.
