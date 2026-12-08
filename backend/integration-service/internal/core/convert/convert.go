package convert

import (
	"time"

	accessv1 "github.com/accessflow/access-management/backend/integration-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/store"
)

func Time(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func TimePtr(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func AccessRequest(r *domain.AccessRequest) *accessv1.AccessRequest {
	if r == nil {
		return nil
	}
	services := make([]*accessv1.ServiceRef, 0, len(r.Services))
	for _, svc := range r.Services {
		services = append(services, &accessv1.ServiceRef{Code: svc.Code, Name: svc.Name})
	}
	history := make([]*accessv1.HistoryEntry, 0, len(r.History))
	for _, h := range r.History {
		history = append(history, &accessv1.HistoryEntry{
			Timestamp: Time(h.Timestamp),
			Action:    h.Action,
			Actor:     h.Actor,
			Source:    h.Source,
			Comment:   h.Comment,
		})
	}
	return &accessv1.AccessRequest{
		Id:                 r.ID,
		RequestId:          r.RequestID,
		Employee:           r.Employee,
		EmployeeName:       r.EmployeeName,
		Requester:          r.Requester,
		RequesterName:      r.RequesterName,
		Approver:           r.Approver,
		ApproverName:       r.ApproverName,
		Services:           services,
		Reason:             r.Reason,
		StartDate:          r.StartDate,
		EndDate:            r.EndDate,
		Status:             r.Status,
		CreatedAt:          Time(r.CreatedAt),
		ApprovedAt:         TimePtr(r.ApprovedAt),
		RejectedAt:         TimePtr(r.RejectedAt),
		DecisionComment:    r.DecisionComment,
		DecisionBy:         r.DecisionBy,
		DecisionSource:     r.DecisionSource,
		TelegramMessageId:  r.TelegramMessageID,
		TelegramChatId:     r.TelegramChatID,
		NotificationSentAt: TimePtr(r.NotificationSentAt),
		History:            history,
		LastSyncedAt:       Time(r.LastSyncedAt),
		ErpUpdatedAt:       Time(r.ERPUpdatedAt),
		TelegramLinked:     r.TelegramLinked,
		ApproverTelegramId: r.ApproverTelegramID,
	}
}

func User(u *domain.User) *accessv1.User {
	if u == nil {
		return nil
	}
	return &accessv1.User{
		Name:           u.Name,
		Email:          u.Email,
		FullName:       u.FullName,
		Roles:          u.Roles,
		TelegramUserId: u.TelegramUserID,
		TelegramChatId: u.TelegramChatID,
		TelegramLinked: u.TelegramLinked,
		Enabled:        u.Enabled,
	}
}

func FromUser(pb *accessv1.User) domain.User {
	if pb == nil {
		return domain.User{}
	}
	return domain.User{
		Name:           pb.GetName(),
		Email:          pb.GetEmail(),
		FullName:       pb.GetFullName(),
		Roles:          pb.GetRoles(),
		TelegramUserID: pb.GetTelegramUserId(),
		TelegramChatID: pb.GetTelegramChatId(),
		TelegramLinked: pb.GetTelegramLinked(),
		Enabled:        pb.GetEnabled(),
	}
}

func FromService(pb *accessv1.Service) domain.Service {
	if pb == nil {
		return domain.Service{}
	}
	return domain.Service{Code: pb.GetCode(), Name: pb.GetName(), Category: pb.GetCategory(), Active: pb.GetActive()}
}

func Service(s *domain.Service) *accessv1.Service {
	if s == nil {
		return nil
	}
	return &accessv1.Service{Code: s.Code, Name: s.Name, Category: s.Category, Active: s.Active}
}

func DashboardStats(s store.DashboardStats) *accessv1.DashboardStats {
	statuses := make([]*accessv1.StatusCount, 0, len(s.ByStatus))
	for _, item := range s.ByStatus {
		statuses = append(statuses, &accessv1.StatusCount{Status: item.Status, Count: item.Count})
	}
	trend := make([]*accessv1.TrendPoint, 0, len(s.Trend))
	for _, item := range s.Trend {
		trend = append(trend, &accessv1.TrendPoint{Date: item.Date, Created: item.Created, Approved: item.Approved, Rejected: item.Rejected})
	}
	var last string
	if s.LastSyncedAt != nil {
		last = Time(*s.LastSyncedAt)
	}
	return &accessv1.DashboardStats{
		Total:                s.Total,
		Pending:              s.Pending,
		Approved:             s.Approved,
		Rejected:             s.Rejected,
		AverageApprovalHours: s.AverageHours,
		ByStatus:             statuses,
		Trend:                trend,
		LastSyncedAt:         last,
	}
}

func Analytics(a store.Analytics) *accessv1.Analytics {
	services := make([]*accessv1.ServiceCount, 0, len(a.ByService))
	for _, item := range a.ByService {
		services = append(services, &accessv1.ServiceCount{Code: item.Code, Name: item.Name, Count: item.Count})
	}
	approvers := make([]*accessv1.ApproverCount, 0, len(a.ByApprover))
	for _, item := range a.ByApprover {
		approvers = append(approvers, &accessv1.ApproverCount{
			Approver: item.Approver, ApproverName: item.ApproverName,
			Count: item.Count, AverageHours: item.AverageHours,
		})
	}
	trend := make([]*accessv1.TrendPoint, 0, len(a.Trend))
	for _, item := range a.Trend {
		trend = append(trend, &accessv1.TrendPoint{Date: item.Date, Created: item.Created, Approved: item.Approved, Rejected: item.Rejected})
	}
	return &accessv1.Analytics{
		ByService:            services,
		ByApprover:           approvers,
		Trend:                trend,
		AverageApprovalHours: a.AverageHours,
		Total:                a.Total,
	}
}

func FromAccessRequest(pb *accessv1.AccessRequest) *domain.AccessRequest {
	if pb == nil {
		return nil
	}
	services := make([]domain.ServiceRef, 0, len(pb.GetServices()))
	for _, svc := range pb.GetServices() {
		services = append(services, domain.ServiceRef{Code: svc.GetCode(), Name: svc.GetName()})
	}
	history := make([]domain.HistoryEntry, 0, len(pb.GetHistory()))
	for _, h := range pb.GetHistory() {
		history = append(history, domain.HistoryEntry{
			Timestamp: parseTime(h.GetTimestamp()),
			Action:    h.GetAction(),
			Actor:     h.GetActor(),
			Source:    h.GetSource(),
			Comment:   h.GetComment(),
		})
	}
	return &domain.AccessRequest{
		ID:                 pb.GetId(),
		RequestID:          pb.GetRequestId(),
		Employee:           pb.GetEmployee(),
		EmployeeName:       pb.GetEmployeeName(),
		Requester:          pb.GetRequester(),
		RequesterName:      pb.GetRequesterName(),
		Approver:           pb.GetApprover(),
		ApproverName:       pb.GetApproverName(),
		Services:           services,
		Reason:             pb.GetReason(),
		StartDate:          pb.GetStartDate(),
		EndDate:            pb.GetEndDate(),
		Status:             pb.GetStatus(),
		CreatedAt:          parseTime(pb.GetCreatedAt()),
		ApprovedAt:         parseTimePtr(pb.GetApprovedAt()),
		RejectedAt:         parseTimePtr(pb.GetRejectedAt()),
		DecisionComment:    pb.GetDecisionComment(),
		DecisionBy:         pb.GetDecisionBy(),
		DecisionSource:     pb.GetDecisionSource(),
		TelegramMessageID:  pb.GetTelegramMessageId(),
		TelegramChatID:     pb.GetTelegramChatId(),
		NotificationSentAt: parseTimePtr(pb.GetNotificationSentAt()),
		History:            history,
		LastSyncedAt:       parseTime(pb.GetLastSyncedAt()),
		ERPUpdatedAt:       parseTime(pb.GetErpUpdatedAt()),
		TelegramLinked:     pb.GetTelegramLinked(),
		ApproverTelegramID: pb.GetApproverTelegramId(),
	}
}

func parseTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return t.UTC()
	}
	if t, err := time.Parse("2006-01-02 15:04:05", value); err == nil {
		return t.UTC()
	}
	return time.Time{}
}

func parseTimePtr(value string) *time.Time {
	t := parseTime(value)
	if t.IsZero() {
		return nil
	}
	return &t
}

func CreateInput(req *accessv1.CreateAccessRequestRequest) domain.CreateInput {
	return domain.CreateInput{
		Employee:       req.GetEmployee(),
		Approver:       req.GetApprover(),
		Requester:      req.GetRequester(),
		Services:       req.GetServices(),
		Reason:         req.GetReason(),
		StartDate:      req.GetStartDate(),
		EndDate:        req.GetEndDate(),
		IdempotencyKey: req.GetIdempotencyKey(),
	}
}
