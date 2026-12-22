package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlatformMigrationSeedsGOWABlastPolicy(t *testing.T) {
	s := testServer(t)
	if err := migratePlatform(s.db); err != nil { t.Fatal(err) }
	var productName, code, billing string
	var devices, grace, duration int
	err := s.db.QueryRow(`SELECT p.name,pl.code,pl.billing_type,pl.duration_days,pl.device_limit,pl.offline_grace_days
		FROM products p JOIN plans pl ON pl.product_id=p.id WHERE p.id='gowa-blast' AND pl.code='lifetime'`).
		Scan(&productName,&code,&billing,&duration,&devices,&grace)
	if err != nil { t.Fatal(err) }
	if productName != "GOWA Blast" || code != "lifetime" || billing != "lifetime" || duration != 0 || devices != 1 || grace != 30 {
		t.Fatalf("unexpected GOWA Blast defaults: product=%q code=%q billing=%q duration=%d devices=%d grace=%d",productName,code,billing,duration,devices,grace)
	}
}

func TestCreateProductAndPlan(t *testing.T) {
	s := testServer(t)
	if err := migratePlatform(s.db); err != nil { t.Fatal(err) }

	productReq := httptest.NewRequest("POST","/v1/admin/products",strings.NewReader(`{"id":"kafa-crm","name":"KAFA CRM","description":"CRM"}`))
	productRes := httptest.NewRecorder()
	s.createProduct(productRes,productReq)
	if productRes.Code != 201 { t.Fatalf("create product: %d %s",productRes.Code,productRes.Body.String()) }

	planReq := httptest.NewRequest("POST","/v1/admin/products/kafa-crm/plans",strings.NewReader(`{"code":"pro-annual","name":"Pro Annual","billing_type":"recurring","duration_days":365,"device_limit":3,"offline_grace_days":14,"entitlements":{"contacts.import":true,"campaigns.max":100}}`))
	planReq.SetPathValue("id","kafa-crm")
	planRes := httptest.NewRecorder()
	s.createPlan(planRes,planReq)
	if planRes.Code != 201 { t.Fatalf("create plan: %d %s",planRes.Code,planRes.Body.String()) }

	var devices,grace,duration int
	if err := s.db.QueryRow("SELECT device_limit,offline_grace_days,duration_days FROM plans WHERE id='kafa-crm-pro-annual'").Scan(&devices,&grace,&duration); err != nil { t.Fatal(err) }
	if devices != 3 || grace != 14 || duration != 365 { t.Fatalf("unexpected plan policy: devices=%d grace=%d duration=%d",devices,grace,duration) }
}
