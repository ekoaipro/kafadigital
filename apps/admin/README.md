# KAFA Digital Admin Dashboard

A dependency-free static admin dashboard for the KAFA Digital License API.

## Features

- Dashboard totals: products, active/revoked licenses, and unverified payments.
- Product catalog with plan and license counts.
- Latest license list with product filtering.
- Admin bearer token is held in browser session storage only and sent over HTTPS.

## Serve

Serve this directory from the same origin as the License API, or configure a reverse proxy so the following API paths resolve on the same origin:

- `GET /v1/admin/dashboard`
- `GET /v1/admin/products`
- `GET /v1/admin/licenses?limit=50`

The API must be configured with `LICENSE_ADMIN_TOKEN`. Do not expose this dashboard over public plain HTTP. Restrict access using HTTPS, an allowlist/VPN, and appropriate reverse-proxy authentication. The current shared bearer token is an MVP control, not a substitute for user accounts, roles, MFA, or audit attribution.

## Current limitation

This first UI slice is read-only. Product creation, plan configuration, license issuance, revocation, payment review, and member self-service are planned follow-up work.
