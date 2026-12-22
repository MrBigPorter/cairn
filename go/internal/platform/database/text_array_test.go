package database

import (
	"slices"
	"strings"
	"testing"
)

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestTextArray_ScanParsesPostgreSQLTextFormat(t *testing.T) {
	tests := []struct {
		name string
		raw  any
		want []string
	}{
		{name: "nil", raw: nil, want: nil},
		{name: "empty array", raw: "{}", want: []string{}},
		{name: "single element", raw: "{im}", want: []string{"im"}},
		{name: "multiple elements", raw: "{im,ops}", want: []string{"im", "ops"}},
		{name: "quoted comma and quote", raw: `{"a,b","c\"d"}`, want: []string{"a,b", `c"d`}},
		{name: "empty and NULL strings", raw: `{"","NULL"}`, want: []string{"", "NULL"}},
		{name: "escaped delimiter", raw: `{a\,b,c}`, want: []string{"a,b", "c"}},
		{name: "unquoted spaces trimmed", raw: `{ im , ops }`, want: []string{"im", "ops"}},
		{name: "internal spaces kept", raw: `{a b}`, want: []string{"a b"}},
		{name: "escaped spaces kept", raw: `{a\ b\ }`, want: []string{"a b "}},
		{name: "quoted spaces kept", raw: `{" padded "}`, want: []string{" padded "}},
		{name: "bytes source", raw: []byte(`{"x","y"}`), want: []string{"x", "y"}},
		{name: "unicode", raw: `{"消息","会话"}`, want: []string{"消息", "会话"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got TextArray
			if err := got.Scan(tt.raw); err != nil {
				t.Fatalf("Scan(%v) error = %v", tt.raw, err)
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("Scan(%v) = %v, want nil", tt.raw, got)
				}
				return
			}
			if got == nil {
				t.Fatalf("Scan(%v) = nil, want non-nil slice %v", tt.raw, tt.want)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Scan(%v) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: negative
func TestTextArray_ScanRejectsNullElementsAndMalformedInput(t *testing.T) {
	tests := []struct {
		name string
		raw  any
	}{
		{name: "unquoted null element", raw: "{im,NULL}"},
		{name: "lowercase null element", raw: "{null,im}"},
		{name: "missing closing brace", raw: `{"secret-token-123"`},
		{name: "unterminated quote", raw: `{"secret-token-123}`},
		{name: "trailing comma", raw: "{im,}"},
		{name: "missing opening brace", raw: `im}`},
		{name: "unescaped quote in unquoted element", raw: `{a"b}`},
		{name: "unsupported source", raw: 42},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := TextArray([]string{"previous"})
			err := value.Scan(tt.raw)
			if err == nil {
				t.Fatalf("Scan(%v) error = nil, want error", tt.raw)
			}
			if !slices.Equal(value, []string{"previous"}) {
				t.Fatalf("Scan(%v) modified receiver on error: %v", tt.raw, value)
			}
			if strings.Contains(err.Error(), "secret-token-123") {
				t.Fatalf("Scan(%v) error leaked input: %v", tt.raw, err)
			}
		})
	}
}
