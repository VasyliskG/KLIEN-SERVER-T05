package handler

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/auth"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/dto"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/model"
)

// dummyHash використовується, коли користувача не знайдено: bcrypt виконується завжди,
// тож за часом відповіді не можна визначити, чи існує email (захист від user enumeration).
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcrypt.DefaultCost)

// AuthHandler обробляє реєстрацію та вхід.
type AuthHandler struct {
	DB     *gorm.DB
	Tokens *auth.TokenManager
}

// Register godoc
//
//	@Summary		Реєстрація інженера
//	@Description	Створює обліковий запис. Пароль зберігається лише у вигляді bcrypt-гешу.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			credentials	body		dto.RegisterDTO	true	"Email та пароль (мін. 6 символів)"
//	@Success		201			{object}	model.User
//	@Failure		400			{object}	dto.ValidationErrorResponse
//	@Failure		409			{object}	dto.ErrorResponse	"Email вже зареєстровано"
//	@Failure		500			{object}	dto.ErrorResponse
//	@Router			/auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var in dto.RegisterDTO
	if err := c.ShouldBindJSON(&in); err != nil {
		respondBindError(c, err)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		c.JSON(http.StatusBadRequest, dto.ValidationErrorResponse{
			Error: "Validation failed", Fields: map[string]string{"password": "must be at most 72 bytes long"},
		})
		return
	}
	if err != nil {
		internalError(c, "hash password", err)
		return
	}

	user := model.User{Email: normalizeEmail(in.Email), PasswordHash: string(hash)}
	if err := h.DB.WithContext(c.Request.Context()).Create(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			c.JSON(http.StatusConflict, dto.ErrorResponse{Error: "User with this email already exists"})
			return
		}
		internalError(c, "create user", err)
		return
	}

	c.JSON(http.StatusCreated, user)
}

// Login godoc
//
//	@Summary		Вхід та отримання JWT
//	@Description	Перевіряє пароль (bcrypt) і повертає токен HS256, дійсний 24 години.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			credentials	body		dto.LoginDTO	true	"Облікові дані"
//	@Success		200			{object}	dto.TokenResponse
//	@Failure		400			{object}	dto.ValidationErrorResponse
//	@Failure		401			{object}	dto.ErrorResponse	"Невірний email або пароль"
//	@Failure		500			{object}	dto.ErrorResponse
//	@Router			/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var in dto.LoginDTO
	if err := c.ShouldBindJSON(&in); err != nil {
		respondBindError(c, err)
		return
	}

	var user model.User
	err := h.DB.WithContext(c.Request.Context()).Where("email = ?", normalizeEmail(in.Email)).First(&user).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
		invalidCredentials(c)
		return
	case err != nil:
		internalError(c, "find user", err)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		invalidCredentials(c)
		return
	}

	token, exp, err := h.Tokens.Issue(user.ID)
	if err != nil {
		internalError(c, "issue token", err)
		return
	}
	c.JSON(http.StatusOK, dto.TokenResponse{Token: token, ExpiresAt: exp.UTC().Format(time.RFC3339)})
}

func invalidCredentials(c *gin.Context) {
	c.JSON(http.StatusUnauthorized, dto.ErrorResponse{Error: "Invalid email or password"})
}

func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// internalError логує подробиці на сервері, а клієнту не розкриває внутрішніх деталей.
func internalError(c *gin.Context, op string, err error) {
	log.Printf("[ERROR] %s: %v", op, err)
	c.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "Internal server error"})
}
