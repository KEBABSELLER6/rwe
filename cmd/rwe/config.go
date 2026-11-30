package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const projectConfigFile = ".rwe.json"

type config struct {
	Server    string   `json:"server"`
	Image     string   `json:"image"`
	Caches    []string `json:"caches"`
	Artifacts []string `json:"artifacts"`
	Token     string   `json:"token"`

	OIDCIssuer   string `json:"oidc_issuer"`
	OIDCClientID string `json:"oidc_client_id"`

	dir string
}

var defaultConfig = config{
	Server: "http://localhost:8999",
	Image:  "golang:1.27",
}

func loadConfig(dir string) (config, error) {
	cfg := defaultConfig
	cfg.dir = dir

	if userDir, err := os.UserConfigDir(); err == nil {
		if err := mergeFile(&cfg, filepath.Join(userDir, "rwe", "config.json"), true); err != nil {
			return config{}, err
		}
	}
	if err := mergeFile(&cfg, filepath.Join(dir, projectConfigFile), false); err != nil {
		return config{}, err
	}

	mergeEnv(&cfg.Server, "RWE_URL")
	mergeEnv(&cfg.Token, "RWE_TOKEN")
	mergeEnv(&cfg.Image, "RWE_IMAGE")
	return cfg, nil
}

func mergeFile(cfg *config, path string, allowToken bool) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	var file config
	if err := json.Unmarshal(raw, &file, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("config %s: %w", path, err)
	}
	if file.Token != "" && !allowToken {
		return fmt.Errorf("config %s: token belongs in ~/.config/rwe/config.json or RWE_TOKEN, not in a project file", path)
	}
	if file.Server != "" {
		cfg.Server = file.Server
	}
	if file.Image != "" {
		cfg.Image = file.Image
	}
	if file.Caches != nil {
		cfg.Caches = file.Caches
	}
	if file.Artifacts != nil {
		cfg.Artifacts = file.Artifacts
	}
	if file.Token != "" {
		cfg.Token = file.Token
	}
	if file.OIDCIssuer != "" {
		cfg.OIDCIssuer = file.OIDCIssuer
	}
	if file.OIDCClientID != "" {
		cfg.OIDCClientID = file.OIDCClientID
	}
	return nil
}

func mergeEnv(field *string, key string) {
	if v := os.Getenv(key); v != "" {
		*field = v
	}
}
