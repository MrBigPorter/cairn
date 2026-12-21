package identity

import "testing"

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestStatus_ValidAndActive(t *testing.T) {
	cases := []struct {
		name       string
		status     Status
		wantValid  bool
		wantActive bool
	}{
		{name: "active", status: StatusActive, wantValid: true, wantActive: true},
		{name: "disabled", status: StatusDisabled, wantValid: true, wantActive: false},
		{name: "revoked is api key only", status: "REVOKED", wantValid: false, wantActive: false},
		{name: "lowercase active", status: "active", wantValid: false, wantActive: false},
		{name: "empty", status: "", wantValid: false, wantActive: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.status.Valid(); got != tc.wantValid {
				t.Errorf("%q.Valid() = %v, want %v", tc.status, got, tc.wantValid)
			}
			if got := tc.status.Active(); got != tc.wantActive {
				t.Errorf("%q.Active() = %v, want %v", tc.status, got, tc.wantActive)
			}
		})
	}
}
