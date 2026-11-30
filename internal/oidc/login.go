package oidc

import (
	"cmp"
	"context"
	"fmt"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var loginScopes = []string{"openid", "offline_access", "groups", "email"}

func Login(ctx context.Context, issuer, clientID string, prompt func(url, code string)) (*oauth2.Token, error) {
	provider, err := gooidc.NewProvider(gooidc.ClientContext(ctx, httpClient), issuer)
	if err != nil {
		return nil, fmt.Errorf("discover %s: %w", issuer, err)
	}
	conf := &oauth2.Config{ClientID: clientID, Endpoint: provider.Endpoint(), Scopes: loginScopes}
	if conf.Endpoint.DeviceAuthURL == "" {
		return nil, fmt.Errorf("%s offers no device login", issuer)
	}

	auth, err := conf.DeviceAuth(ctx)
	if err != nil {
		return nil, fmt.Errorf("start device login: %w", err)
	}
	prompt(cmp.Or(auth.VerificationURIComplete, auth.VerificationURI), auth.UserCode)

	token, err := conf.DeviceAccessToken(ctx, auth)
	if err != nil {
		return nil, fmt.Errorf("device login: %w", err)
	}
	return token, nil
}
