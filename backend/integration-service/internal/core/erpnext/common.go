package erpnext

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
)

var htmlTag = regexp.MustCompile(`<[^>]+>`)

func frappeError(body []byte, status int) string {
	var payload struct {
		Exception      string          `json:"exception"`
		ExcType        string          `json:"exc_type"`
		Message        json.RawMessage `json:"message"`
		ServerMessages string          `json:"_server_messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		text := strings.TrimSpace(string(body))
		if len(text) > 300 {
			text = text[:300]
		}
		return fmt.Sprintf("ERPNext returned HTTP %d: %s", status, text)
	}
	parts := make([]string, 0, 3)
	if payload.ServerMessages != "" {
		var messages []string
		if json.Unmarshal([]byte(payload.ServerMessages), &messages) == nil {
			for _, m := range messages {
				var obj struct {
					Message string `json:"message"`
				}
				if json.Unmarshal([]byte(m), &obj) == nil && obj.Message != "" {
					parts = append(parts, cleanMessage(obj.Message))
				} else if m != "" {
					parts = append(parts, cleanMessage(m))
				}
			}
		}
	}
	if len(payload.Message) > 0 {
		var text string
		if json.Unmarshal(payload.Message, &text) == nil && text != "" {
			parts = append(parts, cleanMessage(text))
		}
	}
	if len(parts) == 0 {
		if payload.Exception != "" {
			parts = append(parts, cleanMessage(payload.Exception))
		} else if payload.ExcType != "" {
			parts = append(parts, payload.ExcType)
		}
	}
	if len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("ERPNext returned HTTP %d", status))
	}
	result := strings.Join(parts, " ")
	if len(result) > 500 {
		result = result[:500]
	}
	return result
}

func cleanMessage(value string) string {
	value = html.UnescapeString(value)
	value = htmlTag.ReplaceAllString(value, " ")
	return strings.Join(strings.Fields(value), " ")
}

func parseTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.000000",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func dateOnly(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) >= 10 {
		return value[:10]
	}
	return value
}

func (c *Client) ListServices(ctx context.Context) ([]domain.Service, error) {
	query := url.Values{}
	query.Set("fields", `["name","service_name","category","is_active"]`)
	query.Set("limit_page_length", "200")
	query.Set("order_by", "service_name asc")
	var out struct {
		Data []struct {
			Name        string `json:"name"`
			ServiceName string `json:"service_name"`
			Category    string `json:"category"`
			IsActive    int    `json:"is_active"`
		} `json:"data"`
	}
	if err := c.request(ctx, http.MethodGet, "/api/resource/Access Service", query, nil, &out, requestOptions{
		auth: true, retry: true, timeout: 15 * time.Second,
	}); err != nil {
		return nil, err
	}
	services := make([]domain.Service, 0, len(out.Data))
	for _, row := range out.Data {
		name := row.ServiceName
		if name == "" {
			name = row.Name
		}
		services = append(services, domain.Service{
			Code:     row.Name,
			Name:     name,
			Category: row.Category,
			Active:   row.IsActive == 1,
		})
	}
	return services, nil
}
