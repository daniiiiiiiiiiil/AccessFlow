package erpnext

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
)

type serviceJSON struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Service string `json:"service"`
	Note    string `json:"note"`
}

type historyJSON struct {
	Timestamp string `json:"timestamp"`
	Action    string `json:"action"`
	Actor     string `json:"actor"`
	Source    string `json:"source"`
	Comment   string `json:"comment"`
}

type accessRequestJSON struct {
	Name               string        `json:"name"`
	RequestID          string        `json:"request_id"`
	Employee           string        `json:"employee"`
	EmployeeName       string        `json:"employee_name"`
	Requester          string        `json:"requester"`
	RequesterName      string        `json:"requester_name"`
	Approver           string        `json:"approver"`
	ApproverName       string        `json:"approver_name"`
	Services           []serviceJSON `json:"services"`
	Reason             string        `json:"reason"`
	StartDate          string        `json:"start_date"`
	EndDate            string        `json:"end_date"`
	Status             string        `json:"status"`
	CreatedAt          string        `json:"created_at"`
	ApprovedAt         string        `json:"approved_at"`
	RejectedAt         string        `json:"rejected_at"`
	DecisionComment    string        `json:"decision_comment"`
	DecisionBy         string        `json:"decision_by"`
	DecisionSource     string        `json:"decision_source"`
	TelegramMessageID  string        `json:"telegram_message_id"`
	TelegramChatID     string        `json:"telegram_chat_id"`
	ApproverTelegramID string        `json:"approver_telegram_id"`
	NotificationSentAt string        `json:"notification_sent_at"`
	History            []historyJSON `json:"history"`
	Modified           string        `json:"modified"`
	TelegramLinked     bool          `json:"telegram_linked"`
}

type methodEnvelope struct {
	Message json.RawMessage `json:"message"`
}

func decodeMethod[T any](raw json.RawMessage) (T, error) {
	var zero T
	if len(raw) == 0 {
		return zero, fmt.Errorf("empty Frappe method response")
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return zero, err
	}
	return value, nil
}

func (c *Client) CreateAccessRequest(ctx context.Context, in domain.CreateInput) (domain.AccessRequest, bool, error) {
	payload := map[string]any{
		"employee":        in.Employee,
		"requester":       in.Requester,
		"approver":        in.Approver,
		"services":        in.Services,
		"reason":          in.Reason,
		"start_date":      in.StartDate,
		"end_date":        in.EndDate,
		"idempotency_key": in.IdempotencyKey,
	}
	var env methodEnvelope
	if err := c.request(ctx, http.MethodPost, "/api/method/"+createMethod, nil, payload, &env, requestOptions{
		auth: true, integration: true, retry: false, timeout: 30 * time.Second,
	}); err != nil {
		return domain.AccessRequest{}, false, err
	}
	var result struct {
		Success        bool              `json:"success"`
		Code           string            `json:"code"`
		Message        string            `json:"message"`
		Request        accessRequestJSON `json:"request"`
		TelegramLinked bool              `json:"telegram_linked"`
	}
	if _, err := decodeMethod[any](env.Message); err != nil {
		return domain.AccessRequest{}, false, fmt.Errorf("decode create response: %w", err)
	}
	if err := json.Unmarshal(env.Message, &result); err != nil {
		return domain.AccessRequest{}, false, fmt.Errorf("decode create result: %w", err)
	}
	if !result.Success {
		return domain.AccessRequest{}, false, &APIError{Status: 422, Code: result.Code, Message: result.Message}
	}
	return mapAccessRequest(result.Request), result.TelegramLinked, nil
}

