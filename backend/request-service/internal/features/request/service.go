package request

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	accessv1 "github.com/accessflow/access-management/backend/request-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/request-service/internal/core/convert"
	"github.com/accessflow/access-management/backend/request-service/internal/core/domain"
	"github.com/accessflow/access-management/backend/request-service/internal/core/kafka"
	"github.com/accessflow/access-management/backend/request-service/internal/core/store"
	"github.com/accessflow/access-management/backend/request-service/pkg/config"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

type Service struct {
	cfg         *config.Config
	store       *store.Store
	integration accessv1.IntegrationServiceClient
	producer    *kafka.Producer
	topics      kafka.Topics
	log         *slog.Logger
	syncMu      sync.Mutex
	workerID    string
}

func New(cfg *config.Config, st *store.Store, integration accessv1.IntegrationServiceClient, producer *kafka.Producer, topics kafka.Topics, log *slog.Logger) *Service {
	host, _ := os.Hostname()
	return &Service{
		cfg: cfg, store: st, integration: integration, producer: producer, topics: topics, log: log,
		workerID: host + "-" + uuid.NewString()[:8],
	}
}

func (s *Service) Create(ctx context.Context, req *accessv1.CreateAccessRequestRequest) (*accessv1.CreateAccessRequestResponse, error) {
	input := convert.CreateInput(req)
	validated, err := domain.ValidateCreate(input, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if req.GetIdempotencyKey() == "" {
		validated.IdempotencyKey = uuid.NewString()
	}
	hash := hashInput(validated)
	record, owner, err := s.store.BeginIdempotency(ctx, "access-request:create", validated.IdempotencyKey, hash)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrIdempotencyPending):
			return nil, status.Error(codes.Aborted, "a request with this idempotency key is already in progress")
		case errors.Is(err, store.ErrIdempotencyMismatch):
			return nil, status.Error(codes.InvalidArgument, "idempotency key was already used with a different payload")
		default:
			return nil, status.Error(codes.Internal, "could not reserve idempotency key")
		}
	}
	if !owner && record.Status == "completed" {
		var replay accessv1.CreateAccessRequestResponse
		if err := protojson.Unmarshal(record.Response, &replay); err != nil {
			return nil, status.Error(codes.Internal, "could not decode idempotent response")
		}
		replay.IdempotentReplay = true
		return &replay, nil
	}

	erpCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	erp, err := s.integration.CreateErpAccessRequest(erpCtx, &accessv1.CreateErpAccessRequestRequest{
		Employee:       validated.Employee,
		Approver:       validated.Approver,
		Requester:      validated.Requester,
		Services:       validated.Services,
		Reason:         validated.Reason,
		StartDate:      validated.StartDate,
		EndDate:        validated.EndDate,
		IdempotencyKey: validated.IdempotencyKey,
	})
	if err != nil {
		_ = s.store.FailIdempotency(ctx, "access-request:create", validated.IdempotencyKey)
		return nil, grpcStatus("ERPNext create failed", err)
	}
	if erp.GetRequest() == nil {
		_ = s.store.FailIdempotency(ctx, "access-request:create", validated.IdempotencyKey)
		return nil, status.Error(codes.Internal, "ERPNext returned an empty request")
	}
	response := &accessv1.CreateAccessRequestResponse{
		Request:        erp.GetRequest(),
		TelegramLinked: erp.GetTelegramLinked(),
	}
	_ = s.store.CompleteIdempotency(ctx, "access-request:create", validated.IdempotencyKey, response)

	domainReq := convert.FromAccessRequest(erp.GetRequest())
	events := []store.OutboxEvent{{
		AggregateType: "access_request",
		AggregateID:   domainReq.ID,
		EventType:     "access-request.created",
		DedupeKey:     "created:" + domainReq.ID,
		Payload:       domainReq,
	}}
	if _, err := s.store.UpsertRequest(ctx, domainReq, events); err != nil {
		// ERPNext is the source of truth and the idempotency record is already
		// complete. The projection can be repaired by the synchronizer.
		s.log.ErrorContext(ctx, "projection write failed after ERPNext create", "request_id", domainReq.ID, "error", err)
	}
	return response, nil
}

