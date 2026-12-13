package ascapi

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newKeyPEM returns a fresh P-256 key and its .p8-style PEM encoding.
func newKeyPEM(t *testing.T) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func decodePart(t *testing.T, part string, v any) {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}

func TestSignToken(t *testing.T) {
	key, _ := newKeyPEM(t)
	iat := time.Unix(1_800_000_000, 0)

	token, err := signToken(key, "KEY123", "issuer-uuid", iat, tokenTTL)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}

	var header map[string]string
	decodePart(t, parts[0], &header)
	if header["alg"] != "ES256" || header["kid"] != "KEY123" || header["typ"] != "JWT" {
		t.Fatalf("header = %v", header)
	}

	var claims struct {
		Iss string `json:"iss"`
		Iat int64  `json:"iat"`
		Exp int64  `json:"exp"`
		Aud string `json:"aud"`
	}
	decodePart(t, parts[1], &claims)
	if claims.Iss != "issuer-uuid" || claims.Aud != audience || claims.Iat != iat.Unix() {
		t.Fatalf("claims = %+v", claims)
	}
	if got := time.Duration(claims.Exp-claims.Iat) * time.Second; got > 20*time.Minute {
		t.Fatalf("lifetime %v is over Apple's 20 minutes", got)
	}

	// The signature must be raw r||s (64 bytes) and verify with the public key.
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != 64 {
		t.Fatalf("signature is %d bytes, want 64", len(sig))
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(&key.PublicKey, digest[:], r, s) {
		t.Fatal("signature does not verify")
	}
}

func TestParsePrivateKey(t *testing.T) {
	_, pemBytes := newKeyPEM(t)
	if _, err := parsePrivateKey(pemBytes); err != nil {
		t.Fatalf("valid key: %v", err)
	}
	if _, err := parsePrivateKey([]byte("not a key")); err == nil {
		t.Fatal("garbage was accepted")
	}
	// Newlines lost (for example pasted into a one-line field) must fail clearly.
	if _, err := parsePrivateKey(bytes.ReplaceAll(pemBytes, []byte("\n"), []byte(" "))); err == nil {
		t.Fatal("PEM without newlines was accepted")
	}
}

// countingLoader hands out the PEM and counts how often the key was read.
type countingLoader struct {
	pem     []byte
	calls   int
	forgets int
	last    []byte
}

func (l *countingLoader) forget() { l.forgets++ }

func (l *countingLoader) load(context.Context) (Credentials, error) {
	l.calls++
	l.last = bytes.Clone(l.pem)
	return Credentials{KeyID: "KEY123", IssuerID: "issuer-uuid", PrivateKey: l.last}, nil
}

func TestTokenSourceReusesAndRefreshes(t *testing.T) {
	_, pemBytes := newKeyPEM(t)
	loader := &countingLoader{pem: pemBytes}
	ts := NewTokenSource(loader.load, loader.forget)
	now := time.Unix(1_800_000_000, 0)
	ts.now = func() time.Time { return now }
	ctx := context.Background()

	first, err := ts.Token(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(loader.last, make([]byte, len(loader.last))) {
		t.Fatal("key bytes were not cleared after signing")
	}
	if ts.KeyID() != "KEY123" {
		t.Fatalf("KeyID() = %q", ts.KeyID())
	}

	now = now.Add(tokenTTL - refreshMargin - time.Second)
	if again, _ := ts.Token(ctx); again != first || loader.calls != 1 {
		t.Fatalf("token was re-signed before the refresh margin (calls=%d)", loader.calls)
	}

	now = now.Add(time.Second)
	if renewed, _ := ts.Token(ctx); renewed == first || loader.calls != 2 {
		t.Fatalf("token was not re-signed at the refresh margin (calls=%d)", loader.calls)
	}

	ts.Invalidate()
	if _, err := ts.Token(ctx); err != nil || loader.calls != 3 || loader.forgets != 1 {
		t.Fatalf("Invalidate did not force a new token (calls=%d, err=%v)", loader.calls, err)
	}
}

func TestTokenSourceLoaderError(t *testing.T) {
	ts := NewTokenSource(func(context.Context) (Credentials, error) {
		return Credentials{}, errors.New("op read: not signed in")
	}, nil)
	if _, err := ts.Token(context.Background()); err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("err = %v", err)
	}
}

// handlerTransport serves requests in process with an http.Handler, so the
// tests need no network and no open port.
type handlerTransport struct{ h http.Handler }

func (ht handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	ht.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *countingLoader) {
	t.Helper()
	_, pemBytes := newKeyPEM(t)
	loader := &countingLoader{pem: pemBytes}
	c := New(NewTokenSource(loader.load, loader.forget))
	c.BaseURL = "https://asc.test"
	c.HTTP = &http.Client{Transport: handlerTransport{handler}}
	return c, loader
}

func TestClientRetriesOnceOn401(t *testing.T) {
	requests := 0
	c, loader := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Errorf("missing bearer token")
		}
		if requests == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"meta":{"paging":{"total":3}}}`))
	})

	var out struct {
		Meta struct {
			Paging struct {
				Total int `json:"total"`
			} `json:"paging"`
		} `json:"meta"`
	}
	if err := c.Get(context.Background(), "/v1/apps", nil, &out); err != nil {
		t.Fatal(err)
	}
	if requests != 2 || loader.calls != 2 || loader.forgets != 1 || out.Meta.Paging.Total != 3 {
		t.Fatalf("requests=%d signs=%d forgets=%d total=%d", requests, loader.calls, loader.forgets, out.Meta.Paging.Total)
	}
}

func TestClientAPIError(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"errors":[{"title":"Forbidden","detail":"The API key in use does not allow this request"}]}`))
	})

	err := c.Get(context.Background(), "/v1/apps", nil, &struct{}{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden || !strings.Contains(apiErr.Detail, "does not allow") {
		t.Fatalf("err = %v", err)
	}
}