func (c *Client) GetAccessRequest(ctx context.Context, requestID string) (domain.AccessRequest, error) {
	var env methodEnvelope
	if err := c.request(ctx, http.MethodPost, "/api/method/"+getMethod, nil, map[string]string{
		"request_id": requestID,
	}, &env, requestOptions{auth: true, integration: true, retry: true, timeout: 20 * time.Second}); err != nil {
		return domain.AccessRequest{}, err
	}
	var result struct {
		Success bool              `json:"success"`
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Request accessRequestJSON `json:"request"`
	}
	if err := json.Unmarshal(env.Message, &result); err != nil {
		return domain.AccessRequest{}, fmt.Errorf("decode get response: %w", err)
	}
	if !result.Success {
		status := http.StatusBadGateway
		if result.Code == "NOT_FOUND" {
			status = http.StatusNotFound
		}
		return domain.AccessRequest{}, &APIError{Status: status, Code: result.Code, Message: result.Message}
	}
	return mapAccessRequest(result.Request), nil
}

func (c *Client) ListAccessRequests(ctx context.Context, req *ListOptions) ([]domain.AccessRequest, int64, error) {
	filters := make([][]any, 0, 4)
	if req.Status != "" {
		filters = append(filters, []any{"status", "=", req.Status})
	}
	if req.Employee != "" {
		filters = append(filters, []any{"employee", "=", req.Employee})
	}
	if req.Approver != "" {
		filters = append(filters, []any{"approver", "=", req.Approver})
	}
	query := url.Values{}
	query.Set("fields", `["name"]`)
	query.Set("limit_start", strconv.Itoa(max(0, (req.Page-1)*req.PageSize)))
	query.Set("limit_page_length", strconv.Itoa(req.PageSize))
	query.Set("order_by", "modified desc")
	if len(filters) > 0 {
		raw, _ := json.Marshal(filters)
		query.Set("filters", string(raw))
	}
	if strings.TrimSpace(req.Search) != "" {
		orFilters, _ := json.Marshal([][]any{
			{"request_id", "like", "%" + req.Search + "%"},
			{"employee_name", "like", "%" + req.Search + "%"},
			{"requester_name", "like", "%" + req.Search + "%"},
			{"approver_name", "like", "%" + req.Search + "%"},
			{"reason", "like", "%" + req.Search + "%"},
		})
		query.Set("or_filters", string(orFilters))
	}
	var list struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := c.request(ctx, http.MethodGet, "/api/resource/Access Request", query, nil, &list, requestOptions{
		auth: true, retry: true, timeout: 30 * time.Second,
	}); err != nil {
		return nil, 0, err
	}
	requests := make([]domain.AccessRequest, 0, len(list.Data))
	for _, row := range list.Data {
		doc, err := c.GetAccessRequest(ctx, row.Name)
		if err != nil {
			return nil, 0, err
		}
		requests = append(requests, doc)
	}
	total := int64(len(requests))
	if req.WithTotal {
		query.Set("limit_page_length", "0")
		query.Del("limit_start")
		var count struct {
			Data []struct {
				Name string `json:"name"`
			} `json:"data"`
		}
		if err := c.request(ctx, http.MethodGet, "/api/resource/Access Request", query, nil, &count, requestOptions{
			auth: true, retry: true, timeout: 30 * time.Second,
		}); err == nil {
			total = int64(len(count.Data))
		}
	}
	return requests, total, nil
}

// ListAll is used by the periodic reconciliation. It pages through ERPNext
// without a search filter.
func (c *Client) ListAll(ctx context.Context, pageSize int) ([]domain.AccessRequest, error) {
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 100
	}
	all := make([]domain.AccessRequest, 0)
	for page := 1; page <= 100; page++ {
		rows, _, err := c.ListAccessRequests(ctx, &ListOptions{Page: page, PageSize: pageSize})
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
		if len(rows) < pageSize {
			break
		}
	}
	return all, nil
}

type ListOptions struct {
	Page      int
	PageSize  int
	Status    string
	Search    string
	Employee  string
	Approver  string
	WithTotal bool
}

