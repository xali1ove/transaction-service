package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"transaction-service/internal/domain"
)

// Repository — интерфейс для работы с хранилищем.
//
// Ключевая идея паттерна Repository:
//   - service знает только этот интерфейс
//   - service НЕ знает что под ним PostgreSQL, MySQL или in-memory
//   - это позволяет легко подменить реализацию в тестах (mock)
//
// Интерфейс определяется там, где он используется — в пакете repository,
// который импортирует service. Это идиома Go: "accept interfaces, return structs".
type Repository interface {
	// WithTx выполняет функцию внутри SQL транзакции.
	// Если fn вернёт ошибку — автоматически делает ROLLBACK.
	// Если fn вернёт nil — делает COMMIT.
	WithTx(ctx context.Context, fn func(tx pgx.Tx) error) error

	// GetBalanceForUpdate читает баланс клиента с блокировкой строки (SELECT FOR UPDATE).
	// Должна вызываться внутри транзакции (WithTx).
	GetBalanceForUpdate(ctx context.Context, tx pgx.Tx, clientID int64) (float64, error)

	// UpdateBalance обновляет баланс клиента.
	// Должна вызываться внутри транзакции (WithTx).
	UpdateBalance(ctx context.Context, tx pgx.Tx, clientID int64, newBalance float64) error

	// CreateTransaction создаёт запись транзакции с указанным статусом.
	CreateTransaction(ctx context.Context, tx pgx.Tx, clientID int64, amount float64, status domain.TransactionStatus) (int64, error)

	// UpdateTransactionStatus меняет статус транзакции.
	UpdateTransactionStatus(ctx context.Context, tx pgx.Tx, txID int64, status domain.TransactionStatus) error

	// RecoverPendingTransactions помечает все pending транзакции как failed.
	// Вызывается при старте сервера для восстановления после краша.
	RecoverPendingTransactions(ctx context.Context) (int64, error)

	// GetClient возвращает клиента по ID.
	GetClient(ctx context.Context, clientID int64) (*domain.Client, error)

	// GetTransactionHistory возвращает последние транзакции клиента.
	GetTransactionHistory(ctx context.Context, clientID int64, limit int) ([]domain.Transaction, error)
}
