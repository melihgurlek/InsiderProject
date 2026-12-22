package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/melihgurlek/backend-path/internal/domain"
)

func TestTransactionLimits(t *testing.T) {
	const userID = 5551
	pool := getTestConn(t)
	defer pool.Close()
	ctx := context.Background()
	repo := NewTransactionLimitPostgresRepository(pool)

	tests := []struct {
		name    string
		rule    domain.TransactionLimitRule
		allowed []domain.Money
		refused domain.Money
	}{
		{"per transaction", domain.TransactionLimitRule{RuleType: domain.RuleMaxPerTransaction, LimitAmount: 10 * domain.Unit}, []domain.Money{10 * domain.Unit}, 10*domain.Unit + 1},
		{"daily total", domain.TransactionLimitRule{RuleType: domain.RuleDailyTotal, LimitAmount: 30, Window: 24 * time.Hour}, []domain.Money{10, 20}, 1},
		{"count", domain.TransactionLimitRule{RuleType: domain.RuleTxCount, LimitAmount: 2 * domain.Unit, Window: time.Hour}, []domain.Money{1, 1}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clean := func() {
				pool.Exec(ctx, "DELETE FROM transaction_limit_rules WHERE user_id = $1", userID)
				pool.Exec(ctx, "DELETE FROM user_transactions WHERE user_id = $1", userID)
			}
			clean()
			defer clean()

			rule := tc.rule
			rule.ID, rule.UserID, rule.Currency, rule.Active = uuid.NewString(), userID, "USD", true
			if _, err := repo.AddRule(ctx, rule); err != nil {
				t.Fatal(err)
			}
			for _, amount := range tc.allowed {
				if err := repo.CheckAndRecordTransaction(ctx, userID, amount, "USD", time.Now()); err != nil {
					t.Fatalf("%s should be allowed: %v", amount, err)
				}
			}
			if err := repo.CheckAndRecordTransaction(ctx, userID, tc.refused, "USD", time.Now()); err == nil {
				t.Fatalf("%s should be refused", tc.refused)
			}
		})
	}
}
