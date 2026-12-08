package integration

import (
	"context"
	"errors"
	"net/http"
	"time"

	accessv1 "github.com/accessflow/access-management/backend/integration-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/convert"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/erpnext"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GRPCServer struct {
	accessv1.UnimplementedIntegrationServiceServer
	svc *Service
}

func NewGRPCServer(svc *Service) *GRPCServer { return &GRPCServer{svc: svc} }

func (s *GRPCServer) Authenticate(ctx context.Context, req *accessv1.AuthenticateRequest) (*accessv1.AuthenticateResponse, error) {
	user, err := s.svc.Authenticate(ctx, req.GetUsername(), req.GetPassword())
	if err != nil {
		return nil, mapIntegrationError(err)
	}
	return &accessv1.AuthenticateResponse{User: convert.User(&user), Message: "ok"}, nil
}

func (s *GRPCServer) CreateErpAccessRequest(ctx context.Context, req *accessv1.CreateErpAccessRequestRequest) (*accessv1.ErpAccessRequest, error) {
	in := domain.CreateInput{
		Employee: req.GetEmployee(), Approver: req.GetApprover(), Requester: req.GetRequester(),
		Services: req.GetServices(), Reason: req.GetReason(), StartDate: req.GetStartDate(),
		EndDate: req.GetEndDate(), IdempotencyKey: req.GetIdempotencyKey(),
	}
	request, linked, err := s.svc.CreateAccessRequest(ctx, in)
	if err != nil {
		return nil, mapIntegrationError(err)
	}
	return &accessv1.ErpAccessRequest{Request: convert.AccessRequest(&request), TelegramLinked: linked}, nil
}

func (s *GRPCServer) GetErpAccessRequest(ctx context.Context, req *accessv1.GetErpAccessRequestRequest) (*accessv1.ErpAccessRequest, error) {
	request, err := s.svc.GetAccessRequest(ctx, req.GetRequestId())
	if err != nil {
		return nil, mapIntegrationError(err)
	}
	return &accessv1.ErpAccessRequest{Request: convert.AccessRequest(&request), TelegramLinked: request.TelegramLinked}, nil
}

func (s *GRPCServer) ListErpAccessRequests(ctx context.Context, req *accessv1.ListErpAccessRequestsRequest) (*accessv1.ListErpAccessRequestsResponse, error) {
	requests, total, err := s.svc.ListAccessRequests(ctx, req)
	if err != nil {
		return nil, mapIntegrationError(err)
	}
	out := make([]*accessv1.AccessRequest, 0, len(requests))
	for i := range requests {
		out = append(out, convert.AccessRequest(&requests[i]))
	}
	return &accessv1.ListErpAccessRequestsResponse{Requests: out, Total: total}, nil
}

func (s *GRPCServer) ListErpUsers(ctx context.Context, req *accessv1.ListErpUsersRequest) (*accessv1.ListErpUsersResponse, error) {
	users, err := s.svc.ListUsers(ctx, req.GetSearch())
	if err != nil {
		return nil, mapIntegrationError(err)
	}
	out := make([]*accessv1.User, 0, len(users))
	for i := range users {
		out = append(out, convert.User(&users[i]))
	}
	return &accessv1.ListErpUsersResponse{Users: out}, nil
}

func (s *GRPCServer) UpsertUser(ctx context.Context, req *accessv1.UpsertUserRequest) (*accessv1.UpsertUserResponse, error) {
	user, err := s.svc.UpsertUser(ctx, req)
	if err != nil {
		return nil, mapIntegrationError(err)
	}
	return &accessv1.UpsertUserResponse{User: convert.User(&user)}, nil
}

func (s *GRPCServer) ListErpServices(ctx context.Context, req *accessv1.ListErpServicesRequest) (*accessv1.ListErpServicesResponse, error) {
	services, err := s.svc.ListServices(ctx)
	if err != nil {
		return nil, mapIntegrationError(err)
	}
	out := make([]*accessv1.Service, 0, len(services))
	for i := range services {
		out = append(out, convert.Service(&services[i]))
	}
	return &accessv1.ListErpServicesResponse{Services: out}, nil
}

func (s *GRPCServer) Health(ctx context.Context, req *accessv1.HealthRequest) (*accessv1.HealthResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if err := s.svc.store.Ping(ctx); err != nil {
		return &accessv1.HealthResponse{Status: "degraded", Service: "integration-service", Detail: err.Error()}, nil
	}
	if err := s.svc.erp.Ping(ctx); err != nil {
		return &accessv1.HealthResponse{Status: "degraded", Service: "integration-service", Detail: "erpnext: " + err.Error()}, nil
	}
	return &accessv1.HealthResponse{Status: "ok", Service: "integration-service", Version: "1.0.0"}, nil
}

func mapIntegrationError(err error) error {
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
	var apiErr *erpnext.APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden:
			return status.Error(codes.Unauthenticated, apiErr.Message)
		case apiErr.Status == http.StatusNotFound:
			return status.Error(codes.NotFound, apiErr.Message)
		case apiErr.Status == http.StatusConflict:
			return status.Error(codes.Aborted, apiErr.Message)
		case apiErr.Status >= 500:
			return status.Error(codes.Unavailable, apiErr.Message)
		default:
			return status.Error(codes.InvalidArgument, apiErr.Message)
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "ERPNext request timed out")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	default:
		return status.Error(codes.Unavailable, "ERPNext is unavailable")
	}
}
