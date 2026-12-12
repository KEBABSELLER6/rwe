package oidc

import (
	"context"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var browserScopes = []string{"openid", "groups", "email"}

func (c *GroupChecker) AuthCodeURL(redirectURI, state, verifier string) string {
	return c.browserConfig(redirectURI).AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

func (c *GroupChecker) Exchange(ctx context.Context, redirectURI, code, verifier string) (string, error) {
	token, err := c.browserConfig(redirectURI).Exchange(gooidc.ClientContext(ctx, httpClient), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}

func (c *GroupChecker) browserConfig(redirectURI string) *oauth2.Config {
	endpoint := c.provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &oauth2.Config{ClientID: c.clientID, Endpoint: endpoint, RedirectURL: redirectURI, Scopes: browserScopes}
}
