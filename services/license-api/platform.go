package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var productSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

type createProductRequest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type createPlanRequest struct {
	Code             string         `json:"code"`
	Name             string         `json:"name"`
	BillingType      string         `json:"billing_type"` // lifetime, one_time, recurring
	DurationDays     int            `json:"duration_days"` // 0 means no expiry
	DeviceLimit      int            `json:"device_limit"`
	OfflineGraceDays int            `json:"offline_grace_days"`
	Entitlements     map[string]any `json:"entitlements"`
}

func migratePlatform(db *sql.DB) error {
	// Additive migration: existing MVP rows are preserved and assigned to GOWA Blast.
	if err := ensureColumn(db, "licenses", "product_id", "TEXT NOT NULL DEFAULT 'gowa-blast'"); err != nil { return err }
	if err := ensureColumn(db, "licenses", "plan_id", "TEXT NOT NULL DEFAULT 'gowa-blast-lifetime'"); err != nil { return err }
	if err := ensureColumn(db, "licenses", "expires_at", "INTEGER"); err != nil { return err }
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS products (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 description TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL DEFAULT 'active',
 created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS plans (
 id TEXT PRIMARY KEY,
 product_id TEXT NOT NULL REFERENCES products(id),
 code TEXT NOT NULL,
 name TEXT NOT NULL,
 billing_type TEXT NOT NULL,
 duration_days INTEGER NOT NULL DEFAULT 0,
 device_limit INTEGER NOT NULL DEFAULT 1,
 offline_grace_days INTEGER NOT NULL DEFAULT 30,
 status TEXT NOT NULL DEFAULT 'active',
 created_at INTEGER NOT NULL,
 UNIQUE(product_id, code)
);
CREATE TABLE IF NOT EXISTS plan_entitlements (
 plan_id TEXT NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
 entitlement_key TEXT NOT NULL,
 entitlement_value TEXT NOT NULL,
 PRIMARY KEY(plan_id, entitlement_key)
);
CREATE INDEX IF NOT EXISTS idx_plans_product ON plans(product_id);
CREATE INDEX IF NOT EXISTS idx_licenses_product ON licenses(product_id);
INSERT OR IGNORE INTO products(id,name,description,status,created_at)
 VALUES('gowa-blast','GOWA Blast','WhatsApp multi-device broadcast application','active',unixepoch());
INSERT OR IGNORE INTO plans(id,product_id,code,name,billing_type,duration_days,device_limit,offline_grace_days,status,created_at)
 VALUES('gowa-blast-lifetime','gowa-blast','lifetime','Lifetime','lifetime',0,1,30,'active',unixepoch());
UPDATE licenses SET product_id='gowa-blast', plan_id='gowa-blast-lifetime'
 WHERE product_id='' OR product_id IS NULL;
`)
	if err != nil { return err }
	return migrateActivationTable(db)
}

func ensureColumn(db *sql.DB, table, column, definition string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil { return err }
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil { return err }
		if name == column { return rows.Err() }
	}
	if err := rows.Err(); err != nil { return err }
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
	return err
}

func (s *Server) listProducts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT p.id,p.name,p.description,p.status,
		(SELECT COUNT(*) FROM plans pl WHERE pl.product_id=p.id AND pl.status='active')
		FROM products p WHERE p.status='active' ORDER BY p.name`)
	if err != nil { writeError(w,500,"database_error","could not list products"); return }
	defer rows.Close()
	products := make([]map[string]any,0)
	for rows.Next() {
		var id,name,description,status string
		var plans int
		if err := rows.Scan(&id,&name,&description,&status,&plans); err != nil { writeError(w,500,"database_error","could not read products"); return }
		products = append(products,map[string]any{"id":id,"name":name,"description":description,"status":status,"active_plan_count":plans})
	}
	if err := rows.Err(); err != nil { writeError(w,500,"database_error","could not read products"); return }
	writeJSON(w,200,map[string]any{"products":products})
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	var req createProductRequest
	if err := decodeJSON(w,r,&req); err != nil { writeError(w,400,"invalid_request",err.Error()); return }
	req.ID = strings.TrimSpace(strings.ToLower(req.ID))
	req.Name = strings.TrimSpace(req.Name)
	if !productSlugPattern.MatchString(req.ID) || req.Name == "" {
		writeError(w,400,"invalid_product","id must be a 2-63 character lowercase slug and name is required"); return
	}
	_,err := s.db.Exec("INSERT INTO products(id,name,description,status,created_at) VALUES(?,?,?,'active',?)",req.ID,req.Name,strings.TrimSpace(req.Description),time.Now().UTC().Unix())
	if err != nil { writeError(w,409,"product_conflict","product id already exists or could not be created"); return }
	s.audit("admin","product.created", "", req.ID)
	writeJSON(w,201,map[string]any{"id":req.ID,"name":req.Name,"status":"active"})
}

