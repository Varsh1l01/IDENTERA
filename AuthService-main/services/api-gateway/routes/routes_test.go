package routes

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	pbDev "github.com/Varsh1l01/IDENTERA/proto/developer"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func init() { gin.SetMode(gin.TestMode) }

func run(fn func(c *gin.Context)) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	fn(c)
	return w
}

func TestWriteGRPCErrorMapsStatus(t *testing.T) {
	cases := []struct {
		err      error
		wantCode int
		wantBody string
	}{
		{status.Error(codes.AlreadyExists, "email already registered"), 409, "email already registered"},
		{status.Error(codes.NotFound, "app not found"), 404, "app not found"},
		{status.Error(codes.PermissionDenied, "not the owner of this app"), 403, "not the owner"},
		{status.Error(codes.InvalidArgument, "at_least_one_auth_method_required"), 400, "at_least_one_auth_method_required"},
		{status.Error(codes.Internal, "pq: secret internal detail"), 500, "Internal Server Error"},
		{errors.New("plain error"), 500, "internal server error"},
	}
	for _, tc := range cases {
		w := run(func(c *gin.Context) { writeGRPCError(c, tc.err) })
		if w.Code != tc.wantCode || !strings.Contains(w.Body.String(), tc.wantBody) {
			t.Fatalf("%v -> %d %s, want %d containing %q", tc.err, w.Code, w.Body, tc.wantCode, tc.wantBody)
		}
		if strings.Contains(w.Body.String(), "rpc error") || strings.Contains(w.Body.String(), "secret internal") {
			t.Fatalf("internal details leaked: %s", w.Body)
		}
	}
}

func TestRateLimitPassedFailsClosed(t *testing.T) {
	w := run(func(c *gin.Context) {
		if rateLimitPassed(c, true, errors.New("redis down")) {
			t.Fatal("request allowed while limiter unavailable")
		}
	})
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503", w.Code)
	}
	w = run(func(c *gin.Context) {
		if rateLimitPassed(c, false, nil) {
			t.Fatal("request allowed over the limit")
		}
	})
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", w.Code)
	}
	run(func(c *gin.Context) {
		if !rateLimitPassed(c, true, nil) {
			t.Fatal("request within limit rejected")
		}
	})
}

func TestIsAllowedRedirectExactMatch(t *testing.T) {
	app := &pbDev.App{RedirectUrls: []string{"https://myapp.test/callback"}}
	for uri, want := range map[string]bool{
		"https://myapp.test/callback":           true,
		"https://myapp.test/callback/../evil":   false,
		"https://myapp.test/callback?x=1":       false,
		"https://evil.test/callback":            false,
		"https://myapp.test.evil.test/callback": false,
		"": false,
	} {
		if got := isAllowedRedirect(app, uri); got != want {
			t.Fatalf("isAllowedRedirect(%q) = %v, want %v", uri, got, want)
		}
	}
}

func TestBuildRedirectURLWithFragment(t *testing.T) {
	got := buildRedirectURLWithFragment("https://myapp.test/cb", url.Values{"access_token": {"abc"}})
	if got != "https://myapp.test/cb#access_token=abc" {
		t.Fatalf("got %s", got)
	}
}

func TestExtractStringClaim(t *testing.T) {
	if v, ok := extractStringClaim("app_1"); !ok || v != "app_1" {
		t.Fatal("string aud not extracted")
	}
	if v, ok := extractStringClaim([]interface{}{"app_2"}); !ok || v != "app_2" {
		t.Fatal("array aud not extracted")
	}
	if _, ok := extractStringClaim(42); ok {
		t.Fatal("non-string aud accepted")
	}
}
