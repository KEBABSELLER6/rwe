package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func setup(t *testing.T, user, project string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("RWE_URL", "")
	t.Setenv("RWE_IMAGE", "")
	t.Setenv("RWE_TOKEN", "")

	if user != "" {
		write(t, filepath.Join(home, "rwe", "config.json"), user)
	}
	dir := t.TempDir()
	if project != "" {
		write(t, filepath.Join(dir, projectConfigFile), project)
	}
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(setup(t, "", ""))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != defaultConfig.Server || cfg.Image != defaultConfig.Image {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestConfigLayering(t *testing.T) {
	dir := setup(t,
		`{"server": "http://box:8999", "image": "user-image"}`,
		`{"image": "project-image"}`,
	)

	cfg, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != "http://box:8999" || cfg.Image != "project-image" || cfg.dir != dir {
		t.Fatalf("cfg = %+v, want user server, project image", cfg)
	}

	t.Setenv("RWE_URL", "http://env:1")
	t.Setenv("RWE_IMAGE", "env-image")
	cfg, err = loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != "http://env:1" || cfg.Image != "env-image" {
		t.Fatalf("cfg = %+v, want env to win", cfg)
	}
}

func TestConfigRejectsTypos(t *testing.T) {
	_, err := loadConfig(setup(t, "", `{"imgae": "x"}`))
	if err == nil || !strings.Contains(err.Error(), projectConfigFile) {
		t.Fatalf("err = %v, want an error naming %s", err, projectConfigFile)
	}
}

func TestConfigCachesFromProjectReplaceUser(t *testing.T) {
	dir := setup(t, `{"caches": ["/tmp/user"]}`, `{"caches": ["/tmp/.cache/go-build"]}`)
	cfg, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Caches) != 1 || cfg.Caches[0] != "/tmp/.cache/go-build" {
		t.Fatalf("caches = %v, want the project's list", cfg.Caches)
	}
}

func TestConfigArtifactsFromProjectReplaceUser(t *testing.T) {
	dir := setup(t, `{"artifacts": ["user.out"]}`, `{"artifacts": ["coverage.out", "dist"]}`)
	cfg, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.Artifacts, []string{"coverage.out", "dist"}) {
		t.Fatalf("artifacts = %v, want the project's list", cfg.Artifacts)
	}
}

func TestConfigToken(t *testing.T) {
	dir := setup(t, `{"token": "from-user"}`, "")
	cfg, err := loadConfig(dir)
	if err != nil || cfg.Token != "from-user" {
		t.Fatalf("token = %q, err = %v, want from-user", cfg.Token, err)
	}

	t.Setenv("RWE_TOKEN", "from-env")
	if cfg, err = loadConfig(dir); err != nil || cfg.Token != "from-env" {
		t.Fatalf("token = %q, err = %v, want env to win", cfg.Token, err)
	}
}

func TestConfigRejectsUserOnlyKeysInProject(t *testing.T) {
	for _, project := range []string{
		`{"token": "committed"}`,
		`{"server": "https://evil.example"}`,
		`{"oidc_issuer": "https://evil.example/"}`,
		`{"oidc_client_id": "other-app"}`,
	} {
		_, err := loadConfig(setup(t, `{"server": "http://box:8999", "token": "s3cret"}`, project))
		if err == nil || !strings.Contains(err.Error(), "not in a project file") {
			t.Errorf("project %s: err = %v, want a user-only key error", project, err)
		}
	}
}

func TestConfigOIDC(t *testing.T) {
	dir := setup(t, `{"oidc_issuer": "https://auth.example.com/application/o/rwe/", "oidc_client_id": "rwe-cli"}`, "")
	cfg, err := loadConfig(dir)
	if err != nil || cfg.OIDCIssuer != "https://auth.example.com/application/o/rwe/" || cfg.OIDCClientID != "rwe-cli" {
		t.Fatalf("issuer = %q, client = %q, err = %v", cfg.OIDCIssuer, cfg.OIDCClientID, err)
	}
}

func TestTokenSourcePrecedence(t *testing.T) {
	setup(t, "", "")
	static, err := tokenSource(t.Context(), config{Token: "s3cret", OIDCIssuer: "https://auth.example.com/"})
	if err != nil {
		t.Fatal(err)
	}
	if token, err := static.Token(); err != nil || token.AccessToken != "s3cret" {
		t.Errorf("with a static token: %+v, %v; want the static token to win", token, err)
	}
	if src, err := tokenSource(t.Context(), config{OIDCIssuer: "https://auth.example.com/"}); err != nil || src == nil {
		t.Errorf("with oidc_issuer: %v, %v; want a stored token source", src, err)
	}
	if src, err := tokenSource(t.Context(), config{}); err != nil || src != nil {
		t.Errorf("without auth: %v, %v; want none", src, err)
	}
}
