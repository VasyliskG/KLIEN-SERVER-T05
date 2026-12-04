// Package model описує сутності бази даних (GORM-моделі).
package model

import (
	"time"

	"gorm.io/gorm"
)

// Статуси інциденту.
const (
	StatusOpen       = "open"
	StatusInProgress = "in_progress"
	StatusResolved   = "resolved"
	StatusClosed     = "closed"
)

// User — обліковий запис інженера.
type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Email        string    `gorm:"size:255;uniqueIndex;not null" json:"email"`
	PasswordHash string    `gorm:"size:72;not null" json:"-"` // ніколи не серіалізується
	CreatedAt    time.Time `json:"created_at"`
}

// Incident — технічний інцидент або аварія.
type Incident struct {
	ID          uint      `gorm:"primaryKey" json:"id" example:"1"`
	Title       string    `gorm:"size:100;not null" json:"title" example:"Overheating on Gateway-01"`
	Description string    `gorm:"type:text;not null" json:"description" example:"Core temperature reached 85C"`
	Priority    string    `gorm:"size:20;not null;index" json:"priority" example:"critical"`
	Status      string    `gorm:"size:20;not null;default:'open';index" json:"status" example:"open"`
	UserID      uint      `gorm:"not null;index" json:"user_id" example:"1"`
	User        *User     `gorm:"constraint:OnDelete:CASCADE" json:"-" swaggerignore:"true"`
	CreatedAt   time.Time `json:"created_at"`
}

// AfterFind нормалізує час до UTC: драйвер pgx повертає timestamptz у локальній зоні процесу.
func (u *User) AfterFind(*gorm.DB) error {
	u.CreatedAt = u.CreatedAt.UTC()
	return nil
}

// AfterFind нормалізує час до UTC (див. User.AfterFind).
func (i *Incident) AfterFind(*gorm.DB) error {
	i.CreatedAt = i.CreatedAt.UTC()
	return nil
}
