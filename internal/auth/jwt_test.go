package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const secret = "test-secret-test-secret-test-secret!"

func TestIssueAndParse(t *testing.T) {
	m := NewTokenManager(secret, time.Hour)
	tok, exp, err := m.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(tok, ".") != 2 {
		t.Fatalf("token must have 3 parts: %q", tok)
	}
	if d := time.Until(exp); d < 59*time.Minute || d > time.Hour {
		t.Fatalf("unexpected expiry %v", d)
	}
	claims, err := m.Parse(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != 42 || claims.Subject != "42" {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestParseRejects(t *testing.T) {
	m := NewTokenManager(secret, time.Hour)
	valid, _, _ := m.Issue(1)

	expiredM := NewTokenManager(secret, time.Hour)
	expiredM.now = func() time.Time { return time.Now().Add(-2 * time.Hour) }
	expired, _, _ := expiredM.Issue(1)

	otherKey, _, _ := NewTokenManager("another-secret-another-secret-xx", time.Hour).Issue(1)

	hs512, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, Claims{
		UserID:           1,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}).SignedString([]byte(secret))

	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{
		UserID:           1,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)

	noExp, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{UserID: 1}).SignedString([]byte(secret))

	noUser, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}).SignedString([]byte(secret))

	parts := strings.Split(valid, ".")
	tampered := parts[0] + "." + parts[1] + "x." + parts[2]

	cases := map[string]string{
		"garbage":        "not-a-jwt",
		"expired":        expired,
		"wrong secret":   otherKey,
		"HS512 alg":      hs512,
		"alg none":       none,
		"no exp":         noExp,
		"no userID":      noUser,
		"tampered claim": tampered,
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := m.Parse(tok); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
