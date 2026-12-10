package middleware

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func init() { gin.SetMode(gin.TestMode) }

func serve(h gin.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	r := gin.New()
	r.Use(h)
	r.Any("/x", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestCORSWildcard(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Origin", "https://any.test")
	w := serve(CORSMiddleware([]string{"*"}), req)
	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("wildcard origin not set")
	}
}

func TestCORSAllowlist(t *testing.T) {
	mw := CORSMiddleware([]string{"https://dash.test"})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Origin", "https://dash.test")
	if got := serve(mw, req).Header().Get("Access-Control-Allow-Origin"); got != "https://dash.test" {
		t.Fatalf("allowed origin not echoed: %q", got)
	}
	req = httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Origin", "https://evil.test")
	if got := serve(mw, req).Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("disallowed origin got CORS header %q", got)
	}
	pre := httptest.NewRequest(http.MethodOptions, "/x", nil)
	if serve(mw, pre).Code != http.StatusNoContent {
		t.Fatal("preflight not answered with 204")
	}
}

func bearer(tok string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	return req
}

func TestAuthMiddlewareAlgorithmPinning(t *testing.T) {
	secret := "test-secret"
	claims := jwt.MapClaims{"developer_id": "dev-1", "email": "d@test", "exp": time.Now().Add(time.Hour).Unix()}

	good, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if w := serve(AuthMiddleware(secret), bearer(good)); w.Code != http.StatusOK {
		t.Fatalf("valid developer token rejected: %d", w.Code)
	}

	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	rs, _ := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(k)
	if w := serve(AuthMiddleware(secret), bearer(rs)); w.Code != http.StatusUnauthorized {
		t.Fatalf("RS256 token accepted by HMAC-only middleware: %d", w.Code)
	}

	wrong, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("other"))
	if w := serve(AuthMiddleware(secret), bearer(wrong)); w.Code != http.StatusUnauthorized {
		t.Fatal("token with wrong secret accepted")
	}

	expired, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"developer_id": "dev-1", "exp": time.Now().Add(-time.Minute).Unix()}).SignedString([]byte(secret))
	if w := serve(AuthMiddleware(secret), bearer(expired)); w.Code != http.StatusUnauthorized {
		t.Fatal("expired token accepted")
	}

	if w := serve(AuthMiddleware(secret), httptest.NewRequest(http.MethodGet, "/x", nil)); w.Code != http.StatusUnauthorized {
		t.Fatal("missing token accepted")
	}
}