func (s *Server) createPlan(w http.ResponseWriter, r *http.Request) {
	productID := strings.TrimSpace(r.PathValue("id"))
	var req createPlanRequest
	if err := decodeJSON(w,r,&req); err != nil { writeError(w,400,"invalid_request",err.Error()); return }
	req.Code = strings.TrimSpace(strings.ToLower(req.Code))
	req.Name = strings.TrimSpace(req.Name)
	if !productSlugPattern.MatchString(req.Code) || req.Name == "" ||
		(req.BillingType != "lifetime" && req.BillingType != "one_time" && req.BillingType != "recurring") ||
		req.DurationDays < 0 || req.DeviceLimit < 1 || req.DeviceLimit > 100 ||
		req.OfflineGraceDays < 1 || req.OfflineGraceDays > 90 {
		writeError(w,400,"invalid_plan","invalid code, name, billing_type, duration_days, device_limit, or offline_grace_days"); return
	}
	var exists int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM products WHERE id=? AND status='active'",productID).Scan(&exists); err != nil || exists != 1 {
		writeError(w,404,"product_not_found","active product was not found"); return
	}
	planID := productID + "-" + req.Code
	tx,err := s.db.Begin()
	if err != nil { writeError(w,500,"database_error","could not create plan"); return }
	_,err = tx.Exec(`INSERT INTO plans(id,product_id,code,name,billing_type,duration_days,device_limit,offline_grace_days,status,created_at)
		VALUES(?,?,?,?,?,?,?,?, 'active',?)`,planID,productID,req.Code,req.Name,req.BillingType,req.DurationDays,req.DeviceLimit,req.OfflineGraceDays,time.Now().UTC().Unix())
	if err == nil {
		for key,value := range req.Entitlements {
			if strings.TrimSpace(key)=="" { err = sql.ErrNoRows; break }
			encoded,e := json.Marshal(value); if e != nil { err=e; break }
			if _,e=tx.Exec("INSERT INTO plan_entitlements(plan_id,entitlement_key,entitlement_value) VALUES(?,?,?)",planID,key,string(encoded)); e != nil { err=e; break }
		}
	}
	if err != nil { _ = tx.Rollback(); writeError(w,409,"plan_conflict","plan already exists or its entitlements are invalid"); return }
	if err=tx.Commit(); err != nil { writeError(w,500,"database_error","could not commit plan"); return }
	s.audit("admin","plan.created","",planID)
	writeJSON(w,201,map[string]any{"id":planID,"product_id":productID,"code":req.Code,"name":req.Name,"billing_type":req.BillingType,"duration_days":req.DurationDays,"device_limit":req.DeviceLimit,"offline_grace_days":req.OfflineGraceDays,"entitlements":req.Entitlements})
}


func migrateActivationTable(db *sql.DB) error {
	rows, err := db.Query("PRAGMA index_list(activations)")
	if err != nil { return err }
	uniqueIndexes := make([]string, 0, 2)
	for rows.Next() {
		var seq, unique, partial int
		var name, origin string
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil { rows.Close(); return err }
		if unique == 1 { uniqueIndexes = append(uniqueIndexes, name) }
	}
	if err := rows.Err(); err != nil { rows.Close(); return err }
	rows.Close()

	needsRebuild := false
	for _, name := range uniqueIndexes {
		info, err := db.Query("PRAGMA index_info(\"" + strings.ReplaceAll(name, "\"", "\"\"") + "\")")
		if err != nil { return err }
		columns := make([]string, 0, 2)
		for info.Next() {
			var indexSeq, cid int
			var column string
			if err := info.Scan(&indexSeq, &cid, &column); err != nil { info.Close(); return err }
			columns = append(columns, column)
		}
		infoErr := info.Err()
		info.Close()
		if infoErr != nil { return infoErr }
		if len(columns) == 1 && columns[0] == "license_id" { needsRebuild = true }
	}
	if !needsRebuild { return nil }

	_, err = db.Exec("CREATE TABLE activations_rebuild (id TEXT PRIMARY KEY, license_id TEXT NOT NULL REFERENCES licenses(id), installation_id TEXT NOT NULL, app_version TEXT NOT NULL DEFAULT '', activated_at INTEGER NOT NULL, last_seen_at INTEGER NOT NULL, UNIQUE(license_id, installation_id))")
	if err != nil { return err }
	if _, err = db.Exec("INSERT INTO activations_rebuild(id,license_id,installation_id,app_version,activated_at,last_seen_at) SELECT id,license_id,installation_id,app_version,activated_at,last_seen_at FROM activations"); err != nil { return err }
	if _, err = db.Exec("DROP TABLE activations"); err != nil { return err }
	if _, err = db.Exec("ALTER TABLE activations_rebuild RENAME TO activations"); err != nil { return err }
	_, err = db.Exec("CREATE INDEX IF NOT EXISTS idx_activations_license ON activations(license_id)")
	return err
}
