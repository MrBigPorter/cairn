package identity_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
)

func strPtr(value string) *string { return &value }

// Req: 身份来源扩展与生产安全闸门
// Type: positive
func TestTrustedBackendAssertionVerifier_ReturnsVerifiedAssertion(t *testing.T) {
	verifier := serviceidentity.NewTrustedBackendAssertionVerifier()
	input := identitydomain.AssertionInput{
		AppID:         "11111111-1111-4111-8111-111111111111",
		Provider:      "joymini",
		Issuer:        "user",
		Subject:       "Case-Sensitive-User-42",
		PrincipalType: identitydomain.PrincipalTypeHuman,
		Profile: identitydomain.Profile{
			DisplayName: strPtr("Alice"),
			AvatarURL:   strPtr("https://cdn.example.test/a.png"),
		},
	}
	got, err := verifier.VerifyAssertion(context.Background(), input)
	if err != nil {
		t.Fatalf("VerifyAssertion() error = %v", err)
	}
	if got.Provider != input.Provider || got.Issuer != input.Issuer || got.Subject != input.Subject {
		t.Fatalf("verified namespace = (%q,%q,%q), want input values", got.Provider, got.Issuer, got.Subject)
	}
	if got.Subject != "Case-Sensitive-User-42" {
		t.Fatalf("subject was modified to %q, must preserve case", got.Subject)
	}
	if got.PrincipalType != identitydomain.PrincipalTypeHuman {
		t.Fatalf("PrincipalType = %q, want HUMAN", got.PrincipalType)
	}
	if got.Profile.DisplayName == nil || *got.Profile.DisplayName != "Alice" ||
		got.Profile.AvatarURL == nil || *got.Profile.AvatarURL != "https://cdn.example.test/a.png" {
		t.Fatalf("Profile = %+v, want copied display name and avatar", got.Profile)
	}

	for _, principalType := range []identitydomain.PrincipalType{
		identitydomain.PrincipalTypeHuman,
		identitydomain.PrincipalTypeBot,
		identitydomain.PrincipalTypeAgent,
		identitydomain.PrincipalTypeOperator,
		identitydomain.PrincipalTypeService,
	} {
		input.PrincipalType = principalType
		input.Profile = identitydomain.Profile{}
		if _, err := verifier.VerifyAssertion(context.Background(), input); err != nil {
			t.Errorf("VerifyAssertion(%q) error = %v", principalType, err)
		}
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: adversarial
func TestAssertionVerifiers_RejectMalformedAssertionFields(t *testing.T) {
	mock, err := serviceidentity.NewMockAssertionVerifier("dev")
	if err != nil {
		t.Fatalf("NewMockAssertionVerifier(dev) error = %v", err)
	}
	verifiers := []struct {
		name  string
		value identitydomain.IdentityAssertionVerifier
	}{
		{name: "trusted backend", value: serviceidentity.NewTrustedBackendAssertionVerifier()},
		{name: "mock", value: mock},
	}
	valid := identitydomain.AssertionInput{
		Provider:      "joymini",
		Issuer:        "user",
		Subject:       "user-42",
		PrincipalType: identitydomain.PrincipalTypeHuman,
	}
	cases := []struct {
		name   string
		mutate func(*identitydomain.AssertionInput)
	}{
		{name: "empty provider", mutate: func(in *identitydomain.AssertionInput) { in.Provider = "" }},
		{name: "uppercase provider", mutate: func(in *identitydomain.AssertionInput) { in.Provider = "JoyMini" }},
		{name: "provider whitespace", mutate: func(in *identitydomain.AssertionInput) { in.Provider = "joy mini" }},
		{name: "provider too long", mutate: func(in *identitydomain.AssertionInput) { in.Provider = strings.Repeat("a", 65) }},
		{name: "empty issuer", mutate: func(in *identitydomain.AssertionInput) { in.Issuer = "" }},
		{name: "uppercase issuer", mutate: func(in *identitydomain.AssertionInput) { in.Issuer = "Admin" }},
		{name: "issuer leading hyphen", mutate: func(in *identitydomain.AssertionInput) { in.Issuer = "-admin" }},
		{name: "issuer too long", mutate: func(in *identitydomain.AssertionInput) { in.Issuer = strings.Repeat("i", 65) }},
		{name: "empty subject", mutate: func(in *identitydomain.AssertionInput) { in.Subject = "" }},
		{name: "subject too long", mutate: func(in *identitydomain.AssertionInput) { in.Subject = strings.Repeat("s", 256) }},
		{name: "subject leading space", mutate: func(in *identitydomain.AssertionInput) { in.Subject = " user-42" }},
		{name: "subject trailing newline", mutate: func(in *identitydomain.AssertionInput) { in.Subject = "user-42\n" }},
		{name: "subject control character", mutate: func(in *identitydomain.AssertionInput) { in.Subject = "user\x0042" }},
		{name: "principal type empty", mutate: func(in *identitydomain.AssertionInput) { in.PrincipalType = "" }},
		{name: "principal type lowercase", mutate: func(in *identitydomain.AssertionInput) { in.PrincipalType = "human" }},
		{name: "principal type magic", mutate: func(in *identitydomain.AssertionInput) { in.PrincipalType = "awaiting_human" }},
		{name: "empty display name pointer", mutate: func(in *identitydomain.AssertionInput) { in.Profile.DisplayName = strPtr("") }},
		{name: "display name control", mutate: func(in *identitydomain.AssertionInput) { in.Profile.DisplayName = strPtr("Al\x00ice") }},
		{name: "display name too long", mutate: func(in *identitydomain.AssertionInput) { in.Profile.DisplayName = strPtr(strings.Repeat("d", 256)) }},
		{name: "empty avatar pointer", mutate: func(in *identitydomain.AssertionInput) { in.Profile.AvatarURL = strPtr("") }},
		{name: "avatar control", mutate: func(in *identitydomain.AssertionInput) { in.Profile.AvatarURL = strPtr("https://x.test/\n") }},
		{name: "avatar too long", mutate: func(in *identitydomain.AssertionInput) {
			in.Profile.AvatarURL = strPtr("https://x.test/" + strings.Repeat("a", 2048))
		}},
	}
	for _, verifier := range verifiers {
		for _, tc := range cases {
			t.Run(verifier.name+"/"+tc.name, func(t *testing.T) {
				input := valid
				tc.mutate(&input)
				if _, err := verifier.value.VerifyAssertion(context.Background(), input); !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
					t.Fatalf("VerifyAssertion() error = %v, want ErrInvalidIdentityInput", err)
				}
			})
		}
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: positive
func TestAssertionVerifiers_AcceptBoundaryValues(t *testing.T) {
	verifier := serviceidentity.NewTrustedBackendAssertionVerifier()
	cases := []identitydomain.AssertionInput{
		{
			Provider: "joymini", Issuer: "user", Subject: strings.Repeat("s", 255),
			PrincipalType: identitydomain.PrincipalTypeHuman,
		},
		{
			Provider: "joymini", Issuer: "admin", Subject: "admin-1",
			PrincipalType: identitydomain.PrincipalTypeOperator,
			Profile: identitydomain.Profile{
				DisplayName: strPtr(strings.Repeat("d", 255)),
				AvatarURL:   strPtr("https://x.test/" + strings.Repeat("a", 2033)),
			},
		},
		{
			Provider: "joymini", Issuer: "bot", Subject: "bot-1",
			PrincipalType: identitydomain.PrincipalTypeBot,
			Profile:       identitydomain.Profile{},
		},
	}
	for idx, input := range cases {
		if _, err := verifier.VerifyAssertion(context.Background(), input); err != nil {
			t.Errorf("VerifyAssertion(boundary case %d) error = %v", idx, err)
		}
	}
}

// Req: 身份来源扩展与生产安全闸门
// Type: adversarial
func TestNewAssertionVerifier_SelectsBackendAndGatesMockToDevTest(t *testing.T) {
	for _, env := range []string{"dev", "test"} {
		verifier, err := serviceidentity.NewAssertionVerifier(env, true)
		if err != nil {
			t.Fatalf("NewAssertionVerifier(%q, true) error = %v", env, err)
		}
		if _, ok := verifier.(*serviceidentity.MockAssertionVerifier); !ok {
			t.Fatalf("NewAssertionVerifier(%q, true) type = %T, want *MockAssertionVerifier", env, verifier)
		}
		verifier, err = serviceidentity.NewAssertionVerifier(env, false)
		if err != nil {
			t.Fatalf("NewAssertionVerifier(%q, false) error = %v", env, err)
		}
		if _, ok := verifier.(*serviceidentity.TrustedBackendAssertionVerifier); !ok {
			t.Fatalf("NewAssertionVerifier(%q, false) type = %T, want *TrustedBackendAssertionVerifier", env, verifier)
		}
	}

	for _, env := range []string{"staging", "prod", ""} {
		if _, err := serviceidentity.NewMockAssertionVerifier(env); err == nil {
			t.Fatalf("NewMockAssertionVerifier(%q) succeeded, want rejection", env)
		}
		if _, err := serviceidentity.NewAssertionVerifier(env, true); err == nil {
			t.Fatalf("NewAssertionVerifier(%q, true) succeeded, want mock rejection", env)
		}
		verifier, err := serviceidentity.NewAssertionVerifier(env, false)
		if err != nil {
			t.Fatalf("NewAssertionVerifier(%q, false) error = %v", env, err)
		}
		if _, ok := verifier.(*serviceidentity.TrustedBackendAssertionVerifier); !ok {
			t.Fatalf("NewAssertionVerifier(%q, false) type = %T, want trusted backend verifier", env, verifier)
		}
	}
}
