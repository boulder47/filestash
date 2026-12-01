package plg_authenticate_openid

import (
	"testing"

	"github.com/mickael-kerjean/filestash/server/pkg/env"
)

func TestEncodeDecodeState(t *testing.T) {
	env.SECRET_KEY_DERIVATE_FOR_USER = "0123456789abcdef0123456789abcdef" // 32-byte AES key
	in := stateData{Verifier: "v-123", Nonce: "n-456", RedirectURI: "https://x/api/session/auth/"}
	blob, err := encodeState(in)
	if err != nil {
		t.Fatal(err)
	}
	if blob == "" {
		t.Fatal("empty state blob")
	}
	out, err := decodeState(blob)
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Errorf("round-trip mismatch: %+v != %+v", out, in)
	}
	if _, err := decodeState("garbage"); err == nil {
		t.Error("garbage state should fail to decode")
	}
}

func TestPKCEChallenge(t *testing.T) {
	// RFC 7636 Appendix B test vector.
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	want := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got := pkceChallenge(verifier); got != want {
		t.Errorf("pkceChallenge = %q, want %q", got, want)
	}
}
