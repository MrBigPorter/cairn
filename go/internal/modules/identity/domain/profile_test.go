package identity

import (
	"strings"
	"testing"
)

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestProfileValidation(t *testing.T) {
	displayNameCases := []struct {
		value string
		want  bool
	}{
		{"Joy User", true},
		{"", false},
		{strings.Repeat("名", 255), true},
		{strings.Repeat("名", 256), false},
		{"Joy\nUser", false},
	}
	for _, tc := range displayNameCases {
		if got := ValidDisplayName(tc.value); got != tc.want {
			t.Errorf("ValidDisplayName(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}

	avatarCases := []struct {
		value string
		want  bool
	}{
		{"https://cdn.example.com/a.png", true},
		{"", false},
		{"https://cdn.example.com/" + strings.Repeat("a", 2048), false},
		{"https://cdn.example.com/\n", false},
	}
	for _, tc := range avatarCases {
		if got := ValidAvatarURL(tc.value); got != tc.want {
			t.Errorf("ValidAvatarURL(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}
