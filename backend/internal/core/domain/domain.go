// Package domain contains the business vocabulary shared by the Go services.
// It is deliberately free of database, HTTP and gRPC dependencies so the
// rules can be unit-tested without infrastructure.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	StatusDraft    = "Draft"
	StatusPending  = "Pending"
	StatusApproved = "Approved"
	StatusRejected = "Rejected"

	RoleRequester   = "Access Requester"
	RoleApprover    = "Access Approver"
	RoleAdmin       = "Access Admin"
	RoleIntegration = "Access Integration"
	RoleSysManager  = "System Manager"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrConflict         = errors.New("conflict")
	ErrForbidden        = errors.New("forbidden")
	ErrValidation       = errors.New("validation failed")
	ErrIntegration      = errors.New("integration failed")
	ErrAlreadyProcessed = errors.New("already processed")
)

// ValidationError carries a stable machine-readable code and a user-facing
// message. HTTP and gRPC layers map it without leaking implementation details.
type ValidationError struct {
	Field   string
	Code    string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s: %s", e.Field, e.Message)
	}
	return e.Message
}

func (e *ValidationError) Unwrap() error { return ErrValidation }

type HistoryEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Action    string    `json:"action"`
	Actor     string    `json:"actor"`
	Source    string    `json:"source"`
	Comment   string    `json:"comment,omitempty"`
}

type ServiceRef struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type AccessRequest struct {
	ID                 string         `json:"id"`
	RequestID          string         `json:"request_id"`
	Employee           string         `json:"employee"`
	EmployeeName       string         `json:"employee_name"`
	Requester          string         `json:"requester"`
	RequesterName      string         `json:"requester_name"`
	Approver           string         `json:"approver"`
	ApproverName       string         `json:"approver_name"`
	Services           []ServiceRef   `json:"services"`
	Reason             string         `json:"reason"`
	StartDate          string         `json:"start_date"`
	EndDate            string         `json:"end_date"`
	Status             string         `json:"status"`
	CreatedAt          time.Time      `json:"created_at"`
	ApprovedAt         *time.Time     `json:"approved_at,omitempty"`
	RejectedAt         *time.Time     `json:"rejected_at,omitempty"`
	DecisionComment    string         `json:"decision_comment,omitempty"`
	DecisionBy         string         `json:"decision_by,omitempty"`
	DecisionSource     string         `json:"decision_source,omitempty"`
	TelegramMessageID  string         `json:"telegram_message_id,omitempty"`
	TelegramChatID     string         `json:"telegram_chat_id,omitempty"`
	ApproverTelegramID string         `json:"-"`
	NotificationSentAt *time.Time     `json:"notification_sent_at,omitempty"`
	History            []HistoryEntry `json:"history"`
	LastSyncedAt       time.Time      `json:"last_synced_at"`
	ERPUpdatedAt       time.Time      `json:"erp_updated_at"`
	TelegramLinked     bool           `json:"telegram_linked"`
}

func (r *AccessRequest) IsFinal() bool {
	return r.Status == StatusApproved || r.Status == StatusRejected
}

type User struct {
	Name           string   `json:"name"`
	Email          string   `json:"email"`
	FullName       string   `json:"full_name"`
	Roles          []string `json:"roles"`
	TelegramUserID string   `json:"telegram_user_id,omitempty"`
	TelegramChatID string   `json:"telegram_chat_id,omitempty"`
	TelegramLinked bool     `json:"telegram_linked"`
	Enabled        bool     `json:"enabled"`
}

type Service struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Active   bool   `json:"active"`
}

type CreateInput struct {
	Employee       string
	Approver       string
	Requester      string
	Services       []string
	Reason         string
	StartDate      string
	EndDate        string
	IdempotencyKey string
}

const MaxReasonLength = 2000
const MaxCommentLength = 500
const MaxServices = 20

func HasRole(roles []string, role string) bool {
	for _, r := range roles {
		if r == role {
			return true
		}
	}
	return false
}

func IsAdmin(roles []string) bool {
	return HasRole(roles, RoleAdmin) || HasRole(roles, RoleSysManager) || HasRole(roles, "Administrator")
}

func IsApprover(roles []string) bool { return HasRole(roles, RoleApprover) }
func IsRequester(roles []string) bool {
	return HasRole(roles, RoleRequester) || IsApprover(roles) || IsAdmin(roles)
}