func (s *Service) Get(ctx context.Context, req *accessv1.GetAccessRequestRequest) (*accessv1.AccessRequest, error) {
	if strings.TrimSpace(req.GetViewer()) == "" {
		return nil, status.Error(codes.Unauthenticated, "viewer is required")
	}
	cached, err := s.store.GetRequest(ctx, req.GetRequestId())
	if err == nil && cached != nil {
		if !domain.CanView(cached, req.GetViewer(), req.GetRoles()) {
			return nil, status.Error(codes.PermissionDenied, "access to this request is denied")
		}
		if !req.GetForceRefresh() {
			return convert.AccessRequest(cached), nil
		}
	} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, status.Error(codes.Internal, "could not read projection")
	}

	erpCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	erp, err := s.integration.GetErpAccessRequest(erpCtx, &accessv1.GetErpAccessRequestRequest{RequestId: req.GetRequestId()})
	if err != nil {
		if cached != nil {
			// Serving a stale read model is better than failing the UI; the
			// caller explicitly sees last_synced_at.
			s.log.WarnContext(ctx, "ERPNext refresh failed; returning cached projection", "request_id", req.GetRequestId(), "error", err)
			return convert.AccessRequest(cached), nil
		}
		return nil, grpcStatus("ERPNext read failed", err)
	}
	domainReq := convert.FromAccessRequest(erp.GetRequest())
	if domainReq == nil {
		return nil, status.Error(codes.NotFound, "request not found")
	}
	if !domain.CanView(domainReq, req.GetViewer(), req.GetRoles()) {
		return nil, status.Error(codes.PermissionDenied, "access to this request is denied")
	}
	if err := s.upsertFromERP(ctx, domainReq); err != nil {
		s.log.ErrorContext(ctx, "projection refresh failed", "request_id", domainReq.ID, "error", err)
	}
	return convert.AccessRequest(domainReq), nil
}

func (s *Service) List(ctx context.Context, req *accessv1.ListAccessRequestsRequest) (*accessv1.ListAccessRequestsResponse, error) {
	if strings.TrimSpace(req.GetViewer()) == "" {
		return nil, status.Error(codes.Unauthenticated, "viewer is required")
	}
	rows, total, err := s.store.ListRequests(ctx, store.ListFilter{
		Viewer:   req.GetViewer(),
		Roles:    req.GetRoles(),
		Status:   req.GetStatus(),
		Search:   req.GetSearch(),
		Employee: req.GetEmployee(),
		Approver: req.GetApprover(),
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
		SortBy:   req.GetSortBy(),
		SortDir:  req.GetSortDir(),
	})
	if err != nil {
		return nil, status.Error(codes.Internal, "could not list requests")
	}
	out := make([]*accessv1.AccessRequest, 0, len(rows))
	for i := range rows {
		out = append(out, convert.AccessRequest(&rows[i]))
	}
	page := req.GetPage()
	if page < 1 {
		page = 1
	}
	pageSize := req.GetPageSize()
	if pageSize < 1 {
		pageSize = 25
	}
	totalPages := int32((total + int64(pageSize) - 1) / int64(pageSize))
	return &accessv1.ListAccessRequestsResponse{
		Requests: out, Total: total, Page: page, PageSize: pageSize, TotalPages: totalPages,
	}, nil
}

