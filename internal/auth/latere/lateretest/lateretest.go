// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package lateretest has the keys and tokens of a sign-in service for the tests
// of other packages.
package lateretest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Keys returns an RSA key and a server that has its public half, as the sign-in
// service lists its keys. The server lifetime is bound to the test.
func Keys(t testing.TB) (*rsa.PrivateKey, *httptest.Server) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	kidHash := sha256.Sum256(key.N.Bytes())
	kid := base64.RawURLEncoding.EncodeToString(kidHash[:])[:8]
	jwks, _ := json.Marshal(map[string]any{
		"keys": []map[string]string{{
			"kty": "RSA",
			"kid": kid,
			"alg": "RS256",
			"use": "sig",
			"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}},
	}, jsonopt.Write)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	}))
	t.Cleanup(srv.Close)
	return key, srv
}

// Token returns a token of the sign-in service for the person sub, made out to the
// service aud and signed with key. It ends at exp, which can be in the past.
func Token(t testing.TB, key *rsa.PrivateKey, sub, aud string, exp time.Time) string {
	t.Helper()
	return signed(t, key, map[string]any{
		"sub":            sub,
		"iss":            "https://auth.latere.ai",
		"aud":            aud,
		"exp":            float64(exp.Unix()),
		"iat":            float64(time.Now().Unix()),
		"principal_type": "user",
	})
}

// IDToken returns what the sign-in service at the address issuer says to the program client about
// the person sub, for the sign-in that began with nonce.
func IDToken(t testing.TB, key *rsa.PrivateKey, issuer, sub, client, nonce string) string {
	t.Helper()
	return signed(t, key, map[string]any{
		"sub": sub, "iss": issuer, "aud": client, "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
	})
}

func signed(t testing.TB, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	kidHash := sha256.Sum256(key.N.Bytes())
	kid := base64.RawURLEncoding.EncodeToString(kidHash[:])[:8]
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": kid}, jsonopt.Write)
	payload, _ := json.Marshal(claims, jsonopt.Write)
	in := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}
