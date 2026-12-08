package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/accessflow/access-management/backend/notification-service/internal/core/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type UpsertResult struct {
	Created   bool
	Changed   bool
	OldStatus string
}

func (s *Store) UpsertRequest(ctx context.Context, r *domain.AccessRequest, events []OutboxEvent) (UpsertResult, error) {
	result := UpsertResult{}
	historyRaw, err := json.Marshal(r.History)
	if err != nil {
		return result, err
	}
	start, err := time.Parse("2006-01-02", r.StartDate)
	if err != nil {
		return result, fmt.Errorf("start_date: %w", err)
	}
	end, err := time.Parse("2006-01-02", r.EndDate)
	if err != nil {
		return result, fmt.Errorf("end_date: %w", err)
	}
	erpUpdated := r.ERPUpdatedAt
	if erpUpdated.IsZero() {
		erpUpdated = time.Now().UTC()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var oldStatus string
	var oldERP time.Time
	var oldMessage, oldNotification string
	err = tx.QueryRow(ctx, `
		SELECT status, erp_updated_at,
		       coalesce(telegram_message_id,''),
		       coalesce(to_char(notification_sent_at, 'YYYY-MM-DD"T"HH24:MI:SS'), '')
		FROM access_requests WHERE id=$1`, r.ID).
		Scan(&oldStatus, &oldERP, &oldMessage, &oldNotification)
	switch {
	case err == pgx.ErrNoRows:
		result.Created = true
		result.Changed = true
	case err != nil:
		return result, err
	default:
		result.OldStatus = oldStatus
		result.Changed = oldStatus != r.Status ||
			erpUpdated.After(oldERP) ||
			oldMessage != r.TelegramMessageID ||
			(oldNotification == "") != (r.NotificationSentAt == nil)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO access_requests (
			id, request_id, employee, employee_name, requester, requester_name, approver, approver_name,
			reason, start_date, end_date, status, created_at, approved_at, rejected_at,
			decision_comment, decision_by, decision_source, telegram_message_id, telegram_chat_id,
			approver_telegram_id, notification_sent_at, history, erp_updated_at, synced_at
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,now()
		)
		ON CONFLICT (id) DO UPDATE SET
			request_id=EXCLUDED.request_id,
			employee=EXCLUDED.employee,
			employee_name=EXCLUDED.employee_name,
			requester=EXCLUDED.requester,
			requester_name=EXCLUDED.requester_name,
			approver=EXCLUDED.approver,
			approver_name=EXCLUDED.approver_name,
			reason=EXCLUDED.reason,
			start_date=EXCLUDED.start_date,
			end_date=EXCLUDED.end_date,
			status=EXCLUDED.status,
			created_at=EXCLUDED.created_at,
			approved_at=EXCLUDED.approved_at,
			rejected_at=EXCLUDED.rejected_at,
			decision_comment=EXCLUDED.decision_comment,
			decision_by=EXCLUDED.decision_by,
			decision_source=EXCLUDED.decision_source,
			telegram_message_id=EXCLUDED.telegram_message_id,
			telegram_chat_id=EXCLUDED.telegram_chat_id,
			approver_telegram_id=EXCLUDED.approver_telegram_id,
			notification_sent_at=EXCLUDED.notification_sent_at,
			history=EXCLUDED.history,
			erp_updated_at=EXCLUDED.erp_updated_at,
			synced_at=now()`,
		r.ID, r.RequestID, r.Employee, r.EmployeeName, r.Requester, r.RequesterName, r.Approver, r.ApproverName,
		r.Reason, start, end, r.Status, r.CreatedAt, r.ApprovedAt, r.RejectedAt,
		r.DecisionComment, r.DecisionBy, r.DecisionSource, r.TelegramMessageID, r.TelegramChatID,
		r.ApproverTelegramID, r.NotificationSentAt, historyRaw, erpUpdated)
	if err != nil {
		return result, fmt.Errorf("upsert access_request: %w", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM access_request_services WHERE request_id=$1`, r.ID); err != nil {
		return result, err
	}
	for _, svc := range r.Services {
		if _, err := tx.Exec(ctx, `
			INSERT INTO access_request_services (request_id, service_code, service_name)
			VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, r.ID, svc.Code, svc.Name); err != nil {
			return result, err
		}
	}
	if err := s.enqueueOutbox(ctx, tx, events); err != nil {
		return result, err
	}
	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Store) GetRequest(ctx context.Context, id string) (*domain.AccessRequest, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, request_id, employee, employee_name, requester, requester_name, approver, approver_name,
		       reason, start_date::text, end_date::text, status, created_at, approved_at, rejected_at,
		       decision_comment, decision_by, decision_source, telegram_message_id, telegram_chat_id,
		       approver_telegram_id, notification_sent_at, history, synced_at, erp_updated_at
		FROM access_requests WHERE id=$1`, id)
	r, err := scanRequest(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	services, err := s.ListServicesForRequest(ctx, id)
	if err != nil {
		return nil, err
	}
	r.Services = services
	r.TelegramLinked = r.ApproverTelegramID != ""
	return r, nil
}

func scanRequest(row interface{ Scan(...any) error }) (*domain.AccessRequest, error) {
	var r domain.AccessRequest
	var historyRaw []byte
	var approvedAt, rejectedAt, notificationAt pgtype.Timestamptz
	err := row.Scan(
		&r.ID, &r.RequestID, &r.Employee, &r.EmployeeName, &r.Requester, &r.RequesterName, &r.Approver, &r.ApproverName,
		&r.Reason, &r.StartDate, &r.EndDate, &r.Status, &r.CreatedAt, &approvedAt, &rejectedAt,
		&r.DecisionComment, &r.DecisionBy, &r.DecisionSource, &r.TelegramMessageID, &r.TelegramChatID,
		&r.ApproverTelegramID, &notificationAt, &historyRaw, &r.LastSyncedAt, &r.ERPUpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if approvedAt.Valid {
		t := approvedAt.Time
		r.ApprovedAt = &t
	}
	if rejectedAt.Valid {
		t := rejectedAt.Time
		r.RejectedAt = &t
	}
	if notificationAt.Valid {
		t := notificationAt.Time
		r.NotificationSentAt = &t
	}
	history, err := scanHistory(historyRaw)
	if err != nil {
		return nil, err
	}
	r.History = history
	r.TelegramLinked = r.ApproverTelegramID != ""
	return &r, nil
}

func (s *Store) ListServicesForRequest(ctx context.Context, requestID string) ([]domain.ServiceRef, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT service_code, service_name FROM access_request_services
		WHERE request_id=$1 ORDER BY service_name, service_code`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ServiceRef, 0)
	for rows.Next() {
		var svc domain.ServiceRef
		if err := rows.Scan(&svc.Code, &svc.Name); err != nil {
			return nil, err
		}
		out = append(out, svc)
	}
	return out, rows.Err()
}

type ListFilter struct {
	Viewer   string
	Roles    []string
	Status   string
	Search   string
	Employee string
	Approver string
	Page     int
	PageSize int
	SortBy   string
	SortDir  string
}

func (s *Store) ListRequests(ctx context.Context, f ListFilter) ([]domain.AccessRequest, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 25
	}
	where, args := permissionClause(f.Viewer, f.Roles, 1)
	if f.Status != "" {
		where += fmt.Sprintf(" AND status=$%d", len(args)+1)
		args = append(args, f.Status)
	}
	if f.Employee != "" {
		where += fmt.Sprintf(" AND employee=$%d", len(args)+1)
		args = append(args, f.Employee)
	}
	if f.Approver != "" {
		where += fmt.Sprintf(" AND approver=$%d", len(args)+1)
		args = append(args, f.Approver)
	}
	if strings.TrimSpace(f.Search) != "" {
		n := len(args) + 1
		where += fmt.Sprintf(" AND (request_id ILIKE $%d OR employee_name ILIKE $%d OR requester_name ILIKE $%d OR approver_name ILIKE $%d OR reason ILIKE $%d)", n, n, n, n, n)
		args = append(args, "%"+strings.TrimSpace(f.Search)+"%")
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM access_requests WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count requests: %w", err)
	}

	sortBy := map[string]string{
		"created_at": "created_at", "status": "status", "employee_name": "employee_name",
		"approver_name": "approver_name", "request_id": "request_id", "approved_at": "approved_at",
		"start_date": "start_date", "end_date": "end_date",
	}[f.SortBy]
	if sortBy == "" {
		sortBy = "created_at"
	}
	dir := "DESC"
	if strings.EqualFold(f.SortDir, "asc") {
		dir = "ASC"
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	query := fmt.Sprintf(`
		SELECT id, request_id, employee, employee_name, requester, requester_name, approver, approver_name,
		       reason, start_date::text, end_date::text, status, created_at, approved_at, rejected_at,
		       decision_comment, decision_by, decision_source, telegram_message_id, telegram_chat_id,
		       approver_telegram_id, notification_sent_at, history, synced_at, erp_updated_at
		FROM access_requests WHERE %s
		ORDER BY %s %s, id DESC LIMIT $%d OFFSET $%d`,
		where, sortBy, dir, len(args)-1, len(args))
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list requests: %w", err)
	}
	defer rows.Close()
	out := make([]domain.AccessRequest, 0)
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		services, err := s.ListServicesForRequest(ctx, out[i].ID)
		if err != nil {
			return nil, 0, err
		}
		out[i].Services = services
	}
	return out, total, nil
}

func permissionClause(viewer string, roles []string, start int) (string, []any) {
	if domain.IsAdmin(roles) {
		return "true", nil
	}
	arg := fmt.Sprintf("$%d", start)
	if domain.IsApprover(roles) {
		return fmt.Sprintf("(approver=%s OR requester=%s)", arg, arg), []any{viewer}
	}
	return fmt.Sprintf("requester=%s", arg), []any{viewer}
}

func (s *Store) MarkEventStatus(ctx context.Context, id, status string) error {
	_, err := s.pool.Exec(ctx, `UPDATE access_requests SET last_event_status=$2 WHERE id=$1`, id, status)
	return err
}

func (s *Store) RecordRequestEvent(ctx context.Context, requestID, eventType, actor, source, comment string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO request_events (request_id, event_type, actor, source, comment, payload)
		VALUES ($1,$2,$3,$4,$5,$6)`, requestID, eventType, actor, source, comment, raw)
	return err
}
