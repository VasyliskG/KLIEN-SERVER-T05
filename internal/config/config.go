// Package config зчитує налаштування сервісу зі змінних середовища.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"time"
)

// minSecretLen — мінімальна довжина секрету HMAC-SHA256 (256 біт).
const minSecretLen = 32

// Config — повна конфігурація застосунку.
type Config struct {
	Addr      string
	DB        DBConfig
	JWTSecret string
	JWTTTL    time.Duration
}

// DBConfig — параметри підключення до PostgreSQL.
type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

// DSN формує рядок підключення для драйвера pgx.
func (c DBConfig) DSN() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
		c.Host, c.Port, c.User, c.Password, c.Name, c.SSLMode)
}

// Load читає конфігурацію зі змінних середовища зі значеннями за замовчуванням.
func Load() (Config, error) {
	cfg := Config{
		Addr: env("APP_ADDR", ":8080"),
		DB: DBConfig{
			Host:     env("DB_HOST", "localhost"),
			Port:     env("DB_PORT", "5437"),
			User:     env("DB_USER", "postgres"),
			Password: env("DB_PASSWORD", "postgres"),
			Name:     env("DB_NAME", "incidents"),
			SSLMode:  env("DB_SSLMODE", "disable"),
		},
		JWTSecret: os.Getenv("JWT_SECRET"),
	}

	ttl, err := time.ParseDuration(env("JWT_TTL", "24h"))
	if err != nil || ttl <= 0 {
		return Config{}, fmt.Errorf("invalid JWT_TTL: %q", os.Getenv("JWT_TTL"))
	}
	cfg.JWTTTL = ttl

	switch {
	case cfg.JWTSecret == "":
		// Режим розробки: випадковий секрет. Токени стають недійсними після перезапуску.
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return Config{}, fmt.Errorf("generate JWT secret: %w", err)
		}
		cfg.JWTSecret = hex.EncodeToString(buf)
		log.Println("[CONFIG] JWT_SECRET не задано — згенеровано випадковий секрет (лише для розробки)")
	case len(cfg.JWTSecret) < minSecretLen:
		return Config{}, fmt.Errorf("JWT_SECRET must be at least %d characters", minSecretLen)
	}

	return cfg, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}