func (s *Service) SyncOne(ctx context.Context, requestID, actor, viewer string, roles []string) (*accessv1.SyncAccessRequestResponse, error) {
	if strings.TrimSpace(viewer) == "" {
		return nil, status.Error(codes.Unauthenticated, "viewer is required")
	}
	erpCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	erp, err := s.integration.GetErpAccessRequest(erpCtx, &accessv1.GetErpAccessRequestRequest{RequestId: requestID})
	if err != nil {
		return nil, grpcStatus("ERPNext read failed", err)
	}
	domainReq := convert.FromAccessRequest(erp.GetRequest())
	if domainReq == nil {
		return nil, status.Error(codes.NotFound, "request not found")
	}
	// IDOR guard: synchronization must never reveal or refresh a request the
	// caller cannot read. The check is server-side, not only in the UI.
	if !domain.CanView(domainReq, viewer, roles) {
		return nil, status.Error(codes.PermissionDenied, "access to this request is denied")
	}
	created, changed, err := s.upsertFromERPWithResult(ctx, domainReq)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not update projection")
	}
	if actor != "" && changed {
		_ = s.store.RecordRequestEvent(ctx, domainReq.ID, "synced", actor, "sync", "projection refreshed", nil)
	}
	return &accessv1.SyncAccessRequestResponse{Request: convert.AccessRequest(domainReq), Created: created, Changed: changed}, nil
}

func (s *Service) SyncAll(ctx context.Context, actor string) (*accessv1.SyncAllResponse, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	fetched, created, updated, unchanged := 0, 0, 0, 0
	page := int32(1)
	for {
		erpCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		resp, err := s.integration.ListErpAccessRequests(erpCtx, &accessv1.ListErpAccessRequestsRequest{Page: page, PageSize: 100})
		cancel()
		if err != nil {
			return nil, grpcStatus("ERPNext synchronization failed", err)
		}
		for _, pbReq := range resp.GetRequests() {
			domainReq := convert.FromAccessRequest(pbReq)
			if domainReq == nil {
				continue
			}
			fetched++
			wasCreated, changed, err := s.upsertFromERPWithResult(ctx, domainReq)
			if err != nil {
				s.log.ErrorContext(ctx, "sync upsert failed", "request_id", domainReq.ID, "error", err)
				continue
			}
			if wasCreated {
				created++
			} else if changed {
				updated++
			} else {
				unchanged++
			}
		}
		if len(resp.GetRequests()) < 100 || page >= 100 {
			break
		}
		page++
	}
	if err := s.syncDirectory(ctx); err != nil {
		s.log.WarnContext(ctx, "directory sync failed", "error", err)
	}
	if actor != "" {
		_ = s.store.RecordRequestEvent(ctx, "system", "full_sync", actor, "sync", "full synchronization completed", map[string]any{
			"fetched": fetched, "created": created, "updated": updated, "unchanged": unchanged,
		})
	}
	return &accessv1.SyncAllResponse{
		Fetched: int32(fetched), Created: int32(created), Updated: int32(updated), Unchanged: int32(unchanged),
		SyncedAt: convert.Time(time.Now().UTC()),
	}, nil
}

func (s *Service) upsertFromERP(ctx context.Context, r *domain.AccessRequest) error {
	_, _, err := s.upsertFromERPWithResult(ctx, r)
	return err
}

func (s *Service) upsertFromERPWithResult(ctx context.Context, r *domain.AccessRequest) (bool, bool, error) {
	old, oldErr := s.store.GetRequest(ctx, r.ID)
	created := errors.Is(oldErr, domain.ErrNotFound) || old == nil
	events := make([]store.OutboxEvent, 0, 2)
	if created {
		events = append(events, store.OutboxEvent{
			AggregateType: "access_request", AggregateID: r.ID,
			EventType: "access-request.created", DedupeKey: "created:" + r.ID, Payload: r,
		})
	}
	if (created && r.Status != domain.StatusPending) || (!created && old.Status != r.Status) {
		events = append(events, store.OutboxEvent{
			AggregateType: "access_request", AggregateID: r.ID,
			EventType: "access-request.status-changed", DedupeKey: "status:" + r.ID + ":" + r.Status, Payload: r,
		})
	}
	result, err := s.store.UpsertRequest(ctx, r, events)
	if err != nil {
		return false, false, err
	}
	return result.Created, result.Changed, nil
}

