package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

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
