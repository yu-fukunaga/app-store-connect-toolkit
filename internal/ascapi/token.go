package ascapi

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const (
	// tokenTTL stays a minute under Apple's 20-minute limit, so a clock
	// running slightly fast does not get the token rejected.
	tokenTTL = 19 * time.Minute
	// refreshMargin re-signs this long before expiry, so a token never runs
	// out in the middle of a request.
	refreshMargin = 2 * time.Minute
)

// Credentials is what signing a token needs. Only PrivateKey is secret.
type Credentials struct {
	KeyID      string
	IssuerID   string
	PrivateKey []byte // PEM-encoded PKCS#8, as in a .p8 file
}

// CredentialsLoader returns what signing needs. It is called each time a
// token is signed; TokenSource clears PrivateKey right after signing, so a
// loader should hand out a fresh copy each time and keep none.
type CredentialsLoader func(ctx context.Context) (Credentials, error)

// TokenSource signs tokens lazily and reuses one until shortly before it
// expires. The token lives in memory only; the private key only while signing.
type TokenSource struct {
	load   CredentialsLoader
	forget func()
	now    func() time.Time

	mu     sync.Mutex
	token  string
	expiry time.Time
	keyID  string
}

// NewTokenSource returns a TokenSource that gets its credentials from load.
// If the loader caches anything (such as the key ID), pass forget to drop it:
// Invalidate calls it, so credentials Apple rejected are read afresh. forget
// may be nil.
func NewTokenSource(load CredentialsLoader, forget func()) *TokenSource {
	return &TokenSource{load: load, forget: forget, now: time.Now}
}

// Token returns a valid token, signing a new one if needed.
func (ts *TokenSource) Token(ctx context.Context) (string, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	now := ts.now()
	if ts.token != "" && now.Before(ts.expiry.Add(-refreshMargin)) {
		return ts.token, nil
	}

	creds, err := ts.load(ctx)
	if err != nil {
		return "", fmt.Errorf("load credentials: %w", err)
	}
	defer clear(creds.PrivateKey) // best effort: Go may have made copies we cannot reach

	key, err := parsePrivateKey(creds.PrivateKey)
	if err != nil {
		return "", err
	}
	token, err := signToken(key, creds.KeyID, creds.IssuerID, now, tokenTTL)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	ts.token, ts.expiry, ts.keyID = token, now.Add(tokenTTL), creds.KeyID
	return token, nil
}

// KeyID returns the ID of the key behind the current token, or "" before the
// first one is signed.
func (ts *TokenSource) KeyID() string {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.keyID
}

// Invalidate drops the cached token, and whatever the loader cached, so the
// next Token call loads the credentials again and signs a new token.
func (ts *TokenSource) Invalidate() {
	ts.mu.Lock()
	ts.token, ts.expiry = "", time.Time{}
	ts.mu.Unlock()
	if ts.forget != nil {
		ts.forget()
	}
}
