package token_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/token"
)

const (
	testKey1 = "test-signing-key-one-at-least-32-bytes-long!!"
	testKey2 = "test-signing-key-two-at-least-32-bytes-long!!"
	testKey3 = "test-signing-key-three-at-least-32-bytes-long"
	testApp  = "11111111-1111-4111-8111-111111111111"
	testPrin = "22222222-2222-4222-8222-222222222222"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func decodeSegment(t *testing.T, segment string) map[string]any {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		t.Fatalf("decode segment: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal segment: %v", err)
	}
	return out
}

func signHS256(t *testing.T, key string, header, payload map[string]any) string {
	t.Helper()
	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(payloadJSON)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Req: 平台访问令牌换发
// Type: positive
func TestTokenIssuer_IssueAndVerifyClaims(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: now}
	issuer, err := token.New(token.Config{
		SigningKey:   testKey1,
		SigningKeyID: "k1",
		TTL:          15 * time.Minute,
		Clock:        clock,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	issued, err := issuer.Issue(context.Background(), identitydomain.TokenIssueInput{
		AppID:       testApp,
		PrincipalID: testPrin,
		Scopes:      []string{identitydomain.ScopeIM},
	})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if issued.TokenType != identitydomain.TokenTypeBearer {
		t.Fatalf("TokenType = %q, want Bearer", issued.TokenType)
	}
	if issued.ExpiresIn != 900 {
		t.Fatalf("ExpiresIn = %d, want 900", issued.ExpiresIn)
	}
	if len(issued.Scopes) != 1 || issued.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("Scopes = %v, want [im]", issued.Scopes)
	}

	parts := strings.Split(issued.AccessToken, ".")
	if len(parts) != 3 {
		t.Fatalf("token segments = %d, want 3", len(parts))
	}
	header := decodeSegment(t, parts[0])
	if header["alg"] != "HS256" || header["typ"] != "JWT" || header["kid"] != "k1" {
		t.Fatalf("header = %v, want alg HS256 typ JWT kid k1", header)
	}
	payload := decodeSegment(t, parts[1])
	wantKeys := map[string]bool{
		"iss": true, "aud": true, "sub": true, "app_id": true,
		"scopes": true, "jti": true, "iat": true, "exp": true,
	}
	if len(payload) != len(wantKeys) {
		t.Fatalf("payload claims = %v, want exactly %v keys", payload, wantKeys)
	}
	for key := range wantKeys {
		if _, ok := payload[key]; !ok {
			t.Errorf("payload missing claim %q", key)
		}
	}
	for _, forbidden := range []string{"participant_id", "subject", "display_name", "avatar_url", "profile"} {
		if _, ok := payload[forbidden]; ok {
			t.Errorf("payload must not contain %q", forbidden)
		}
	}
	if payload["iss"] != "cairn" || payload["aud"] != "cairn-api" || payload["sub"] != testPrin || payload["app_id"] != testApp {
		t.Fatalf("unexpected identity claims: %v", payload)
	}
	if jti, _ := payload["jti"].(string); len(jti) < 16 {
		t.Errorf("jti = %q, want high-entropy token id", jti)
	}
	if int64(payload["iat"].(float64)) != now.Unix() {
		t.Errorf("iat = %v, want %d", payload["iat"], now.Unix())
	}
	if int64(payload["exp"].(float64)) != now.Add(15*time.Minute).Unix() {
		t.Errorf("exp = %v, want %d", payload["exp"], now.Add(15*time.Minute).Unix())
	}

	claims, err := issuer.Verify(context.Background(), issued.AccessToken)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if claims.Issuer != "cairn" || claims.Audience != "cairn-api" || claims.Subject != testPrin ||
		claims.AppID != testApp || claims.KeyID != "k1" || claims.TokenID == "" ||
		len(claims.Scopes) != 1 || claims.Scopes[0] != identitydomain.ScopeIM {
		t.Fatalf("unexpected verified claims: %+v", claims)
	}
	if !claims.IssuedAt.Equal(now) || !claims.ExpiresAt.Equal(now.Add(15*time.Minute)) {
		t.Fatalf("verified times = %v/%v", claims.IssuedAt, claims.ExpiresAt)
	}
	if strings.Contains(issued.AccessToken, testPrin+".") {
		t.Fatal("token must not embed raw identity profile outside signed claims")
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestTokenIssuer_ExpiryBoundary(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: now}
	issuer, err := token.New(token.Config{
		SigningKey:   testKey1,
		SigningKeyID: "k1",
		TTL:          60 * time.Second,
		Clock:        clock,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	issued, err := issuer.Issue(context.Background(), identitydomain.TokenIssueInput{
		AppID: testApp, PrincipalID: testPrin, Scopes: []string{identitydomain.ScopeIM},
	})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if issued.ExpiresIn != 60 {
		t.Fatalf("ExpiresIn = %d, want 60", issued.ExpiresIn)
	}
	clock.now = now.Add(59 * time.Second)
	if _, err := issuer.Verify(context.Background(), issued.AccessToken); err != nil {
		t.Fatalf("Verify() one second before exp error = %v", err)
	}
	clock.now = now.Add(60 * time.Second)
	if _, err := issuer.Verify(context.Background(), issued.AccessToken); !errors.Is(err, identitydomain.ErrInvalidCredential) {
		t.Fatalf("Verify() exactly at exp error = %v, want ErrInvalidCredential", err)
	}
	clock.now = now.Add(61 * time.Second)
	if _, err := issuer.Verify(context.Background(), issued.AccessToken); !errors.Is(err, identitydomain.ErrInvalidCredential) {
		t.Fatalf("Verify() after exp error = %v, want ErrInvalidCredential", err)
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: adversarial
func TestTokenIssuer_RejectsTamperingWrongKeysAndAlgorithmConfusion(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: now}
	issuer, err := token.New(token.Config{
		SigningKey: testKey1, SigningKeyID: "k1", TTL: 15 * time.Minute, Clock: clock,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	issued, err := issuer.Issue(context.Background(), identitydomain.TokenIssueInput{
		AppID: testApp, PrincipalID: testPrin, Scopes: []string{identitydomain.ScopeIM},
	})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	parts := strings.Split(issued.AccessToken, ".")

	validPayload := map[string]any{
		"iss": "cairn", "aud": "cairn-api", "sub": testPrin, "app_id": testApp,
		"scopes": []string{"im"}, "jti": "abcdefghijklmnopqrstuv",
		"iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix(),
	}
	validHeader := map[string]any{"alg": "HS256", "typ": "JWT", "kid": "k1"}

	tamperedPayload := map[string]any{}
	for k, v := range validPayload {
		tamperedPayload[k] = v
	}
	tamperedPayload["sub"] = "33333333-3333-4333-8333-333333333333"

	cases := []struct {
		name  string
		token string
	}{
		{name: "tampered payload", token: parts[0] + "." + base64.RawURLEncoding.EncodeToString(mustJSON(t, tamperedPayload)) + "." + parts[2]},
		{name: "tampered header", token: base64.RawURLEncoding.EncodeToString(mustJSON(t, map[string]any{"alg": "HS256", "typ": "JWT", "kid": "k2"})) + "." + parts[1] + "." + parts[2]},
		{name: "tampered signature", token: parts[0] + "." + parts[1] + "." + flipLast(parts[2])},
		{name: "wrong signing key", token: signHS256(t, testKey2, validHeader, validPayload)},
		{name: "alg none with empty signature", token: base64.RawURLEncoding.EncodeToString(mustJSON(t, map[string]any{"alg": "none", "typ": "JWT", "kid": "k1"})) + "." + parts[1] + "."},
		{name: "alg none signed with key", token: signHS256(t, testKey1, map[string]any{"alg": "none", "typ": "JWT", "kid": "k1"}, validPayload)},
		{name: "alg HS384", token: signHS256(t, testKey1, map[string]any{"alg": "HS384", "typ": "JWT", "kid": "k1"}, validPayload)},
		{name: "alg RS256", token: signHS256(t, testKey1, map[string]any{"alg": "RS256", "typ": "JWT", "kid": "k1"}, validPayload)},
		{name: "missing kid", token: signHS256(t, testKey1, map[string]any{"alg": "HS256", "typ": "JWT"}, validPayload)},
		{name: "unknown kid", token: signHS256(t, testKey1, map[string]any{"alg": "HS256", "typ": "JWT", "kid": "k9"}, validPayload)},
		{name: "wrong typ", token: signHS256(t, testKey1, map[string]any{"alg": "HS256", "typ": "at+jwt", "kid": "k1"}, validPayload)},
		{name: "missing typ", token: signHS256(t, testKey1, map[string]any{"alg": "HS256", "kid": "k1"}, validPayload)},
		{name: "wrong issuer", token: signHS256(t, testKey1, validHeader, withClaim(validPayload, "iss", "evil"))},
		{name: "wrong audience", token: signHS256(t, testKey1, validHeader, withClaim(validPayload, "aud", "other"))},
		{name: "missing subject", token: signHS256(t, testKey1, validHeader, withClaim(validPayload, "sub", ""))},
		{name: "missing app id", token: signHS256(t, testKey1, validHeader, withClaim(validPayload, "app_id", ""))},
		{name: "missing jti", token: signHS256(t, testKey1, validHeader, withClaim(validPayload, "jti", ""))},
		{name: "empty scopes", token: signHS256(t, testKey1, validHeader, withClaim(validPayload, "scopes", []string{}))},
		{name: "unknown scope syntax", token: signHS256(t, testKey1, validHeader, withClaim(validPayload, "scopes", []string{"IM"}))},
		{name: "exp not after iat", token: signHS256(t, testKey1, validHeader, withClaim(withClaim(validPayload, "iat", now.Unix()), "exp", now.Unix()))},
		{name: "malformed token two segments", token: parts[0] + "." + parts[1]},
		{name: "malformed token empty", token: ""},
		{name: "malformed base64 header", token: "!!!." + parts[1] + "." + parts[2]},
		{name: "malformed json payload", token: signRaw(t, testKey1, mustJSON(t, validHeader), []byte("{not-json"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := issuer.Verify(context.Background(), tc.token); !errors.Is(err, identitydomain.ErrInvalidCredential) {
				t.Fatalf("Verify() error = %v, want ErrInvalidCredential", err)
			}
		})
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: positive
func TestTokenIssuer_KIDRotationAndMultiInstanceVerification(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: now}
	oldIssuer, err := token.New(token.Config{
		SigningKey: testKey1, SigningKeyID: "k1", TTL: 15 * time.Minute, Clock: clock,
	})
	if err != nil {
		t.Fatalf("old New() error = %v", err)
	}
	oldToken, err := oldIssuer.Issue(context.Background(), identitydomain.TokenIssueInput{
		AppID: testApp, PrincipalID: testPrin, Scopes: []string{identitydomain.ScopeIM},
	})
	if err != nil {
		t.Fatalf("old Issue() error = %v", err)
	}

	rotatedConfig := token.Config{
		SigningKey:         testKey2,
		SigningKeyID:       "k2",
		PreviousVerifyKeys: map[string]string{"k1": testKey1},
		TTL:                15 * time.Minute,
		Clock:              clock,
	}
	instanceA, err := token.New(rotatedConfig)
	if err != nil {
		t.Fatalf("instanceA New() error = %v", err)
	}
	instanceB, err := token.New(rotatedConfig)
	if err != nil {
		t.Fatalf("instanceB New() error = %v", err)
	}

	claims, err := instanceA.Verify(context.Background(), oldToken.AccessToken)
	if err != nil {
		t.Fatalf("rotated issuer Verify(old token) error = %v", err)
	}
	if claims.KeyID != "k1" {
		t.Fatalf("old token kid = %q, want k1", claims.KeyID)
	}

	newToken, err := instanceA.Issue(context.Background(), identitydomain.TokenIssueInput{
		AppID: testApp, PrincipalID: testPrin, Scopes: []string{identitydomain.ScopeIM},
	})
	if err != nil {
		t.Fatalf("new Issue() error = %v", err)
	}
	newHeader := decodeSegment(t, strings.Split(newToken.AccessToken, ".")[0])
	if newHeader["kid"] != "k2" {
		t.Fatalf("new token kid = %v, want k2 (previous key must never sign)", newHeader["kid"])
	}
	if _, err := instanceB.Verify(context.Background(), newToken.AccessToken); err != nil {
		t.Fatalf("multi-instance Verify(new token) error = %v", err)
	}

	strictIssuer, err := token.New(token.Config{
		SigningKey: testKey2, SigningKeyID: "k2", TTL: 15 * time.Minute, Clock: clock,
	})
	if err != nil {
		t.Fatalf("strict New() error = %v", err)
	}
	if _, err := strictIssuer.Verify(context.Background(), oldToken.AccessToken); !errors.Is(err, identitydomain.ErrInvalidCredential) {
		t.Fatalf("issuer without previous key Verify(old token) error = %v, want ErrInvalidCredential", err)
	}

	// Previous keys are verify-only: a previous key token must not be accepted
	// if signed by a key that is not configured as previous.
	otherKeyToken := signHS256(t, testKey3, map[string]any{"alg": "HS256", "typ": "JWT", "kid": "k1"}, map[string]any{
		"iss": "cairn", "aud": "cairn-api", "sub": testPrin, "app_id": testApp,
		"scopes": []string{"im"}, "jti": "abcdefghijklmnopqrstuv",
		"iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix(),
	})
	if _, err := instanceA.Verify(context.Background(), otherKeyToken); !errors.Is(err, identitydomain.ErrInvalidCredential) {
		t.Fatalf("Verify(old kid with wrong previous key) error = %v, want ErrInvalidCredential", err)
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: adversarial
func TestTokenIssuer_RejectsInvalidConfigurationAndIssueInput(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: now}
	cases := []struct {
		name string
		cfg  token.Config
	}{
		{name: "empty signing key", cfg: token.Config{SigningKey: "", SigningKeyID: "k1", TTL: time.Minute}},
		{name: "short signing key", cfg: token.Config{SigningKey: "short-key", SigningKeyID: "k1", TTL: time.Minute}},
		{name: "whitespace signing key", cfg: token.Config{SigningKey: " " + testKey1, SigningKeyID: "k1", TTL: time.Minute}},
		{name: "low-entropy repeated signing key", cfg: token.Config{SigningKey: strings.Repeat("a", 40), SigningKeyID: "k1", TTL: time.Minute}},
		{name: "low-entropy numeric signing key", cfg: token.Config{SigningKey: strings.Repeat("0123456789", 4), SigningKeyID: "k1", TTL: time.Minute}},
		{name: "empty kid", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "", TTL: time.Minute}},
		{name: "invalid kid", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "bad kid", TTL: time.Minute}},
		{name: "weak dev kid", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "dev-1", TTL: time.Minute}},
		{name: "weak example kid", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "example-1", TTL: time.Minute}},
		{name: "zero ttl", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", TTL: 0}},
		{name: "ttl below minimum", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", TTL: 59 * time.Second}},
		{name: "ttl above maximum", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", TTL: 3601 * time.Second}},
		{name: "ttl fractional seconds", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", TTL: 90 * time.Second / 2}},
		{name: "conflicting previous kid", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", PreviousVerifyKeys: map[string]string{"k1": testKey2}, TTL: time.Minute}},
		{name: "empty previous key", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", PreviousVerifyKeys: map[string]string{"k0": ""}, TTL: time.Minute}},
		{name: "short previous key", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", PreviousVerifyKeys: map[string]string{"k0": "short-key"}, TTL: time.Minute}},
		{name: "low-entropy previous key", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", PreviousVerifyKeys: map[string]string{"k0": strings.Repeat("a", 40)}, TTL: time.Minute}},
		{name: "empty previous kid", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", PreviousVerifyKeys: map[string]string{"": testKey2}, TTL: time.Minute}},
		{name: "invalid previous kid", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", PreviousVerifyKeys: map[string]string{"bad kid": testKey2}, TTL: time.Minute}},
		{name: "weak previous kid", cfg: token.Config{SigningKey: testKey1, SigningKeyID: "k1", PreviousVerifyKeys: map[string]string{"dev-1": testKey2}, TTL: time.Minute}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := token.New(tc.cfg); err == nil {
				t.Fatal("New() succeeded, want validation error")
			}
		})
	}

	issuer, err := token.New(token.Config{SigningKey: testKey1, SigningKeyID: "k1", TTL: time.Minute, Clock: clock})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	badInputs := []identitydomain.TokenIssueInput{
		{AppID: "", PrincipalID: testPrin, Scopes: []string{"im"}},
		{AppID: testApp, PrincipalID: "", Scopes: []string{"im"}},
		{AppID: testApp, PrincipalID: testPrin, Scopes: nil},
		{AppID: testApp, PrincipalID: testPrin, Scopes: []string{}},
		{AppID: testApp, PrincipalID: testPrin, Scopes: []string{"IM"}},
	}
	for i, input := range badInputs {
		if _, err := issuer.Issue(context.Background(), input); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
			t.Errorf("Issue(bad input %d) error = %v, want ErrInvalidIdentityInput", i, err)
		}
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return raw
}

func withClaim(payload map[string]any, key string, value any) map[string]any {
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		out[k] = v
	}
	out[key] = value
	return out
}

func flipLast(segment string) string {
	if segment == "" {
		return "A"
	}
	raw, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil || len(raw) == 0 {
		return segment + "A"
	}
	raw[len(raw)-1] ^= 0x01
	return base64.RawURLEncoding.EncodeToString(raw)
}

func signRaw(t *testing.T, key string, headerJSON, payloadJSON []byte) string {
	t.Helper()
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(payloadJSON)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