// CanView implements the same policy as ERPNext's row-level permission hook.
func CanView(r *AccessRequest, viewer string, roles []string) bool {
	if viewer == "" {
		return false
	}
	if IsAdmin(roles) {
		return true
	}
	if IsApprover(roles) && (r.Approver == viewer || r.Requester == viewer) {
		return true
	}
	return r.Requester == viewer
}

func CanCreate(roles []string) bool { return IsRequester(roles) }

func ValidateCreate(in CreateInput, now time.Time) (CreateInput, error) {
	in.Employee = strings.TrimSpace(in.Employee)
	in.Approver = strings.TrimSpace(in.Approver)
	in.Requester = strings.TrimSpace(in.Requester)
	in.Reason = strings.TrimSpace(in.Reason)

	if in.Employee == "" {
		return in, &ValidationError{Field: "employee", Code: "REQUIRED", Message: "employee is required"}
	}
	if in.Requester == "" {
		return in, &ValidationError{Field: "requester", Code: "REQUIRED", Message: "requester is required"}
	}
	if in.Approver == "" {
		return in, &ValidationError{Field: "approver", Code: "REQUIRED", Message: "approver is required"}
	}
	if in.Approver == in.Requester {
		return in, &ValidationError{Field: "approver", Code: "SELF_APPROVAL", Message: "requester cannot approve their own request"}
	}
	if len(in.Services) == 0 {
		return in, &ValidationError{Field: "services", Code: "REQUIRED", Message: "at least one service is required"}
	}
	if len(in.Services) > MaxServices {
		return in, &ValidationError{Field: "services", Code: "TOO_MANY", Message: fmt.Sprintf("at most %d services are allowed", MaxServices)}
	}
	seen := map[string]struct{}{}
	unique := make([]string, 0, len(in.Services))
	for _, s := range in.Services {
		s = strings.TrimSpace(s)
		if s == "" {
			return in, &ValidationError{Field: "services", Code: "EMPTY", Message: "service code cannot be empty"}
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		unique = append(unique, s)
	}
	in.Services = unique
	if len(in.Reason) < 5 {
		return in, &ValidationError{Field: "reason", Code: "TOO_SHORT", Message: "reason must contain at least 5 characters"}
	}
	if len(in.Reason) > MaxReasonLength {
		return in, &ValidationError{Field: "reason", Code: "TOO_LONG", Message: fmt.Sprintf("reason is limited to %d characters", MaxReasonLength)}
	}

	start, err := time.Parse("2006-01-02", strings.TrimSpace(in.StartDate))
	if err != nil {
		return in, &ValidationError{Field: "start_date", Code: "INVALID_DATE", Message: "start_date must be YYYY-MM-DD"}
	}
	end, err := time.Parse("2006-01-02", strings.TrimSpace(in.EndDate))
	if err != nil {
		return in, &ValidationError{Field: "end_date", Code: "INVALID_DATE", Message: "end_date must be YYYY-MM-DD"}
	}
	if end.Before(start) {
		return in, &ValidationError{Field: "end_date", Code: "DATE_ORDER", Message: "end_date cannot be earlier than start_date"}
	}
	start = start.UTC()
	end = end.UTC()
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	if start.Before(today.AddDate(-1, 0, 0)) {
		return in, &ValidationError{Field: "start_date", Code: "TOO_OLD", Message: "start_date cannot be more than one year in the past"}
	}
	if start.After(today.AddDate(2, 0, 0)) {
		return in, &ValidationError{Field: "start_date", Code: "TOO_FAR", Message: "start_date cannot be more than two years in the future"}
	}
	if end.After(today.AddDate(3, 0, 0)) {
		return in, &ValidationError{Field: "end_date", Code: "TOO_FAR", Message: "end_date cannot be more than three years in the future"}
	}
	return in, nil
}

// NormalizeDecision accepts the Telegram button vocabulary and returns the
// canonical value or an error.
func NormalizeDecision(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "approve", "approved", "accept":
		return "approve", nil
	case "reject", "rejected", "decline":
		return "reject", nil
	default:
		return "", &ValidationError{Field: "decision", Code: "INVALID", Message: "decision must be approve or reject"}
	}
}
