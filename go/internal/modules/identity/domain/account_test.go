package identity

import "testing"

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestAccountActiveFollowsStatus(t *testing.T) {
	if !(Account{Status: StatusActive}).Active() || (Account{Status: StatusDisabled}).Active() {
		t.Fatal("account active state must follow status")
	}
}
