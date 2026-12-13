// Package ascapi talks to the App Store Connect API.
//
// Requests are authenticated with a short-lived JWT signed (ES256) by an API
// key. Where the key comes from is the caller's business: it passes a
// CredentialsLoader, called only when a token has to be signed. The key is
// dropped right after. See token.go for the lifecycle.
package ascapi

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"time"
)

// audience is the fixed "aud" claim Apple expects.
const audience = "appstoreconnect-v1"

// parsePrivateKey reads the PEM-encoded PKCS#8 P-256 key in a .p8 file.
func parsePrivateKey(pemBytes []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("private key: not a PEM \"PRIVATE KEY\" block")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("private key: %w", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("private key: not an ECDSA P-256 key")
	}
	return key, nil
}

// signToken builds a JWT for the App Store Connect API, valid from iat for ttl.
func signToken(key *ecdsa.PrivateKey, keyID, issuerID string, iat time.Time, ttl time.Duration) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "ES256", "kid": keyID, "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iss": issuerID,
		"iat": iat.Unix(),
		"exp": iat.Add(ttl).Unix(),
		"aud": audience,
	})
	if err != nil {
		return "", err
	}

	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)

	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	// JWS wants r and s as two fixed 32-byte big-endian numbers (RFC 7518
	// §3.4), not the ASN.1 DER form that ecdsa.SignASN1 would return.
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])

	return signingInput + "." + enc.EncodeToString(sig), nil
}
