package erpnext

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

type WebhookEvent struct {
	RequestID string
	Status    string
	Employee  string
	Approver  string
	Services  []string
	EventType string
	Raw       json.RawMessage
}

func (c *Client) VerifyWebhook(rawBody []byte, signature string) bool {
	if c.webhookSecret == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(c.webhookSecret))
	mac.Write(rawBody)
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.TrimSpace(signature)))
}

func WebhookHash(rawBody []byte) string {
	sum := sha256.Sum256(rawBody)
	return hex.EncodeToString(sum[:])
}

func ParseWebhook(rawBody []byte) (WebhookEvent, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rawBody, &fields); err != nil {
		return WebhookEvent{}, fmt.Errorf("webhook body is not an object: %w", err)
	}
	event := WebhookEvent{Raw: append([]byte(nil), rawBody...)}
	event.RequestID = stringField(fields["request_id"])
	event.Status = stringField(fields["status"])
	event.Employee = stringField(fields["employee"])
	event.Approver = stringField(fields["approver"])
	event.EventType = stringField(fields["event"])
	if event.RequestID == "" {
		event.RequestID = stringField(fields["name"])
	}
	if event.RequestID == "" {
		return WebhookEvent{}, fmt.Errorf("webhook has no request_id")
	}
	if services, ok := fields["services"]; ok {
		event.Services = parseServices(services)
	}
	return event, nil
}

func stringField(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

func parseServices(raw json.RawMessage) []string {
	var asStrings []string
	if json.Unmarshal(raw, &asStrings) == nil {
		out := make([]string, 0, len(asStrings))
		for _, s := range asStrings {
			if strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	var asObjects []struct {
		Code    string `json:"code"`
		Service string `json:"service"`
		Name    string `json:"name"`
	}
	if json.Unmarshal(raw, &asObjects) == nil {
		out := make([]string, 0, len(asObjects))
		for _, s := range asObjects {
			code := firstNonEmpty(s.Code, s.Service, s.Name)
			if code != "" {
				out = append(out, code)
			}
		}
		return out
	}
	return nil
}
