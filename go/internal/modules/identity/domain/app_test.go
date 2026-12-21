package identity

import "testing"

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestAppActiveFollowsStatus(t *testing.T) {
	if !(App{Status: StatusActive}).Active() || (App{Status: StatusDisabled}).Active() {
		t.Fatal("app active state must follow status")
	}
}
