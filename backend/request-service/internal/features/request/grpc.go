package request

import (
	"context"
	"errors"
	"time"

	accessv1 "github.com/accessflow/access-management/backend/request-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/request-service/internal/core/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GRPCServer struct {
	accessv1.UnimplementedRequestServiceServer
	svc *Service
}

func NewGRPCServer(svc *Service) *GRPCServer { return &GRPCServer{svc: svc} }

func (s *GRPCServer) CreateAccessRequest(ctx context.Context, req *accessv1.CreateAccessRequestRequest) (*accessv1.CreateAccessRequestResponse, error) {
	resp, err := s.svc.Create(ctx, req)
	return resp, mapError(err)
}

func (s *GRPCServer) GetAccessRequest(ctx context.Context, req *accessv1.GetAccessRequestRequest) (*accessv1.AccessRequest, error) {
	resp, err := s.svc.Get(ctx, req)
	return resp, mapError(err)
}

func (s *GRPCServer) ListAccessRequests(ctx context.Context, req *accessv1.ListAccessRequestsRequest) (*accessv1.ListAccessRequestsResponse, error) {
	resp, err := s.svc.List(ctx, req)
	return resp, mapError(err)
}

func (s *GRPCServer) SyncAccessRequest(ctx context.Context, req *accessv1.SyncAccessRequestRequest) (*accessv1.SyncAccessRequestResponse, error) {
	resp, err := s.svc.SyncOne(ctx, req.GetRequestId(), req.GetActor(), req.GetViewer(), req.GetRoles())
	return resp, mapError(err)
}

func (s *GRPCServer) SyncAll(ctx context.Context, req *accessv1.SyncAllRequest) (*accessv1.SyncAllResponse, error) {
	resp, err := s.svc.SyncAll(ctx, req.GetActor())
	return resp, mapError(err)
}

func (s *GRPCServer) GetDashboardStats(ctx context.Context, req *accessv1.DashboardStatsRequest) (*accessv1.DashboardStats, error) {
	resp, err := s.svc.Dashboard(ctx, req)
	return resp, mapError(err)
}

func (s *GRPCServer) GetAnalytics(ctx context.Context, req *accessv1.AnalyticsRequest) (*accessv1.Analytics, error) {
	resp, err := s.svc.Analytics(ctx, req)
	return resp, mapError(err)
}

func (s *GRPCServer) ListUsers(ctx context.Context, req *accessv1.ListUsersRequest) (*accessv1.ListUsersResponse, error) {
	resp, err := s.svc.Users(ctx, req)
	return resp, mapError(err)
}

func (s *GRPCServer) UpsertUser(ctx context.Context, req *accessv1.UpsertUserRequest) (*accessv1.UpsertUserResponse, error) {
	user, err := s.svc.UpsertUser(ctx, req)
	if err != nil {
		return nil, mapError(err)
	}
	return &accessv1.UpsertUserResponse{User: user}, nil
}

func (s *GRPCServer) ListServices(ctx context.Context, req *accessv1.ListServicesRequest) (*accessv1.ListServicesResponse, error) {
	resp, err := s.svc.Services(ctx)
	return resp, mapError(err)
}

func (s *GRPCServer) Health(ctx context.Context, req *accessv1.HealthRequest) (*accessv1.HealthResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := s.svc.Health(ctx); err != nil {
		return &accessv1.HealthResponse{Status: "degraded", Service: "request-service", Detail: err.Error()}, nil
	}
	return &accessv1.HealthResponse{Status: "ok", Service: "request-service", Version: "1.0.0"}, nil
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	var validation *domain.ValidationError
	if errors.As(err, &validation) {
		return status.Error(codes.InvalidArgument, validation.Error())
	}
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, domain.ErrForbidden):
		return status.Error(codes.PermissionDenied, "forbidden")
	case errors.Is(err, domain.ErrConflict):
		return status.Error(codes.Aborted, "conflict")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "request timed out")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
