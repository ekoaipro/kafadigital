package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	planLifetime = "lifetime"
	maxBodyBytes = 1 << 20
)

type Server struct {
	db          *sql.DB
	adminToken  string
	privateKey  ed25519.PrivateKey
	publicKey   ed25519.PublicKey
	gracePeriod time.Duration
}

type licenseClaims struct {
	ActivationID string `json:"activation_id"`
	LicenseID    string `json:"license_id"`
	ProductID    string `json:"product_id,omitempty"`
	IssuedAt     int64  `json:"iat"`
	ExpiresAt    int64  `json:"exp"`
}

type createLicenseRequest struct {
	CustomerName  string `json:"customer_name"`
	CustomerEmail string `json:"customer_email"`
	OrderReference string `json:"order_reference"`
	PaymentReference string `json:"payment_reference"`
	PaymentVerified bool `json:"payment_verified"`
	Notes string `json:"notes"`
}

type activateRequest struct {
	LicenseKey    string `json:"license_key"`
	InstallationID string `json:"installation_id"`
	AppVersion    string `json:"app_version"`
}

type refreshRequest struct {
	InstallationID string `json:"installation_id"`
}

func main() {
	generateKey := flag.Bool("generate-signing-key", false, "generate an Ed25519 private key for LICENSE_SIGNING_PRIVATE_KEY")
	flag.Parse()
	if *generateKey {
		_, privateKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil { log.Fatal(err) }
		fmt.Println(base64.RawStdEncoding.EncodeToString(privateKey))
		return
	}

	adminToken := strings.TrimSpace(os.Getenv("LICENSE_ADMIN_TOKEN"))
	if len(adminToken) < 32 { log.Fatal("LICENSE_ADMIN_TOKEN is required and must be at least 32 characters") }
	privateBytes, err := base64.RawStdEncoding.DecodeString(strings.TrimSpace(os.Getenv("LICENSE_SIGNING_PRIVATE_KEY")))
	if err != nil || len(privateBytes) != ed25519.PrivateKeySize {
		log.Fatal("LICENSE_SIGNING_PRIVATE_KEY must be a base64-raw-encoded Ed25519 private key; generate with -generate-signing-key")
	}

	dbPath := env("LICENSE_DB_PATH", "./data/licenses.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil { log.Fatal(err) }
	db, err := sql.Open("sqlite", dbPath)
	if err != nil { log.Fatal(err) }
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;`); err != nil { log.Fatal(err) }
	if err := migrate(db); err != nil { log.Fatal(err) }
	if err := migratePlatform(db); err != nil { log.Fatal(err) }
	if err := migrateMemberAuth(db); err != nil { log.Fatal(err) }

	days, _ := strconv.Atoi(env("LICENSE_OFFLINE_GRACE_DAYS", "30"))
	if days < 1 || days > 90 { log.Fatal("LICENSE_OFFLINE_GRACE_DAYS must be between 1 and 90") }
	privateKey := ed25519.PrivateKey(privateBytes)
	s := &Server{db: db, adminToken: adminToken, privateKey: privateKey, publicKey: privateKey.Public().(ed25519.PublicKey), gracePeriod: time.Duration(days) * 24 * time.Hour}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v1/meta", s.meta)
	mux.HandleFunc("GET /v1/products", s.listProducts)
	mux.Handle("POST /v1/admin/products", s.admin(http.HandlerFunc(s.createProduct)))
	mux.Handle("GET /v1/admin/dashboard", s.admin(http.HandlerFunc(s.adminDashboard)))
	mux.Handle("GET /v1/admin/products", s.admin(http.HandlerFunc(s.adminListProducts)))
	mux.Handle("GET /v1/admin/products/{id}/plans", s.admin(http.HandlerFunc(s.adminListPlans)))
	mux.Handle("GET /v1/admin/licenses", s.admin(http.HandlerFunc(s.adminListLicenses)))
	mux.Handle("POST /v1/admin/products/{id}/plans", s.admin(http.HandlerFunc(s.createPlan)))
	mux.Handle("POST /v1/admin/products/{id}/licenses", s.admin(http.HandlerFunc(s.createProductLicense)))
	mux.HandleFunc("POST /v1/products/{id}/activations", s.activateProduct)
	mux.HandleFunc("POST /v1/products/{id}/activations/refresh", s.refreshProduct)
	mux.HandleFunc("GET /v1/products/{id}/licenses/status", s.statusProduct)
	mux.HandleFunc("POST /v1/activations", s.activate)
	mux.HandleFunc("POST /v1/activations/refresh", s.refresh)
	mux.HandleFunc("GET /v1/licenses/status", s.status)
	mux.Handle("POST /v1/admin/licenses", s.admin(http.HandlerFunc(s.createLicense)))
	mux.Handle("POST /v1/admin/licenses/{id}/revoke", s.admin(http.HandlerFunc(s.revokeLicense)))

	addr := env("LICENSE_ADDR", "127.0.0.1:8091")
	log.Printf("KAFA Digital License Platform listening on %s", addr)
	server := &http.Server{
		Addr: addr,
		Handler: securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout: 60 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS licenses (
 id TEXT PRIMARY KEY,
 key_hash TEXT NOT NULL UNIQUE,
 customer_name TEXT NOT NULL,
 customer_email TEXT NOT NULL DEFAULT '',
 order_reference TEXT NOT NULL DEFAULT '',
 payment_reference TEXT NOT NULL DEFAULT '',
 payment_verified INTEGER NOT NULL DEFAULT 0,
 plan TEXT NOT NULL DEFAULT 'lifetime',
 status TEXT NOT NULL DEFAULT 'active',
 device_limit INTEGER NOT NULL DEFAULT 1,
 created_at INTEGER NOT NULL,
 revoked_at INTEGER,
 notes TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS activations (
 id TEXT PRIMARY KEY,
 license_id TEXT NOT NULL REFERENCES licenses(id),
 installation_id TEXT NOT NULL,
 app_version TEXT NOT NULL DEFAULT '',
 activated_at INTEGER NOT NULL,
 last_seen_at INTEGER NOT NULL,
 UNIQUE(license_id, installation_id),
 UNIQUE(license_id)
);
CREATE TABLE IF NOT EXISTS audit_logs (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 actor TEXT NOT NULL,
 action TEXT NOT NULL,
 license_id TEXT NOT NULL DEFAULT '',
 details TEXT NOT NULL DEFAULT '',
 created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_licenses_status ON licenses(status);
CREATE INDEX IF NOT EXISTS idx_activations_license ON activations(license_id);
`)
	return err
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status":"ok"})
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"product":"GOWA Blast", "plan":planLifetime,
		"device_limit":1, "offline_grace_seconds":int64(s.gracePeriod.Seconds()),
		"token_algorithm":"Ed25519",
		"public_key":base64.RawStdEncoding.EncodeToString(s.publicKey),
	})
}

