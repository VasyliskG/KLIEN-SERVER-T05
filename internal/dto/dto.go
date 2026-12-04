// Package dto описує вхідні та вихідні структури API з правилами валідації.
package dto

// CreateIncidentDTO — тіло запиту створення інциденту.
type CreateIncidentDTO struct {
	Title       string `json:"title" binding:"required,min=3,max=100" example:"Overheating on Gateway-01"`
	Description string `json:"description" binding:"required,max=10000" example:"Core temperature reached 85C"`
	Priority    string `json:"priority" binding:"required,oneof=low medium high critical" enums:"low,medium,high,critical" example:"critical"`
}

// UpdateStatusDTO — тіло запиту зміни статусу.
type UpdateStatusDTO struct {
	Status string `json:"status" binding:"required,oneof=open in_progress resolved closed" enums:"open,in_progress,resolved,closed" example:"in_progress"`
}

// ListIncidentsQuery — необов'язкові фільтри списку інцидентів.
type ListIncidentsQuery struct {
	Priority string `form:"priority" binding:"omitempty,oneof=low medium high critical"`
	Status   string `form:"status" binding:"omitempty,oneof=open in_progress resolved closed"`
}

// RegisterDTO — тіло запиту реєстрації.
type RegisterDTO struct {
	Email    string `json:"email" binding:"required,email,max=255" example:"engineer@company.internal"`
	Password string `json:"password" binding:"required,min=6,max=72" example:"SuperSecretPassword123"`
}

// LoginDTO — облікові дані для входу.
type LoginDTO struct {
	Email    string `json:"email" binding:"required,email" example:"engineer@company.internal"`
	Password string `json:"password" binding:"required" example:"SuperSecretPassword123"`
}

// TokenResponse — відповідь на успішний вхід.
type TokenResponse struct {
	Token     string `json:"token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	ExpiresAt string `json:"expires_at" example:"2026-12-05T10:00:00Z"`
}

// ErrorResponse — уніфікована помилка.
type ErrorResponse struct {
	Error string `json:"error" example:"error message"`
}

// ValidationErrorResponse — помилка валідації з переліком некоректних полів.
type ValidationErrorResponse struct {
	Error  string            `json:"error" example:"Validation failed"`
	Fields map[string]string `json:"fields,omitempty" example:"title:field is required,priority:must be one of low medium high critical"`
}
