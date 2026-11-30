package handler

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/KEBABSELLER6/rwe/internal/oidc"
)

type TokenChecker interface {
	Check(ctx context.Context, token string) error
}

func RequireAuth(token string, checker TokenChecker, next http.Handler) http.Handler {
	if token == "" && checker == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch {
		case !ok || bearer == "":
			unauthorized(w)
		case token != "" && subtle.ConstantTimeCompare([]byte(bearer), []byte(token)) == 1:
			next.ServeHTTP(w, r)
		case checker == nil:
			unauthorized(w)
		default:
			err := checker.Check(r.Context(), bearer)
			switch {
			case err == nil:
				next.ServeHTTP(w, r)
			case errors.Is(err, oidc.ErrInvalidToken):
				unauthorized(w)
			case errors.Is(err, oidc.ErrMissingGroup):
				writeJSON(w, http.StatusForbidden, ErrorResponse{Message: "token lacks the required group"})
			default:
				slog.Error("check token", "err", err)
				writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Message: "cannot check the token right now"})
			}
		}
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeJSON(w, http.StatusUnauthorized, ErrorResponse{Message: "missing or invalid token"})
}
