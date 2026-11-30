package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/KEBABSELLER6/rwe/internal/oidc"
	"golang.org/x/oauth2"
)

func loginCmd(ctx context.Context, cfg config) error {
	if cfg.OIDCIssuer == "" || cfg.OIDCClientID == "" {
		return errors.New("login needs oidc_issuer and oidc_client_id in ~/.config/rwe/config.json")
	}
	store, err := tokenStore()
	if err != nil {
		return err
	}
	token, err := oidc.Login(ctx, cfg.OIDCIssuer, cfg.OIDCClientID, func(url, code string) {
		fmt.Fprintf(os.Stderr, "Open %s\nand check that it shows the code %s\n", url, code)
	})
	if err != nil {
		return err
	}
	where, err := store.Save(cfg.OIDCIssuer, token)
	if err != nil {
		return fmt.Errorf("save login: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Logged in, token saved in %s\n", where)
	return nil
}

func logoutCmd() error {
	store, err := tokenStore()
	if err != nil {
		return err
	}
	return store.Delete()
}

func tokenSource(ctx context.Context, cfg config) (oauth2.TokenSource, error) {
	switch {
	case cfg.Token != "":
		return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: cfg.Token}), nil
	case cfg.OIDCIssuer != "":
		store, err := tokenStore()
		if err != nil {
			return nil, err
		}
		return oidc.NewStoredTokenSource(ctx, cfg.OIDCIssuer, cfg.OIDCClientID, store), nil
	}
	return nil, nil
}

func tokenStore() (oidc.TokenStore, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return oidc.TokenStore{}, err
	}
	return oidc.TokenStore{File: filepath.Join(dir, "rwe", "token.json")}, nil
}
