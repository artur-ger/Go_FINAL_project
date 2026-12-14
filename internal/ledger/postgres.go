package ledger

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"spendwise/internal/domain"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (p *Postgres) Create(ctx context.Context, tx domain.Transaction) error {
	_, err := p.pool.Exec(ctx, `
		INSERT INTO transactions (id, user_id, amount_cents, category, description, occurred_on, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, tx.ID, tx.UserID, tx.AmountCents, tx.Category, tx.Description, tx.OccurredOn, tx.CreatedAt)
	return err
}

func (p *Postgres) ListTransactions(ctx context.Context, userID uuid.UUID) ([]domain.Transaction, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, user_id, amount_cents, category, description, occurred_on, created_at
		FROM transactions WHERE user_id = $1
		ORDER BY occurred_on DESC, created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Transaction
	for rows.Next() {
		var tx domain.Transaction
		if err := rows.Scan(&tx.ID, &tx.UserID, &tx.AmountCents, &tx.Category, &tx.Description, &tx.OccurredOn, &tx.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, tx)
	}
	return out, rows.Err()
}

func (p *Postgres) SumByCategory(ctx context.Context, userID uuid.UUID, from, to time.Time) (map[string]int64, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT category, COALESCE(SUM(amount_cents), 0)
		FROM transactions
		WHERE user_id = $1 AND occurred_on >= $2 AND occurred_on <= $3
		GROUP BY category
	`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var cat string
		var sum int64
		if err := rows.Scan(&cat, &sum); err != nil {
			return nil, err
		}
		out[cat] = sum
	}
	return out, rows.Err()
}

func (p *Postgres) Upsert(ctx context.Context, b domain.Budget) (domain.Budget, error) {
	row := p.pool.QueryRow(ctx, `
		INSERT INTO budgets (id, user_id, category, limit_cents, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, category)
		DO UPDATE SET limit_cents = EXCLUDED.limit_cents, updated_at = EXCLUDED.updated_at
		RETURNING id, user_id, category, limit_cents, updated_at
	`, b.ID, b.UserID, b.Category, b.LimitCents, b.UpdatedAt)
	var out domain.Budget
	if err := row.Scan(&out.ID, &out.UserID, &out.Category, &out.LimitCents, &out.UpdatedAt); err != nil {
		return domain.Budget{}, err
	}
	return out, nil
}

func (p *Postgres) ListBudgets(ctx context.Context, userID uuid.UUID) ([]domain.Budget, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, user_id, category, limit_cents, updated_at
		FROM budgets WHERE user_id = $1 ORDER BY category
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Budget
	for rows.Next() {
		var b domain.Budget
		if err := rows.Scan(&b.ID, &b.UserID, &b.Category, &b.LimitCents, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (p *Postgres) GetByCategory(ctx context.Context, userID uuid.UUID, category string) (domain.Budget, bool, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id, user_id, category, limit_cents, updated_at
		FROM budgets WHERE user_id = $1 AND category = $2
	`, userID, category)
	var b domain.Budget
	if err := row.Scan(&b.ID, &b.UserID, &b.Category, &b.LimitCents, &b.UpdatedAt); err != nil {
		if err == pgx.ErrNoRows || err == sql.ErrNoRows {
			return domain.Budget{}, false, nil
		}
		return domain.Budget{}, false, err
	}
	return b, true, nil
}