type DecisionResult struct {
	Success    bool   `json:"success"`
	Idempotent bool   `json:"idempotent"`
	RequestID  string `json:"request_id"`
	Status     string `json:"status"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	DecidedAt  string `json:"decided_at"`
	DecidedBy  string `json:"decided_by"`
	HTTPStatus int    `json:"-"`
}

type DecisionInput struct {
	RequestID         string
	Decision          string
	Approver          string
	TelegramUserID    string
	TelegramMessageID string
	TelegramChatID    string
	CallbackID        string
	Comment           string
}

func (c *Client) DecideAccessRequest(ctx context.Context, in DecisionInput) (DecisionResult, error) {
	payload := map[string]any{
		"request_id":          in.RequestID,
		"decision":            in.Decision,
		"approver":            in.Approver,
		"telegram_user_id":    in.TelegramUserID,
		"telegram_message_id": in.TelegramMessageID,
		"telegram_chat_id":    in.TelegramChatID,
		"callback_id":         in.CallbackID,
		"comment":             in.Comment,
	}
	var env methodEnvelope
	if err := c.request(ctx, http.MethodPost, "/api/method/"+decideMethod, nil, payload, &env, requestOptions{
		auth: true, integration: true, retry: true, timeout: 30 * time.Second,
	}); err != nil {
		var apiErr *APIError
		if ok := asAPIError(err, &apiErr); ok {
			return DecisionResult{Success: false, Code: apiErr.Code, Message: apiErr.Message, HTTPStatus: apiErr.Status}, err
		}
		return DecisionResult{}, err
	}
	var result DecisionResult
	if err := json.Unmarshal(env.Message, &result); err != nil {
		return DecisionResult{}, fmt.Errorf("decode decision: %w", err)
	}
	if !result.Success {
		return result, &APIError{Status: 409, Code: result.Code, Message: result.Message}
	}
	return result, nil
}

func asAPIError(err error, target **APIError) bool {
	if e, ok := err.(*APIError); ok {
		*target = e
		return true
	}
	return false
}

func mapAccessRequest(doc accessRequestJSON) domain.AccessRequest {
	id := doc.Name
	if id == "" {
		id = doc.RequestID
	}
	services := make([]domain.ServiceRef, 0, len(doc.Services))
	for _, s := range doc.Services {
		code := s.Code
		if code == "" {
			code = s.Service
		}
		name := s.Name
		if name == "" {
			name = code
		}
		services = append(services, domain.ServiceRef{Code: code, Name: name})
	}
	history := make([]domain.HistoryEntry, 0, len(doc.History))
	for _, h := range doc.History {
		history = append(history, domain.HistoryEntry{
			Timestamp: parseTime(h.Timestamp),
			Action:    h.Action,
			Actor:     h.Actor,
			Source:    h.Source,
			Comment:   h.Comment,
		})
	}
	return domain.AccessRequest{
		ID:                 id,
		RequestID:          firstNonEmpty(doc.RequestID, id),
		Employee:           doc.Employee,
		EmployeeName:       doc.EmployeeName,
		Requester:          doc.Requester,
		RequesterName:      doc.RequesterName,
		Approver:           doc.Approver,
		ApproverName:       doc.ApproverName,
		Services:           services,
		Reason:             doc.Reason,
		StartDate:          dateOnly(doc.StartDate),
		EndDate:            dateOnly(doc.EndDate),
		Status:             doc.Status,
		CreatedAt:          parseTime(doc.CreatedAt),
		ApprovedAt:         timePtr(parseTime(doc.ApprovedAt)),
		RejectedAt:         timePtr(parseTime(doc.RejectedAt)),
		DecisionComment:    doc.DecisionComment,
		DecisionBy:         doc.DecisionBy,
		DecisionSource:     doc.DecisionSource,
		TelegramMessageID:  doc.TelegramMessageID,
		TelegramChatID:     doc.TelegramChatID,
		ApproverTelegramID: doc.ApproverTelegramID,
		NotificationSentAt: timePtr(parseTime(doc.NotificationSentAt)),
		History:            history,
		LastSyncedAt:       time.Now().UTC(),
		ERPUpdatedAt:       parseTime(doc.Modified),
		TelegramLinked:     doc.TelegramLinked || strings.TrimSpace(doc.ApproverTelegramID) != "",
	}
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
