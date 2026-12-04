package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/config"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/database"
	"github.com/VasyliskG/KLIEN-SERVER-T05/internal/model"
)

// Інтеграційні тести працюють зі справжньою PostgreSQL.
// Запуск: TEST_DB_NAME=incidents_test go test ./...  (інакше тести пропускаються).
const testSecret = "integration-secret-integration-secret"

func setup(t *testing.T) *gin.Engine {
	t.Helper()
	name := os.Getenv("TEST_DB_NAME")
	if name == "" {
		t.Skip("TEST_DB_NAME is not set: skipping PostgreSQL integration tests")
	}
	gin.SetMode(gin.TestMode)

	cfg := config.DBConfig{
		Host: envOr("DB_HOST", "localhost"), Port: envOr("DB_PORT", "5437"),
		User: envOr("DB_USER", "postgres"), Password: envOr("DB_PASSWORD", "postgres"),
		Name: name, SSLMode: "disable",
	}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().DropTable(&model.Incident{}, &model.User{}); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return NewRouter(Deps{DB: db, JWTSecret: testSecret, JWTTTL: time.Hour})
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type resp struct {
	Code int
	Body map[string]any
	Raw  string
}

func do(t *testing.T, r *gin.Engine, method, path, token string, body any) resp {
	t.Helper()
	var buf bytes.Buffer
	if s, ok := body.(string); ok {
		buf.WriteString(s)
	} else if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	out := resp{Code: w.Code, Raw: w.Body.String()}
	_ = json.Unmarshal(w.Body.Bytes(), &out.Body)
	return out
}

func expect(t *testing.T, got resp, code int) {
	t.Helper()
	if got.Code != code {
		t.Fatalf("status = %d, want %d; body = %s", got.Code, code, got.Raw)
	}
}

func registerAndLogin(t *testing.T, r *gin.Engine, email string) string {
	t.Helper()
	expect(t, do(t, r, "POST", "/api/v1/auth/register", "", map[string]string{"email": email, "password": "secret123"}), 201)
	res := do(t, r, "POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": "secret123"})
	expect(t, res, 200)
	tok, _ := res.Body["token"].(string)
	if strings.Count(tok, ".") != 2 {
		t.Fatalf("bad token %q", tok)
	}
	return tok
}

func TestAuthFlow(t *testing.T) {
	r := setup(t)

	res := do(t, r, "POST", "/api/v1/auth/register", "", map[string]string{"email": "Engineer@Company.Internal", "password": "secret123"})
	expect(t, res, 201)
	if res.Body["email"] != "engineer@company.internal" {
		t.Fatalf("email not normalized: %v", res.Body)
	}
	if strings.Contains(res.Raw, "password") || strings.Contains(res.Raw, "$2a$") {
		t.Fatalf("password hash leaked: %s", res.Raw)
	}

	expect(t, do(t, r, "POST", "/api/v1/auth/register", "", map[string]string{"email": "engineer@company.internal", "password": "secret123"}), 409)

	res = do(t, r, "POST", "/api/v1/auth/register", "", map[string]string{"email": "not-an-email", "password": "123"})
	expect(t, res, 400)
	fields, _ := res.Body["fields"].(map[string]any)
	if fields["email"] == nil || fields["password"] == nil {
		t.Fatalf("expected email+password field errors: %s", res.Raw)
	}

	expect(t, do(t, r, "POST", "/api/v1/auth/login", "", map[string]string{"email": "engineer@company.internal", "password": "wrong-pass"}), 401)
	expect(t, do(t, r, "POST", "/api/v1/auth/login", "", map[string]string{"email": "nobody@company.internal", "password": "secret123"}), 401)
	expect(t, do(t, r, "POST", "/api/v1/auth/login", "", map[string]string{"email": "engineer@company.internal", "password": "secret123"}), 200)
}

