package service

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/jackc/pgx/v5"

	"transaction-service/internal/domain"
	"transaction-service/internal/repository"
)

// job — задание в очереди клиента
type job struct {
	amount float64
	result chan jobResult
}

// jobResult — результат выполнения задания
type jobResult struct {
	txID       int64
	newBalance float64
	err        error
}

// TransactionService — сервис обработки транзакций.
//
// Зависит от интерфейса repository.Repository, а не от конкретной реализации.
// Это "Dependency Injection" (DI) — зависимости передаются снаружи, а не создаются внутри.
// Преимущества:
//   - легко тестировать: передаём mock вместо реального PostgreSQL
//   - легко менять реализацию: MySQL вместо PostgreSQL — меняем одну строку в main.go
type TransactionService struct {
	repo   repository.Repository
	mu     sync.Mutex        // защищает queues от одновременного доступа
	queues map[int64]chan job // очередь на каждого клиента
}

// New создаёт сервис и восстанавливает pending транзакции при старте
func New(ctx context.Context, repo repository.Repository) (*TransactionService, error) {
	s := &TransactionService{
		repo:   repo,
		queues: make(map[int64]chan job),
	}

	// При старте помечаем незавершённые транзакции как failed.
	// Это защита от потери данных если сервер упал в момент обработки.
	n, err := repo.RecoverPendingTransactions(ctx)
	if err != nil {
		return nil, fmt.Errorf("recover pending transactions: %w", err)
	}
	if n > 0 {
		log.Printf("[service] recovered %d pending transactions -> marked as failed", n)
	}

	return s, nil
}

// Submit ставит запрос в очередь клиента и блокируется до получения результата.
func (s *TransactionService) Submit(ctx context.Context, req domain.TransactionRequest) (*domain.TransactionResult, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	queue := s.getOrCreateQueue(req.ClientID)

	// Буфер 1 — воркер не заблокируется на отправке даже если ctx уже отменён
	result := make(chan jobResult, 1)

	select {
	case queue <- job{amount: req.Amount, result: result}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	select {
	case res := <-result:
		if res.err != nil {
			return nil, res.err
		}
		return &domain.TransactionResult{
			TransactionID: res.txID,
			ClientID:      req.ClientID,
			NewBalance:    res.newBalance,
			Status:        domain.StatusDone,
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// GetClient возвращает данные клиента
func (s *TransactionService) GetClient(ctx context.Context, clientID int64) (*domain.Client, error) {
	return s.repo.GetClient(ctx, clientID)
}

// GetHistory возвращает историю транзакций клиента
func (s *TransactionService) GetHistory(ctx context.Context, clientID int64) ([]domain.Transaction, error) {
	return s.repo.GetTransactionHistory(ctx, clientID, 50)
}

// getOrCreateQueue возвращает очередь клиента или создаёт новую вместе с воркером
func (s *TransactionService) getOrCreateQueue(clientID int64) chan job {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ch, ok := s.queues[clientID]; ok {
		return ch
	}

	ch := make(chan job, 100)
	s.queues[clientID] = ch

	go s.runWorker(clientID, ch)
	log.Printf("[service] worker started for client %d", clientID)

	return ch
}

// runWorker — горутина, последовательно обрабатывающая задания одного клиента
func (s *TransactionService) runWorker(clientID int64, queue chan job) {
	for j := range queue {
		j.result <- s.processTransaction(clientID, j.amount)
	}
}

// processTransaction выполняет транзакцию атомарно внутри одной SQL транзакции.
//
// Шаги:
//  1. Создаём запись со статусом 'pending' (защита от краша)
//  2. Читаем баланс с блокировкой строки (SELECT FOR UPDATE)
//  3. Проверяем достаточность средств
//  4. Обновляем баланс
//  5. Помечаем транзакцию как 'done'
//  6. COMMIT — или ROLLBACK если любой шаг вернул ошибку
func (s *TransactionService) processTransaction(clientID int64, amount float64) jobResult {
	ctx := context.Background()

	var txID int64
	var newBalance float64

	err := s.repo.WithTx(ctx, func(tx pgx.Tx) error {
		// Шаг 1: pending-запись — если сервер упадёт до COMMIT,
		// при следующем старте найдём её и пометим как failed
		id, err := s.repo.CreateTransaction(ctx, tx, clientID, amount, domain.StatusPending)
		if err != nil {
			return err
		}
		txID = id

		// Шаг 2: читаем баланс с блокировкой строки.
		// FOR UPDATE: никакая другая транзакция не изменит баланс
		// пока мы его обрабатываем — защита на уровне БД.
		balance, err := s.repo.GetBalanceForUpdate(ctx, tx, clientID)
		if err != nil {
			return err
		}

		// Шаг 3: проверяем достаточность средств
		newBalance = balance + amount
		if newBalance < 0 {
			// Сохраняем статус 'failed' в рамках той же транзакции
			if err := s.repo.UpdateTransactionStatus(ctx, tx, txID, domain.StatusFailed); err != nil {
				return err
			}
			return domain.ErrInsufficientFunds
		}

		// Шаг 4: обновляем баланс
		if err := s.repo.UpdateBalance(ctx, tx, clientID, newBalance); err != nil {
			return err
		}

		// Шаг 5: помечаем как выполненную
		return s.repo.UpdateTransactionStatus(ctx, tx, txID, domain.StatusDone)
		// Шаг 6: WithTx сделает COMMIT автоматически
	})

	if err != nil {
		return jobResult{err: err}
	}

	return jobResult{txID: txID, newBalance: newBalance}
}