func (s *Server) createLicense(w http.ResponseWriter, r *http.Request) {
	var req createLicenseRequest
	if err := decodeJSON(w, r, &req); err != nil { writeError(w, 400, "invalid_request", err.Error()); return }
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	if req.CustomerName == "" { writeError(w, 400, "invalid_customer", "customer_name is required"); return }
	if !req.PaymentVerified { writeError(w, 409, "payment_not_verified", "payment must be manually verified before issuing a license"); return }

	keyBytes := make([]byte, 24)
	if _, err := rand.Read(keyBytes); err != nil { writeError(w, 500, "internal_error", "could not generate license key"); return }
	key := strings.ToUpper(hex.EncodeToString(keyBytes))
	key = "GOWA-" + key[:8] + "-" + key[8:16] + "-" + key[16:24] + "-" + key[24:32] + "-" + key[32:40] + "-" + key[40:]
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil { writeError(w, 500, "internal_error", "could not generate license id"); return }
	id := hex.EncodeToString(idBytes)
	now := time.Now().UTC().Unix()
	_, err := s.db.Exec(`INSERT INTO licenses(id,key_hash,customer_name,customer_email,order_reference,payment_reference,payment_verified,plan,status,device_limit,created_at,notes) VALUES(?,?,?,?,?,?,1,'lifetime','active',1,?,?)`,
		id, hashKey(key), req.CustomerName, strings.TrimSpace(req.CustomerEmail), strings.TrimSpace(req.OrderReference), strings.TrimSpace(req.PaymentReference), now, strings.TrimSpace(req.Notes))
	if err != nil { writeError(w, 500, "database_error", "could not create license"); return }
	s.audit("admin", "license.created", id, "manual payment verified")
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":id, "license_key":key, "customer_name":req.CustomerName,
		"plan":"lifetime", "device_limit":1, "status":"active",
		"created_at":time.Unix(now,0).UTC().Format(time.RFC3339),
		"warning":"Copy this key now. The server stores only its hash and cannot display it again.",
	})
}

