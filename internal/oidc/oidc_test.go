package oidc

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const issuerPath = "/application/o/rwe/"

var (
	userinfoCalls         atomic.Int64
	beforeRefreshRejected func()
)

var signingKey = must(rsa.GenerateKey(rand.Reader, 2048))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func signedToken(t *testing.T, issuer, audience, subject string, expiry time.Time) string {
	t.Helper()
	encode := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	unsigned := encode(map[string]string{"alg": "RS256", "kid": "test", "typ": "JWT"}) + "." +
		encode(map[string]any{"iss": issuer, "aud": audience, "sub": subject, "exp": expiry.Unix()})
	sum := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, signingKey, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func tokenSubject(bearer string) string {
	parts := strings.Split(bearer, ".")
	if len(parts) != 3 {
		return bearer
	}
	var claims struct {
		Sub string `json:"sub"`
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	json.Unmarshal(raw, &claims)
	return claims.Sub
}

func fakeProvider(t *testing.T, docIssuerPath string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("GET "+issuerPath+".well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":"%s/authorize","token_endpoint":"%s/token","userinfo_endpoint":"%s/userinfo","device_authorization_endpoint":"%s/device","jwks_uri":"%s/jwks"}`,
			srv.URL+docIssuerPath, srv.URL, srv.URL, srv.URL, srv.URL, srv.URL)
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, r *http.Request) {
		key := signingKey.PublicKey
		fmt.Fprintf(w, `{"keys":[{"kty":"RSA","kid":"test","alg":"RS256","use":"sig","n":%q,"e":%q}]}`,
			base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()))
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
		case r.FormValue("code") == "code-1" && r.FormValue("code_verifier") == "verifier-1" && r.FormValue("redirect_uri") == "https://box/ui/callback":
			fmt.Fprint(w, `{"access_token":"browser","token_type":"Bearer","expires_in":300}`)
		case r.FormValue("refresh_token") == "refresh-1":
			fmt.Fprint(w, `{"access_token":"member-2","refresh_token":"refresh-2","token_type":"Bearer","expires_in":300}`)
		default:
			if beforeRefreshRejected != nil {
				beforeRefreshRejected()
			}
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
		}
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
		userinfoCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch tokenSubject(bearer) {
		case "member":
			fmt.Fprint(w, `{"sub":"a","groups":["other","rwe_users"]}`)
		case "outsider":
			fmt.Fprint(w, `{"sub":"b","groups":["other"]}`)
		case "single-group":
			fmt.Fprint(w, `{"sub":"c","groups":"rwe_users"}`)
		case "odd-groups":
			fmt.Fprint(w, `{"sub":"d","groups":{"rwe_users":true}}`)
		case "proxy-error":
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprint(w, "<html>Bad Gateway</html>")
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	return srv
}

func TestNewGroupCheckerRejectsOtherIssuer(t *testing.T) {
	srv := fakeProvider(t, "/application/o/other/")
	if _, err := NewGroupChecker(t.Context(), srv.URL+issuerPath, "rwe-cli", "rwe_users"); err == nil {
		t.Fatal("want an error for a document of another issuer")
	}
}

func TestGroupChecker(t *testing.T) {
	srv := fakeProvider(t, issuerPath)
	issuer := srv.URL + issuerPath
	c, err := NewGroupChecker(t.Context(), issuer, "rwe-cli", "rwe_users")
	if err != nil {
		t.Fatal(err)
	}

	valid := time.Now().Add(time.Hour)
	member := signedToken(t, issuer, "rwe-cli", "member", valid)
	tests := []struct {
		name  string
		token string
		want  error
	}{
		{"member", member, nil},
		{"outsider", signedToken(t, issuer, "rwe-cli", "outsider", valid), ErrMissingGroup},
		{"issued to another app", signedToken(t, issuer, "wiki", "member", valid), ErrInvalidToken},
		{"other issuer", signedToken(t, srv.URL+"/application/o/other/", "rwe-cli", "member", valid), ErrInvalidToken},
		{"expired", signedToken(t, issuer, "rwe-cli", "member", time.Now().Add(-time.Minute)), ErrInvalidToken},
		{"opaque", "member", ErrInvalidToken},
		{"revoked", signedToken(t, issuer, "rwe-cli", "revoked", valid), ErrInvalidToken},
		{"groups as one string", signedToken(t, issuer, "rwe-cli", "single-group", valid), nil},
		{"groups in another shape", signedToken(t, issuer, "rwe-cli", "odd-groups", valid), ErrMissingGroup},
	}
	for _, tt := range tests {
		if err := c.Check(t.Context(), tt.token); !errors.Is(err, tt.want) {
			t.Errorf("%s: Check = %v, want %v", tt.name, err, tt.want)
		}
	}

	err = c.Check(t.Context(), signedToken(t, issuer, "rwe-cli", "proxy-error", valid))
	if err == nil || errors.Is(err, ErrInvalidToken) || errors.Is(err, ErrMissingGroup) {
		t.Errorf("Check with a 502 from userinfo = %v, want an unavailable error", err)
	}

	uncached := signedToken(t, issuer, "rwe-cli", "member", valid.Add(time.Second))
	srv.Close()
	err = c.Check(t.Context(), uncached)
	if err == nil || errors.Is(err, ErrInvalidToken) || errors.Is(err, ErrMissingGroup) {
		t.Errorf("Check with the provider down = %v, want an unavailable error", err)
	}
}

func TestGroupCheckerCachesUserinfo(t *testing.T) {
	srv := fakeProvider(t, issuerPath)
	issuer := srv.URL + issuerPath
	c, err := NewGroupChecker(t.Context(), issuer, "rwe-cli", "rwe_users")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	c.now = func() time.Time { return now }

	valid := now.Add(time.Hour)
	member := signedToken(t, issuer, "rwe-cli", "member", valid)
	outsider := signedToken(t, issuer, "rwe-cli", "outsider", valid)
	check := func(token string, want error, wantCalls int64) {
		t.Helper()
		if err := c.Check(t.Context(), token); !errors.Is(err, want) {
			t.Errorf("Check = %v, want %v", err, want)
		}
		if got := userinfoCalls.Load(); got != wantCalls {
			t.Errorf("userinfo calls = %d, want %d", got, wantCalls)
		}
	}

	userinfoCalls.Store(0)
	check(member, nil, 1)
	check(member, nil, 1)
	check(outsider, ErrMissingGroup, 2)
	check(outsider, ErrMissingGroup, 2)
	check(signedToken(t, issuer, "rwe-cli", "revoked", valid), ErrInvalidToken, 3)
	check(signedToken(t, issuer, "wiki", "member", valid), ErrInvalidToken, 3)

	now = now.Add(userinfoCacheTTL)
	check(member, nil, 4)
}
