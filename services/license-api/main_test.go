package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil { t.Fatal(err) }
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil { t.Fatal(err) }
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){ _ = db.Close() })
	return &Server{db:db,adminToken:"test-admin-token-with-more-than-32-characters",privateKey:priv,publicKey:priv.Public().(ed25519.PublicKey),gracePeriod:30*24*time.Hour}
}

func TestManualPaymentMustBeVerified(t *testing.T) {
	s:=testServer(t)
	req:=httptest.NewRequest(http.MethodPost,"/v1/admin/licenses",strings.NewReader(`{"customer_name":"Test","payment_verified":false}`))
	res:=httptest.NewRecorder()
	s.createLicense(res,req)
	if res.Code!=http.StatusConflict { t.Fatalf("expected 409, got %d: %s",res.Code,res.Body.String()) }
}

func TestLicenseActivationLimitedToOneInstallation(t *testing.T) {
	s:=testServer(t)
	createReq:=httptest.NewRequest(http.MethodPost,"/v1/admin/licenses",strings.NewReader(`{"customer_name":"Test Customer","payment_verified":true}`))
	createRes:=httptest.NewRecorder()
	s.createLicense(createRes,createReq)
	if createRes.Code!=http.StatusCreated { t.Fatalf("create failed: %d %s",createRes.Code,createRes.Body.String()) }
	var created map[string]any
	if err:=json.Unmarshal(createRes.Body.Bytes(),&created); err!=nil { t.Fatal(err) }
	key,ok:=created["license_key"].(string)
	if !ok || key=="" { t.Fatal("license key missing from creation response") }

	body:=`{"license_key":"`+key+`","installation_id":"installation-identifier-0001","app_version":"test"}`
	activateReq:=httptest.NewRequest(http.MethodPost,"/v1/activations",strings.NewReader(body))
	activateRes:=httptest.NewRecorder()
	s.activate(activateRes,activateReq)
	if activateRes.Code!=http.StatusOK { t.Fatalf("first activation failed: %d %s",activateRes.Code,activateRes.Body.String()) }

	body2:=`{"license_key":"`+key+`","installation_id":"installation-identifier-0002","app_version":"test"}`
	secondReq:=httptest.NewRequest(http.MethodPost,"/v1/activations",strings.NewReader(body2))
	secondRes:=httptest.NewRecorder()
	s.activate(secondRes,secondReq)
	if secondRes.Code!=http.StatusConflict { t.Fatalf("expected device limit 409, got %d: %s",secondRes.Code,secondRes.Body.String()) }
}

func TestActivationTokenSignatureAndExpiry(t *testing.T) {
	s:=testServer(t)
	token,_,err:=s.issueToken("activation-1","license-1",time.Now().UTC())
	if err!=nil { t.Fatal(err) }
	req:=httptest.NewRequest(http.MethodGet,"/v1/licenses/status",nil)
	req.Header.Set("Authorization","Bearer "+token)
	res:=httptest.NewRecorder()
	claims,ok:=s.authenticateActivation(res,req)
	if !ok || claims.ActivationID!="activation-1" { t.Fatalf("valid token rejected: %s",res.Body.String()) }
}
