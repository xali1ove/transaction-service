package service_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"transaction-service/internal/domain"
	"transaction-service/internal/service"
)

// mockRepo — фейковая реализация repository.Repository для тестов.
// Вместо реального PostgreSQL — данные в памяти.
// Именно ради этого service зависит от интерфейса, а не от конкретного репозитория.
type mockRepo struct {
	clients      map[int64]float64 // clientID -> balance
	transactions []domain.Transaction
	pendingCount int64
}

func newMockRepo(balances map[int64]float64) *mockRepo {
	return &mockRepo{clients: balances}
}

func (m *mockRepo) WithTx(_ context.Context, fn func(pgx.Tx) error) error {
	// В тестах SQL транзакции не нужны — просто выполняем fn с nil
	return fn(nil)
}

func (m *mockRepo) GetBalanceForUpdate(_ context.Context, _ pgx.Tx, clientID int64) (float64, error) {
	balance, ok := m.clients[clientID]
	if !ok {
		return 0, domain.ErrClientNotFound
	}
	return balance, nil
}

func (m *mockRepo) UpdateBalance(_ context.Context, _ pgx.Tx, clientID int64, newBalance float64) error {
	m.clients[clientID] = newBalance
	return nil
}

func (m *mockRepo) CreateTransaction(_ context.Context, _ pgx.Tx, clientID int64, amount float64, status domain.TransactionStatus) (int64, error) {
	id := int64(len(m.transactions) + 1)
	m.transactions = append(m.transactions, domain.Transaction{
		ID:       id,
		ClientID: clientID,
		Amount:   amount,
		Status:   status,
	})
	return id, nil
}

func (m *mockRepo) UpdateTransactionStatus(_ context.Context, _ pgx.Tx, txID int64, status domain.TransactionStatus) error {
	for i := range m.transactions {
		if m.transactions[i].ID == txID {
			m.transactions[i].Status = status
		}
	}
	return nil
}

func (m *mockRepo) RecoverPendingTransactions(_ context.Context) (int64, error) {
	return m.pendingCount, nil
}

func (m *mockRepo) GetClient(_ context.Context, clientID int64) (*domain.Client, error) {
	balance, ok := m.clients[clientID]
	if !ok {
		return nil, domain.ErrClientNotFound
	}
	return &domain.Client{ID: clientID, Name: "Test", Balance: balance}, nil
}

func (m *mockRepo) GetTransactionHistory(_ context.Context, _ int64, _ int) ([]domain.Transaction, error) {
	return m.transactions, nil
}

// --- Тесты ---

// TestSubmit_Success проверяет успешное списание средств
func TestSubmit_Success(t *testing.T) {
	repo := newMockRepo(map[int64]float64{1: 1000.00})
	svc, err := service.New(context.Background(), repo)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	result, err := svc.Submit(context.Background(), domain.TransactionRequest{
		ClientID: 1,
		Amount:   -300.00,
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	// Проверяем результат
	if result.NewBalance != 700.00 {
		t.Errorf("expected balance 700, got %v", result.NewBalance)
	}
	if result.Status != domain.StatusDone {
		t.Errorf("expected status done, got %v", result.Status)
	}

	// Проверяем что баланс реально изменился в репозитории
	client, _ := repo.GetClient(context.Background(), 1)
	if client.Balance != 700.00 {
		t.Errorf("expected repo balance 700, got %v", client.Balance)
	}
}

// TestSubmit_InsufficientFunds проверяет отказ при нехватке средств
func TestSubmit_InsufficientFunds(t *testing.T) {
	repo := newMockRepo(map[int64]float64{1: 100.00})
	svc, _ := service.New(context.Background(), repo)

	_, err := svc.Submit(context.Background(), domain.TransactionRequest{
		ClientID: 1,
		Amount:   -500.00, // больше чем есть на балансе
	})

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	// Проверяем что это именно ErrInsufficientFunds, а не другая ошибка
	// errors.Is работает потому что используем sentinel errors в domain
	if err != domain.ErrInsufficientFunds {
		t.Errorf("expected ErrInsufficientFunds, got: %v", err)
	}

	// Баланс не должен измениться
	client, _ := repo.GetClient(context.Background(), 1)
	if client.Balance != 100.00 {
		t.Errorf("balance should not change, got %v", client.Balance)
	}
}

// TestSubmit_ClientNotFound проверяет ошибку при несуществующем клиенте
func TestSubmit_ClientNotFound(t *testing.T) {
	repo := newMockRepo(map[int64]float64{})
	svc, _ := service.New(context.Background(), repo)

	_, err := svc.Submit(context.Background(), domain.TransactionRequest{
		ClientID: 999,
		Amount:   -100.00,
	})

	if err != domain.ErrClientNotFound {
		t.Errorf("expected ErrClientNotFound, got: %v", err)
	}
}

// TestSubmit_Deposit проверяет пополнение баланса
func TestSubmit_Deposit(t *testing.T) {
	repo := newMockRepo(map[int64]float64{1: 500.00})
	svc, _ := service.New(context.Background(), repo)

	result, err := svc.Submit(context.Background(), domain.TransactionRequest{
		ClientID: 1,
		Amount:   +250.00,
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	if result.NewBalance != 750.00 {
		t.Errorf("expected 750, got %v", result.NewBalance)
	}
}

// TestSubmit_InvalidRequest проверяет валидацию входных данных
func TestSubmit_InvalidRequest(t *testing.T) {
	repo := newMockRepo(map[int64]float64{})
	svc, _ := service.New(context.Background(), repo)

	tests := []struct {
		name string
		req  domain.TransactionRequest
	}{
		{"zero client_id", domain.TransactionRequest{ClientID: 0, Amount: 100}},
		{"negative client_id", domain.TransactionRequest{ClientID: -1, Amount: 100}},
		{"zero amount", domain.TransactionRequest{ClientID: 1, Amount: 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Submit(context.Background(), tt.req)
			if err == nil {
				t.Error("expected validation error, got nil")
			}
		})
	}
}
