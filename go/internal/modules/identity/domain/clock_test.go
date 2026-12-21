package identity

import (
	"testing"
	"time"
)

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestSystemClockDefaultsToUTC(t *testing.T) {
	var clock Clock = SystemClock{}
	now := clock.Now()
	if now.IsZero() || now.Location() != time.UTC {
		t.Fatalf("SystemClock.Now() = %v, want non-zero UTC time", now)
	}
}
