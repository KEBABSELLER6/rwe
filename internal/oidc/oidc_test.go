package oidc

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const issuerPath = "/application/o/rwe/"

func fakeProvider(t *testing.T, docIssuerPath string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("GET "+issuerPath+".well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"issuer":%q,"token_endpoint":"%s/token","userinfo_endpoint":"%s/userinfo","device_authorization_endpoint":"%s/device"}`,
			srv.URL+docIssuerPath, srv.URL, srv.URL, srv.URL)
	})
	mux.HandleFunc("POST /device", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"device_code":"dev-1","user_code":"ABCD-EFGH","verification_uri":"%s/device","verification_uri_complete":"%s/device?code=ABCD-EFGH","interval":1}`, srv.URL, srv.URL)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.FormValue("client_id") != "rwe-cli":
			w.WriteHeader(http.StatusBadRequest)
		case r.FormValue("device_code") == "dev-1":
			fmt.Fprint(w, `{"access_token":"member","refresh_token":"refresh-1","token_type":"Bearer","expires_in":300}`)
		case r.FormValue("refresh_token") == "refresh-1":
			fmt.Fprint(w, `{"access_token":"member-2","refresh_token":"refresh-2","token_type":"Bearer","expires_in":300}`)
		default:
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
		}
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Header.Get("Authorization") {
		case "Bearer member":
			fmt.Fprint(w, `{"sub":"a","groups":["other","rwe_users"]}`)
		case "Bearer outsider":
			fmt.Fprint(w, `{"sub":"b","groups":["other"]}`)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	return srv
}

func TestNewGroupCheckerRejectsOtherIssuer(t *testing.T) {
	srv := fakeProvider(t, "/application/o/other/")
	if _, err := NewGroupChecker(t.Context(), srv.URL+issuerPath, "rwe_users"); err == nil {
		t.Fatal("want an error for a document of another issuer")
	}
}

func TestGroupChecker(t *testing.T) {
	srv := fakeProvider(t, issuerPath)
	c, err := NewGroupChecker(t.Context(), srv.URL+issuerPath, "rwe_users")
	if err != nil {
		t.Fatal(err)
	}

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

	srv.Close()
	err = c.Check(t.Context(), "member")
	if err == nil || errors.Is(err, ErrInvalidToken) || errors.Is(err, ErrMissingGroup) {
		t.Errorf("Check with the provider down = %v, want an unavailable error", err)
	}
}
