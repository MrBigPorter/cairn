package version

import "testing"

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestVersion_HasDefaultBuildVersion(t *testing.T) {
	if Version == "" {
		t.Fatal("Version must not be empty")
	}
}