func (s *Server) activate(w http.ResponseWriter, r *http.Request) {
	var req activateRequest
	if err := decodeJSON(w, r, &req); err != nil { writeError(w, 400, "invalid_request", err.Error()); return }
	req.LicenseKey = strings.TrimSpace(req.LicenseKey)
	req.InstallationID = strings.TrimSpace(req.InstallationID)
	if len(req.LicenseKey) < 20 || len(req.InstallationID) < 16 || len(req.InstallationID) > 128 {
		writeError(w, 400, "invalid_activation", "license_key or installation_id is invalid"); return
	}

	// Keep the license/device-limit check and activation insert in one transaction.
	// This prevents two concurrent requests from both observing an unused device slot.
	tx, err := s.db.Begin()
	if err != nil { writeError(w, 500, "database_error", "could not begin activation"); return }
	defer tx.Rollback()

	var id, status string
	var verified, limit int
	err = tx.QueryRow("SELECT id,status,payment_verified,device_limit FROM licenses WHERE key_hash=?", hashKey(req.LicenseKey)).Scan(&id,&status,&verified,&limit)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, 404, "license_not_found", "license key was not found"); return }
	if err != nil { writeError(w, 500, "database_error", "could not read license"); return }
	if status != "active" || verified != 1 { writeError(w, 403, "license_inactive", "license is not active"); return }

	var activationID string
	err = tx.QueryRow("SELECT id FROM activations WHERE license_id=? AND installation_id=?", id, req.InstallationID).Scan(&activationID)
	now := time.Now().UTC()
	isNew := errors.Is(err, sql.ErrNoRows)
	if isNew {
		var count int
		if err := tx.QueryRow("SELECT COUNT(*) FROM activations WHERE license_id=?", id).Scan(&count); err != nil {
			writeError(w, 500, "database_error", "could not check device limit"); return
		}
		if count >= limit { writeError(w, 409, "device_limit_reached", "this lifetime license is already activated on another computer"); return }
		buf := make([]byte, 16)
		if _, err := rand.Read(buf); err != nil { writeError(w, 500, "internal_error", "could not create activation"); return }
		activationID = hex.EncodeToString(buf)
		if _, err := tx.Exec("INSERT INTO activations(id,license_id,installation_id,app_version,activated_at,last_seen_at) VALUES(?,?,?,?,?,?)", activationID,id,req.InstallationID,req.AppVersion,now.Unix(),now.Unix()); err != nil {
			writeError(w, 409, "activation_conflict", "activation could not be created"); return
		}
	} else if err != nil {
		writeError(w, 500, "database_error", "could not read activation"); return
	} else {
		if _, err := tx.Exec("UPDATE activations SET app_version=?,last_seen_at=? WHERE id=?", req.AppVersion,now.Unix(),activationID); err != nil {
			writeError(w, 500, "database_error", "could not update activation"); return
		}
	}
	if err := tx.Commit(); err != nil { writeError(w, 409, "activation_conflict", "activation could not be committed; retry the request"); return }
	if isNew { s.audit("client", "license.activated", id, "new device activation") }

	token, expires, err := s.issueToken(activationID,id,now)
	if err != nil { writeError(w, 500, "signing_error", "could not issue activation token"); return }
	writeJSON(w, 200, map[string]any{"activation_id":activationID,"activation_token":token,"token_expires_at":expires.Format(time.RFC3339),"offline_grace_days":int(s.gracePeriod.Hours()/24),"plan":"lifetime","device_limit":1})
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.authenticateActivation(w,r); if !ok { return }
	var installationID string
	if err := decodeJSON(w,r,&refreshRequest{InstallationID:installationID}); err != nil { /* body is optional; token binds activation */ }
	var status string
	err := s.db.QueryRow(`SELECT l.status,a.installation_id FROM licenses l JOIN activations a ON a.license_id=l.id WHERE l.id=? AND a.id=?`,claims.LicenseID,claims.ActivationID).Scan(&status,&installationID)
	if err != nil || status != "active" { writeError(w,403,"license_inactive","license is not active"); return }
	now := time.Now().UTC()
	_, _ = s.db.Exec("UPDATE activations SET last_seen_at=? WHERE id=?",now.Unix(),claims.ActivationID)
	token, expires, err := s.issueToken(claims.ActivationID,claims.LicenseID,now)
	if err != nil { writeError(w,500,"signing_error","could not refresh activation token"); return }
	writeJSON(w,200,map[string]any{"activation_token":token,"token_expires_at":expires.Format(time.RFC3339),"offline_grace_days":int(s.gracePeriod.Hours()/24)})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.authenticateActivation(w,r); if !ok { return }
	var status, customer string
	err := s.db.QueryRow(`SELECT l.status,l.customer_name FROM licenses l JOIN activations a ON a.license_id=l.id WHERE l.id=? AND a.id=?`,claims.LicenseID,claims.ActivationID).Scan(&status,&customer)
	if err != nil || status != "active" { writeError(w,403,"license_inactive","license is not active"); return }
	writeJSON(w,200,map[string]any{"status":status,"plan":"lifetime","customer_name":customer,"device_limit":1,"offline_grace_days":int(s.gracePeriod.Hours()/24)})
}

