// Package plg_authenticate_openid adds a generic OpenID Connect / OAuth2
// authentication method (SEC-2). It implements the standard authorization-code
// flow with PKCE and ID-token (JWKS) verification, and exposes the user's claims
// to the attribute-mapping section exactly like the other IdP plugins.
//
// It is fully additive: nothing runs unless an admin selects "openid" as the
// identity provider. Available attributes after a successful login:
//
//	{{ .user }} {{ .email }} {{ .sub }} {{ .name }} {{ .preferred_username }}
//	{{ .given_name }} {{ .family_name }} {{ .groups }} {{ .roles }}
//	{{ .email_verified }} {{ .id_token }} {{ .access_token }}
package plg_authenticate_openid

import (
	"net/http"
	"net/url"
	"strings"

	. "github.com/mickael-kerjean/filestash/server/common"
)

func init() {
	Hooks.Register.AuthenticationMiddleware("openid", OpenID{})
}

type OpenID struct{}

func (this OpenID) Setup() Form {
	return Form{
		Elmnts: []FormElement{
			{
				Name: "banner",
				Type: "hidden",
				Description: `Authenticate users against any OpenID Connect provider (Keycloak, Entra ID, Okta, Auth0, Google, ...).

Register this application at your IdP with the redirect URI:
    {your Filestash URL}/api/session/auth/

Attributes available in the attribute mapping section:
{{ .user }}, {{ .email }}, {{ .sub }}, {{ .name }}, {{ .preferred_username }}, {{ .groups }}, {{ .roles }}, {{ .id_token }}, {{ .access_token }}`,
			},
			{Name: "type", Type: "hidden", Value: "openid"},
			{
				Name:        "issuer",
				Type:        "text",
				Placeholder: "https://idp.example.com/realms/myrealm",
				Description: "Issuer URL (its /.well-known/openid-configuration is used for discovery)",
			},
			{Name: "client_id", Type: "text", Placeholder: "filestash"},
			{Name: "client_secret", Type: "password"},
			{
				Name:        "scope",
				Type:        "text",
				Placeholder: "openid email profile",
				Description: "Space-separated scopes. Default: \"openid email profile\"",
			},
			{
				Name:        "redirect_url",
				Type:        "text",
				Placeholder: "https://files.example.com/api/session/auth/",
				Description: "Optional. Override the redirect URI (needed behind a reverse proxy that rewrites host/scheme)",
			},
		},
	}
}

func (this OpenID) EntryPoint(idpParams map[string]string, req *http.Request, res http.ResponseWriter) error {
	issuer := strings.TrimRight(idpParams["issuer"], "/")
	clientID := idpParams["client_id"]
	if issuer == "" || clientID == "" {
		return NewError("openid: 'issuer' and 'client_id' are required", 500)
	}
	scope := idpParams["scope"]
	if scope == "" {
		scope = "openid email profile"
	}
	d, err := fetchDiscovery(issuer)
	if err != nil {
		return err
	}
	verifier := RandomString(64)
	nonce := RandomString(32)
	redirectURI := callbackURL(req, idpParams)
	state, err := encodeState(stateData{Verifier: verifier, Nonce: nonce, RedirectURI: redirectURI})
	if err != nil {
		return err
	}
	u, err := url.Parse(d.AuthEndpoint)
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", scope)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", pkceChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	http.Redirect(res, req, u.String(), http.StatusSeeOther)
	return nil
}

func (this OpenID) Callback(formData map[string]string, idpParams map[string]string, res http.ResponseWriter) (map[string]string, error) {
	code := formData["code"]
	if code == "" {
		// Not a provider redirect yet -> let the core bounce the user to EntryPoint.
		return nil, ErrAuthenticationFailed
	}
	if e := formData["error"]; e != "" {
		return nil, NewError("openid: "+e, 401)
	}
	st, err := decodeState(formData["state"])
	if err != nil {
		return nil, NewError("openid: invalid or expired state", 400)
	}
	issuer := strings.TrimRight(idpParams["issuer"], "/")
	d, err := fetchDiscovery(issuer)
	if err != nil {
		return nil, err
	}
	tok, err := exchangeCode(d, idpParams["client_id"], idpParams["client_secret"], code, st.Verifier, st.RedirectURI)
	if err != nil {
		return nil, err
	}
	claims, err := verifyIDToken(d, tok.IDToken, idpParams["client_id"], st.Nonce)
	if err != nil {
		return nil, err
	}
	return claimsToAttributes(claims, tok), nil
}

// callbackURL is the redirect_uri sent to the IdP and reused at token exchange.
// It must match exactly between the two requests, so it is also carried in the
// signed state. Admins can override it when behind a proxy.
func callbackURL(req *http.Request, idpParams map[string]string) string {
	if u := strings.TrimSpace(idpParams["redirect_url"]); u != "" {
		return u
	}
	scheme := "http"
	if req.TLS != nil || strings.EqualFold(req.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := req.Host
	if h := req.Header.Get("X-Forwarded-Host"); h != "" {
		host = h
	}
	return scheme + "://" + host + WithBase("/api/session/auth/")
}
