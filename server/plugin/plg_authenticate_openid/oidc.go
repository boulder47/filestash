package plg_authenticate_openid

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	. "github.com/mickael-kerjean/filestash/server/common"

	"github.com/golang-jwt/jwt/v5"
)

type discovery struct {
	Issuer        string `json:"issuer"`
	AuthEndpoint  string `json:"authorization_endpoint"`
	TokenEndpoint string `json:"token_endpoint"`
	JwksURI       string `json:"jwks_uri"`
}

type tokenResponse struct {
	IDToken     string `json:"id_token"`
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// --- small TTL caches for discovery docs and JWKS (keyed by URL) ---

var (
	cacheMu   sync.Mutex
	discCache = map[string]cachedDisc{}
	jwksCache = map[string]cachedKeys{}
)

const cacheTTL = time.Hour

type cachedDisc struct {
	doc discovery
	exp time.Time
}
type cachedKeys struct {
	keys []jwk
	exp  time.Time
}

func httpGetJSON(u string, out interface{}) error {
	resp, err := HTTPClient().Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return NewError(fmt.Sprintf("openid: GET %s -> %d", u, resp.StatusCode), 502)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

func fetchDiscovery(issuer string) (discovery, error) {
	issuer = strings.TrimRight(issuer, "/")
	cacheMu.Lock()
	if c, ok := discCache[issuer]; ok && time.Now().Before(c.exp) {
		cacheMu.Unlock()
		return c.doc, nil
	}
	cacheMu.Unlock()

	var d discovery
	if err := httpGetJSON(issuer+"/.well-known/openid-configuration", &d); err != nil {
		return d, err
	}
	if d.AuthEndpoint == "" || d.TokenEndpoint == "" || d.JwksURI == "" {
		return d, NewError("openid: discovery document is missing required endpoints", 502)
	}
	if d.Issuer == "" {
		d.Issuer = issuer
	}
	cacheMu.Lock()
	discCache[issuer] = cachedDisc{doc: d, exp: time.Now().Add(cacheTTL)}
	cacheMu.Unlock()
	return d, nil
}

func exchangeCode(d discovery, clientID, clientSecret, code, verifier, redirectURI string) (tokenResponse, error) {
	var tok tokenResponse
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("code_verifier", verifier)

	req, err := http.NewRequest(http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return tok, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := HTTPClient().Do(req)
	if err != nil {
		return tok, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return tok, NewError(fmt.Sprintf("openid: token exchange failed (%d)", resp.StatusCode), 401)
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return tok, err
	}
	if tok.IDToken == "" {
		return tok, NewError("openid: no id_token in token response", 401)
	}
	return tok, nil
}

func fetchJWKS(jwksURI string) ([]jwk, error) {
	cacheMu.Lock()
	if c, ok := jwksCache[jwksURI]; ok && time.Now().Before(c.exp) {
		cacheMu.Unlock()
		return c.keys, nil
	}
	cacheMu.Unlock()

	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := httpGetJSON(jwksURI, &set); err != nil {
		return nil, err
	}
	cacheMu.Lock()
	jwksCache[jwksURI] = cachedKeys{keys: set.Keys, exp: time.Now().Add(cacheTTL)}
	cacheMu.Unlock()
	return set.Keys, nil
}

// jwkToRSA builds an *rsa.PublicKey from a JWK's base64url modulus/exponent.
func jwkToRSA(k jwk) (*rsa.PublicKey, error) {
	if k.Kty != "RSA" {
		return nil, NewError("openid: unsupported key type "+k.Kty, 500)
	}
	nb, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, err
	}
	eb, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, err
	}
	return &rsa.PublicKey{
		N: new(big.Int).SetBytes(nb),
		E: int(new(big.Int).SetBytes(eb).Int64()),
	}, nil
}

// validateToken parses and validates an ID token with the given key func. It is
// separated from JWKS fetching so it can be unit-tested with a local key.
func validateToken(idToken string, keyfunc jwt.Keyfunc, issuer, clientID, nonce string) (jwt.MapClaims, error) {
	parsed, err := jwt.Parse(
		idToken, keyfunc,
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512"}),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(clientID),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok || !parsed.Valid {
		return nil, NewError("openid: invalid id token", 401)
	}
	if nonce != "" {
		if c, _ := claims["nonce"].(string); c != nonce {
			return nil, NewError("openid: nonce mismatch", 401)
		}
	}
	return claims, nil
}

func verifyIDToken(d discovery, idToken, clientID, nonce string) (jwt.MapClaims, error) {
	keyfunc := func(t *jwt.Token) (interface{}, error) {
		kid, _ := t.Header["kid"].(string)
		keys, err := fetchJWKS(d.JwksURI)
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			if kid == "" || k.Kid == kid {
				if pub, err := jwkToRSA(k); err == nil {
					return pub, nil
				}
			}
		}
		return nil, NewError("openid: no matching JWKS key", 401)
	}
	return validateToken(idToken, keyfunc, d.Issuer, clientID, nonce)
}

// claimsToAttributes flattens the useful claims into string attributes that the
// attribute-mapping section can template ({{ .email }}, {{ .groups }}, ...).
func claimsToAttributes(claims jwt.MapClaims, tok tokenResponse) map[string]string {
	out := map[string]string{
		"id_token":     tok.IDToken,
		"access_token": tok.AccessToken,
	}
	str := func(key string) {
		if v, ok := claims[key].(string); ok && v != "" {
			out[key] = v
		}
	}
	for _, k := range []string{"sub", "email", "name", "preferred_username", "given_name", "family_name", "nickname", "locale"} {
		str(k)
	}
	// convenient aliases
	if out["email"] != "" {
		out["user"] = out["email"]
	} else if out["preferred_username"] != "" {
		out["user"] = out["preferred_username"]
	} else {
		out["user"] = out["sub"]
	}
	if v, ok := claims["email_verified"].(bool); ok {
		out["email_verified"] = fmt.Sprintf("%t", v)
	}
	out["groups"] = joinClaim(claims["groups"])
	out["roles"] = joinClaim(claims["roles"])
	return out
}

func joinClaim(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case []interface{}:
		parts := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := e.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ",")
	default:
		return ""
	}
}