func (s *Server) revokeLicense(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	result, err := s.db.Exec("UPDATE licenses SET status='revoked',revoked_at=? WHERE id=? AND status!='revoked'",time.Now().UTC().Unix(),id)
	if err != nil { writeError(w,500,"database_error","could not revoke license"); return }
	n,_ := result.RowsAffected()
	if n == 0 { writeError(w,404,"license_not_found","license was not found or already revoked"); return }
	s.audit("admin","license.revoked",id,"revoked by admin")
	writeJSON(w,200,map[string]string{"status":"revoked","license_id":id})
}

func (s *Server) issueToken(activationID, licenseID string, now time.Time) (string,time.Time,error) {
	expires := now.Add(s.gracePeriod)
	claims := licenseClaims{ActivationID:activationID,LicenseID:licenseID,IssuedAt:now.Unix(),ExpiresAt:expires.Unix()}
	payload, err := json.Marshal(claims); if err != nil { return "",time.Time{},err }
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	sig := ed25519.Sign(s.privateKey,[]byte(encoded))
	return encoded+"."+base64.RawURLEncoding.EncodeToString(sig),expires,nil
}

func (s *Server) authenticateActivation(w http.ResponseWriter,r *http.Request) (licenseClaims,bool) {
	var zero licenseClaims
	header := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer "))
	parts := strings.Split(header,".")
	if len(parts)!=2 { writeError(w,401,"unauthorized","valid activation token required"); return zero,false }
	sig,err:=base64.RawURLEncoding.DecodeString(parts[1])
	if err!=nil || !ed25519.Verify(s.publicKey,[]byte(parts[0]),sig) { writeError(w,401,"invalid_token","activation token signature is invalid"); return zero,false }
	payload,err:=base64.RawURLEncoding.DecodeString(parts[0]); if err!=nil { writeError(w,401,"invalid_token","activation token is invalid"); return zero,false }
	var claims licenseClaims
	if json.Unmarshal(payload,&claims)!=nil || claims.ExpiresAt<time.Now().UTC().Unix() { writeError(w,401,"token_expired","activation token expired; connect to the internet to renew"); return zero,false }
	return claims,true
}

func (s *Server) admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		got:=strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer "))
		if len(got)!=len(s.adminToken) || subtleCompare(got,s.adminToken)==false { writeError(w,401,"admin_unauthorized","admin authentication required"); return }
		next.ServeHTTP(w,r)
	})
}

func (s *Server) audit(actor,action,licenseID,details string) {
	_,_ = s.db.Exec("INSERT INTO audit_logs(actor,action,license_id,details,created_at) VALUES(?,?,?,?,?)",actor,action,licenseID,details,time.Now().UTC().Unix())
}

func decodeJSON(w http.ResponseWriter,r *http.Request,dst any) error {
	r.Body=http.MaxBytesReader(w,r.Body,maxBodyBytes)
	defer r.Body.Close()
	dec:=json.NewDecoder(r.Body); dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
func writeJSON(w http.ResponseWriter,status int,value any) {
	w.Header().Set("Content-Type","application/json; charset=utf-8")
	w.WriteHeader(status); _=json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter,status int,code,message string) {
	writeJSON(w,status,map[string]string{"error":code,"message":message})
}
func hashKey(key string) string { sum:=sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(key)))); return hex.EncodeToString(sum[:]) }
func env(key,fallback string) string { if v:=strings.TrimSpace(os.Getenv(key)); v!="" { return v }; return fallback }
func subtleCompare(a,b string) bool {
	if len(a)!=len(b) { return false }
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		w.Header().Set("X-Content-Type-Options","nosniff")
		w.Header().Set("Cache-Control","no-store")
		if ip,_,err:=net.SplitHostPort(r.RemoteAddr); err==nil && ip!="" { w.Header().Set("Vary","Authorization") }
		next.ServeHTTP(w,r)
	})
}
