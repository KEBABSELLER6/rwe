package handler

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/oauth2"
)

const (
	oidcCookie = "rwe_oidc"
	oidcTTL    = 10 * time.Minute
)

type BrowserLogin interface {
	AuthCodeURL(redirectURI, state, verifier string) string
	Exchange(ctx context.Context, redirectURI, code, verifier string) (string, error)
}

func (a *auth) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	state, verifier := rand.Text(), oauth2.GenerateVerifier()
	flow := url.Values{"state": {state}, "verifier": {verifier}, "next": {safeNext(r.URL.Query().Get("next"))}}
	http.SetCookie(w, &http.Cookie{
		Name:     oidcCookie,
		Value:    a.seal(flow.Encode(), time.Now().Add(oidcTTL)),
		Path:     "/ui/callback",
		MaxAge:   int(oidcTTL.Seconds()),
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, a.login.AuthCodeURL(callbackURL(r), state, verifier), http.StatusFound)
}

func (a *auth) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Path: "/ui/callback", MaxAge: -1, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode})

	flow, ok := a.oidcFlow(r)
	if !ok {
		a.renderLogin(w, r, http.StatusBadRequest, "/ui/", "login expired, try again")
		return
	}
	next, q := flow.Get("next"), r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(flow.Get("state"))) != 1 {
		a.renderLogin(w, r, http.StatusBadRequest, next, "login state does not match, try again")
		return
	}
	if e := q.Get("error"); e != "" {
		a.renderLogin(w, r, http.StatusUnauthorized, next, "provider refused the login: "+e)
		return
	}

	token, err := a.login.Exchange(r.Context(), callbackURL(r), q.Get("code"), flow.Get("verifier"))
	if err != nil {
		a.renderLogin(w, r, http.StatusUnauthorized, next, "provider rejected the login code, try again")
		return
	}
	if status, msg := a.check(r.Context(), token); status != http.StatusOK {
		if msg == "" {
			msg = "provider returned an invalid token"
		}
		a.renderLogin(w, r, status, next, msg)
		return
	}

	a.startSession(w, r)
	renderPage(w, r, http.StatusOK, "continue", next)
}

func (a *auth) oidcFlow(r *http.Request) (url.Values, bool) {
	c, err := r.Cookie(oidcCookie)
	if err != nil {
		return nil, false
	}
	payload, ok := a.open(c.Value)
	if !ok {
		return nil, false
	}
	flow, err := url.ParseQuery(payload)
	return flow, err == nil
}

func callbackURL(r *http.Request) string {
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/ui/callback"
}
