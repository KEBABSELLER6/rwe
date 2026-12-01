package oidc

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

func newTestSource(t *testing.T, issuer string, stored *oauth2.Token) (*StoredTokenSource, TokenStore) {
	t.Helper()
	keyring.MockInit()
	store := TokenStore{File: filepath.Join(t.TempDir(), "token.json")}
	if stored != nil {
		if _, err := store.Save(issuer, stored); err != nil {
			t.Fatal(err)
		}
	}
	return NewStoredTokenSource(t.Context(), issuer, "rwe-cli", store), store
}

func TestStoredTokenSourceUsesValidToken(t *testing.T) {
	src, _ := newTestSource(t, "http://127.0.0.1:1/unreachable/", &oauth2.Token{AccessToken: "a", Expiry: time.Now().Add(time.Hour)})
	token, err := src.Token()
	if err != nil || token.AccessToken != "a" {
		t.Fatalf("Token = %+v, %v; want the stored token without contacting the issuer", token, err)
	}
}

func TestStoredTokenSourceRefreshesAndSaves(t *testing.T) {
	srv := fakeProvider(t, issuerPath)
	issuer := srv.URL + issuerPath
	src, store := newTestSource(t, issuer, &oauth2.Token{AccessToken: "old", RefreshToken: "refresh-1", Expiry: time.Now().Add(-time.Minute)})

	token, err := src.Token()
	if err != nil || token.AccessToken != "member-2" {
		t.Fatalf("Token = %+v, %v; want the refreshed token", token, err)
	}
	saved, err := store.Load(issuer)
	if err != nil || saved.RefreshToken != "refresh-2" {
		t.Fatalf("stored = %+v, %v; want the rotated refresh token", saved, err)
	}
}

func TestStoredTokenSourceRefreshesAfterCancel(t *testing.T) {
	srv := fakeProvider(t, issuerPath)
	issuer := srv.URL + issuerPath
	_, store := newTestSource(t, issuer, &oauth2.Token{AccessToken: "old", RefreshToken: "refresh-1", Expiry: time.Now().Add(-time.Minute)})

	ctx, cancel := context.WithCancel(t.Context())
	src := NewStoredTokenSource(ctx, issuer, "rwe-cli", store)
	cancel()

	if token, err := src.Token(); err != nil || token.AccessToken != "member-2" {
		t.Fatalf("Token = %+v, %v; want a refresh after Ctrl-C so the job can still be cancelled", token, err)
	}
}

func TestStoredTokenSourceUsesRefreshFromOtherProcess(t *testing.T) {
	otherRefreshWait = 0
	srv := fakeProvider(t, issuerPath)
	issuer := srv.URL + issuerPath
	src, store := newTestSource(t, issuer, &oauth2.Token{AccessToken: "old", RefreshToken: "used-by-other", Expiry: time.Now().Add(-time.Minute)})

	beforeRefreshRejected = func() {
		store.Save(issuer, &oauth2.Token{AccessToken: "from-other", RefreshToken: "rotated", Expiry: time.Now().Add(time.Hour)})
	}
	t.Cleanup(func() { beforeRefreshRejected = nil })

	if token, err := src.Token(); err != nil || token.AccessToken != "from-other" {
		t.Fatalf("Token = %+v, %v; want the token the other process saved", token, err)
	}
}

func TestStoredTokenSourceRefreshRejected(t *testing.T) {
	otherRefreshWait = 0
	srv := fakeProvider(t, issuerPath)
	src, _ := newTestSource(t, srv.URL+issuerPath, &oauth2.Token{AccessToken: "old", RefreshToken: "revoked", Expiry: time.Now().Add(-time.Minute)})
	if _, err := src.Token(); err == nil {
		t.Fatal("want an error for a rejected refresh token")
	}
}

func TestStoredTokenSourceNotLoggedIn(t *testing.T) {
	src, _ := newTestSource(t, testIssuer, nil)
	if _, err := src.Token(); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("Token = %v, want ErrNotLoggedIn", err)
	}
}
