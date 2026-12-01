package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrMissingGroup = errors.New("missing group")
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

type GroupChecker struct {
	provider *gooidc.Provider
	verifier *gooidc.IDTokenVerifier
	group    string
}

func NewGroupChecker(ctx context.Context, issuer, clientID, group string) (*GroupChecker, error) {
	provider, err := gooidc.NewProvider(gooidc.ClientContext(ctx, httpClient), issuer)
	if err != nil {
		return nil, fmt.Errorf("discover %s: %w", issuer, err)
	}
	verifier := provider.Verifier(&gooidc.Config{ClientID: clientID})
	return &GroupChecker{provider: provider, verifier: verifier, group: group}, nil
}

func (c *GroupChecker) Check(ctx context.Context, token string) error {
	if _, err := c.verifier.Verify(gooidc.ClientContext(ctx, httpClient), token); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	tokens := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	info, err := c.provider.UserInfo(gooidc.ClientContext(ctx, httpClient), tokens)
	var unreachable *url.Error
	switch {
	case errors.As(err, &unreachable):
		return fmt.Errorf("userinfo: %w", err)
	case err != nil:
		return fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	var claims struct {
		Groups []string `json:"groups"`
	}
	if err := info.Claims(&claims); err != nil {
		return fmt.Errorf("userinfo claims: %w", err)
	}
	if !slices.Contains(claims.Groups, c.group) {
		return ErrMissingGroup
	}
	return nil
}
