package identity

import (
	"strings"
	"testing"
)

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestValidSubject(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "numeric id", value: "42", want: true},
		{name: "mixed case preserved", value: "User-42", want: true},
		{name: "max length", value: strings.Repeat("x", 255), want: true},
		{name: "too long", value: strings.Repeat("x", 256), want: false},
		{name: "empty", value: "", want: false},
		{name: "leading space", value: " 42", want: false},
		{name: "trailing space", value: "42 ", want: false},
		{name: "newline control", value: "42\n43", want: false},
		{name: "tab control", value: "42\t43", want: false},
		{name: "unicode control", value: "42\u008543", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidSubject(tc.value); got != tc.want {
				t.Fatalf("ValidSubject(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
