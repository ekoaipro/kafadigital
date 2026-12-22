package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Server) adminDashboard(w http.ResponseWriter, r *http.Request) {
	var products, activeLicenses, revokedLicenses, pendingPayments int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM products").Scan(&products); err != nil {
		writeError(w, 500, "database_error", "could not load dashboard")
		return
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM licenses WHERE status='active'").Scan(&activeLicenses); err != nil {
		writeError(w, 500, "database_error", "could not load dashboard")
		return
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM licenses WHERE status='revoked'").Scan(&revokedLicenses); err != nil {
		writeError(w, 500, "database_error", "could not load dashboard")
		return
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM licenses WHERE payment_verified=0").Scan(&pendingPayments); err != nil {
		writeError(w, 500, "database_error", "could not load dashboard")
		return
	}
	writeJSON(w, 200, map[string]any{
		"generated_at": time.Now().UTC().Format(time.RFC3339),
		"products": products, "active_licenses": activeLicenses,
		"revoked_licenses": revokedLicenses, "pending_payments": pendingPayments,
	})
}

func (s *Server) adminListProducts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT p.id,p.name,p.description,p.status,p.created_at,
		(SELECT COUNT(*) FROM plans pl WHERE pl.product_id=p.id),
		(SELECT COUNT(*) FROM licenses l WHERE l.product_id=p.id)
		FROM products p ORDER BY p.created_at DESC,p.name`)
	if err != nil { writeError(w,500,"database_error","could not list products"); return }
	defer rows.Close()
	items := make([]map[string]any,0)
	for rows.Next() {
		var id,name,description,status string
		var created int64
		var plans,licenses int
		if err := rows.Scan(&id,&name,&description,&status,&created,&plans,&licenses); err != nil {
			writeError(w,500,"database_error","could not read products"); return
		}
		items = append(items,map[string]any{"id":id,"name":name,"description":description,"status":status,
			"created_at":time.Unix(created,0).UTC().Format(time.RFC3339),"plan_count":plans,"license_count":licenses})
	}
	if err := rows.Err(); err != nil { writeError(w,500,"database_error","could not read products"); return }
	writeJSON(w,200,map[string]any{"products":items})
}

func (s *Server) adminListPlans(w http.ResponseWriter, r *http.Request) {
	productID := strings.TrimSpace(r.PathValue("id"))
	rows, err := s.db.Query(`SELECT id,code,name,billing_type,duration_days,device_limit,offline_grace_days,status,created_at
		FROM plans WHERE product_id=? ORDER BY created_at DESC,name`,productID)
	if err != nil { writeError(w,500,"database_error","could not list plans"); return }
	type planRow struct { id,code,name,billing,status string; duration,devices,grace int; created int64 }
	plans := make([]planRow,0)
	for rows.Next() {
		var p planRow
		if err := rows.Scan(&p.id,&p.code,&p.name,&p.billing,&p.duration,&p.devices,&p.grace,&p.status,&p.created); err != nil {
			rows.Close(); writeError(w,500,"database_error","could not read plans"); return
		}
		plans=append(plans,p)
	}
	if err := rows.Err(); err != nil { rows.Close(); writeError(w,500,"database_error","could not read plans"); return }
	_ = rows.Close()
	items := make([]map[string]any,0,len(plans))
	for _, p := range plans {
		entitlements := map[string]any{}
		erows, e := s.db.Query("SELECT entitlement_key,entitlement_value FROM plan_entitlements WHERE plan_id=?",p.id)
		if e != nil { writeError(w,500,"database_error","could not read plan entitlements"); return }
		for erows.Next() {
			var key, raw string
			if e = erows.Scan(&key,&raw); e != nil { break }
			var value any
			if json.Unmarshal([]byte(raw),&value) == nil { entitlements[key]=value }
		}
		e = erows.Err()
		_ = erows.Close()
		if e != nil { writeError(w,500,"database_error","could not read plan entitlements"); return }
		items = append(items,map[string]any{"id":p.id,"code":p.code,"name":p.name,"billing_type":p.billing,
			"duration_days":p.duration,"device_limit":p.devices,"offline_grace_days":p.grace,"status":p.status,
			"created_at":time.Unix(p.created,0).UTC().Format(time.RFC3339),"entitlements":entitlements})
	}
	writeJSON(w,200,map[string]any{"product_id":productID,"plans":items})
}

func (s *Server) adminListLicenses(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 { writeError(w,400,"invalid_limit","limit must be between 1 and 100"); return }
		limit = value
	}
	if limit > 100 { limit = 100 }
	productID := strings.TrimSpace(r.URL.Query().Get("product_id"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	query := `SELECT l.id,l.customer_name,l.customer_email,l.order_reference,l.payment_reference,
		l.payment_verified,l.status,l.device_limit,l.created_at,l.expires_at,p.id,p.name,pl.code,pl.name,
		(SELECT COUNT(*) FROM activations a WHERE a.license_id=l.id)
		FROM licenses l LEFT JOIN products p ON p.id=l.product_id LEFT JOIN plans pl ON pl.id=l.plan_id WHERE 1=1`
	args := make([]any,0,3)
	if productID != "" { query += " AND l.product_id=?"; args=append(args,productID) }
	if status != "" { query += " AND l.status=?"; args=append(args,status) }
	query += " ORDER BY l.created_at DESC LIMIT ?"
	args=append(args,limit)
	rows, err := s.db.Query(query,args...)
	if err != nil { writeError(w,500,"database_error","could not list licenses"); return }
	defer rows.Close()
	items := make([]map[string]any,0)
	for rows.Next() {
		var id,customer,email,orderRef,paymentRef,licenseStatus string
		var verified,devices,activations int
		var created int64
		var expires *int64
		var pid,pname,planCode,planName *string
		if err := rows.Scan(&id,&customer,&email,&orderRef,&paymentRef,&verified,&licenseStatus,&devices,&created,&expires,&pid,&pname,&planCode,&planName,&activations); err != nil {
			writeError(w,500,"database_error","could not read licenses"); return
		}
		item := map[string]any{"id":id,"customer_name":customer,"customer_email":email,
			"order_reference":orderRef,"payment_reference":paymentRef,"payment_verified":verified==1,
			"status":licenseStatus,"device_limit":devices,"activation_count":activations,
			"created_at":time.Unix(created,0).UTC().Format(time.RFC3339)}
		if expires != nil { item["expires_at"]=time.Unix(*expires,0).UTC().Format(time.RFC3339) }
		if pid != nil { item["product_id"]=*pid }
		if pname != nil { item["product_name"]=*pname }
		if planCode != nil { item["plan_code"]=*planCode }
		if planName != nil { item["plan_name"]=*planName }
		items=append(items,item)
	}
	if err := rows.Err(); err != nil { writeError(w,500,"database_error","could not read licenses"); return }
	writeJSON(w,200,map[string]any{"licenses":items,"limit":limit})
}
