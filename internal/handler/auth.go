package handler

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/KEBABSELLER6/rwe/internal/oidc"
)

const (
	sessionCookie = "rwe_session"
	sessionTTL    = 7 * 24 * time.Hour
)

type TokenChecker interface {
	Check(ctx context.Context, token string) error
}

type auth struct {
	token   string
	checker TokenChecker
	login   BrowserLogin
	key     []byte
}

func RequireAuth(token string, checker TokenChecker, next http.Handler) http.Handler {
	if token == "" && checker == nil {
		return next
	}
	a := &auth{token: token, checker: checker, key: make([]byte, 32)}
	rand.Read(a.key)
	a.login, _ = checker.(BrowserLogin)

	mux := http.NewServeMux()
	if a.login != nil {
		mux.HandleFunc("GET /ui/login/oidc", a.handleOIDCStart)
		mux.HandleFunc("GET /ui/callback", a.handleOIDCCallback)
	}
	mux.HandleFunc("GET /ui/login", a.handleLoginPage)
	mux.HandleFunc("POST /ui/login", a.handleLogin)
	mux.HandleFunc("POST /ui/logout", handleLogout)
	mux.Handle("GET /ui/static/{name}", next)
	mux.Handle("/", a.guard(next))
	return mux
}

func (a *auth) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer, hasBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch {
		case hasBearer:
			if status, msg := a.check(r.Context(), bearer); status != http.StatusOK {
				deny(w, status, msg)
				return
			}
		case isRead(r) && a.validSession(r):
		case isRead(r) && isUIPath(r.URL.Path):
			http.Redirect(w, r, "/ui/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		default:
			deny(w, http.StatusUnauthorized, "")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *auth) check(ctx context.Context, token string) (int, string) {
	switch {
	case token == "":
		return http.StatusUnauthorized, ""
	case a.token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(a.token)) == 1:
		return http.StatusOK, ""
	case a.checker == nil:
		return http.StatusUnauthorized, ""
	}
	err := a.checker.Check(ctx, token)
	switch {
	case err == nil:
		return http.StatusOK, ""
	case errors.Is(err, oidc.ErrInvalidToken):
		return http.StatusUnauthorized, ""
	case errors.Is(err, oidc.ErrMissingGroup):
		return http.StatusForbidden, "token lacks the required group"
	default:
		slog.Error("check token", "err", err)
		return http.StatusServiceUnavailable, "cannot check the token right now"
	}
}

func deny(w http.ResponseWriter, status int, msg string) {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
		msg = "missing or invalid token"
	}
	writeJSON(w, status, ErrorResponse{Message: msg})
}

type loginPage struct {
	Next  string
	Error string
	OIDC  bool
}

func (a *auth) renderLogin(w http.ResponseWriter, r *http.Request, status int, next, msg string) {
	renderPage(w, r, status, "login", loginPage{Next: next, Error: msg, OIDC: a.login != nil})
}

func (a *auth) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	a.renderLogin(w, r, http.StatusOK, safeNext(r.URL.Query().Get("next")), "")
}

func (a *auth) handleLogin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	next := safeNext(r.PostFormValue("next"))
	if status, msg := a.check(r.Context(), r.PostFormValue("token")); status != http.StatusOK {
		if msg == "" {
			msg = "invalid token"
		}
		a.renderLogin(w, r, status, next, msg)
		return
	}

	a.startSession(w, r)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (a *auth) startSession(w http.ResponseWriter, r *http.Request) {
	expires := time.Now().Add(sessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    a.seal("", expires),
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteStrictMode,
	})
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/ui/login", http.StatusSeeOther)
}

func (a *auth) validSession(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	_, ok := a.open(c.Value)
	return ok
}

func (a *auth) seal(payload string, expires time.Time) string {
	msg := strconv.FormatInt(expires.Unix(), 10) + "." + payload
	return msg + "." + hex.EncodeToString(a.mac(msg))
}

func (a *auth) open(value string) (string, bool) {
	msg, sig, ok := cutLast(value, ".")
	if !ok {
		return "", false
	}
	got, err := hex.DecodeString(sig)
	if err != nil || !hmac.Equal(got, a.mac(msg)) {
		return "", false
	}
	exp, payload, _ := strings.Cut(msg, ".")
	unix, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || !time.Now().Before(time.Unix(unix, 0)) {
		return "", false
	}
	return payload, true
}

func cutLast(s, sep string) (string, string, bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

func (a *auth) mac(msg string) []byte {
	h := hmac.New(sha256.New, a.key)
	h.Write([]byte(msg))
	return h.Sum(nil)
}

func isRead(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}

func isUIPath(path string) bool {
	return path == "/" || path == "/ui" || strings.HasPrefix(path, "/ui/")
}

func safeNext(next string) string {
	if !strings.HasPrefix(next, "/ui/") || strings.ContainsAny(next, "\\\r\n") {
		return "/ui/"
	}
	return next
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}
