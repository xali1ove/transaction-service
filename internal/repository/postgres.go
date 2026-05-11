package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"transaction-service/internal/domain"
)

// PostgresRepository — реализация Repository поверх PostgreSQL.
// service видит только интерфейс Repository, не знает про этот тип.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgres создаёт новый PostgresRepository и проверяет соединение.
// Возвращает интерфейс Repository, а не конкретный *PostgresRepository —
// это гарантирует что снаружи никто не привяжется к конкретной реализации.
func NewPostgres(ctx context.Context, dsn string) (Repository, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return &PostgresRepository{pool: pool}, nil
}

// WithTx — обёртка над SQL транзакцией с автоматическим COMMIT/ROLLBACK.
// fn получает pgx.Tx и выполняет несколько SQL запросов атомарно.
// Паттерн "functional options" для транзакций — очень распространён в Go.
func (r *PostgresRepository) WithTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	// defer с замыканием позволяет сделать rollback если fn паникует или возвращает ошибку
	defer func() {
		// Rollback безопасно вызывать после Commit — он просто вернёт ошибку которую мы игнорируем
		_ = tx.Rollback(ctx)
	}()

	if err := fn(tx); err != nil {
		return err // defer сделает rollback
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// GetBalanceForUpdate читает баланс с блокировкой строки.
// FOR UPDATE — PostgreSQL блокирует строку до конца транзакции.
// Другие транзакции будут ждать если попытаются изменить эту строку.
func (r *PostgresRepository) GetBalanceForUpdate(ctx context.Context, tx pgx.Tx, clientID int64) (float64, error) {
	var balance float64
	err := tx.QueryRow(ctx,
		`SELECT balance FROM clients WHERE id = $1 FOR UPDATE`,
		clientID,
	).Scan(&balance)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrClientNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get balance: %w", err)
	}

	return balance, nil
}

// UpdateBalance обновляет баланс клиента внутри транзакции
func (r *PostgresRepository) UpdateBalance(ctx context.Context, tx pgx.Tx, clientID int64, newBalance float64) error {
	_, err := tx.Exec(ctx,
		`UPDATE clients SET balance = $1 WHERE id = $2`,
		newBalance, clientID,
	)
	if err != nil {
		return fmt.Errorf("update balance: %w", err)
	}
	return nil
}

// CreateTransaction вставляет запись транзакции и возвращает её ID
func (r *PostgresRepository) CreateTransaction(ctx context.Context, tx pgx.Tx, clientID int64, amount float64, status domain.TransactionStatus) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx,
		`INSERT INTO transactions (client_id, amount, status) VALUES ($1, $2, $3) RETURNING id`,
		clientID, amount, string(status),
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create transaction: %w", err)
	}
	return id, nil
}

// UpdateTransactionStatus меняет статус транзакции
func (r *PostgresRepository) UpdateTransactionStatus(ctx context.Context, tx pgx.Tx, txID int64, status domain.TransactionStatus) error {
	_, err := tx.Exec(ctx,
		`UPDATE transactions SET status = $1 WHERE id = $2`,
		string(status), txID,
	)
	if err != nil {
		return fmt.Errorf("update transaction status: %w", err)
	}
	return nil
}

// RecoverPendingTransactions помечает незавершённые транзакции как failed.
// Используется при старте сервера.
func (r *PostgresRepository) RecoverPendingTransactions(ctx context.Context) (int64, error) {
	result, err := r.pool.Exec(ctx,
		`UPDATE transactions SET status = 'failed' WHERE status = 'pending'`,
	)
	if err != nil {
		return 0, fmt.Errorf("recover pending: %w", err)
	}
	return result.RowsAffected(), nil
}

// GetClient возвращает клиента по ID
func (r *PostgresRepository) GetClient(ctx context.Context, clientID int64) (*domain.Client, error) {
	var c domain.Client
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, balance FROM clients WHERE id = $1`,
		clientID,
	).Scan(&c.ID, &c.Name, &c.Balance)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrClientNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get client: %w", err)
	}

	return &c, nil
}

// GetTransactionHistory возвращает последние N транзакций клиента
func (r *PostgresRepository) GetTransactionHistory(ctx context.Context, clientID int64, limit int) ([]domain.Transaction, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, client_id, amount, status, created_at
		 FROM transactions
		 WHERE client_id = $1
		 ORDER BY created_at DESC
		 LIMIT $2`,
		clientID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("get history: %w", err)
	}
	defer rows.Close()

	var txs []domain.Transaction
	for rows.Next() {
		var t domain.Transaction
		var status string
		if err := rows.Scan(&t.ID, &t.ClientID, &t.Amount, &status, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		t.Status = domain.TransactionStatus(status)
		txs = append(txs, t)
	}

	return txs, rows.Err()
}
