package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProductScopedLicenseCannotCrossActivate(t *testing.T) {
	s := testServer(t)
	if err := migratePlatform(s.db); err != nil { t.Fatal(err) }
	_, err := s.db.Exec("INSERT INTO products(id,name,status,created_at) VALUES('kafa-crm','KAFA CRM','active',unixepoch())")
	if err != nil { t.Fatal(err) }
	_, err = s.db.Exec("INSERT INTO plans(id,product_id,code,name,billing_type,duration_days,device_limit,offline_grace_days,status,created_at) VALUES('kafa-crm-lifetime','kafa-crm','lifetime','Lifetime','lifetime',0,1,30,'active',unixepoch())")
	if err != nil { t.Fatal(err) }

	createReq := httptest.NewRequest("POST","/v1/admin/products/kafa-crm/licenses",strings.NewReader("{\"customer_name\":\"Test Customer\",\"plan_code\":\"lifetime\",\"payment_verified\":true}"))
	createReq.SetPathValue("id","kafa-crm")
	createRes := httptest.NewRecorder()
	s.createProductLicense(createRes,createReq)
	if createRes.Code != 201 { t.Fatalf("create product license: %d %s",createRes.Code,createRes.Body.String()) }
	var created map[string]any
	if err := json.Unmarshal(createRes.Body.Bytes(),&created); err != nil { t.Fatal(err) }
	key,ok := created["license_key"].(string)
	if !ok || key == "" { t.Fatal("license key missing") }

	body := "{\"license_key\":\"" + key + "\",\"installation_id\":\"installation-identifier-1234\",\"app_version\":\"1.0.0\"}"
	activateReq := httptest.NewRequest("POST","/v1/products/kafa-crm/activations",strings.NewReader(body))
	activateReq.SetPathValue("id","kafa-crm")
	activateRes := httptest.NewRecorder()
	s.activateProduct(activateRes,activateReq)
	if activateRes.Code != 200 { t.Fatalf("activate product license: %d %s",activateRes.Code,activateRes.Body.String()) }

	var activated map[string]any
	if err := json.Unmarshal(activateRes.Body.Bytes(),&activated); err != nil { t.Fatal(err) }
	token,ok := activated["activation_token"].(string)
	if !ok || token == "" { t.Fatal("activation token missing") }

	wrongProductReq := httptest.NewRequest("GET","/v1/products/gowa-blast/licenses/status",nil)
	wrongProductReq.SetPathValue("id","gowa-blast")
	wrongProductReq.Header.Set("Authorization","Bearer "+token)
	wrongProductRes := httptest.NewRecorder()
	s.statusProduct(wrongProductRes,wrongProductReq)
	if wrongProductRes.Code != 403 { t.Fatalf("expected product mismatch 403, got %d: %s",wrongProductRes.Code,wrongProductRes.Body.String()) }
}

func TestProductPlanDeviceLimitAndGraceAreApplied(t *testing.T) {
	s := testServer(t)
	if err := migratePlatform(s.db); err != nil { t.Fatal(err) }
	_,err:=s.db.Exec("INSERT INTO products(id,name,status,created_at) VALUES('kafa-tool','KAFA Tool','active',unixepoch())")
	if err!=nil { t.Fatal(err) }
	_,err=s.db.Exec("INSERT INTO plans(id,product_id,code,name,billing_type,duration_days,device_limit,offline_grace_days,status,created_at) VALUES('kafa-tool-pro','kafa-tool','pro','Pro','one_time',90,2,7,'active',unixepoch())")
	if err!=nil { t.Fatal(err) }
	rawKey := "KAFA-012345678901234567890123456789012345678901234567"
	_,err=s.db.Exec("INSERT INTO licenses(id,key_hash,customer_name,payment_verified,plan,status,device_limit,created_at,product_id,plan_id,expires_at) VALUES('lic-1',?,'Test',1,'pro','active',2,unixepoch(),'kafa-tool','kafa-tool-pro',?)",hashKey(rawKey),time.Now().Add(90*24*time.Hour).Unix())
	if err!=nil { t.Fatal(err) }
	body := "{\"license_key\":\"" + rawKey + "\",\"installation_id\":\"installation-identifier-0001\",\"app_version\":\"1.0\"}"
	req:=httptest.NewRequest("POST","/v1/products/kafa-tool/activations",strings.NewReader(body))
	req.SetPathValue("id","kafa-tool")
	res:=httptest.NewRecorder()
	s.activateProduct(res,req)
	if res.Code!=200 { t.Fatalf("activation failed: %d %s",res.Code,res.Body.String()) }
	var payload map[string]any
	if err:=json.Unmarshal(res.Body.Bytes(),&payload); err!=nil { t.Fatal(err) }
	if payload["offline_grace_days"]!=float64(7) || payload["device_limit"]!=float64(2) { t.Fatalf("plan policy not applied: %#v",payload) }

	secondPayload, _ := json.Marshal(map[string]string{"license_key": rawKey, "installation_id": "installation-identifier-0002", "app_version": "1.0"})
	secondReq := httptest.NewRequest("POST","/v1/products/kafa-tool/activations",strings.NewReader(string(secondPayload)))
	secondReq.SetPathValue("id","kafa-tool")
	secondRes := httptest.NewRecorder()
	s.activateProduct(secondRes,secondReq)
	if secondRes.Code != 200 { t.Fatalf("second device should be allowed: %d %s",secondRes.Code,secondRes.Body.String()) }

	thirdPayload, _ := json.Marshal(map[string]string{"license_key": rawKey, "installation_id": "installation-identifier-0003", "app_version": "1.0"})
	thirdReq := httptest.NewRequest("POST","/v1/products/kafa-tool/activations",strings.NewReader(string(thirdPayload)))
	thirdReq.SetPathValue("id","kafa-tool")
	thirdRes := httptest.NewRecorder()
	s.activateProduct(thirdRes,thirdReq)
	if thirdRes.Code != 409 { t.Fatalf("third device should exceed limit: %d %s",thirdRes.Code,thirdRes.Body.String()) }
}
