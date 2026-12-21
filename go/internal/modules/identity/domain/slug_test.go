package identity

import (
	"strings"
	"testing"
)

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestValidSlug(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{"joymini", true},
		{"joy-mini_2", true},
		{"0bot", true},
		{"", false},
		{"JoyMini", false},
		{"-joymini", false},
		{"joymini!", false},
		{strings.Repeat("a", 64), true},
		{strings.Repeat("a", 65), false},
	}
	for _, tc := range cases {
		if got := ValidSlug(tc.value); got != tc.want {
			t.Errorf("ValidSlug(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}