func (s *Service) syncDirectory(ctx context.Context) error {
	userCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	users, err := s.integration.ListErpUsers(userCtx, &accessv1.ListErpUsersRequest{})
	cancel()
	if err != nil {
		return err
	}
	domainUsers := make([]domain.User, 0, len(users.GetUsers()))
	for _, u := range users.GetUsers() {
		domainUsers = append(domainUsers, convert.FromUser(u))
	}
	if err := s.store.UpsertUsers(ctx, domainUsers); err != nil {
		return err
	}

	svcCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	services, err := s.integration.ListErpServices(svcCtx, &accessv1.ListErpServicesRequest{})
	cancel()
	if err != nil {
		return err
	}
	domainServices := make([]domain.Service, 0, len(services.GetServices()))
	for _, svc := range services.GetServices() {
		domainServices = append(domainServices, convert.FromService(svc))
	}
	return s.store.UpsertServices(ctx, domainServices)
}

func (s *Service) Dashboard(ctx context.Context, req *accessv1.DashboardStatsRequest) (*accessv1.DashboardStats, error) {
	if strings.TrimSpace(req.GetViewer()) == "" {
		return nil, status.Error(codes.Unauthenticated, "viewer is required")
	}
	stats, err := s.store.GetDashboardStats(ctx, req.GetViewer(), req.GetRoles())
	if err != nil {
		s.log.ErrorContext(ctx, "dashboard calculation failed", "error", err)
		return nil, status.Error(codes.Internal, "could not calculate dashboard")
	}
	return convert.DashboardStats(stats), nil
}

func (s *Service) Analytics(ctx context.Context, req *accessv1.AnalyticsRequest) (*accessv1.Analytics, error) {
	if strings.TrimSpace(req.GetViewer()) == "" {
		return nil, status.Error(codes.Unauthenticated, "viewer is required")
	}
	analytics, err := s.store.GetAnalytics(ctx, req.GetViewer(), req.GetRoles(), int(req.GetDays()))
	if err != nil {
		s.log.ErrorContext(ctx, "analytics calculation failed", "error", err)
		return nil, status.Error(codes.Internal, "could not calculate analytics")
	}
	return convert.Analytics(analytics), nil
}

func (s *Service) Users(ctx context.Context, req *accessv1.ListUsersRequest) (*accessv1.ListUsersResponse, error) {
	users, total, err := s.store.ListUsers(ctx, req.GetSearch(), req.GetRole(), int(req.GetPage()), int(req.GetPageSize()))
	if err != nil {
		return nil, status.Error(codes.Internal, "could not list users")
	}
	out := make([]*accessv1.User, 0, len(users))
	for i := range users {
		out = append(out, convert.User(&users[i]))
	}
	page := req.GetPage()
	if page < 1 {
		page = 1
	}
	pageSize := req.GetPageSize()
	if pageSize < 1 {
		pageSize = 25
	}
	return &accessv1.ListUsersResponse{Users: out, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *Service) UpsertUser(ctx context.Context, req *accessv1.UpsertUserRequest) (*accessv1.User, error) {
	user := domain.User{
		Name:           strings.ToLower(strings.TrimSpace(req.GetEmail())),
		Email:          strings.ToLower(strings.TrimSpace(req.GetEmail())),
		FullName:       strings.TrimSpace(req.GetFullName()),
		Roles:          req.GetRoles(),
		TelegramUserID: strings.TrimSpace(req.GetTelegramUserId()),
		TelegramChatID: strings.TrimSpace(req.GetTelegramChatId()),
		TelegramLinked: strings.TrimSpace(req.GetTelegramUserId()) != "",
		Enabled:        req.GetEnabled(),
	}
	if user.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "email is required")
	}
	if err := s.store.UpsertUsers(ctx, []domain.User{user}); err != nil {
		return nil, status.Error(codes.Internal, "could not update user projection")
	}
	return convert.User(&user), nil
}

