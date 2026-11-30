package oidc

import (
	"testing"
)

func TestLogin(t *testing.T) {
	srv := fakeProvider(t, issuerPath)
	var shownURL, shownCode string
	token, err := Login(t.Context(), srv.URL+issuerPath, "rwe-cli", func(url, code string) { shownURL, shownCode = url, code })
	if err != nil {
		t.Fatal(err)
	}
	if shownURL != srv.URL+"/device?code=ABCD-EFGH" || shownCode != "ABCD-EFGH" {
		t.Errorf("prompt got %q, %q", shownURL, shownCode)
	}
	if token.AccessToken != "member" || token.RefreshToken != "refresh-1" {
		t.Errorf("token = %+v", token)
	}
}
