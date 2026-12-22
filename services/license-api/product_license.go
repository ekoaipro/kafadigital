package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type createProductLicenseRequest struct {
	CustomerName string `json:"customer_name"`
	CustomerEmail string `json:"customer_email"`
	OrderReference string `json:"order_reference"`
	PaymentReference string `json:"payment_reference"`
	PaymentVerified bool `json:"payment_verified"`
	PlanCode string `json:"plan_code"`
	Notes string `json:"notes"`
}

func (s *Server) createProductLicense(w http.ResponseWriter, r *http.Request) {
	productID := strings.TrimSpace(r.PathValue("id"))
	var req createProductLicenseRequest
	if err := decodeJSON(w, r, &req); err != nil { writeError(w, 400, "invalid_request", err.Error()); return }
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.PlanCode = strings.TrimSpace(strings.ToLower(req.PlanCode))
	if req.CustomerName == "" || req.PlanCode == "" { writeError(w, 400, "invalid_license", "customer_name and plan_code are required"); return }
	if !req.PaymentVerified { writeError(w, 409, "payment_not_verified", "payment must be manually verified before issuing a license"); return }

	var planID, billingType string
	var durationDays, deviceLimit, graceDays int
	err := s.db.QueryRow("SELECT pl.id,pl.billing_type,pl.duration_days,pl.device_limit,pl.offline_grace_days FROM plans pl JOIN products p ON p.id=pl.product_id WHERE pl.product_id=? AND pl.code=? AND pl.status='active' AND p.status='active'", productID, req.PlanCode).Scan(&planID, &billingType, &durationDays, &deviceLimit, &graceDays)
	if err == sql.ErrNoRows { writeError(w, 404, "plan_not_found", "active product plan was not found"); return }
	if err != nil { writeError(w, 500, "database_error", "could not load plan"); return }

	keyBytes := make([]byte, 24)
	if _, err = rand.Read(keyBytes); err != nil { writeError(w, 500, "internal_error", "could not generate license key"); return }
	prefix := strings.ToUpper(strings.ReplaceAll(productID, "-", ""))
	if len(prefix) > 8 { prefix = prefix[:8] }
	key := prefix + "-" + strings.ToUpper(hex.EncodeToString(keyBytes))
	idBytes := make([]byte, 16)
	if _, err = rand.Read(idBytes); err != nil { writeError(w, 500, "internal_error", "could not generate license id"); return }
	id := hex.EncodeToString(idBytes)
	now := time.Now().UTC()
	var expiresAt any
	if billingType != "lifetime" && durationDays > 0 { expiresAt = now.Add(time.Duration(durationDays) * 24 * time.Hour).Unix() }
	_, err = s.db.Exec("INSERT INTO licenses(id,key_hash,customer_name,customer_email,order_reference,payment_reference,payment_verified,plan,status,device_limit,created_at,notes,product_id,plan_id,expires_at) VALUES(?,?,?,?,?,?,1,?,'active',?,?,?,?,?,?)",
		id, hashKey(key), req.CustomerName, strings.TrimSpace(req.CustomerEmail), strings.TrimSpace(req.OrderReference), strings.TrimSpace(req.PaymentReference), req.PlanCode, deviceLimit, now.Unix(), strings.TrimSpace(req.Notes), productID, planID, expiresAt)
	if err != nil { writeError(w, 500, "database_error", "could not create product license"); return }
	s.audit("admin", "license.created", id, "product="+productID+" plan="+req.PlanCode+"; payment manually verified")
	writeJSON(w, 201, map[string]any{"id": id, "product_id": productID, "plan_id": planID, "plan_code": req.PlanCode, "license_key": key, "customer_name": req.CustomerName, "billing_type": billingType, "expires_at": expiresAt, "device_limit": deviceLimit, "offline_grace_days": graceDays, "status": "active", "created_at": now.Format(time.RFC3339), "warning": "Copy this key now. The server stores only its hash and cannot display it again."})
}

