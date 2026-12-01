package oidc

import (
	"context"
	"fmt"
	"sync"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type StoredTokenSource struct {
	ctx      context.Context
	issuer   string
	clientID string
	store    TokenStore

	mu    sync.Mutex
	token *oauth2.Token
}

func NewStoredTokenSource(ctx context.Context, issuer, clientID string, store TokenStore) *StoredTokenSource {
	return &StoredTokenSource{ctx: context.WithoutCancel(ctx), issuer: issuer, clientID: clientID, store: store}
}

func (s *StoredTokenSource) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token.Valid() {
		return s.token, nil
	}

	stored, err := s.store.Load(s.issuer)
	if err != nil {
		return nil, err
	}
	if stored.Valid() {
		s.token = stored
		return stored, nil
	}

	provider, err := gooidc.NewProvider(gooidc.ClientContext(s.ctx, httpClient), s.issuer)
	if err != nil {
		return nil, fmt.Errorf("discover %s: %w", s.issuer, err)
	}
	conf := &oauth2.Config{ClientID: s.clientID, Endpoint: provider.Endpoint()}
	fresh, err := conf.TokenSource(context.WithValue(s.ctx, oauth2.HTTPClient, httpClient), stored).Token()
	if err != nil {
		return nil, fmt.Errorf("refresh login, run rwe login if it keeps failing: %w", err)
	}
	if _, err := s.store.Save(s.issuer, fresh); err != nil {
		return nil, fmt.Errorf("save refreshed login: %w", err)
	}
	s.token = fresh
	return fresh, nil
}
