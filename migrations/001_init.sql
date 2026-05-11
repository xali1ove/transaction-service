-- migrations/001_init.sql
-- Запускать: psql -U postgres -d transaction_db -f migrations/001_init.sql

-- Таблица клиентов
CREATE TABLE IF NOT EXISTS clients (
    id      BIGSERIAL PRIMARY KEY,
    name    TEXT NOT NULL,
    -- NUMERIC(18, 2) — точное хранение денег (18 цифр, 2 после запятой)
    -- Никогда не используй FLOAT для денег! Из-за погрешности вещественных чисел
    -- 0.1 + 0.2 = 0.30000000000000004, что неприемлемо для финансов
    balance NUMERIC(18, 2) NOT NULL DEFAULT 0,
    -- Ограничение: баланс не может быть отрицательным
    CONSTRAINT balance_non_negative CHECK (balance >= 0)
);

-- Таблица транзакций
CREATE TABLE IF NOT EXISTS transactions (
    id         BIGSERIAL PRIMARY KEY,
    client_id  BIGINT NOT NULL REFERENCES clients(id),
    amount     NUMERIC(18, 2) NOT NULL,
    -- Статусы:
    --   pending — транзакция создана, но ещё не завершена
    --   done    — успешно выполнена
    --   failed  — не выполнена (нехватка средств или ошибка)
    status     TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT valid_status CHECK (status IN ('pending', 'done', 'failed'))
);

-- Индекс для быстрого поиска транзакций клиента
-- Без индекса поиск по client_id = полный перебор всей таблицы (медленно)
CREATE INDEX IF NOT EXISTS idx_transactions_client_id ON transactions(client_id);

-- Индекс для поиска незавершённых транзакций при старте сервера
CREATE INDEX IF NOT EXISTS idx_transactions_pending ON transactions(status) WHERE status = 'pending';

-- Тестовые данные: несколько клиентов с балансом
INSERT INTO clients (name, balance) VALUES
    ('Alice',   1000.00),
    ('Bob',     500.00),
    ('Charlie', 2500.00)
ON CONFLICT DO NOTHING;
