package transport

import (
	"net/url"
	"strings"
	"testing"
)

// Req: 受保护接口鉴权与凭据安全
// Type: positive
func TestHasQueryCredential_DetectsCredentialsUnderArbitraryNames(t *testing.T) {
	jwtValue := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJl"
	tests := []struct {
		name  string
		query string
	}{
		{name: "api key prefix", query: "next=cairn_ak_prefix_" + strings.Repeat("s", 32)},
		{name: "bearer value", query: "redirect=Bearer%20" + jwtValue},
		{name: "jwt value", query: "session=" + jwtValue},
		{name: "credential key name", query: "api_key=opaque"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := url.Parse("http://example.test/protected?" + tt.query)
			if err != nil {
				t.Fatalf("url.Parse() error = %v", err)
			}
			if !HasQueryCredential(parsed) {
				t.Fatalf("HasQueryCredential(%q) = false, want true", tt.query)
			}
		})
	}
}

// Req: 受保护接口鉴权与凭据安全
// Type: negative
func TestHasQueryCredential_AllowsOrdinaryDottedValues(t *testing.T) {
	tests := []string{
		"version=1.2.3",
		"from=2026.12.21&to=2026.12.22",
		"redirect=/docs/v1.2.3/index.html",
	}
	for _, query := range tests {
		t.Run(query, func(t *testing.T) {
			parsed, err := url.Parse("http://example.test/protected?" + query)
			if err != nil {
				t.Fatalf("url.Parse() error = %v", err)
			}
			if HasQueryCredential(parsed) {
				t.Fatalf("HasQueryCredential(%q) = true, want false", query)
			}
		})
	}
}
