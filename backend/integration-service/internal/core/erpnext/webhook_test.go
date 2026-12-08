package erpnext

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestVerifyWebhook(t *testing.T) {
	secret := "webhook-secret"
	client := New("http://example.test", "key", "secret", "token", secret, nil)
	body := []byte(`{"request_id":"AR-2026-00001","status":"Pending"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if !client.VerifyWebhook(body, signature) {
		t.Fatal("expected valid signature")
	}
	if client.VerifyWebhook(body, "invalid") {
		t.Fatal("expected invalid signature")
	}
	if client.VerifyWebhook([]byte("tampered"), signature) {
		t.Fatal("expected tampered body to fail")
	}
}

func TestParseWebhook(t *testing.T) {
	event, err := ParseWebhook([]byte(`{
		"request_id": "AR-2026-00001",
		"status": "Pending",
		"employee": "employee@example.com",
		"approver": "approver@example.com",
		"services": [{"service":"JIRA"},{"service":"GITLAB"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if event.RequestID != "AR-2026-00001" || event.Status != "Pending" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if len(event.Services) != 2 || event.Services[0] != "JIRA" {
		t.Fatalf("unexpected services: %v", event.Services)
	}
}
