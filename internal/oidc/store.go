package oidc

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

const (
	keyringService = "rwe"
	keyringUser    = "oidc-token"
)

var ErrNotLoggedIn = errors.New("not logged in, run rwe login")

type storedToken struct {
	Issuer string        `json:"issuer"`
	Token  *oauth2.Token `json:"token"`
}

type TokenStore struct {
	File string
}

func (s TokenStore) Save(issuer string, token *oauth2.Token) (where string, err error) {
	raw, err := json.Marshal(storedToken{Issuer: issuer, Token: token})
	if err != nil {
		return "", err
	}
	if err := keyring.Set(keyringService, keyringUser, string(raw)); err == nil {
		if err := os.Remove(s.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		return "the OS keyring", nil
	}
	if err := os.MkdirAll(filepath.Dir(s.File), 0o700); err != nil {
		return "", err
	}
	return s.File + " (no OS keyring available)", os.WriteFile(s.File, raw, 0o600)
}

func (s TokenStore) Load(issuer string) (*oauth2.Token, error) {
	raw, err := keyring.Get(keyringService, keyringUser)
	if err != nil {
		file, fileErr := os.ReadFile(s.File)
		if fileErr != nil {
			return nil, ErrNotLoggedIn
		}
		raw = string(file)
	}
	var stored storedToken
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, fmt.Errorf("read stored token: %w", err)
	}
	if stored.Issuer != issuer || stored.Token == nil {
		return nil, ErrNotLoggedIn
	}
	return stored.Token, nil
}

func (s TokenStore) Delete() error {
	keyringErr := keyring.Delete(keyringService, keyringUser)
	fileErr := os.Remove(s.File)
	switch {
	case fileErr == nil:
		keyringErr = nil
	case errors.Is(fileErr, fs.ErrNotExist):
		fileErr = nil
	}
	if errors.Is(keyringErr, keyring.ErrNotFound) {
		keyringErr = nil
	}
	return errors.Join(keyringErr, fileErr)
}
