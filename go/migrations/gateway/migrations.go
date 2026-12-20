package gatewaymigrations

import (
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
)

var upMigrationPattern = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.up\.sql$`)

// LatestVersion returns the highest embedded migration version.
func LatestVersion() (int, error) {
	entries, err := fs.ReadDir(Files, ".")
	if err != nil {
		return 0, fmt.Errorf("read embedded migrations: %w", err)
	}
	latest := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		match := upMigrationPattern.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		version, err := strconv.Atoi(match[1])
		if err != nil {
			return 0, fmt.Errorf("parse migration version %q: %w", entry.Name(), err)
		}
		if version > latest {
			latest = version
		}
	}
	if latest == 0 {
		return 0, fmt.Errorf("no embedded gateway migrations found")
	}
	return latest, nil
}
