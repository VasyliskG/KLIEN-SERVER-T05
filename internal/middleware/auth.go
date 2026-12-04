// Package middleware містить проміжні обробники Gin.
package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/auth"
)

// ContextUserID — ключ, під яким ID автентифікованого користувача зберігається в gin.Context.
const ContextUserID = "userID"

const bearerPrefix = "Bearer "

// AuthMiddleware перевіряє заголовок "Authorization: Bearer <token>" і кладе userID у контекст.
// За відсутності або недійсності токена ланцюжок переривається з 401.
func AuthMiddleware(secretKey string) gin.HandlerFunc {
	// TTL не використовується під час перевірки — лише при випуску токенів.
	return authWith(auth.NewTokenManager(secretKey, time.Hour))
}

func authWith(tm *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if len(header) <= len(bearerPrefix) || !strings.EqualFold(header[:len(bearerPrefix)], bearerPrefix) {
			abortUnauthorized(c)
			return
		}

		claims, err := tm.Parse(strings.TrimSpace(header[len(bearerPrefix):]))
		if err != nil {
			abortUnauthorized(c)
			return
		}

		c.Set(ContextUserID, claims.UserID)
		c.Next()
	}
}

func abortUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", `Bearer realm="incident-tracker"`)
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized access"})
}

// UserID повертає ID автентифікованого користувача з контексту.
func UserID(c *gin.Context) (uint, bool) {
	v, ok := c.Get(ContextUserID)
	if !ok {
		return 0, false
	}
	id, ok := v.(uint)
	return id, ok && id != 0
}
