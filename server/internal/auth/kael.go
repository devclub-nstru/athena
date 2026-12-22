package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/devclub-nstru/athena/internal/config"
)

const (
	jwksCacheTTL       = 5 * time.Minute
	backchannelEvent   = "http://schemas.openid.net/event/backchannel-logout"
	maxResponseBodyLen = 1 << 20 // 1 MiB
)

// KaelTokenResponse matches POST /oidc/token response.
type KaelTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token"`
}

// KaelIDClaims holds the verified claims of a Kael ID token (typ: "JWT").
type KaelIDClaims struct {
	Issuer        string `json:"iss"`
	Subject       string `json:"sub"`
	Audience      any    `json:"aud"`
	ExpiresAt     int64  `json:"exp"`
	IssuedAt      int64  `json:"iat"`
	NotBefore     int64  `json:"nbf"`
	Nonce         string `json:"nonce"`
	SessionID     string `json:"sid"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

// KaelLogoutClaims holds the verified claims of a Kael back-channel logout token.
type KaelLogoutClaims struct {
	Issuer    string         `json:"iss"`
	Subject   string         `json:"sub"`
	Audience  any            `json:"aud"`
	ExpiresAt int64          `json:"exp"`
	IssuedAt  int64          `json:"iat"`
	SessionID string         `json:"sid"`
	Events    map[string]any `json:"events"`
}

// PKCEParams holds generated state, nonce, verifier, and S256 challenge.
type PKCEParams struct {
	State     string
	Nonce     string
	Verifier  string
	Challenge string
}

type jwksDocument struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid"`
}

// KaelClient handles OIDC flows and RS256 JWKS verification against Kael.
type KaelClient struct {
	cfg        config.KaelConfig
	httpClient *http.Client

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

// NewKaelClient constructs a Kael OIDC client.
func NewKaelClient(cfg config.KaelConfig) *KaelClient {
	return &KaelClient{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		keys: make(map[string]*rsa.PublicKey),
	}
}

// GeneratePKCE creates fresh cryptographically random PKCE S256, state, and nonce values.
func GeneratePKCE() (*PKCEParams, error) {
	verifier, err := randomBase64URL(32)
	if err != nil {
		return nil, err
	}
	state, err := randomBase64URL(16)
	if err != nil {
		return nil, err
	}
	nonce, err := randomBase64URL(16)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	return &PKCEParams{
		State:     state,
		Nonce:     nonce,
		Verifier:  verifier,
		Challenge: challenge,
	}, nil
}

// AuthorizeURL builds the Kael /oidc/authorize redirect URL.
func (k *KaelClient) AuthorizeURL(params *PKCEParams) string {
	u, _ := url.Parse(strings.TrimRight(k.cfg.Issuer, "/") + "/oidc/authorize")
	q := u.Query()
	q.Set("client_id", k.cfg.ClientID)
	q.Set("redirect_uri", k.cfg.RedirectURI)
	q.Set("response_type", "code")
	q.Set("scope", "openid profile email")
	q.Set("state", params.State)
	q.Set("nonce", params.Nonce)
	q.Set("code_challenge", params.Challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String()
}

// LogoutURL builds the RP-initiated logout redirect URL. Kael requires
// id_token_hint whenever post_logout_redirect_uri is provided.
func (k *KaelClient) LogoutURL(idTokenHint string) string {
	if k.cfg.PostLogoutRedirectURI == "" || idTokenHint == "" {
		return ""
	}
	u, _ := url.Parse(strings.TrimRight(k.cfg.Issuer, "/") + "/oidc/logout")
	q := u.Query()
	q.Set("id_token_hint", idTokenHint)
	q.Set("post_logout_redirect_uri", k.cfg.PostLogoutRedirectURI)
	q.Set("state", "signed_out")
	u.RawQuery = q.Encode()
	return u.String()
}

// ExchangeCode exchanges an authorization code + PKCE verifier for Kael tokens.
func (k *KaelClient) ExchangeCode(ctx context.Context, code, codeVerifier string) (*KaelTokenResponse, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {k.cfg.RedirectURI},
		"client_id":     {k.cfg.ClientID},
		"client_secret": {k.cfg.ClientSecret},
		"code_verifier": {codeVerifier},
	}
	return k.postTokenForm(ctx, form)
}

// RefreshToken rotates a single-use Kael refresh token.
func (k *KaelClient) RefreshToken(ctx context.Context, refreshToken string) (*KaelTokenResponse, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {k.cfg.ClientID},
		"client_secret": {k.cfg.ClientSecret},
	}
	return k.postTokenForm(ctx, form)
}

// RevokeToken revokes an access or refresh token at Kael.
func (k *KaelClient) RevokeToken(ctx context.Context, token string) error {
	endpoint := strings.TrimRight(k.cfg.Issuer, "/") + "/oidc/revoke"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(k.cfg.ClientID, k.cfg.ClientSecret)

	resp, err := k.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBodyLen))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("kael revoke returned status %d", resp.StatusCode)
	}
	return nil
}

// VerifyIDToken verifies a Kael ID token (typ: "JWT", iss, aud, exp, nonce).
func (k *KaelClient) VerifyIDToken(ctx context.Context, rawToken, expectedNonce string) (*KaelIDClaims, error) {
	payload, err := k.verifyJWT(ctx, rawToken, "JWT")
	if err != nil {
		return nil, err
	}

	var claims KaelIDClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, fmt.Errorf("parse id token claims: %w", err)
	}
	if err := k.validateCommonClaims(claims.Issuer, claims.Audience, claims.ExpiresAt, claims.NotBefore); err != nil {
		return nil, err
	}
	if claims.Subject == "" {
		return nil, errors.New("id token missing sub")
	}
	if expectedNonce != "" && claims.Nonce != expectedNonce {
		return nil, errors.New("id token nonce mismatch")
	}
	return &claims, nil
}

