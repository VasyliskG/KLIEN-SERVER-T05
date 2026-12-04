// Incident Tracker API — REST-сервіс обліку технічних інцидентів (Gin + GORM + PostgreSQL + JWT).
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/VasyliskG/KLIEN-SERVER-T05/docs"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/config"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/database"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/handler"
)

// @title						Incident Tracker API
// @version					1.0
// @description				REST-сервіс обліку технічних інцидентів та аварій. Практична робота № 5 (Gin + GORM + PostgreSQL + JWT).
// @contact.name				VasyliskG
// @contact.url				https://github.com/VasyliskG/KLIEN-SERVER-T05
// @license.name				MIT
// @host						localhost:8080
// @BasePath					/api/v1
// @schemes					http
// @securityDefinitions.apikey	BearerAuth
// @in							header
// @name						Authorization
// @description				Введіть "Bearer {token}", де token отримано з POST /auth/login.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[CONFIG] %v", err)
	}

	db, err := database.Connect(cfg.DB)
	if err != nil {
		log.Fatalf("[GORM] %v", err)
	}
	if err := database.Migrate(db); err != nil {
		log.Fatalf("[GORM] %v", err)
	}

	docs.SwaggerInfo.Host = hostForDocs(cfg.Addr)

	router := handler.NewRouter(handler.Deps{
		DB:        db,
		JWTSecret: cfg.JWTSecret,
		JWTTTL:    cfg.JWTTTL,
		Swagger:   true,
	})

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		base := "http://" + docs.SwaggerInfo.Host
		log.Printf("[СЕРВЕР] Сервіс успішно запущено на %s", base)
		log.Printf("[СЕРВЕР] Swagger UI доступний за адресою: %s/swagger/index.html", base)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[СЕРВЕР] %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("[СЕРВЕР] Отримано сигнал завершення, зупиняємо сервер...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[СЕРВЕР] Помилка graceful shutdown: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
	log.Println("[СЕРВЕР] Сервер зупинено")
}

// hostForDocs перетворює ":8080" на "localhost:8080" для Swagger UI.
func hostForDocs(addr string) string {
	if len(addr) > 0 && addr[0] == ':' {
		return "localhost" + addr
	}
	return addr
}