func (s *Server) activateProduct(w http.ResponseWriter, r *http.Request) {
	productID := strings.TrimSpace(r.PathValue("id"))
	var req activateRequest
	if err := decodeJSON(w, r, &req); err != nil { writeError(w, 400, "invalid_request", err.Error()); return }
	req.LicenseKey = strings.TrimSpace(req.LicenseKey)
	req.InstallationID = strings.TrimSpace(req.InstallationID)
	if len(req.LicenseKey) < 20 || len(req.InstallationID) < 16 || len(req.InstallationID) > 128 { writeError(w, 400, "invalid_activation", "license_key or installation_id is invalid"); return }

	var licenseID, status, planID string
	var verified, deviceLimit, graceDays int
	var expires sql.NullInt64
	err := s.db.QueryRow("SELECT id,status,payment_verified,device_limit,plan_id,expires_at FROM licenses WHERE key_hash=? AND product_id=?", hashKey(req.LicenseKey), productID).Scan(&licenseID, &status, &verified, &deviceLimit, &planID, &expires)
	if err == sql.ErrNoRows { writeError(w, 404, "license_not_found", "license was not found for this product"); return }
	if err != nil { writeError(w, 500, "database_error", "could not read license"); return }
	now := time.Now().UTC()
	if status != "active" || verified != 1 { writeError(w, 403, "license_inactive", "license is not active"); return }
	if expires.Valid && now.Unix() > expires.Int64 { writeError(w, 403, "license_expired", "license term has expired"); return }
	if err = s.db.QueryRow("SELECT offline_grace_days FROM plans WHERE id=? AND status='active'", planID).Scan(&graceDays); err != nil { writeError(w, 403, "plan_inactive", "license plan is not active"); return }

	var activationID string
	err = s.db.QueryRow("SELECT id FROM activations WHERE license_id=? AND installation_id=?", licenseID, req.InstallationID).Scan(&activationID)
	if err == sql.ErrNoRows {
		var count int
		if err = s.db.QueryRow("SELECT COUNT(*) FROM activations WHERE license_id=?", licenseID).Scan(&count); err != nil { writeError(w, 500, "database_error", "could not check device limit"); return }
		if count >= deviceLimit { writeError(w, 409, "device_limit_reached", "license device limit has been reached"); return }
		buf := make([]byte, 16)
		if _, err = rand.Read(buf); err != nil { writeError(w, 500, "internal_error", "could not create activation"); return }
		activationID = hex.EncodeToString(buf)
		_, err = s.db.Exec("INSERT INTO activations(id,license_id,installation_id,app_version,activated_at,last_seen_at) VALUES(?,?,?,?,?,?)", activationID, licenseID, req.InstallationID, req.AppVersion, now.Unix(), now.Unix())
		if err != nil { writeError(w, 409, "activation_conflict", "activation could not be created"); return }
		s.audit("client", "license.activated", licenseID, "product="+productID)
	} else if err != nil { writeError(w, 500, "database_error", "could not read activation"); return
	} else { _, _ = s.db.Exec("UPDATE activations SET app_version=?,last_seen_at=? WHERE id=?", req.AppVersion, now.Unix(), activationID) }

	token, expiry, err := s.issueScopedToken(activationID, licenseID, productID, now, time.Duration(graceDays)*24*time.Hour)
	if err != nil { writeError(w, 500, "signing_error", "could not issue activation token"); return }
	entitlements := map[string]any{}
	rows, err := s.db.Query("SELECT entitlement_key,entitlement_value FROM plan_entitlements WHERE plan_id=?", planID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var key, value string
			if rows.Scan(&key, &value) == nil { var decoded any; if json.Unmarshal([]byte(value), &decoded) == nil { entitlements[key] = decoded } }
		}
	}
	writeJSON(w, 200, map[string]any{"activation_id": activationID, "activation_token": token, "token_expires_at": expiry.Format(time.RFC3339), "product_id": productID, "plan_id": planID, "offline_grace_days": graceDays, "device_limit": deviceLimit, "entitlements": entitlements})
}