func (s *Service) Services(ctx context.Context) (*accessv1.ListServicesResponse, error) {
	services, err := s.store.ListServices(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not list services")
	}
	out := make([]*accessv1.Service, 0, len(services))
	for i := range services {
		out = append(out, convert.Service(&services[i]))
	}
	return &accessv1.ListServicesResponse{Services: out}, nil
}

func (s *Service) Health(ctx context.Context) error {
	return s.store.Ping(ctx)
}

// ---------------------------------------------------------------------------
// Background workers
// ---------------------------------------------------------------------------
func (s *Service) RunOutbox(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.PublishOutboxOnce(ctx); err != nil {
				s.log.WarnContext(ctx, "outbox publish iteration failed", "error", err)
			}
		}
	}
}

func (s *Service) PublishOutboxOnce(ctx context.Context) error {
	events, err := s.store.ClaimOutboxBatch(ctx, 50, s.workerID)
	if err != nil {
		return err
	}
	for _, event := range events {
		topic := s.topicFor(event.EventType)
		if topic == "" {
			_ = s.store.MarkOutboxError(ctx, event.ID, s.workerID, "unknown event type")
			continue
		}
		var payload any
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			_ = s.store.MarkOutboxError(ctx, event.ID, s.workerID, "invalid payload")
			continue
		}
		if _, err := s.producer.Publish(ctx, topic, event.AggregateID, event.EventType, "request-service", payload); err != nil {
			_ = s.store.MarkOutboxError(ctx, event.ID, s.workerID, err.Error())
			continue
		}
		if err := s.store.MarkOutboxPublished(ctx, event.ID, s.workerID); err != nil {
			s.log.ErrorContext(ctx, "could not mark outbox event published", "event_id", event.ID, "error", err)
		}
	}
	return nil
}

func (s *Service) topicFor(eventType string) string {
	switch eventType {
	case "access-request.created":
		return s.topics.RequestCreated
	case "access-request.status-changed":
		return s.topics.StatusChanged
	default:
		return ""
	}
}

func (s *Service) RunReconciler(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			syncCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
			if _, err := s.SyncAll(syncCtx, "reconciler"); err != nil {
				s.log.WarnContext(ctx, "periodic synchronization failed", "error", err)
			}
			cancel()
			_ = s.store.CleanupIdempotency(ctx)
		}
	}
}

func (s *Service) RunERPChangedConsumer(ctx context.Context, consumer *kafka.Consumer) {
	go func() {
		if err := consumer.Run(ctx, func(handlerCtx context.Context, event kafka.Event) error {
			var payload struct {
				RequestID string `json:"request_id"`
				ID        string `json:"id"`
			}
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				return err
			}
			requestID := payload.RequestID
			if requestID == "" {
				requestID = payload.ID
			}
			if requestID == "" {
				return fmt.Errorf("event has no request id")
			}
			_, err := s.SyncOne(handlerCtx, requestID, "kafka", "system", []string{domain.RoleAdmin})
			return err
		}); err != nil {
			s.log.ErrorContext(ctx, "ERP changed consumer stopped", "error", err)
		}
	}()
}

func hashInput(in domain.CreateInput) string {
	raw, _ := json.Marshal(struct {
		Employee  string   `json:"employee"`
		Approver  string   `json:"approver"`
		Requester string   `json:"requester"`
		Services  []string `json:"services"`
		Reason    string   `json:"reason"`
		Start     string   `json:"start_date"`
		End       string   `json:"end_date"`
	}{in.Employee, in.Approver, in.Requester, in.Services, in.Reason, in.StartDate, in.EndDate})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func grpcStatus(message string, err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	return status.Errorf(codes.Unavailable, "%s: %v", message, err)
}