// VerifyLogoutToken verifies a Kael back-channel logout token (typ: "logout+jwt").
func (k *KaelClient) VerifyLogoutToken(ctx context.Context, rawToken string) (*KaelLogoutClaims, error) {
	payload, err := k.verifyJWT(ctx, rawToken, "logout+jwt")
	if err != nil {
		return nil, err
	}

	var claims KaelLogoutClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, fmt.Errorf("parse logout token claims: %w", err)
	}
	if err := k.validateCommonClaims(claims.Issuer, claims.Audience, claims.ExpiresAt, 0); err != nil {
		return nil, err
	}
	if _, ok := claims.Events[backchannelEvent]; !ok {
		return nil, errors.New("logout token missing backchannel event")
	}
	if claims.SessionID == "" && claims.Subject == "" {
		return nil, errors.New("logout token missing both sid and sub")
	}
	return &claims, nil
}

func (k *KaelClient) postTokenForm(ctx context.Context, form url.Values) (*KaelTokenResponse, error) {
	endpoint := strings.TrimRight(k.cfg.Issuer, "/") + "/oidc/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := k.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call kael token endpoint: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyLen))
	if err != nil {
		return nil, fmt.Errorf("read kael token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kael token endpoint returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var tokens KaelTokenResponse
	if err := json.Unmarshal(body, &tokens); err != nil {
		return nil, fmt.Errorf("decode kael token response: %w", err)
	}
	return &tokens, nil
}

func (k *KaelClient) verifyJWT(ctx context.Context, rawToken, expectedTyp string) ([]byte, error) {
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid JWT format")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid JWT header encoding")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return nil, errors.New("invalid JWT header JSON")
	}
	if hdr.Alg != "RS256" {
		return nil, fmt.Errorf("unsupported JWT alg %q", hdr.Alg)
	}
	if hdr.Typ != expectedTyp {
		return nil, fmt.Errorf("unexpected JWT typ %q, want %q", hdr.Typ, expectedTyp)
	}

	pubKey, err := k.getKey(ctx, hdr.Kid)
	if err != nil {
		return nil, err
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid JWT signature encoding")
	}
	signedInput := parts[0] + "." + parts[1]
	digest := sha256.Sum256([]byte(signedInput))
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, digest[:], sig); err != nil {
		return nil, errors.New("JWT signature verification failed")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid JWT payload encoding")
	}
	return payload, nil
}

func (k *KaelClient) validateCommonClaims(issuer string, aud any, exp, nbf int64) error {
	if strings.TrimRight(issuer, "/") != strings.TrimRight(k.cfg.Issuer, "/") {
		return fmt.Errorf("issuer mismatch: got %q", issuer)
	}
	if !audienceContains(aud, k.cfg.ClientID) {
		return errors.New("audience mismatch")
	}
	now := time.Now().UTC().Unix()
	if exp <= now {
		return errors.New("token expired")
	}
	if nbf > 0 && nbf > now+30 {
		return errors.New("token not yet valid")
	}
	return nil
}

func (k *KaelClient) getKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	k.mu.RLock()
	cached, ok := k.keys[kid]
	fresh := time.Since(k.fetchedAt) < jwksCacheTTL
	k.mu.RUnlock()
	if ok && fresh {
		return cached, nil
	}

	if err := k.refreshJWKS(ctx); err != nil {
		if ok {
			return cached, nil
		}
		return nil, err
	}

	k.mu.RLock()
	defer k.mu.RUnlock()
	pub, ok := k.keys[kid]
	if !ok {
		return nil, fmt.Errorf("signing key %q not found in JWKS", kid)
	}
	return pub, nil
}

func (k *KaelClient) refreshJWKS(ctx context.Context) error {
	endpoint := strings.TrimRight(k.cfg.Issuer, "/") + "/.well-known/jwks.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}

	resp, err := k.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetch JWKS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS endpoint returned status %d", resp.StatusCode)
	}

	var doc jwksDocument
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBodyLen)).Decode(&doc); err != nil {
		return fmt.Errorf("decode JWKS: %w", err)
	}

	parsed := make(map[string]*rsa.PublicKey, len(doc.Keys))
	for _, key := range doc.Keys {
		if key.Kty != "RSA" || key.Kid == "" {
			continue
		}
		pub, err := parseRSAPublicJWK(key)
		if err != nil {
			continue
		}
		parsed[key.Kid] = pub
	}
	if len(parsed) == 0 {
		return errors.New("no valid RSA keys found in JWKS")
	}

	k.mu.Lock()
	k.keys = parsed
	k.fetchedAt = time.Now()
	k.mu.Unlock()
	return nil
}

func parseRSAPublicJWK(key jwk) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(key.N)
	if err != nil {
		return nil, err
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(key.E)
	if err != nil {
		return nil, err
	}
	n := new(big.Int).SetBytes(nBytes)
	e := new(big.Int).SetBytes(eBytes)
	if !e.IsInt64() {
		return nil, errors.New("invalid RSA exponent")
	}
	return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
}

func audienceContains(aud any, target string) bool {
	switch v := aud.(type) {
	case string:
		return v == target
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == target {
				return true
			}
		}
	}
	return false
}

func randomBase64URL(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
