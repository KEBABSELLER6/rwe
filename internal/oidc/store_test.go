package oidc

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

const testIssuer = "https://auth.example.com/application/o/rwe/"

func TestTokenStoreKeyring(t *testing.T) {
	keyring.MockInit()
	s := TokenStore{File: filepath.Join(t.TempDir(), "token.json")}

	where, err := s.Save(testIssuer, &oauth2.Token{AccessToken: "a", RefreshToken: "r"})
	if err != nil || where != "the OS keyring" {
		t.Fatalf("Save = %q, %v", where, err)
	}
	if _, err := os.Stat(s.File); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("token file written although the keyring worked: %v", err)
	}
	checkStored(t, s)
}

func TestTokenStoreFileFallback(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service"))
	s := TokenStore{File: filepath.Join(t.TempDir(), "rwe", "token.json")}

	if _, err := s.Save(testIssuer, &oauth2.Token{AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.File)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("token file = %v, %v; want mode 600", info, err)
	}
	checkStored(t, s)
}

func TestTokenStoreDeleteWithoutKeyring(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service"))
	s := TokenStore{File: filepath.Join(t.TempDir(), "token.json")}
	if err := s.Delete(); err != nil {
		t.Fatalf("Delete with nothing stored = %v, want nil", err)
	}
}

func checkStored(t *testing.T, s TokenStore) {
	t.Helper()
	token, err := s.Load(testIssuer)
	if err != nil || token.AccessToken != "a" || token.RefreshToken != "r" {
		t.Fatalf("Load = %+v, %v", token, err)
	}
	if _, err := s.Load("https://other.example.com/"); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("Load for another issuer = %v, want ErrNotLoggedIn", err)
	}
	if err := s.Delete(); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := s.Load(testIssuer); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("Load after Delete = %v, want ErrNotLoggedIn", err)
	}
}
