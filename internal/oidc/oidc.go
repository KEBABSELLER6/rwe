package oidc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrMissingGroup = errors.New("missing group")
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

const userinfoCacheTTL = time.Minute

type GroupChecker struct {
	provider *gooidc.Provider
	verifier *gooidc.IDTokenVerifier
	clientID string
	group    string

	now   func() time.Time
	mu    sync.Mutex
	cache map[[sha256.Size]byte]cachedCheck
}

type cachedCheck struct {
	err   error
	until time.Time
}

func NewGroupChecker(ctx context.Context, issuer, clientID, group string) (*GroupChecker, error) {
	provider, err := gooidc.NewProvider(gooidc.ClientContext(ctx, httpClient), issuer)
	if err != nil {
		return nil, fmt.Errorf("discover %s: %w", issuer, err)
	}
	verifier := provider.Verifier(&gooidc.Config{ClientID: clientID})
	return &GroupChecker{provider: provider, verifier: verifier, clientID: clientID, group: group, now: time.Now, cache: map[[sha256.Size]byte]cachedCheck{}}, nil
}

func (c *GroupChecker) Check(ctx context.Context, token string) error {
	if _, err := c.verifier.Verify(gooidc.ClientContext(ctx, httpClient), token); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	key := sha256.Sum256([]byte(token))
	c.mu.Lock()
	cached, ok := c.cache[key]
	c.mu.Unlock()
	if ok && c.now().Before(cached.until) {
		return cached.err
	}

	err := c.checkGroup(ctx, token)
	if err == nil || errors.Is(err, ErrMissingGroup) {
		c.remember(key, err)
	}
	return err
}

func (c *GroupChecker) remember(key [sha256.Size]byte, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for k, v := range c.cache {
		if !now.Before(v.until) {
			delete(c.cache, k)
		}
	}
	c.cache[key] = cachedCheck{err: err, until: now.Add(userinfoCacheTTL)}
}

func (c *GroupChecker) checkGroup(ctx context.Context, token string) error {
	tokens := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	info, err := c.provider.UserInfo(gooidc.ClientContext(ctx, httpClient), tokens)
	switch {
	case err == nil:
	case rejectedStatus(err):
		return fmt.Errorf("%w: %v", ErrInvalidToken, err)
	default:
		return fmt.Errorf("userinfo: %w", err)
	}

	var claims struct {
		Groups any `json:"groups"`
	}
	if err := info.Claims(&claims); err != nil {
		return fmt.Errorf("userinfo claims: %w", err)
	}
	if !hasGroup(claims.Groups, c.group) {
		return ErrMissingGroup
	}
	return nil
}

func rejectedStatus(err error) bool {
	status, _, _ := strings.Cut(err.Error(), " ")
	switch status {
	case "400", "401", "403":
		return true
	}
	return false
}

func hasGroup(groups any, want string) bool {
	switch groups := groups.(type) {
	case string:
		return groups == want
	case []any:
		return slices.Contains(groups, any(want))
	}
	return false
}
