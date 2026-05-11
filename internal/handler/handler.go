package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"transaction-service/internal/domain"
)

// Service — интерфейс сервиса, который нужен хендлеру.
//
// Хендлер определяет интерфейс сам для себя (не импортирует из пакета service).
// Это идиома Go: интерфейс объявляется там, где используется, а не там, где реализуется.
// Преимущество: handler не зависит от пакета service — можно тестировать независимо.
type Service interface {
	Submit(ctx context.Context, req domain.TransactionRequest) (*domain.TransactionResult, error)
	GetClient(ctx context.Context, clientID int64) (*domain.Client, error)
	GetHistory(ctx context.Context, clientID int64) ([]domain.Transaction, error)
}

// Handler содержит HTTP хендлеры.
// Знает только про HTTP: парсинг запросов и формирование ответов.
// Не знает про SQL, горутины или бизнес-правила — это задача сервиса.
type Handler struct {
	svc Service
}

// New создаёт Handler. Принимает интерфейс, а не конкретный *service.TransactionService.
func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes регистрирует все маршруты.
// Синтаксис "METHOD /path" доступен начиная с Go 1.22.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /transaction", h.Transaction)
	mux.HandleFunc("GET /balance", h.Balance)
	mux.HandleFunc("GET /history", h.History)
}

// Transaction обрабатывает POST /transaction
//
// Пример запроса:
//
//	curl -X POST http://localhost:8080/transaction \
//	  -H "Content-Type: application/json" \
//	  -d '{"client_id": 1, "amount": -100.00}'
func (h *Handler) Transaction(w http.ResponseWriter, r *http.Request) {
	var req domain.TransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}

	result, err := h.svc.Submit(r.Context(), req)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// Balance обрабатывает GET /balance?client_id=1
func (h *Handler) Balance(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseClientID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	client, err := h.svc.GetClient(r.Context(), clientID)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, client)
}

// History обрабатывает GET /history?client_id=1
func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseClientID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	txs, err := h.svc.GetHistory(r.Context(), clientID)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	// Возвращаем пустой массив вместо null если транзакций нет
	if txs == nil {
		txs = []domain.Transaction{}
	}

	writeJSON(w, http.StatusOK, txs)
}

// handleServiceError переводит бизнес-ошибки в HTTP статусы.
// Централизованная обработка — не дублируем switch в каждом хендлере.
func (h *Handler) handleServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInsufficientFunds):
		writeError(w, http.StatusPaymentRequired, "insufficient funds")
	case errors.Is(err, domain.ErrClientNotFound):
		writeError(w, http.StatusNotFound, "client not found")
	default:
		// Внутренние ошибки логируем, но не раскрываем детали клиенту
		log.Printf("[handler] internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

// --- вспомогательные функции ---

func parseClientID(r *http.Request) (int64, error) {
	raw := r.URL.Query().Get("client_id")
	if raw == "" {
		return 0, errors.New("client_id query param is required")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("client_id must be a positive integer")
	}
	return id, nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("[handler] encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