func (s *Server) refreshProduct(w http.ResponseWriter, r *http.Request) {
	productID := strings.TrimSpace(r.PathValue("id"))
	claims, ok := s.authenticateActivation(w, r)
	if !ok { return }
	if claims.ProductID != productID { writeError(w, 403, "product_mismatch", "activation token belongs to another product"); return }
	var status string
	var graceDays int
	var expires sql.NullInt64
	err := s.db.QueryRow("SELECT l.status,pl.offline_grace_days,l.expires_at FROM licenses l JOIN activations a ON a.license_id=l.id JOIN plans pl ON pl.id=l.plan_id WHERE l.id=? AND a.id=? AND l.product_id=? AND pl.status='active'", claims.LicenseID, claims.ActivationID, productID).Scan(&status, &graceDays, &expires)
	if err != nil || status != "active" { writeError(w, 403, "license_inactive", "license is not active"); return }
	now := time.Now().UTC()
	if expires.Valid && now.Unix() > expires.Int64 { writeError(w, 403, "license_expired", "license term has expired"); return }
	_, _ = s.db.Exec("UPDATE activations SET last_seen_at=? WHERE id=?", now.Unix(), claims.ActivationID)
	token, expiry, err := s.issueScopedToken(claims.ActivationID, claims.LicenseID, productID, now, time.Duration(graceDays)*24*time.Hour)
	if err != nil { writeError(w, 500, "signing_error", "could not refresh activation token"); return }
	writeJSON(w, 200, map[string]any{"activation_token": token, "token_expires_at": expiry.Format(time.RFC3339), "product_id": productID, "offline_grace_days": graceDays})
}

func (s *Server) statusProduct(w http.ResponseWriter, r *http.Request) {
	productID := strings.TrimSpace(r.PathValue("id"))
	claims, ok := s.authenticateActivation(w, r)
	if !ok { return }
	if claims.ProductID != productID { writeError(w, 403, "product_mismatch", "activation token belongs to another product"); return }
	var status, customer, planCode string
	var deviceLimit, graceDays int
	var expires sql.NullInt64
	err := s.db.QueryRow("SELECT l.status,l.customer_name,l.plan,l.device_limit,pl.offline_grace_days,l.expires_at FROM licenses l JOIN activations a ON a.license_id=l.id JOIN plans pl ON pl.id=l.plan_id WHERE l.id=? AND a.id=? AND l.product_id=?", claims.LicenseID, claims.ActivationID, productID).Scan(&status, &customer, &planCode, &deviceLimit, &graceDays, &expires)
	if err != nil || status != "active" { writeError(w, 403, "license_inactive", "license is not active"); return }
	if expires.Valid && time.Now().UTC().Unix() > expires.Int64 { writeError(w, 403, "license_expired", "license term has expired"); return }
	var expiresValue any
	if expires.Valid { expiresValue = time.Unix(expires.Int64, 0).UTC().Format(time.RFC3339) }
	writeJSON(w, 200, map[string]any{"status": status, "product_id": productID, "plan": planCode, "customer_name": customer, "device_limit": deviceLimit, "offline_grace_days": graceDays, "expires_at": expiresValue})
}

func (s *Server) issueScopedToken(activationID, licenseID, productID string, now time.Time, grace time.Duration) (string, time.Time, error) {
	expires := now.Add(grace)
	claims := licenseClaims{ActivationID: activationID, LicenseID: licenseID, ProductID: productID, IssuedAt: now.Unix(), ExpiresAt: expires.Unix()}
	payload, err := json.Marshal(claims)
	if err != nil { return "", time.Time{}, err }
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	signature := ed25519.Sign(s.privateKey, []byte(encoded))
	return encoded + "." + base64.RawURLEncoding.EncodeToString(signature), expires, nil
}
