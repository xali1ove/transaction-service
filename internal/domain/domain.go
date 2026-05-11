package domain

import (
	"errors"
	"time"
)

// Sentinel errors — именованные ошибки, которые можно сравнивать через errors.Is().
// Определяем их в domain, потому что они — часть бизнес-логики, а не HTTP или БД.
var (
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrClientNotFound    = errors.New("client not found")
)

// TransactionStatus — статус транзакции.
// Используем именованный тип (не просто string) чтобы компилятор помогал избежать опечаток.
type TransactionStatus string

const (
	StatusPending TransactionStatus = "pending"
	StatusDone    TransactionStatus = "done"
	StatusFailed  TransactionStatus = "failed"
)

// Client — клиент в системе
type Client struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Balance float64 `json:"balance"`
}

// Transaction — запись о транзакции
type Transaction struct {
	ID        int64             `json:"id"`
	ClientID  int64             `json:"client_id"`
	Amount    float64           `json:"amount"` // + пополнение, - списание
	Status    TransactionStatus `json:"status"`
	CreatedAt time.Time         `json:"created_at"`
}

// TransactionRequest — входные данные для транзакции
type TransactionRequest struct {
	ClientID int64   `json:"client_id"`
	Amount   float64 `json:"amount"`
}

// Validate проверяет корректность запроса.
// Валидация — часть бизнес-логики, поэтому живёт в domain, а не в handler.
func (r TransactionRequest) Validate() error {
	if r.ClientID <= 0 {
		return errors.New("client_id must be positive")
	}
	if r.Amount == 0 {
		return errors.New("amount must not be zero")
	}
	return nil
}

// TransactionResult — результат выполненной транзакции
type TransactionResult struct {
	TransactionID int64             `json:"transaction_id"`
	ClientID      int64             `json:"client_id"`
	NewBalance    float64           `json:"new_balance"`
	Status        TransactionStatus `json:"status"`
}
