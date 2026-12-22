package main

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestMemberPasswordHashAndVerification(t *testing.T) {
	hash, err := hashMemberPassword("correct horse battery staple")
	if err != nil { t.Fatal(err) }
	if hash == "correct horse battery staple" { t.Fatal("password was stored in plaintext") }
	if !verifyMemberPassword(hash, "correct horse battery staple") { t.Fatal("correct password did not verify") }
	if verifyMemberPassword(hash, "incorrect password") { t.Fatal("incorrect password verified") }
	if _, err := hashMemberPassword("short"); err == nil { t.Fatal("short password was accepted") }
}

func TestMemberTokensAreRandomAndStoredAsDigests(t *testing.T) {
	plain1, digest1, err := newMemberToken()
	if err != nil { t.Fatal(err) }
	plain2, digest2, err := newMemberToken()
	if err != nil { t.Fatal(err) }
	if plain1 == plain2 || digest1 == digest2 { t.Fatal("member tokens were not unique") }
	if plain1 == digest1 || len(digest1) != 64 { t.Fatal("unexpected token digest format") }
}

func TestMemberEmailNormalization(t *testing.T) {
	got, err := normalizeMemberEmail("  CUSTOMER@Example.COM ")
	if err != nil { t.Fatal(err) }
	if got != "customer@example.com" { t.Fatalf("unexpected normalized email: %q", got) }
	if _, err := normalizeMemberEmail("not-an-email"); err == nil { t.Fatal("invalid email accepted") }
}

func TestMemberSchemaMigrationIsAdditive(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil { t.Fatal(err) }
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil { t.Fatal(err) }
	if _, err := db.Exec("INSERT INTO licenses(id,key_hash,customer_name,plan,status,device_limit,created_at) VALUES('legacy-1','hash-1','Legacy','lifetime','active',1,100)"); err != nil { t.Fatal(err) }
	if err := migratePlatform(db); err != nil { t.Fatal(err) }
	if err := migrateMemberAuth(db); err != nil { t.Fatal(err) }
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM licenses WHERE id='legacy-1' AND product_id='gowa-blast' AND plan_id='gowa-blast-lifetime'").Scan(&count); err != nil { t.Fatal(err) }
	if count != 1 { t.Fatal("legacy GOWA Blast license was not preserved") }
	for _, table := range []string{"customers","customer_sessions","customer_email_tokens","license_customer_links","device_reset_requests"} {
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count); err != nil { t.Fatal(err) }
		if count != 1 { t.Fatalf("member table %q was not created", table) }
	}
}
