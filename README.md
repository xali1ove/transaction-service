# Transaction Service

Учебный проект — сервис для обработки финансовых транзакций на Go.

Делал как тестовое задание чтобы разобраться с горутинами, каналами и PostgreSQL транзакциями.

## Задание

Реализовать систему транзакций:
- у каждого клиента своя очередь запросов
- при нехватке средств — отклонять запрос
- если сервер упал в момент транзакции — данные не должны потеряться

## Что использовал

- **Go** — горутины и каналы для очереди на каждого клиента
- **PostgreSQL** — хранение клиентов и истории транзакций
- **pgx** — драйвер для работы с PostgreSQL
- `SELECT FOR UPDATE` — блокировка строки при проверке баланса
- SQL транзакции — атомарность операций

## Как запустить

```bash
# База данных
createdb transaction_db
psql transaction_db -f migrations/001_init.sql

# Окружение
cp .env.example .env

# Запуск
go run cmd/server/main.go
```

## API

```bash
# Баланс клиента
curl "http://localhost:8080/balance?client_id=1"

# Списание
curl -X POST http://localhost:8080/transaction \
  -H "Content-Type: application/json" \
  -d '{"client_id": 1, "amount": -100}'

# Пополнение
curl -X POST http://localhost:8080/transaction \
  -H "Content-Type: application/json" \
  -d '{"client_id": 1, "amount": 500}'

# История
curl "http://localhost:8080/history?client_id=1"
```

## Структура

```
├── cmd/server/        — точка входа
├── internal/
│   ├── config/        — конфигурация
│   ├── domain/        — структуры и ошибки
│   ├── repository/    — работа с БД
│   ├── service/       — бизнес-логика
│   └── handler/       — HTTP хендлеры
└── migrations/        — SQL схема
```

## Тесты

```bash
go test ./... -v
```

Тесты сервиса написаны с mock-репозиторием — PostgreSQL для них не нужен.
