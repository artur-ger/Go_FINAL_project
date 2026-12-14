package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "spendwise/gen/auth/v1"
	ledgerv1 "spendwise/gen/ledger/v1"
	"spendwise/internal/platform/jwtx"
)

type ledgerStub struct {
	create func(ctx context.Context, in *ledgerv1.CreateTransactionRequest, opts ...grpc.CallOption) (*ledgerv1.Transaction, error)
	list   func(ctx context.Context, in *ledgerv1.ListTransactionsRequest, opts ...grpc.CallOption) (*ledgerv1.ListTransactionsResponse, error)
}

func (l ledgerStub) CreateTransaction(ctx context.Context, in *ledgerv1.CreateTransactionRequest, opts ...grpc.CallOption) (*ledgerv1.Transaction, error) {
	return l.create(ctx, in, opts...)
}
func (l ledgerStub) ListTransactions(ctx context.Context, in *ledgerv1.ListTransactionsRequest, opts ...grpc.CallOption) (*ledgerv1.ListTransactionsResponse, error) {
	if l.list != nil {
		return l.list(ctx, in, opts...)
	}
	return &ledgerv1.ListTransactionsResponse{}, nil
}
func (l ledgerStub) UpsertBudget(context.Context, *ledgerv1.UpsertBudgetRequest, ...grpc.CallOption) (*ledgerv1.Budget, error) {
	return nil, status.Error(codes.Unimplemented, "no")
}
func (l ledgerStub) ListBudgets(context.Context, *ledgerv1.ListBudgetsRequest, ...grpc.CallOption) (*ledgerv1.ListBudgetsResponse, error) {
	return &ledgerv1.ListBudgetsResponse{}, nil
}
func (l ledgerStub) GetSummary(context.Context, *ledgerv1.GetSummaryRequest, ...grpc.CallOption) (*ledgerv1.Summary, error) {
	return &ledgerv1.Summary{}, nil
}
func (l ledgerStub) ExportTransactionsCSV(context.Context, *ledgerv1.ExportCSVRequest, ...grpc.CallOption) (*ledgerv1.CSVPayload, error) {
	return &ledgerv1.CSVPayload{Content: []byte("id\n")}, nil
}
func (l ledgerStub) ImportTransactionsCSV(context.Context, *ledgerv1.ImportCSVRequest, ...grpc.CallOption) (*ledgerv1.ImportResult, error) {
	return &ledgerv1.ImportResult{}, nil
}
func (l ledgerStub) BulkCreateTransactions(context.Context, *ledgerv1.BulkCreateRequest, ...grpc.CallOption) (*ledgerv1.BulkCreateResult, error) {
	return &ledgerv1.BulkCreateResult{}, nil
}

type authStub struct{}

func (authStub) Register(context.Context, *authv1.RegisterRequest, ...grpc.CallOption) (*authv1.AuthResponse, error) {
	return &authv1.AuthResponse{AccessToken: "t", TokenType: "Bearer", ExpiresIn: 1, UserId: "u", Email: "a@b.c"}, nil
}
func (authStub) Login(context.Context, *authv1.LoginRequest, ...grpc.CallOption) (*authv1.AuthResponse, error) {
	return &authv1.AuthResponse{AccessToken: "t", TokenType: "Bearer"}, nil
}

func token(t *testing.T) string {
	t.Helper()
	tok, err := jwtx.Sign([]byte("test-secret"), "11111111-1111-1111-1111-111111111111", "a@b.c", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestPing(t *testing.T) {
	s := New(authStub{}, ledgerStub{}, "test-secret")
	rr := httptest.NewRecorder()
	s.Router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if rr.Code != 200 {
		t.Fatalf("status %d", rr.Code)
	}
}

func TestProtectedWithoutToken(t *testing.T) {
	s := New(authStub{}, ledgerStub{}, "test-secret")
	rr := httptest.NewRecorder()
	s.Router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/transactions", nil))
	if rr.Code != 401 {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
}

func TestCreateTransactionValidation(t *testing.T) {
	s := New(authStub{}, ledgerStub{}, "test-secret")
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/transactions", bytes.NewBufferString(`{"amount":0,"category":"food","date":"2026-01-01"}`))
	req.Header.Set("Authorization", "Bearer "+token(t))
	req.Header.Set("Content-Type", "application/json")
	s.Router.ServeHTTP(rr, req)
	if rr.Code != 400 {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
}

func TestCreateTransactionSuccessAndConflict(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		grpc   error
		want   int
		create bool
	}{
		{name: "created", create: true, want: 201},
		{name: "budget exceeded", grpc: status.Error(codes.FailedPrecondition, "transaction exceeds category budget"), want: 409},
		{name: "internal", grpc: status.Error(codes.Internal, "boom"), want: 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := ledgerStub{create: func(ctx context.Context, in *ledgerv1.CreateTransactionRequest, opts ...grpc.CallOption) (*ledgerv1.Transaction, error) {
				if tc.grpc != nil {
					return nil, tc.grpc
				}
				return &ledgerv1.Transaction{Id: "1", AmountCents: in.AmountCents, Category: in.Category, OccurredOn: in.OccurredOn}, nil
			}}
			s := New(authStub{}, stub, "test-secret")
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/transactions", bytes.NewBufferString(`{"amount":10.5,"category":"food","date":"2026-01-01"}`))
			req.Header.Set("Authorization", "Bearer "+token(t))
			s.Router.ServeHTTP(rr, req)
			if rr.Code != tc.want {
				t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
			}
			var body map[string]any
			_ = json.Unmarshal(rr.Body.Bytes(), &body)
			if tc.want >= 400 {
				if _, ok := body["error"]; !ok {
					t.Fatalf("expected error envelope: %s", rr.Body.String())
				}
			}
		})
	}
}
