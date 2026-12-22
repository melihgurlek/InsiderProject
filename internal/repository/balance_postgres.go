package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/melihgurlek/backend-path/internal/domain"
)

type BalancePostgresRepository struct {
	pool *pgxpool.Pool
}

func NewBalancePostgresRepository(pool *pgxpool.Pool) *BalancePostgresRepository {
	return &BalancePostgresRepository{pool: pool}
}

func (r *BalancePostgresRepository) Create(balance *domain.Balance) error {
	_, err := r.pool.Exec(context.Background(), "INSERT INTO balances (user_id, amount, last_updated_at) VALUES ($1, $2, $3)", balance.UserID, balance.Amount, balance.LastUpdatedAt)
	return err
}

func (r *BalancePostgresRepository) GetByUserID(userID int) (*domain.Balance, error) {
	balance := &domain.Balance{}
	query := `SELECT user_id, amount, last_updated_at FROM balances WHERE user_id = $1`
	err := r.pool.QueryRow(context.Background(), query, userID).Scan(&balance.UserID, &balance.Amount, &balance.LastUpdatedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return balance, nil
}

// GetHistoricalBalances calculates balance history from transaction data
func (r *BalancePostgresRepository) GetHistoricalBalance(userID int, limit int) ([]*domain.Balance, error) {
	// One row per day, newest first, over the last 30 days. The running total starts from the
	// first transaction ever, not the first in the window, and days without one carry it over.
	query := `
		WITH daily AS (
			SELECT
				created_at::date AS day,
				SUM(CASE WHEN to_user_id = $1 THEN amount ELSE -amount END) AS change
			FROM transactions
			WHERE (to_user_id = $1 OR from_user_id = $1) AND status = 'completed'
			GROUP BY 1
		),
		days AS (
			SELECT generate_series(MIN(day), GREATEST(MAX(day), CURRENT_DATE), INTERVAL '1 day')::date AS day
			FROM daily
		)
		SELECT $1::integer, amount, day
		FROM (
			SELECT days.day, SUM(COALESCE(daily.change, 0)) OVER (ORDER BY days.day) AS amount
			FROM days LEFT JOIN daily USING (day)
		) history
		WHERE day >= CURRENT_DATE - 30
		ORDER BY day DESC
		LIMIT $2
	`

	rows, err := r.pool.Query(context.Background(), query, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var balances []*domain.Balance
	for rows.Next() {
		balance := &domain.Balance{}
		err := rows.Scan(&balance.UserID, &balance.Amount, &balance.LastUpdatedAt)
		if err != nil {
			return nil, err
		}
		balances = append(balances, balance)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return balances, nil
}

// GetBalanceAtTime calculates the balance at a specific point in time from transaction history
func (r *BalancePostgresRepository) GetBalanceAtTime(userID int, timestamp time.Time) (*domain.Balance, error) {
	query := `
		SELECT 
			$1::integer as user_id,
			COALESCE(SUM(CASE 
				WHEN to_user_id = $1 AND type IN ('credit', 'transfer') THEN amount
				WHEN from_user_id = $1 AND type IN ('debit', 'transfer') THEN -amount
				ELSE 0 
			END), 0) as amount,
			$2::timestamp as last_updated_at
		FROM transactions 
		WHERE (to_user_id = $1 OR from_user_id = $1) 
			AND status = 'completed'
			AND created_at <= $2
	`

	balance := &domain.Balance{}
	err := r.pool.QueryRow(context.Background(), query, userID, timestamp).Scan(
		&balance.UserID, &balance.Amount, &balance.LastUpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// No transactions found, return zero balance
			return &domain.Balance{
				UserID:        userID,
				Amount:        0,
				LastUpdatedAt: timestamp,
			}, nil
		}
		return nil, err
	}

	return balance, nil
}

func (r *BalancePostgresRepository) GetCurrentBalance(userID int) (*domain.Balance, error) {
	query := `
		SELECT 
			$1::integer as user_id,
			COALESCE(SUM(CASE 
				WHEN to_user_id = $1 AND type IN ('credit', 'transfer') THEN amount
				WHEN from_user_id = $1 AND type IN ('debit', 'transfer') THEN -amount
				ELSE 0 
			END), 0) as amount,
			NOW()::timestamp as last_updated_at
		FROM transactions 
		WHERE (to_user_id = $1 OR from_user_id = $1) 
			AND status = 'completed'
	`

	balance := &domain.Balance{}
	err := r.pool.QueryRow(context.Background(), query, userID).Scan(
		&balance.UserID, &balance.Amount, &balance.LastUpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return balance, nil
}
