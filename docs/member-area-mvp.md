# KAFA Digital Member Area — MVP Design

## Status

Design specification only. The current License API does **not** yet provide customer login, customer sessions, password recovery, customer license lookup, or self-service device reset. Do not publish a member-area frontend that implies these operations are live until the API and deployment work in this document are complete.

## Goals

Give a verified purchaser a private account where they can:

1. Sign in securely and view their purchases across KAFA Digital products.
2. View license status, plan, purchase reference, expiry (when applicable), device allowance, and last activation.
3. Reveal/copy a license key only through a deliberate, audited action if secure key recovery is supported.
4. Request a device reset when replacing or reinstalling a computer.
5. See request status and support instructions.

The member area must never expose another customer's records by guessing an email, order number, license ID, or URL.

## Important current limitation: license keys

The License API stores only a one-way hash of each license key. The plaintext key is returned once during issuance and cannot be reconstructed. Therefore, the first member-area release must **not promise key recovery** for existing licenses.

For new purchases, choose one of these approaches before implementation:

- **Recommended:** create the customer account and attach the purchase/license to it during verified issuance; deliver the key once through the authenticated purchase flow and let the customer save it.
- Alternative: introduce envelope-encrypted key storage with a separately managed encryption key, strict access controls, audit logs, and a key-recovery threat model. Do not store plaintext keys.

## Identity and account lifecycle

- Use verified email ownership. Account creation requires a short-lived, single-use email verification token.
- Store password hashes using Argon2id with parameters calibrated for the production host; never store passwords or reversible password encryption.
- Use opaque, cryptographically random server-side sessions. Store only a hash of each session token in the database.
- Session cookies: HttpOnly, Secure, SameSite=Lax (or Strict where compatible), Path=/; rotate session ID after login and privilege changes.
- Add CSRF protection to state-changing cookie-authenticated requests.
- Rate-limit login, verification, resend, password-reset, and device-reset endpoints. Return generic authentication errors to reduce account enumeration.
- Password reset tokens must be single-use, hashed at rest, short-lived, and invalidate existing sessions after successful reset.
- Require re-authentication for sensitive actions such as changing email or requesting device release.
- Do not use the shared admin bearer token for customer authentication.

## Proposed data model (additive migrations)

### customers
- id (opaque random ID, primary key)
- email_normalized (unique)
- display_name
- password_hash
- email_verified_at (nullable timestamp)
- status (active, disabled)
- created_at, updated_at

### customer_sessions
- id
- customer_id (foreign key)
- token_hash (unique)
- expires_at
- created_at
- last_seen_at
- revoked_at (nullable)

### customer_email_tokens
- id
- customer_id
- token_hash (unique)
- purpose (verify_email, reset_password, change_email)
- expires_at
- consumed_at (nullable)
- created_at

### license_customer_links
- license_id (unique foreign key)
- customer_id (foreign key)
- linked_at
- linked_by (admin, checkout, migration)
- Do not automatically link records solely because an unverified email string matches.

### device_reset_requests
- id
- customer_id
- license_id
- activation_id (nullable)
- reason
- status (pending, approved, rejected, cancelled)
- reviewed_by (nullable admin ID)
- review_note (nullable)
- created_at, reviewed_at (nullable)

Add indexes for customer lookup, session expiry, token expiry, license ownership, and pending reset requests. Preserve all existing license and activation rows.

## Proposed customer API

All routes below are proposed and are not implemented yet.

| Method | Route | Purpose |
|---|---|---|
| POST | /v1/member/register | Create account and send email verification |
| POST | /v1/member/verify-email | Consume verification token |
| POST | /v1/member/login | Verify credentials and issue session cookie |
| POST | /v1/member/logout | Revoke current session |
| GET | /v1/member/me | Return current customer profile |
| POST | /v1/member/password/forgot | Send generic password-reset response |
| POST | /v1/member/password/reset | Consume reset token and update password |
| GET | /v1/member/licenses | List only licenses linked to current customer |
| GET | /v1/member/licenses/{id} | Return safe details for an owned license |
| POST | /v1/member/licenses/{id}/device-reset-requests | Submit a reset request |
| GET | /v1/member/device-reset-requests | List own reset requests |
| POST | /v1/member/device-reset-requests/{id}/cancel | Cancel own pending request |

Every license query must constrain by the authenticated customer ID in SQL. Never accept customer_id from the request body as an authorization selector.

## Device reset policy

The initial release should use **manual approval**, not automatic deletion of an activation:

1. Customer selects a license and submits a reason.
2. API verifies ownership and creates a pending request.
3. Admin reviews the request and verifies the customer's claim.
4. Approval revokes/deletes only the targeted activation in a transaction and records an audit event.
5. The customer activates on the replacement computer using the existing license key.

A reset must not change plan, expiry, payment verification, or other licenses. Add cooldowns and abuse monitoring before considering automatic resets. Existing offline activation tokens may remain valid until their signed expiry; explain this clearly in the UI.

## Admin workflow additions

- Queue of pending device-reset requests.
- Approve/reject with required reason and admin attribution.
- Customer account disable/enable and session revocation.
- Link an existing license to a customer only after verifying ownership; record actor and evidence reference.
- Audit every account, ownership, reset, and sensitive key-delivery action.

## Frontend pages

- /member/login
- /member/register
- /member/verify-email
- /member/forgot-password
- /member/reset-password
- /member/dashboard
- /member/licenses/{id}
- /member/device-reset-requests

Use server-rendered or static frontend assets served behind the same HTTPS origin as the API. The UI must display loading, empty, expired, revoked, and error states. Do not place session tokens or license keys in localStorage, analytics, URLs, or logs.

## Delivery sequence

1. **Foundation:** additive schema migrations, password hashing, email delivery interface, session middleware, CSRF, rate limiting, and security tests.
2. **Identity:** register, verify email, login/logout, current profile, password reset, and session revocation.
3. **Ownership:** safe customer/license linking and customer-scoped license listing/detail endpoints.
4. **Device reset:** request, customer status, admin review, transactional activation release, and audit coverage.
5. **Frontend:** member pages and accessibility/responsive testing.
6. **Staging:** email delivery tests, abuse/rate-limit tests, cross-customer authorization tests, migration/backup restore tests, and manual security review.

## Acceptance criteria

- Unauthenticated requests cannot read member data.
- Customer A cannot list, read, reset, or cancel Customer B's license/request, even with guessed IDs.
- Email verification and password-reset tokens are single-use and expire.
- Passwords, session tokens, verification tokens, and reset tokens are never stored in plaintext.
- Cookie-authenticated mutations reject invalid CSRF tokens.
- Login and recovery flows are rate-limited and avoid account enumeration.
- Device reset approval changes only the targeted activation and creates an attributable audit record.
- Existing GOWA Blast policy remains Lifetime, one computer, 30-day offline grace; existing production records and signing keys are not changed by the migration.
- All new migrations and handlers have tests; CI runs tests, race detector, and vet.

## Production boundary

This document does not authorize production deployment or migration. Before rollout, back up the database, test additive migrations against a sanitized copy of the actual legacy database, preserve the signing key, deploy behind HTTPS, and validate the complete customer and admin flows in staging.