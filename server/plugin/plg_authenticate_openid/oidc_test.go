package plg_authenticate_openid

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"math/big"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func signToken(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestValidateToken(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	keyfunc := func(_ *jwt.Token) (interface{}, error) { return &key.PublicKey, nil }
	const iss = "https://idp.example.com"
	const aud = "filestash"
	base := func() jwt.MapClaims {
		return jwt.MapClaims{
			"iss": iss, "aud": aud, "sub": "u1",
			"exp": time.Now().Add(time.Hour).Unix(), "nonce": "n123", "email": "a@b.c",
		}
	}

	claims, err := validateToken(signToken(t, key, base()), keyfunc, iss, aud, "n123")
	if err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if claims["email"] != "a@b.c" {
		t.Errorf("email claim = %v", claims["email"])
	}

	cases := []struct {
		name          string
		mutate        func(jwt.MapClaims)
		iss, aud, non string
		kf            jwt.Keyfunc
	}{
		{"expired", func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, iss, aud, "n123", keyfunc},
		{"wrong issuer", nil, "https://evil", aud, "n123", keyfunc},
		{"wrong audience", nil, iss, "other-client", "n123", keyfunc},
		{"nonce mismatch", nil, iss, aud, "different", keyfunc},
	}
	for _, c := range cases {
		cl := base()
		if c.mutate != nil {
			c.mutate(cl)
		}
		if _, err := validateToken(signToken(t, key, cl), c.kf, c.iss, c.aud, c.non); err == nil {
			t.Errorf("%s: expected rejection, got nil", c.name)
		}
	}

	// signature from a different key must be rejected
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	badKf := func(_ *jwt.Token) (interface{}, error) { return &other.PublicKey, nil }
	if _, err := validateToken(signToken(t, key, base()), badKf, iss, aud, "n123"); err == nil {
		t.Error("bad signature should be rejected")
	}
}

func TestJwkToRSA(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	pub := &key.PublicKey
	k := jwk{
		Kty: "RSA",
		N:   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
	got, err := jwkToRSA(k)
	if err != nil {
		t.Fatal(err)
	}
	if got.N.Cmp(pub.N) != 0 || got.E != pub.E {
		t.Error("jwkToRSA did not round-trip the key")
	}
	if _, err := jwkToRSA(jwk{Kty: "EC"}); err == nil {
		t.Error("non-RSA key should error")
	}
}

func TestClaimsToAttributes(t *testing.T) {
	claims := jwt.MapClaims{
		"sub": "u1", "email": "a@b.c", "name": "Alice",
		"preferred_username": "alice", "email_verified": true,
		"groups": []interface{}{"admins", "staff"},
	}
	attrs := claimsToAttributes(claims, tokenResponse{IDToken: "idt", AccessToken: "at"})
	if attrs["user"] != "a@b.c" {
		t.Errorf("user = %q, want the email", attrs["user"])
	}
	if attrs["groups"] != "admins,staff" {
		t.Errorf("groups = %q", attrs["groups"])
	}
	if attrs["email_verified"] != "true" {
		t.Errorf("email_verified = %q", attrs["email_verified"])
	}
	if attrs["id_token"] != "idt" || attrs["access_token"] != "at" {
		t.Error("tokens were not passed through")
	}
}

func TestJoinClaim(t *testing.T) {
	if joinClaim("a") != "a" || joinClaim([]interface{}{"a", "b"}) != "a,b" || joinClaim(nil) != "" || joinClaim(42) != "" {
		t.Error("joinClaim handling is wrong")
	}
}
