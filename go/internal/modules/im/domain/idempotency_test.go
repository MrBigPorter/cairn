package im

import (
	"strings"
	"testing"
)

// Req: 消息请求幂等
// Type: negative
func TestIdempotencyKeyValidation(t *testing.T) {
	cases := []struct {
		name string
		key  string
		want bool
	}{
		{name: "single visible ascii", key: "a", want: true},
		{name: "max visible ascii", key: "!" + strings.Repeat("~", MaxIdempotencyKeyLength-1), want: true},
		{name: "typical key", key: "send-msg_2026.12:001", want: true},
		{name: "empty", key: "", want: false},
		{name: "over limit", key: strings.Repeat("a", MaxIdempotencyKeyLength+1), want: false},
		{name: "space", key: "key with space", want: false},
		{name: "tab", key: "key\tvalue", want: false},
		{name: "newline", key: "key\nvalue", want: false},
		{name: "non ascii", key: "clé", want: false},
		{name: "delete control", key: "key\x7f", want: false},
		{name: "nul byte", key: "key\x00", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidIdempotencyKey(tc.key); got != tc.want {
				t.Fatalf("ValidIdempotencyKey() = %v, want %v", got, tc.want)
			}
		})
	}
}
