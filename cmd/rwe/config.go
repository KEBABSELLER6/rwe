package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func mergeFile(cfg *config, path string, userFile bool) error {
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
	if !userFile {
		if keys := userOnlyKeys(file); len(keys) > 0 {
			return fmt.Errorf("config %s: %s belong in ~/.config/rwe/config.json, not in a project file anyone can commit", path, strings.Join(keys, ", "))
		}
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

func userOnlyKeys(file config) []string {
	var keys []string
	for key, value := range map[string]string{
		"server":         file.Server,
		"token":          file.Token,
		"oidc_issuer":    file.OIDCIssuer,
		"oidc_client_id": file.OIDCClientID,
	} {
		if value != "" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

func mergeEnv(field *string, key string) {
	if v := os.Getenv(key); v != "" {
		*field = v
	}
}
