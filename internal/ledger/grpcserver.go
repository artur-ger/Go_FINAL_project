package ledger

import (
	"context"

	"github.com/google/uuid"

	ledgerv1 "spendwise/gen/ledger/v1"
	"spendwise/internal/domain"
	"spendwise/internal/platform/grpcx"
)

type GRPCServer struct {
	ledgerv1.UnimplementedLedgerServiceServer
	svc *Service
}

func NewGRPCServer(svc *Service) *GRPCServer {
	return &GRPCServer{svc: svc}
}

func parseUser(id string) (uuid.UUID, error) {
	u, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, domain.ErrInvalidUser
	}
	return u, nil
}

func (s *GRPCServer) CreateTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	uid, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	day, err := domain.ParseDate(req.GetOccurredOn())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	tx, err := s.svc.CreateTransaction(ctx, domain.NewTransaction{
		UserID:      uid,
		AmountCents: req.GetAmountCents(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		OccurredOn:  day,
	})
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	return txProto(tx), nil
}

func (s *GRPCServer) ListTransactions(ctx context.Context, req *ledgerv1.ListTransactionsRequest) (*ledgerv1.ListTransactionsResponse, error) {
	uid, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	items, err := s.svc.ListTransactions(ctx, uid)
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	out := &ledgerv1.ListTransactionsResponse{}
	for _, tx := range items {
		out.Items = append(out.Items, txProto(tx))
	}
	return out, nil
}

func (s *GRPCServer) UpsertBudget(ctx context.Context, req *ledgerv1.UpsertBudgetRequest) (*ledgerv1.Budget, error) {
	uid, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	b, err := s.svc.UpsertBudget(ctx, uid, req.GetCategory(), req.GetLimitCents())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	return budgetProto(b), nil
}

func (s *GRPCServer) ListBudgets(ctx context.Context, req *ledgerv1.ListBudgetsRequest) (*ledgerv1.ListBudgetsResponse, error) {
	uid, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	items, err := s.svc.ListBudgets(ctx, uid)
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	out := &ledgerv1.ListBudgetsResponse{}
	for _, b := range items {
		out.Items = append(out.Items, budgetProto(b))
	}
	return out, nil
}

func (s *GRPCServer) GetSummary(ctx context.Context, req *ledgerv1.GetSummaryRequest) (*ledgerv1.Summary, error) {
	uid, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	sum, err := s.svc.Summary(ctx, uid, req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	out := &ledgerv1.Summary{
		From:            sum.From,
		To:              sum.To,
		TotalSpentCents: sum.TotalSpentCents,
		CacheHit:        sum.CacheHit,
	}
	for _, c := range sum.ByCategory {
		out.ByCategory = append(out.ByCategory, &ledgerv1.CategoryBreakdown{
			Category:          c.Category,
			SpentCents:        c.SpentCents,
			BudgetCents:       c.BudgetCents,
			BudgetUsedPercent: c.BudgetUsedPercent,
		})
	}
	return out, nil
}

func (s *GRPCServer) ExportTransactionsCSV(ctx context.Context, req *ledgerv1.ExportCSVRequest) (*ledgerv1.CSVPayload, error) {
	uid, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	raw, err := s.svc.ExportCSV(ctx, uid)
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	return &ledgerv1.CSVPayload{Content: raw}, nil
}

func (s *GRPCServer) ImportTransactionsCSV(ctx context.Context, req *ledgerv1.ImportCSVRequest) (*ledgerv1.ImportResult, error) {
	uid, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	res, err := s.svc.ImportCSV(ctx, uid, req.GetContent())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	out := &ledgerv1.ImportResult{Imported: int32(res.Imported), Failed: int32(res.Failed)}
	for _, e := range res.Errors {
		out.Errors = append(out.Errors, &ledgerv1.ImportError{Line: int32(e.Line), Message: e.Message})
	}
	return out, nil
}

func (s *GRPCServer) BulkCreateTransactions(ctx context.Context, req *ledgerv1.BulkCreateRequest) (*ledgerv1.BulkCreateResult, error) {
	uid, err := parseUser(req.GetUserId())
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	var items []domain.NewTransaction
	for _, it := range req.GetItems() {
		day, err := domain.ParseDate(it.GetOccurredOn())
		if err != nil {
			items = append(items, domain.NewTransaction{AmountCents: it.GetAmountCents(), Category: it.GetCategory(), Description: it.GetDescription()})
			continue
		}
		items = append(items, domain.NewTransaction{
			AmountCents: it.GetAmountCents(),
			Category:    it.GetCategory(),
			Description: it.GetDescription(),
			OccurredOn:  day,
		})
	}
	res, err := s.svc.BulkCreate(ctx, uid, items)
	if err != nil {
		return nil, grpcx.FromDomain(err)
	}
	out := &ledgerv1.BulkCreateResult{Created: int32(res.Created), Failed: int32(res.Failed)}
	for _, e := range res.Errors {
		out.Errors = append(out.Errors, &ledgerv1.BulkError{Index: int32(e.Index), Message: e.Message})
	}
	return out, nil
}

func txProto(tx domain.Transaction) *ledgerv1.Transaction {
	return &ledgerv1.Transaction{
		Id:          tx.ID.String(),
		UserId:      tx.UserID.String(),
		AmountCents: tx.AmountCents,
		Category:    tx.Category,
		Description: tx.Description,
		OccurredOn:  domain.FormatDate(tx.OccurredOn),
		CreatedAt:   tx.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func budgetProto(b domain.Budget) *ledgerv1.Budget {
	return &ledgerv1.Budget{
		Id:         b.ID.String(),
		UserId:     b.UserID.String(),
		Category:   b.Category,
		LimitCents: b.LimitCents,
		UpdatedAt:  b.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}
