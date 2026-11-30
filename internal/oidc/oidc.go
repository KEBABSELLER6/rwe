package oidc

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrMissingGroup = errors.New("missing group")
)

const requestTimeout = 10 * time.Second

type Provider struct {
	Issuer              string `json:"issuer"`
	DeviceAuthorization string `json:"device_authorization_endpoint"`
	Token               string `json:"token_endpoint"`
	UserInfo            string `json:"userinfo_endpoint"`
}

func Discover(ctx context.Context, issuer string) (Provider, error) {
	var p Provider
	url := strings.TrimSuffix(issuer, "/") + "/.well-known/openid-configuration"
	if err := getJSON(ctx, url, "", &p); err != nil {
		return p, fmt.Errorf("discover %s: %w", issuer, err)
	}
	if strings.TrimSuffix(p.Issuer, "/") != strings.TrimSuffix(issuer, "/") {
		return p, fmt.Errorf("discover %s: document is for issuer %q", issuer, p.Issuer)
	}
	return p, nil
}

type GroupChecker struct {
	UserInfoURL string
	Group       string
}

func (c GroupChecker) Check(ctx context.Context, token string) error {
	var info struct {
		Groups []string `json:"groups"`
	}
	if err := getJSON(ctx, c.UserInfoURL, token, &info); err != nil {
		return fmt.Errorf("userinfo: %w", err)
	}
	if !slices.Contains(info.Groups, c.Group) {
		return ErrMissingGroup
	}
	return nil
}

func getJSON(ctx context.Context, url, token string, v any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case token != "" && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden):
		return ErrInvalidToken
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return json.UnmarshalRead(resp.Body, v)
}
