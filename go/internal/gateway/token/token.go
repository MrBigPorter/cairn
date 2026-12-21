// Package token issues and verifies short-lived platform access tokens using
// HMAC-SHA256 JWTs.
package token

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
)

const (
	tokenIssuerName = "cairn"
	tokenAudience   = "cairn-api"
	tokenTypeJWT    = "JWT"
	algorithmHS256  = "HS256"
	jtiByteLength   = 16
)

// Config holds the signing and verification configuration for an Issuer.
type Config struct {
	SigningKey         string
	SigningKeyID       string
	PreviousVerifyKeys map[string]string
	TTL                time.Duration
	Clock              identitydomain.Clock
}

// Issuer signs platform access tokens with the current key and verifies them
// with the current key or any previous verify-only key selected by kid.
type Issuer struct {
	signingKeyID string
	verifyKeys   map[string][]byte
	ttl          time.Duration
	clock        identitydomain.Clock
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid"`
}

type jwtClaims struct {
	Iss    string   `json:"iss"`
	Aud    string   `json:"aud"`
	Sub    string   `json:"sub"`
	AppID  string   `json:"app_id"`
	Scopes []string `json:"scopes"`
	JTI    string   `json:"jti"`
	Iat    int64    `json:"iat"`
	Exp    int64    `json:"exp"`
}

// New constructs a token Issuer and validates its signing configuration.
func New(cfg Config) (*Issuer, error) {
	if cfg.SigningKey == "" {
		return nil, fmt.Errorf("token: signing key is required")
	}
	if cfg.SigningKeyID == "" {
		return nil, fmt.Errorf("token: signing key id is required")
	}
	if cfg.TTL < time.Second || cfg.TTL%time.Second != 0 {
		return nil, fmt.Errorf("token: ttl must be a positive whole number of seconds")
	}
	verifyKeys := make(map[string][]byte, 1+len(cfg.PreviousVerifyKeys))
	verifyKeys[cfg.SigningKeyID] = []byte(cfg.SigningKey)
	for kid, key := range cfg.PreviousVerifyKeys {
		if kid == "" {
			return nil, fmt.Errorf("token: previous verify key id is required")
		}
		if key == "" {
			return nil, fmt.Errorf("token: previous verify key is required")
		}
		if _, exists := verifyKeys[kid]; exists {
			return nil, fmt.Errorf("token: duplicate kid %q across signing and previous keys", kid)
		}
		verifyKeys[kid] = []byte(key)
	}
	clock := cfg.Clock
	if clock == nil {
		clock = identitydomain.SystemClock{}
	}
	return &Issuer{
		signingKeyID: cfg.SigningKeyID,
		verifyKeys:   verifyKeys,
		ttl:          cfg.TTL,
		clock:        clock,
	}, nil
}

