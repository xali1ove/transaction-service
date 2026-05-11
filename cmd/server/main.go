package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"transaction-service/internal/config"
	"transaction-service/internal/handler"
	"transaction-service/internal/repository"
	"transaction-service/internal/service"
)

func main() {
	// Загружаем .env если он есть (в проде переменные задаются через окружение)
	if err := godotenv.Load(); err != nil {
		log.Println("[main] no .env file, using system environment")
	}

	// Задача main.go — только "склеить" все части вместе (Dependency Injection):
	//   config → repository → service → handler → server
	// Никакой бизнес-логики здесь нет.

	// 1. Конфигурация
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[main] config: %v", err)
	}

	ctx := context.Background()

	// 2. Репозиторий (слой БД)
	repo, err := repository.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("[main] repository: %v", err)
	}
	log.Println("[main] connected to database")

	// 3. Сервис (бизнес-логика)
	svc, err := service.New(ctx, repo)
	if err != nil {
		log.Fatalf("[main] service: %v", err)
	}

	// 4. HTTP хендлер (транспортный слой)
	mux := http.NewServeMux()
	handler.New(svc).RegisterRoutes(mux)

	// 5. HTTP сервер с таймаутами
	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Запускаем в горутине чтобы main мог слушать сигналы завершения
	go func() {
		log.Printf("[main] server listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[main] server: %v", err)
		}
	}()

	// Graceful shutdown: ждём Ctrl+C или kill
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("[main] shutting down...")

	// Даём текущим запросам 30 секунд завершиться
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("[main] forced shutdown: %v", err)
	}

	log.Println("[main] bye")
}
