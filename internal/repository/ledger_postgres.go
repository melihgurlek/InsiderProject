package repository

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/melihgurlek/backend-path/internal/domain"
)

// LedgerPostgresRepository implements domain.LedgerRepository using PostgreSQL.
type LedgerPostgresRepository struct {
	pool *pgxpool.Pool
}

// NewLedgerPostgresRepository creates a new LedgerPostgresRepository.
func NewLedgerPostgresRepository(pool *pgxpool.Pool) *LedgerPostgresRepository {
	return &LedgerPostgresRepository{pool: pool}
}

// Post updates the balances and writes the transaction row in one database transaction.
//
// Balances are read only after their rows are locked, so two posts on one account cannot both act
// on the same old balance. Rows are always locked in user ID order: without that, A->B and B->A at
// the same moment would each hold one row and wait for the other.
func (r *LedgerPostgresRepository) Post(t *domain.Transaction) error {
	if err := t.Validate(); err != nil {
		return err
	}
	ctx := context.Background()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var ids []int
		for _, id := range []*int{t.FromUserID, t.ToUserID} {
			if id != nil {
				ids = append(ids, *id)
			}
		}
		slices.Sort(ids)

		// A first transaction needs a row to lock.
		for _, id := range ids {
			if _, err := tx.Exec(ctx, `INSERT INTO balances (user_id, amount) VALUES ($1, 0) ON CONFLICT (user_id) DO NOTHING`, id); err != nil {
				return err
			}
		}

		balances := make(map[int]domain.Money, len(ids))
		for _, id := range ids {
			var amount domain.Money
			if err := tx.QueryRow(ctx, `SELECT amount FROM balances WHERE user_id = $1 FOR UPDATE`, id).Scan(&amount); err != nil {
				return err
			}
			balances[id] = amount
		}

		if t.FromUserID != nil {
			if balances[*t.FromUserID] < t.Amount {
				return domain.ErrInsufficientBalance
			}
			balances[*t.FromUserID] -= t.Amount
		}
		if t.ToUserID != nil {
			sum, err := balances[*t.ToUserID].Add(t.Amount)
			if err != nil {
				return err
			}
			balances[*t.ToUserID] = sum
		}

		for _, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE balances SET amount = $1, last_updated_at = NOW() WHERE user_id = $2`, balances[id], id); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `INSERT INTO transactions (from_user_id, to_user_id, amount, type, status, created_at)
			VALUES ($1, $2, $3, $4, $5, NOW()) RETURNING id, created_at`,
			t.FromUserID, t.ToUserID, t.Amount, t.Type, t.Status,
		).Scan(&t.ID, &t.CreatedAt)
	})
}
