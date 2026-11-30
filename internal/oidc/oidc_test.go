package oidc

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fakeProvider(t *testing.T, issuerPath string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("GET /application/o/rwe/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"issuer":%q,"token_endpoint":"%s/token","userinfo_endpoint":"%s/userinfo","device_authorization_endpoint":"%s/device"}`,
			srv.URL+issuerPath, srv.URL, srv.URL, srv.URL)
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer member":
			fmt.Fprint(w, `{"email":"a@example.com","groups":["other","rwe_users"]}`)
		case "Bearer outsider":
			fmt.Fprint(w, `{"email":"b@example.com","groups":["other"]}`)
		case "Bearer broken":
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	return srv
}

func TestDiscover(t *testing.T) {
	srv := fakeProvider(t, "/application/o/rwe/")
	p, err := Discover(t.Context(), srv.URL+"/application/o/rwe")
	if err != nil {
		t.Fatal(err)
	}
	if p.UserInfo != srv.URL+"/userinfo" || p.Token != srv.URL+"/token" || p.DeviceAuthorization != srv.URL+"/device" {
		t.Errorf("provider = %+v", p)
	}
}

func TestDiscoverRejectsOtherIssuer(t *testing.T) {
	srv := fakeProvider(t, "/application/o/other/")
	if _, err := Discover(t.Context(), srv.URL+"/application/o/rwe/"); err == nil {
		t.Fatal("want an error for a document of another issuer")
	}
}

func TestGroupChecker(t *testing.T) {
	srv := fakeProvider(t, "/application/o/rwe/")
	c := GroupChecker{UserInfoURL: srv.URL + "/userinfo", Group: "rwe_users"}

	tests := []struct {
		token string
		want  error
	}{
		{"member", nil},
		{"outsider", ErrMissingGroup},
		{"expired", ErrInvalidToken},
	}
	for _, tt := range tests {
		if err := c.Check(t.Context(), tt.token); !errors.Is(err, tt.want) {
			t.Errorf("Check(%q) = %v, want %v", tt.token, err, tt.want)
		}
	}

	err := c.Check(t.Context(), "broken")
	if err == nil || errors.Is(err, ErrInvalidToken) || errors.Is(err, ErrMissingGroup) {
		t.Errorf("Check(broken) = %v, want a provider error", err)
	}
}
