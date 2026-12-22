package database

import "testing"

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestParseUUID_AcceptsCanonicalUppercaseAndLowercase(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "lowercase", raw: "0f8fad5b-d9cb-469f-a165-70867728950e", want: "0f8fad5b-d9cb-469f-a165-70867728950e"},
		{name: "uppercase", raw: "0F8FAD5B-D9CB-469F-A165-70867728950E", want: "0f8fad5b-d9cb-469f-a165-70867728950e"},
		{name: "mixed case", raw: "0f8fAD5b-d9CB-469F-a165-70867728950e", want: "0f8fad5b-d9cb-469f-a165-70867728950e"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseUUID(tt.raw)
			if !ok {
				t.Fatalf("ParseUUID(%q) ok = false, want true", tt.raw)
			}
			if got.String() != tt.want {
				t.Fatalf("ParseUUID(%q).String() = %q, want %q", tt.raw, got.String(), tt.want)
			}
		})
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestParseUUID_RejectsNonCanonicalForms(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty"},
		{name: "no hyphens", raw: "0f8fad5bd9cb469fa16570867728950e"},
		{name: "braces", raw: "{0f8fad5b-d9cb-469f-a165-70867728950e}"},
		{name: "urn", raw: "urn:uuid:0f8fad5b-d9cb-469f-a165-70867728950e"},
		{name: "leading space", raw: " 0f8fad5b-d9cb-469f-a165-70867728950e"},
		{name: "trailing newline", raw: "0f8fad5b-d9cb-469f-a165-70867728950e\n"},
		{name: "non-hex", raw: "zzzzzzzz-d9cb-469f-a165-70867728950e"},
		{name: "too short", raw: "0f8fad5b-d9cb-469f-a165-70867728950"},
		{name: "too long", raw: "0f8fad5b-d9cb-469f-a165-70867728950ee"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := ParseUUID(tt.raw); ok {
				t.Fatalf("ParseUUID(%q) ok = true, want false", tt.raw)
			}
			if IsUUID(tt.raw) {
				t.Fatalf("IsUUID(%q) = true, want false", tt.raw)
			}
		})
	}
}
