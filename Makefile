# Makefile — удобные команды для разработки
# Использование: make <команда>

# Переменные
BINARY=bin/server
MAIN=./cmd/server

.PHONY: run build test lint fmt migrate clean help

## run: запустить сервер (с hot-reload через air если установлен)
run:
	go run $(MAIN)/main.go

## build: собрать бинарник в ./bin/server
build:
	go build -o $(BINARY) $(MAIN)/main.go

## test: запустить все тесты
test:
	go test ./... -v

## test-cover: тесты с покрытием
test-cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

## lint: проверить стиль кода (нужен golangci-lint)
lint:
	golangci-lint run ./...

## fmt: отформатировать код
fmt:
	gofmt -w .
	goimports -w .

## migrate: применить SQL миграции
migrate:
	@echo "Applying migrations..."
	psql "$(DATABASE_URL)" -f migrations/001_init.sql

## tidy: обновить зависимости
tidy:
	go mod tidy

## clean: удалить собранные бинарники
clean:
	rm -rf bin/ coverage.out coverage.html

## help: показать этот список команд
help:
	@grep -E '^##' Makefile | sed 's/## //'
