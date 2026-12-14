package auth

import (
	"context"

	authv1 "spendwise/gen/auth/v1"
	"spendwise/internal/platform/grpcx"
)

type GRPCServer struct {
	authv1.UnimplementedAuthServiceServer
	svc *Service
}

func NewGRPCServer(svc *Service) *GRPCServer {
	return &GRPCServer{svc: svc}
}

func (s *GRPCServer) Register(ctx context.Context, req *authv1.RegisterRequest) (*authv1.AuthResponse, error) {
	tok, err := s.svc.Register(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	return toProto(tok), nil
}

func (s *GRPCServer) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.AuthResponse, error) {
	tok, err := s.svc.Login(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	return toProto(tok), nil
}

func toProto(t Tokens) *authv1.AuthResponse {
	return &authv1.AuthResponse{
		AccessToken: t.AccessToken,
		TokenType:   t.TokenType,
		ExpiresIn:   t.ExpiresIn,
		UserId:      t.UserID.String(),
		Email:       t.Email,
	}
}
