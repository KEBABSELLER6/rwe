package oidc

import (
	"net/url"
	"testing"

	"golang.org/x/oauth2"
)

func TestBrowserLogin(t *testing.T) {
	srv := fakeProvider(t, issuerPath)
	c, err := NewGroupChecker(t.Context(), srv.URL+issuerPath, "rwe-cli", "rwe_users")
	if err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(c.AuthCodeURL("https://box/ui/callback", "state-1", "verifier-1"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	want := map[string]string{
		"client_id":             "rwe-cli",
		"redirect_uri":          "https://box/ui/callback",
		"response_type":         "code",
		"state":                 "state-1",
		"code_challenge_method": "S256",
		"code_challenge":        oauth2.S256ChallengeFromVerifier("verifier-1"),
		"scope":                 "openid groups email",
	}
	if u.Path != "/authorize" {
		t.Errorf("path = %q", u.Path)
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}

	token, err := c.Exchange(t.Context(), "https://box/ui/callback", "code-1", "verifier-1")
	if err != nil || token != "browser" {
		t.Fatalf("exchange = %q, %v", token, err)
	}
	if _, err := c.Exchange(t.Context(), "https://box/ui/callback", "code-1", "wrong"); err == nil {
		t.Error("exchange with the wrong verifier succeeded")
	}
}
