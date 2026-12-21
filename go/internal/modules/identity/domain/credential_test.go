package identity

import (
	"strings"
	"testing"
)

func testRawKey(prefix, filler string) string {
	return "cairn_ak_" + prefix + "_" + strings.Repeat(filler, 40)
}

// Req: 平台访问令牌换发
// Type: positive
func TestParseAPIKey_ValidFormat(t *testing.T) {
	raw := testRawKey("k1abcd12", "s")
	prefix, ok := ParseAPIKey(raw)
	if !ok {
		t.Fatalf("ParseAPIKey(%q) failed", raw)
	}
	if prefix != "k1abcd12" {
		t.Fatalf("ParseAPIKey(%q) prefix = %q, want k1abcd12", raw, prefix)
	}

	rawWithHyphenSecret := "cairn_ak_abcd1234_" + strings.Repeat("a", 20) + "-_" + strings.Repeat("b", 18)
	prefix, ok = ParseAPIKey(rawWithHyphenSecret)
	if !ok || prefix != "abcd1234" {
		t.Fatalf("ParseAPIKey with hyphen/underscore secret = %q, %v; want abcd1234, true", prefix, ok)
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestParseAPIKey_RejectsMalformed(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "wrong scheme", raw: "bearer_" + testRawKey("abcd1234", "s")},
		{name: "missing prefix and secret", raw: "cairn_ak_"},
		{name: "missing separator", raw: "cairn_ak_abcd1234"},
		{name: "empty prefix", raw: "cairn_ak_" + "_" + strings.Repeat("s", 40)},
		{name: "empty secret", raw: "cairn_ak_abcd1234_"},
		{name: "uppercase prefix", raw: testRawKey("ABCD1234", "s")},
		{name: "too short prefix", raw: testRawKey("abc", "s")},
		{name: "too long prefix", raw: testRawKey(strings.Repeat("a", 33), "s")},
		{name: "non alnum prefix", raw: testRawKey("abcd-123", "s")},
		{name: "too short secret", raw: "cairn_ak_abcd1234_" + strings.Repeat("s", 31)},
		{name: "too long secret", raw: "cairn_ak_abcd1234_" + strings.Repeat("s", 129)},
		{name: "secret with disallowed char", raw: "cairn_ak_abcd1234_" + strings.Repeat("s", 30) + "!x"},
		{name: "leading space", raw: " " + testRawKey("abcd1234", "s")},
		{name: "trailing space", raw: testRawKey("abcd1234", "s") + " "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if prefix, ok := ParseAPIKey(tc.raw); ok {
				t.Fatalf("ParseAPIKey(%q) = %q, true; want rejection", tc.raw, prefix)
			}
		})
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestAPIKeyHash_ConstantTimeMatch(t *testing.T) {
	raw := testRawKey("k1abcd12", "s")
	hash := HashAPIKey(raw)
	if len(hash) != 32 {
		t.Fatalf("HashAPIKey() length = %d, want 32", len(hash))
	}
	if again := HashAPIKey(raw); string(again) != string(hash) {
		t.Fatal("HashAPIKey() must be deterministic")
	}
	key := APIKey{KeyPrefix: "k1abcd12", KeyHash: hash}
	if !APIKeyMatchesHash(key, raw) {
		t.Fatal("correct raw key must match stored hash")
	}
	if APIKeyMatchesHash(key, testRawKey("k2abcd12", "s")) {
		t.Fatal("different raw key must not match stored hash")
	}
	if APIKeyMatchesHash(APIKey{KeyHash: hash[:16]}, raw) {
		t.Fatal("truncated hash must not match")
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestGenerateAPIKeyMaterial_ProducesUniqueParseableHighEntropyKeys(t *testing.T) {
	seenRaw := make(map[string]struct{})
	seenPrefix := make(map[string]struct{})
	for i := 0; i < 50; i++ {
		material, err := GenerateAPIKeyMaterial()
		if err != nil {
			t.Fatalf("GenerateAPIKeyMaterial() error = %v", err)
		}
		prefix, ok := ParseAPIKey(material.Raw)
		if !ok {
			t.Fatalf("generated key is not parseable: %q", material.Raw)
		}
		if prefix != material.Prefix {
			t.Fatalf("ParseAPIKey prefix = %q, want %q", prefix, material.Prefix)
		}
		if string(material.Hash) != string(HashAPIKey(material.Raw)) {
			t.Fatal("generated hash does not match HashAPIKey(raw)")
		}
		if len(material.Hash) != 32 {
			t.Fatalf("hash length = %d, want 32", len(material.Hash))
		}
		if _, dup := seenRaw[material.Raw]; dup {
			t.Fatalf("duplicate raw key generated: %q", material.Raw)
		}
		if _, dup := seenPrefix[material.Prefix]; dup {
			t.Fatalf("duplicate prefix generated: %q", material.Prefix)
		}
		seenRaw[material.Raw] = struct{}{}
		seenPrefix[material.Prefix] = struct{}{}
	}
}