func TestIncidentLifecycle(t *testing.T) {
	r := setup(t)
	owner := registerAndLogin(t, r, "owner@company.internal")
	other := registerAndLogin(t, r, "other@company.internal")

	// Захищені маршрути без токена.
	expect(t, do(t, r, "POST", "/api/v1/incidents", "", map[string]string{"title": "x"}), 401)
	expect(t, do(t, r, "PATCH", "/api/v1/incidents/1/status", "", map[string]string{"status": "closed"}), 401)
	res := do(t, r, "DELETE", "/api/v1/incidents/1", "bad.token.value", nil)
	expect(t, res, 401)
	if res.Body["error"] != "Unauthorized access" {
		t.Fatalf("body = %s", res.Raw)
	}

	// Валідація.
	res = do(t, r, "POST", "/api/v1/incidents", owner, map[string]string{"title": "Overheat", "description": "85C", "priority": "urgent"})
	expect(t, res, 400)
	if f, _ := res.Body["fields"].(map[string]any); f["priority"] == nil {
		t.Fatalf("expected priority error: %s", res.Raw)
	}
	res = do(t, r, "POST", "/api/v1/incidents", owner, map[string]string{"title": "ab"})
	expect(t, res, 400)
	if f, _ := res.Body["fields"].(map[string]any); f["title"] == nil || f["description"] == nil || f["priority"] == nil {
		t.Fatalf("expected title/description/priority errors: %s", res.Raw)
	}
	expect(t, do(t, r, "POST", "/api/v1/incidents", owner, `{"title":`), 400)
	expect(t, do(t, r, "POST", "/api/v1/incidents", owner, `{"title":1,"description":"d","priority":"low"}`), 400)

	// Створення.
	res = do(t, r, "POST", "/api/v1/incidents", owner, map[string]string{
		"title": "Overheating on Gateway-01", "description": "Core temperature reached 85C", "priority": "critical",
	})
	expect(t, res, 201)
	id := int(res.Body["id"].(float64))
	created := res.Body["created_at"]
	if res.Body["status"] != "open" || res.Body["user_id"].(float64) != 1 || res.Body["created_at"] == nil {
		t.Fatalf("unexpected incident: %s", res.Raw)
	}
	expect(t, do(t, r, "POST", "/api/v1/incidents", other, map[string]string{"title": "Disk full", "description": "/var 100%", "priority": "low"}), 201)

	// Перегляд — публічний.
	res = do(t, r, "GET", "/api/v1/incidents", "", nil)
	expect(t, res, 200)
	var list []model.Incident
	_ = json.Unmarshal([]byte(res.Raw), &list)
	if len(list) != 2 {
		t.Fatalf("want 2 incidents, got %s", res.Raw)
	}
	res = do(t, r, "GET", "/api/v1/incidents?priority=critical", "", nil)
	_ = json.Unmarshal([]byte(res.Raw), &list)
	if len(list) != 1 || list[0].Priority != "critical" {
		t.Fatalf("filter failed: %s", res.Raw)
	}
	expect(t, do(t, r, "GET", "/api/v1/incidents?priority=urgent", "", nil), 400)

	path := fmt.Sprintf("/api/v1/incidents/%d", id)
	res2 := do(t, r, "GET", path, "", nil)
	expect(t, res2, 200)
	// created_at має бути однаковим (UTC, мікросекунди) одразу після створення і після читання з БД.
	if res2.Body["created_at"] != created {
		t.Fatalf("created_at mismatch: create=%v get=%v", created, res2.Body["created_at"])
	}
	expect(t, do(t, r, "GET", "/api/v1/incidents/9999", "", nil), 404)
	expect(t, do(t, r, "GET", "/api/v1/incidents/abc", "", nil), 400)

	// Зміна статусу.
	expect(t, do(t, r, "PATCH", path+"/status", owner, map[string]string{"status": "done"}), 400)
	res = do(t, r, "PATCH", path+"/status", other, map[string]string{"status": "in_progress"})
	expect(t, res, 200)
	if res.Body["status"] != "in_progress" {
		t.Fatalf("status not updated: %s", res.Raw)
	}
	expect(t, do(t, r, "PATCH", "/api/v1/incidents/9999/status", owner, map[string]string{"status": "closed"}), 404)

	// Видалення: лише власник.
	expect(t, do(t, r, "DELETE", path, other, nil), 403)
	res = do(t, r, "DELETE", path, owner, nil)
	expect(t, res, 204)
	if res.Raw != "" {
		t.Fatalf("204 must have empty body, got %q", res.Raw)
	}
	expect(t, do(t, r, "DELETE", path, owner, nil), 404)
	expect(t, do(t, r, "GET", path, "", nil), 404)
}

// Переконуємося, що на рівні БД геш bcrypt, а не відкритий пароль.
func TestPasswordStoredAsBcrypt(t *testing.T) {
	r := setup(t)
	registerAndLogin(t, r, "hash@company.internal")

	db, err := database.Connect(config.DBConfig{
		Host: envOr("DB_HOST", "localhost"), Port: envOr("DB_PORT", "5437"),
		User: envOr("DB_USER", "postgres"), Password: envOr("DB_PASSWORD", "postgres"),
		Name: os.Getenv("TEST_DB_NAME"), SSLMode: "disable",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	var u model.User
	if err := db.Where("email = ?", "hash@company.internal").First(&u).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u.PasswordHash, "$2a$10$") || strings.Contains(u.PasswordHash, "secret123") {
		t.Fatalf("unexpected hash %q", u.PasswordHash)
	}
}
