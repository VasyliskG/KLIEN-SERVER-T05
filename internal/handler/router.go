// Package handler містить HTTP-обробники та налаштування маршрутів Gin.
package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"gorm.io/gorm"

	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/auth"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/middleware"
)

// Deps — залежності, потрібні для побудови маршрутизатора.
type Deps struct {
	DB        *gorm.DB
	JWTSecret string
	JWTTTL    time.Duration
	// Swagger вмикає /swagger/*any (вимикається в тестах).
	Swagger bool
}

// NewRouter будує gin.Engine з публічними та захищеними маршрутами.
func NewRouter(d Deps) *gin.Engine {
	registerTagNames()

	r := gin.Default()
	r.HandleMethodNotAllowed = true
	_ = r.SetTrustedProxies(nil)

	authH := &AuthHandler{DB: d.DB, Tokens: auth.NewTokenManager(d.JWTSecret, d.JWTTTL)}
	incH := &IncidentHandler{DB: d.DB}

	v1 := r.Group("/api/v1")
	{
		v1.GET("/ping", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "pong"}) })

		// Публічні маршрути.
		v1.POST("/auth/register", authH.Register)
		v1.POST("/auth/login", authH.Login)
		v1.GET("/incidents", incH.List)
		v1.GET("/incidents/:id", incH.Get)

		// Захищені маршрути: JWT Auth Middleware.
		private := v1.Group("/incidents", middleware.AuthMiddleware(d.JWTSecret))
		{
			private.POST("", incH.Create)
			private.PATCH("/:id/status", incH.UpdateStatus)
			private.DELETE("/:id", incH.Delete)
		}
	}

	if d.Swagger {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.PersistAuthorization(true)))
	}

	r.NoRoute(func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{"error": "Route not found"}) })
	r.NoMethod(func(c *gin.Context) { c.JSON(http.StatusMethodNotAllowed, gin.H{"error": "Method not allowed"}) })
	return r
}
