package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/auth"
)

const secret = "test-secret-test-secret-test-secret!"

func newRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/private", AuthMiddleware(secret), func(c *gin.Context) {
		id, ok := UserID(c)
		if !ok {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"userID": id})
	})
	return r
}

func TestAuthMiddleware(t *testing.T) {
	valid, _, _ := auth.NewTokenManager(secret, time.Hour).Issue(7)
	foreign, _, _ := auth.NewTokenManager("some-other-secret-some-other-secret", time.Hour).Issue(7)

	tests := []struct {
		name   string
		header string
		want   int
	}{
		{"no header", "", http.StatusUnauthorized},
		{"no bearer prefix", valid, http.StatusUnauthorized},
		{"basic scheme", "Basic dXNlcjpwYXNz", http.StatusUnauthorized},
		{"empty token", "Bearer ", http.StatusUnauthorized},
		{"invalid token", "Bearer abc.def.ghi", http.StatusUnauthorized},
		{"foreign signature", "Bearer " + foreign, http.StatusUnauthorized},
		{"valid", "Bearer " + valid, http.StatusOK},
		{"valid lowercase scheme", "bearer " + valid, http.StatusOK},
	}
	r := newRouter()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/private", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d, body=%s", w.Code, tt.want, w.Body)
			}
			switch tt.want {
			case http.StatusUnauthorized:
				if !strings.Contains(w.Body.String(), `"Unauthorized access"`) {
					t.Fatalf("body = %s", w.Body)
				}
			case http.StatusOK:
				if w.Body.String() != `{"userID":7}` {
					t.Fatalf("body = %s", w.Body)
				}
			}
		})
	}
}
