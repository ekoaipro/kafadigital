package main

import "database/sql"

// migrateMemberAuth is additive: it does not rewrite existing license,
// activation, signing-key, or customer metadata.
func migrateMemberAuth(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS customers (
 id TEXT PRIMARY KEY,
 email_normalized TEXT NOT NULL UNIQUE,
 display_name TEXT NOT NULL DEFAULT '',
 password_hash TEXT NOT NULL,
 email_verified_at INTEGER,
 status TEXT NOT NULL DEFAULT 'pending',
 created_at INTEGER NOT NULL,
 updated_at INTEGER NOT NULL,
 CHECK(status IN ('pending','active','disabled'))
);
CREATE TABLE IF NOT EXISTS customer_sessions (
 id TEXT PRIMARY KEY,
 customer_id TEXT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
 token_hash TEXT NOT NULL UNIQUE,
 expires_at INTEGER NOT NULL,
 created_at INTEGER NOT NULL,
 last_seen_at INTEGER NOT NULL,
 revoked_at INTEGER
);
CREATE INDEX IF NOT EXISTS idx_customer_sessions_customer ON customer_sessions(customer_id);
CREATE INDEX IF NOT EXISTS idx_customer_sessions_expiry ON customer_sessions(expires_at);
CREATE TABLE IF NOT EXISTS customer_email_tokens (
 id TEXT PRIMARY KEY,
 customer_id TEXT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
 token_hash TEXT NOT NULL UNIQUE,
 purpose TEXT NOT NULL,
 expires_at INTEGER NOT NULL,
 consumed_at INTEGER,
 created_at INTEGER NOT NULL,
 CHECK(purpose IN ('verify_email','reset_password','change_email'))
);
CREATE INDEX IF NOT EXISTS idx_customer_email_tokens_expiry ON customer_email_tokens(expires_at);
CREATE TABLE IF NOT EXISTS license_customer_links (
 license_id TEXT PRIMARY KEY REFERENCES licenses(id) ON DELETE CASCADE,
 customer_id TEXT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
 linked_at INTEGER NOT NULL,
 linked_by TEXT NOT NULL,
 evidence_reference TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_license_customer_links_customer ON license_customer_links(customer_id);
CREATE TABLE IF NOT EXISTS device_reset_requests (
 id TEXT PRIMARY KEY,
 customer_id TEXT NOT NULL REFERENCES customers(id),
 license_id TEXT NOT NULL REFERENCES licenses(id),
 activation_id TEXT,
 reason TEXT NOT NULL,
 status TEXT NOT NULL DEFAULT 'pending',
 reviewed_by TEXT,
 review_note TEXT,
 created_at INTEGER NOT NULL,
 reviewed_at INTEGER,
 CHECK(status IN ('pending','approved','rejected','cancelled'))
);
CREATE INDEX IF NOT EXISTS idx_device_reset_requests_customer ON device_reset_requests(customer_id,created_at);
CREATE INDEX IF NOT EXISTS idx_device_reset_requests_status ON device_reset_requests(status,created_at);
`)
	return err
}
