package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type StatusCount struct {
	Status string
	Count  int64
}

type TrendPoint struct {
	Date     string
	Created  int64
	Approved int64
	Rejected int64
}

type DashboardStats struct {
	Total        int64
	Pending      int64
	Approved     int64
	Rejected     int64
	AverageHours float64
	ByStatus     []StatusCount
	Trend        []TrendPoint
	LastSyncedAt *time.Time
}

type ServiceCount struct {
	Code  string
	Name  string
	Count int64
}

type ApproverCount struct {
	Approver     string
	ApproverName string
	Count        int64
	AverageHours float64
}

type Analytics struct {
	ByService    []ServiceCount
	ByApprover   []ApproverCount
	Trend        []TrendPoint
	AverageHours float64
	Total        int64
}

func (s *Store) GetDashboardStats(ctx context.Context, viewer string, roles []string) (DashboardStats, error) {
	where, args := permissionClause(viewer, roles, 1)
	var out DashboardStats
	var lastSynced pgtype.Timestamptz
	err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT count(*),
		       count(*) FILTER (WHERE status='Pending'),
		       count(*) FILTER (WHERE status='Approved'),
		       count(*) FILTER (WHERE status='Rejected'),
		       coalesce(avg(extract(epoch FROM (approved_at - created_at))/3600.0) FILTER (WHERE status='Approved'), 0),
		       max(synced_at)
		FROM access_requests WHERE %s`, where), args...).
		Scan(&out.Total, &out.Pending, &out.Approved, &out.Rejected, &out.AverageHours, &lastSynced)
	if err != nil {
		return out, fmt.Errorf("dashboard totals: %w", err)
	}
	if lastSynced.Valid {
		t := lastSynced.Time
		out.LastSyncedAt = &t
	}

	statusRows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT status, count(*) FROM access_requests WHERE %s GROUP BY status`, where), args...)
	if err != nil {
		return out, err
	}
	defer statusRows.Close()
	for statusRows.Next() {
		var sc StatusCount
		if err := statusRows.Scan(&sc.Status, &sc.Count); err != nil {
			return out, err
		}
		out.ByStatus = append(out.ByStatus, sc)
	}
	if err := statusRows.Err(); err != nil {
		return out, err
	}

	out.Trend, err = s.trend(ctx, where, args, 14)
	return out, err
}

func (s *Store) GetAnalytics(ctx context.Context, viewer string, roles []string, days int) (Analytics, error) {
	if days < 7 || days > 90 {
		days = 30
	}
	where, args := permissionClause(viewer, roles, 1)
	var out Analytics
	if err := s.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT count(*), coalesce(avg(extract(epoch FROM (approved_at - created_at))/3600.0) FILTER (WHERE status='Approved'), 0)
		FROM access_requests WHERE %s`, where), args...).Scan(&out.Total, &out.AverageHours); err != nil {
		return out, err
	}

	serviceRows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT s.service_code, coalesce(max(s.service_name),''), count(*)
		FROM access_request_services s
		JOIN access_requests ar ON ar.id=s.request_id
		WHERE %s
		GROUP BY s.service_code
		ORDER BY count(*) DESC, s.service_code`, where), args...)
	if err != nil {
		return out, err
	}
	defer serviceRows.Close()
	for serviceRows.Next() {
		var sc ServiceCount
		if err := serviceRows.Scan(&sc.Code, &sc.Name, &sc.Count); err != nil {
			return out, err
		}
		out.ByService = append(out.ByService, sc)
	}
	if err := serviceRows.Err(); err != nil {
		return out, err
	}

	approverRows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT approver, coalesce(max(approver_name),''), count(*),
		       coalesce(avg(extract(epoch FROM (approved_at - created_at))/3600.0) FILTER (WHERE status='Approved'), 0)
		FROM access_requests
		WHERE %s
		GROUP BY approver
		ORDER BY count(*) DESC`, where), args...)
	if err != nil {
		return out, err
	}
	defer approverRows.Close()
	for approverRows.Next() {
		var ac ApproverCount
		if err := approverRows.Scan(&ac.Approver, &ac.ApproverName, &ac.Count, &ac.AverageHours); err != nil {
			return out, err
		}
		out.ByApprover = append(out.ByApprover, ac)
	}
	if err := approverRows.Err(); err != nil {
		return out, err
	}

	out.Trend, err = s.trend(ctx, where, args, days)
	return out, err
}

func (s *Store) trend(ctx context.Context, where string, args []any, days int) ([]TrendPoint, error) {
	query := fmt.Sprintf(`
		WITH days AS (
			SELECT generate_series(current_date - interval '%d days', current_date, interval '1 day')::date AS day
		)
		SELECT to_char(d.day, 'YYYY-MM-DD'),
		       (SELECT count(*) FROM access_requests ar WHERE ar.created_at::date=d.day AND %s),
		       (SELECT count(*) FROM access_requests ar WHERE ar.approved_at::date=d.day AND %s),
		       (SELECT count(*) FROM access_requests ar WHERE ar.rejected_at::date=d.day AND %s)
		FROM days d ORDER BY d.day`, days-1, where, where, where)
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TrendPoint, 0, days)
	for rows.Next() {
		var point TrendPoint
		if err := rows.Scan(&point.Date, &point.Created, &point.Approved, &point.Rejected); err != nil {
			return nil, err
		}
		out = append(out, point)
	}
	return out, rows.Err()
}
