package identity

import (
	"strings"
	"testing"
)

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestValidScope(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{ScopeIM, true},
		{ScopeIMAdmin, true},
		{"ai", true},
		{"", false},
		{"IM", false},
		{"im.v1", false},
		{"1im", false},
		{strings.Repeat("a", 32), true},
		{strings.Repeat("a", 33), false},
	}
	for _, tc := range cases {
		if got := ValidScope(tc.value); got != tc.want {
			t.Errorf("ValidScope(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}
