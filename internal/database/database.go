// Package database відповідає за підключення до PostgreSQL та міграції схеми.
package database

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/config"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/model"
)

// Connect відкриває з'єднання через GORM, налаштовує пул і перевіряє доступність БД (Ping).
func Connect(cfg config.DBConfig) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{
		Logger: logger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true, // 404 — штатна ситуація, не помилка БД
			Colorful:                  false,
		}),
		TranslateError: true, // unique violation -> gorm.ErrDuplicatedKey
		// Точність PostgreSQL — мікросекунди: однакове значення і після Create, і після читання.
		NowFunc: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
	})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB: %w", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	log.Printf("[GORM] Connected to PostgreSQL successfully (host=%s:%s, db=%s)", cfg.Host, cfg.Port, cfg.Name)
	return db, nil
}

// Migrate виконує авто-міграцію таблиць users та incidents.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&model.User{}, &model.Incident{}); err != nil {
		return fmt.Errorf("auto-migrate: %w", err)
	}
	log.Println("[GORM] Auto-migration completed: 'users', 'incidents' tables are up to date.")
	return nil
}
