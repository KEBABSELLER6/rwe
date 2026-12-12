package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/oidc"
)

type fakeChecker map[string]error

func (f fakeChecker) Check(_ context.Context, token string) error {
	if err, ok := f[token]; ok {
		return err
	}
	return oidc.ErrInvalidToken
}

func TestRequireAuth(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	checker := fakeChecker{
		"member":   nil,
		"outsider": oidc.ErrMissingGroup,
		"idp-down": errors.New("userinfo: connection refused"),
	}

	tests := []struct {
		name, token, header string
		checker             TokenChecker
		want                int
	}{
		{"no auth configured", "", "", nil, http.StatusNoContent},
		{"right token", "s3cret", "Bearer s3cret", nil, http.StatusNoContent},
		{"missing header", "s3cret", "", nil, http.StatusUnauthorized},
		{"wrong token", "s3cret", "Bearer nope", nil, http.StatusUnauthorized},
		{"no scheme", "s3cret", "s3cret", nil, http.StatusUnauthorized},
		{"static token with oidc", "s3cret", "Bearer s3cret", checker, http.StatusNoContent},
		{"oidc member", "s3cret", "Bearer member", checker, http.StatusNoContent},
		{"oidc only", "", "Bearer member", checker, http.StatusNoContent},
		{"oidc missing group", "", "Bearer outsider", checker, http.StatusForbidden},
		{"oidc invalid token", "", "Bearer expired", checker, http.StatusUnauthorized},
		{"oidc missing header", "", "", checker, http.StatusUnauthorized},
		{"oidc provider down", "", "Bearer idp-down", checker, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/jobs/x", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			RequireAuth(tt.token, tt.checker, ok).ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func login(t *testing.T, h http.Handler, token, next string) *httptest.ResponseRecorder {
	t.Helper()
	form := url.Values{"token": {token}, "next": {next}}
	req := httptest.NewRequest(http.MethodPost, "/ui/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSessionLogin(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := RequireAuth("s3cret", nil, ok)

	if rec := login(t, h, "nope", ""); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "invalid token") {
		t.Fatalf("wrong token = %d %s", rec.Code, rec.Body)
	}

	rec := login(t, h, "s3cret", "/ui/jobs/x")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/ui/jobs/x" {
		t.Fatalf("login = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookies = %+v", cookies)
	}
	session := cookies[0]

	tampered := *session
	tampered.Value = "9999999999." + strings.Repeat("0", 64)

	tests := []struct {
		name, method, path string
		cookie             *http.Cookie
		want               int
	}{
		{"read with session", http.MethodGet, "/jobs/x", session, http.StatusNoContent},
		{"ui with session", http.MethodGet, "/ui/", session, http.StatusNoContent},
		{"write with session", http.MethodDelete, "/jobs/x", session, http.StatusUnauthorized},
		{"tampered session", http.MethodGet, "/jobs/x", &tampered, http.StatusUnauthorized},
		{"api without session", http.MethodGet, "/jobs/x", nil, http.StatusUnauthorized},
		{"ui without session", http.MethodGet, "/ui/jobs/x", nil, http.StatusFound},
		{"login page", http.MethodGet, "/ui/login", nil, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.cookie != nil {
				req.AddCookie(tt.cookie)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if tt.want == http.StatusFound && rec.Header().Get("Location") != "/ui/login?next=%2Fui%2Fjobs%2Fx" {
				t.Errorf("location = %q", rec.Header().Get("Location"))
			}
		})
	}
}

func TestSessionExpires(t *testing.T) {
	a := &auth{key: []byte("k")}
	req := httptest.NewRequest(http.MethodGet, "/jobs/x", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: a.sign(time.Now().Add(-time.Minute))})
	if a.validSession(req) {
		t.Error("expired session is valid")
	}
}

func TestLogoutClearsSession(t *testing.T) {
	h := RequireAuth("s3cret", nil, http.NotFoundHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ui/logout", nil))
	cookies := rec.Result().Cookies()
	if rec.Code != http.StatusSeeOther || len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Fatalf("logout = %d %+v", rec.Code, cookies)
	}
}

func TestSafeNext(t *testing.T) {
	for next, want := range map[string]string{
		"":                     "/ui/",
		"/ui/jobs/x":           "/ui/jobs/x",
		"//evil.example/ui/":   "/ui/",
		"https://evil.example": "/ui/",
		"/jobs/x":              "/ui/",
		"/ui/\\evil":           "/ui/",
	} {
		if got := safeNext(next); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", next, got, want)
		}
	}
}
