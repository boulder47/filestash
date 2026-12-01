package plg_authenticate_openid

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"

	. "github.com/mickael-kerjean/filestash/server/common"
	"github.com/mickael-kerjean/filestash/server/pkg/env"
)

// stateData is carried through the OIDC round-trip in the (encrypted) `state`
// parameter. Callback() has no *http.Request, so the PKCE verifier, nonce and
// redirect_uri cannot live in a cookie — they travel in the opaque, encrypted
// state blob instead (AES-GCM, so the IdP only ever sees ciphertext).
type stateData struct {
	Verifier    string `json:"v"`
	Nonce       string `json:"n"`
	RedirectURI string `json:"r"`
}

func stateSecret() string { return env.SECRET_KEY_DERIVATE_FOR_USER }

func encodeState(s stateData) (string, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	return EncryptString(stateSecret(), string(b))
}

func decodeState(blob string) (stateData, error) {
	var s stateData
	raw, err := DecryptString(stateSecret(), blob)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal([]byte(raw), &s)
	return s, err
}

// pkceChallenge is the S256 code challenge: base64url(sha256(verifier)).
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
