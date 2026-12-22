package domain

import "context"

// TransactionService defines business logic for transactions.
type TransactionService interface {
	Credit(userID int, amount Money) error
	Debit(userID int, amount Money) error
	Transfer(fromUserID, toUserID int, amount Money) error
	GetTransaction(id int) (*Transaction, error)
	ListUserTransactions(userID int) ([]*Transaction, error)
	ListAllTransactions(ctx context.Context, limit int, offset int) ([]*Transaction, error)
}
