package gatewaymigrations

import (
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var migrationNamePattern = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.(up|down)\.sql$`)

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestLatestVersion_ReturnsBaselineVersion(t *testing.T) {
	version, err := LatestVersion()
	if err != nil {
		t.Fatalf("LatestVersion() error = %v", err)
	}
	if version < 1 {
		t.Fatalf("LatestVersion() = %d, want >= 1", version)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestMigrationFiles_ArePairedAndOrdered(t *testing.T) {
	entries, err := fs.ReadDir(Files, ".")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}
	pairs := map[string]map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		match := migrationNamePattern.FindStringSubmatch(name)
		if match == nil {
			t.Errorf("unexpected file in migrations dir: %s", name)
			continue
		}
		version, direction := match[1], match[2]
		if pairs[version] == nil {
			pairs[version] = map[string]bool{}
		}
		if pairs[version][direction] {
			t.Errorf("duplicate %s migration for version %s", direction, version)
		}
		pairs[version][direction] = true
		content, err := fs.ReadFile(Files, name)
		if err != nil {
			t.Errorf("read %s: %v", name, err)
			continue
		}
		if strings.TrimSpace(string(content)) == "" {
			t.Errorf("migration %s is empty", name)
		}
	}
	if len(pairs) == 0 {
		t.Fatal("no embedded migrations found")
	}
	versions := make([]string, 0, len(pairs))
	for version := range pairs {
		versions = append(versions, version)
	}
	sort.Strings(versions)
	for _, version := range versions {
		if !pairs[version]["up"] || !pairs[version]["down"] {
			t.Errorf("migration version %s must have both up and down files: %v", version, pairs[version])
		}
	}
}
