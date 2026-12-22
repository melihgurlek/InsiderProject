package domain

import "errors"

// ErrInsufficientBalance is returned when an account cannot cover a debit or transfer.
var ErrInsufficientBalance = errors.New("insufficient balance")

// LedgerRepository moves money.
type LedgerRepository interface {
	// Post applies tx to the balances it names and records it, all or nothing. A nil FromUserID
	// or ToUserID is money entering or leaving the system.
	Post(tx *Transaction) error
}
