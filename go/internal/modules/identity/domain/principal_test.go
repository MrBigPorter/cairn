package identity

import "testing"

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestPrincipalActiveFollowsStatus(t *testing.T) {
	if !(Principal{Status: StatusActive}).Active() || (Principal{Status: StatusDisabled}).Active() {
		t.Fatal("principal active state must follow status")
	}
}
