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
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: a.seal("", time.Now().Add(-time.Minute))})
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

type fakeLogin struct {
	fakeChecker
	verifier string
}

func (f *fakeLogin) AuthCodeURL(redirectURI, state, verifier string) string {
	f.verifier = verifier
	return "https://idp.example/authorize?" + url.Values{"state": {state}, "redirect_uri": {redirectURI}}.Encode()
}

func (f *fakeLogin) Exchange(_ context.Context, redirectURI, code, verifier string) (string, error) {
	if verifier != f.verifier || redirectURI != "http://example.com/ui/callback" || code == "bad" {
		return "", errors.New("invalid_grant")
	}
	return code, nil
}

func startOIDC(t *testing.T, h http.Handler) (state string, flow *http.Cookie) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/login/oidc?next=/ui/jobs/x", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("start = %d", rec.Code)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookies = %+v", cookies)
	}
	return loc.Query().Get("state"), cookies[0]
}

func TestOIDCLogin(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := RequireAuth("", &fakeLogin{fakeChecker: fakeChecker{"member": nil, "outsider": oidc.ErrMissingGroup}}, ok)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/login", nil))
	if !strings.Contains(rec.Body.String(), "/ui/login/oidc") {
		t.Error("login page has no OIDC link")
	}

	callback := func(query string, flow *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/ui/callback?"+query, nil)
		if flow != nil {
			req.AddCookie(flow)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	state, flow := startOIDC(t, h)
	rec = callback("code=member&state="+state, flow)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/ui/jobs/x") {
		t.Fatalf("callback = %d %s", rec.Code, rec.Body)
	}
	var session *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			session = c
		}
	}
	if session == nil {
		t.Fatal("no session cookie")
	}
	req := httptest.NewRequest(http.MethodGet, "/jobs/x", nil)
	req.AddCookie(session)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Errorf("read with oidc session = %d", rec.Code)
	}

	tests := []struct {
		name, query string
		noFlow      bool
		want        int
	}{
		{"no flow cookie", "code=member&state=" + state, true, http.StatusBadRequest},
		{"wrong state", "code=member&state=other", false, http.StatusBadRequest},
		{"provider error", "error=access_denied&state=" + state, false, http.StatusUnauthorized},
		{"bad code", "code=bad&state=" + state, false, http.StatusUnauthorized},
		{"missing group", "code=outsider&state=" + state, false, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cookie := flow
			if tt.noFlow {
				cookie = nil
			}
			if rec := callback(tt.query, cookie); rec.Code != tt.want {
				t.Errorf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestNoOIDCLinkWithTokenOnly(t *testing.T) {
	h := RequireAuth("s3cret", nil, http.NotFoundHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/login", nil))
	if strings.Contains(rec.Body.String(), "/ui/login/oidc") {
		t.Error("login page offers OIDC without an issuer")
	}
}