// Issue signs a new platform access token for the given app and principal.
func (i *Issuer) Issue(_ context.Context, input identitydomain.TokenIssueInput) (identitydomain.IssuedToken, error) {
	if input.AppID == "" || input.PrincipalID == "" || len(input.Scopes) == 0 {
		return identitydomain.IssuedToken{}, fmt.Errorf("%w: app_id, principal_id and scopes are required", identitydomain.ErrInvalidIdentityInput)
	}
	scopes := make([]string, len(input.Scopes))
	for idx, scope := range input.Scopes {
		if !identitydomain.ValidScope(scope) {
			return identitydomain.IssuedToken{}, fmt.Errorf("%w: invalid scope", identitydomain.ErrInvalidIdentityInput)
		}
		scopes[idx] = scope
	}

	now := i.clock.Now().UTC()
	issuedAt := now.Unix()
	expiresAt := issuedAt + int64(i.ttl/time.Second)
	jtiBytes := make([]byte, jtiByteLength)
	if _, err := rand.Read(jtiBytes); err != nil {
		return identitydomain.IssuedToken{}, fmt.Errorf("token: generate token id: %w", err)
	}

	headerJSON, err := json.Marshal(jwtHeader{
		Alg: algorithmHS256,
		Typ: tokenTypeJWT,
		Kid: i.signingKeyID,
	})
	if err != nil {
		return identitydomain.IssuedToken{}, fmt.Errorf("token: encode header: %w", err)
	}
	payloadJSON, err := json.Marshal(jwtClaims{
		Iss:    tokenIssuerName,
		Aud:    tokenAudience,
		Sub:    input.PrincipalID,
		AppID:  input.AppID,
		Scopes: scopes,
		JTI:    base64.RawURLEncoding.EncodeToString(jtiBytes),
		Iat:    issuedAt,
		Exp:    expiresAt,
	})
	if err != nil {
		return identitydomain.IssuedToken{}, fmt.Errorf("token: encode claims: %w", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(payloadJSON)
	mac := hmac.New(sha256.New, i.verifyKeys[i.signingKeyID])
	mac.Write([]byte(signingInput))
	accessToken := signingInput + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return identitydomain.IssuedToken{
		AccessToken: accessToken,
		TokenType:   identitydomain.TokenTypeBearer,
		ExpiresIn:   int(i.ttl / time.Second),
		Scopes:      scopes,
	}, nil
}

// Verify checks a platform access token and returns its validated claims.
func (i *Issuer) Verify(_ context.Context, raw string) (identitydomain.TokenClaims, error) {
	if raw == "" {
		return identitydomain.TokenClaims{}, invalidToken("empty token")
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return identitydomain.TokenClaims{}, invalidToken("malformed token")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return identitydomain.TokenClaims{}, invalidToken("malformed header")
	}
	var header jwtHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return identitydomain.TokenClaims{}, invalidToken("malformed header")
	}
	if header.Alg != algorithmHS256 {
		return identitydomain.TokenClaims{}, invalidToken("unsupported algorithm")
	}
	if header.Typ != tokenTypeJWT {
		return identitydomain.TokenClaims{}, invalidToken("unsupported token type")
	}
	if header.Kid == "" {
		return identitydomain.TokenClaims{}, invalidToken("missing key id")
	}
	key, ok := i.verifyKeys[header.Kid]
	if !ok {
		return identitydomain.TokenClaims{}, invalidToken("unknown key id")
	}

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return identitydomain.TokenClaims{}, invalidToken("malformed signature")
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return identitydomain.TokenClaims{}, invalidToken("invalid signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return identitydomain.TokenClaims{}, invalidToken("malformed claims")
	}
	var claims jwtClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return identitydomain.TokenClaims{}, invalidToken("malformed claims")
	}
	if claims.Iss != tokenIssuerName || claims.Aud != tokenAudience {
		return identitydomain.TokenClaims{}, invalidToken("unexpected issuer or audience")
	}
	if claims.Sub == "" || claims.AppID == "" || claims.JTI == "" {
		return identitydomain.TokenClaims{}, invalidToken("missing required claims")
	}
	if len(claims.Scopes) == 0 {
		return identitydomain.TokenClaims{}, invalidToken("missing scopes")
	}
	scopes := make([]string, len(claims.Scopes))
	for idx, scope := range claims.Scopes {
		if !identitydomain.ValidScope(scope) {
			return identitydomain.TokenClaims{}, invalidToken("invalid scope claim")
		}
		scopes[idx] = scope
	}
	if claims.Iat <= 0 || claims.Exp <= 0 || claims.Exp <= claims.Iat {
		return identitydomain.TokenClaims{}, invalidToken("invalid validity window")
	}
	if i.clock.Now().UTC().Unix() >= claims.Exp {
		return identitydomain.TokenClaims{}, invalidToken("token expired")
	}

	return identitydomain.TokenClaims{
		Issuer:    claims.Iss,
		Audience:  claims.Aud,
		Subject:   claims.Sub,
		AppID:     claims.AppID,
		Scopes:    scopes,
		TokenID:   claims.JTI,
		IssuedAt:  time.Unix(claims.Iat, 0).UTC(),
		ExpiresAt: time.Unix(claims.Exp, 0).UTC(),
		KeyID:     header.Kid,
	}, nil
}

func invalidToken(reason string) error {
	return fmt.Errorf("%w: %s", identitydomain.ErrInvalidCredential, reason)
}
