package identity

import "testing"

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestPrincipalType_Valid(t *testing.T) {
	cases := []struct {
		name  string
		value PrincipalType
		want  bool
	}{
		{name: "human", value: PrincipalTypeHuman, want: true},
		{name: "bot", value: PrincipalTypeBot, want: true},
		{name: "agent", value: PrincipalTypeAgent, want: true},
		{name: "operator", value: PrincipalTypeOperator, want: true},
		{name: "service", value: PrincipalTypeService, want: true},
		{name: "lowercase human", value: "human", want: false},
		{name: "magic awaiting human", value: "awaiting_human", want: false},
		{name: "empty", value: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.value.Valid(); got != tc.want {
				t.Fatalf("%q.Valid() = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
