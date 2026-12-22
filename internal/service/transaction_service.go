package service

import (
	"context"
	"errors"

	"github.com/melihgurlek/backend-path/internal/domain"
	"github.com/melihgurlek/backend-path/pkg/metrics"
)

// TransactionServiceImpl implements domain.TransactionService.
type TransactionServiceImpl struct {
	txRepo domain.TransactionRepository
	ledger domain.LedgerRepository
}

// NewTransactionService creates a new TransactionServiceImpl.
func NewTransactionService(txRepo domain.TransactionRepository, ledger domain.LedgerRepository) *TransactionServiceImpl {
	return &TransactionServiceImpl{txRepo: txRepo, ledger: ledger}
}

// recordTransactionMetrics is a helper function to avoid repetition.
func (s *TransactionServiceImpl) recordTransactionMetrics(txType string, amount float64, success bool) {
	status := "failed"
	if success {
		status = "success"
	}
	metrics.TransactionCount.WithLabelValues(txType, status).Inc()
	metrics.TransactionVolume.WithLabelValues(txType, status).Add(amount)
	metrics.AverageTransactionAmount.WithLabelValues(txType).Observe(amount)
}

// post records a completed transaction through the ledger and counts it either way.
func (s *TransactionServiceImpl) post(txType string, from, to *int, amount domain.Money) error {
	if amount <= 0 {
		return errors.New("amount must be positive")
	}
	err := s.ledger.Post(&domain.Transaction{
		FromUserID: from,
		ToUserID:   to,
		Amount:     amount,
		Type:       txType,
		Status:     "completed",
	})
	s.recordTransactionMetrics(txType, amount.Float64(), err == nil)
	return err
}

// Credit adds amount to a user's balance and records a transaction.
func (s *TransactionServiceImpl) Credit(userID int, amount domain.Money) error {
	return s.post("credit", nil, &userID, amount)
}

// Debit subtracts amount from a user's balance and records a transaction.
func (s *TransactionServiceImpl) Debit(userID int, amount domain.Money) error {
	return s.post("debit", &userID, nil, amount)
}

// Transfer moves amount from one user to another, updating both balances and recording a transaction.
func (s *TransactionServiceImpl) Transfer(fromUserID, toUserID int, amount domain.Money) error {
	if fromUserID == toUserID {
		return errors.New("cannot transfer to self")
	}
	return s.post("transfer", &fromUserID, &toUserID, amount)
}

// GetTransaction returns a transaction by ID.
func (s *TransactionServiceImpl) GetTransaction(id int) (*domain.Transaction, error) {
	return s.txRepo.GetByID(id)
}

// ListUserTransactions returns all transactions for a user.
func (s *TransactionServiceImpl) ListUserTransactions(userID int) ([]*domain.Transaction, error) {
	return s.txRepo.ListByUser(userID)
}

// ListAllTransactions returns all transactions.
func (s *TransactionServiceImpl) ListAllTransactions(ctx context.Context, limit int, offset int) ([]*domain.Transaction, error) {
	return s.txRepo.ListAll(ctx, limit, offset)
}
