package architecture_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

var bannedDomainFileNames = map[string]bool{
	"types.go":         true,
	"entities.go":      true,
	"enums.go":         true,
	"constants.go":     true,
	"validation.go":    true,
	"models.go":        true,
	"common.go":        true,
	"helpers.go":       true,
	"dto.go":           true,
	"guard.go":         true,
	"tx.go":            true,
	"row_mapper.go":    true,
	"postgres_repo.go": true,
	"python_client.go": true,
}

var bannedDirectorySegments = map[string]bool{
	"utils":   true,
	"common":  true,
	"shared":  true,
	"helpers": true,
	"misc":    true,
	"pkg":     true,
}

// B1 identity still contains legacy generic filenames. The exception is exact
// per path so new violations cannot inherit it; the architecture migration
// change removes these entries after relocating the files by concept.
var legacyDomainFileExceptions = map[string]bool{
	"gateway/domain/identity/types.go":    true,
	"gateway/domain/identity/entities.go": true,
}

var legacyTestFileExceptions = map[string]bool{
	"gateway/domain/identity/identity_test.go": true,
}

var allowedGatewayDirectories = map[string]bool{
	"gateway":                     true,
	"gateway/domain/identity":     true,
	"gateway/domain/im":           true,
	"gateway/service/identity":    true,
	"gateway/service/im":          true,
	"gateway/repository/identity": true,
	"gateway/repository/im":       true,
	"gateway/handler":             true,
	"gateway/handler/identity":    true,
	"gateway/handler/im":          true,
	"gateway/middleware":          true,
	"gateway/token":               true,
	"gateway/transport":           true,
}

var allowedGatewayContainers = map[string]bool{
	"gateway/domain":     true,
	"gateway/service":    true,
	"gateway/repository": true,
}

var allowedPlatformConcerns = map[string]bool{
	"apperror":       true,
	"response":       true,
	"httpx":          true,
	"requestcontext": true,
	"middleware":     true,
	"websocket":      true,
	"config":         true,
	"logging":        true,
	"redaction":      true,
	"crypto":         true,
	"identifier":     true,
	"clock":          true,
	"version":        true,
	"database":       true,
	"cache":          true,
	"bloom":          true,
	"objectstore":    true,
	"httpclient":     true,
	"worker":         true,
	"resilience":     true,
	"metrics":        true,
	"tracing":        true,
	"pagination":     true,
	"testsupport":    true,
}

var allowedModuleLayers = map[string]bool{
	"domain":     true,
	"service":    true,
	"repository": true,
	"handler":    true,
	"adapter":    true,
	"client":     true,
	"token":      true,
	"executor":   true,
	"storage":    true,
}

var allowedAppLayers = map[string]bool{
	"app":    true,
	"config": true,
	"router": true,
}

func scanInternal(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("stat internal root %s: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("internal root %s is not a directory", root)
	}

	var violations []string
	legacyModules := make(map[string]bool)
	targetModules := make(map[string]bool)
	seenDirs := make(map[string]bool)
	goFileDirs := make(map[string]bool)
	err = filepath.WalkDir(root, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk %s: %w", current, walkErr)
		}
		rel, err := filepath.Rel(root, current)
		if err != nil {
			return fmt.Errorf("relative path %s: %w", current, err)
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if rel != "." {
				seenDirs[rel] = true
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		dirRel := path.Dir(rel)
		goFileDirs[dirRel] = true
		if module := legacyModuleName(dirRel); module != "" {
			legacyModules[module] = true
		}
		if module := targetModuleName(dirRel); module != "" {
			targetModules[module] = true
		}
		if isDomainDirectory(dirRel) {
			domainViolations, err := validateDomainFile(root, rel)
			if err != nil {
				return err
			}
			violations = append(violations, domainViolations...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for dirRel := range seenDirs {
		violations = append(violations, validateDirectories(dirRel, goFileDirs[dirRel])...)
	}
	for module := range targetModules {
		if legacyModules[module] {
			violations = append(violations, fmt.Sprintf("modules/%s: module coexists in internal/modules and legacy gateway; migrate it atomically in a dedicated change", module))
		}
	}
	sort.Strings(violations)
	return violations, nil
}

func legacyModuleName(dirRel string) string {
	segments := strings.Split(dirRel, "/")
	if len(segments) < 3 || segments[0] != "gateway" {
		return ""
	}
	switch segments[1] {
	case "domain", "service", "repository", "handler":
		return segments[2]
	default:
		return ""
	}
}

func targetModuleName(dirRel string) string {
	segments := strings.Split(dirRel, "/")
	if len(segments) >= 3 && segments[0] == "modules" {
		return segments[1]
	}
	return ""
}

func validateDirectories(dirRel string, hasGoFiles bool) []string {
	if dirRel == "." {
		return []string{"<internal root>: directory is not allowed for Go packages"}
	}
	segments := strings.Split(dirRel, "/")
	for _, segment := range segments {
		if bannedDirectorySegments[segment] {
			return []string{fmt.Sprintf("%s: prohibits directory segment %q", dirRel, segment)}
		}
	}

	switch segments[0] {
	case "gateway":
		if allowedGatewayDirectories[dirRel] {
			return nil
		}
		if !hasGoFiles && allowedGatewayContainers[dirRel] {
			return nil
		}
		return []string{fmt.Sprintf("%s: directory is not allowed in the legacy gateway allowlist", dirRel)}
	case "platform":
		if dirRel == "platform" && !hasGoFiles {
			return nil
		}
		if len(segments) == 2 && allowedPlatformConcerns[segments[1]] {
			return nil
		}
		if len(segments) == 3 && ((segments[1] == "cache" && (segments[2] == "memory" || segments[2] == "redis")) ||
			(segments[1] == "bloom" && segments[2] == "redis")) {
			return nil
		}
		return []string{fmt.Sprintf("%s: directory is not allowed under internal/platform", dirRel)}
	case "modules":
		if (dirRel == "modules" || len(segments) == 2) && !hasGoFiles {
			return nil
		}
		if len(segments) == 3 {
			if allowedModuleLayers[segments[2]] || !hasGoFiles {
				return nil
			}
		}
		if len(segments) == 4 && (allowedModuleLayers[segments[3]] || (segments[2] == "repository" && segments[3] == "model")) {
			return nil
		}
		if len(segments) == 5 && segments[3] == "repository" && segments[4] == "model" {
			return nil
		}
		return []string{fmt.Sprintf("%s: directory is not allowed under internal/modules", dirRel)}
	case "apps":
		if (dirRel == "apps" || len(segments) == 2) && !hasGoFiles {
			return nil
		}
		if len(segments) == 3 && allowedAppLayers[segments[2]] {
			return nil
		}
		return []string{fmt.Sprintf("%s: directory is not allowed under internal/apps", dirRel)}
	default:
		return []string{fmt.Sprintf("%s: directory is not allowed", dirRel)}
	}
}

func isDomainDirectory(dirRel string) bool {
	for _, segment := range strings.Split(dirRel, "/") {
		if segment == "domain" {
			return true
		}
	}
	return false
}

func validateDomainFile(root, rel string) ([]string, error) {
	var violations []string
	dirRel := path.Dir(rel)
	base := path.Base(rel)

	fileName := base
	if strings.HasSuffix(fileName, "_test.go") {
		fileName = strings.TrimSuffix(fileName, "_test.go") + ".go"
	}
	if bannedDomainFileNames[fileName] && !legacyDomainFileExceptions[rel] {
		violations = append(violations, fmt.Sprintf("%s: prohibits generic domain file name %q; name the file after its aggregate or concept", rel, base))
	}

	if strings.HasSuffix(base, "_test.go") && base != "architecture_test.go" && !legacyTestFileExceptions[rel] {
		source := strings.TrimSuffix(base, "_test.go") + ".go"
		sourcePath := filepath.Join(root, filepath.FromSlash(dirRel), source)
		if _, err := os.Stat(sourcePath); err != nil {
			if os.IsNotExist(err) {
				violations = append(violations, fmt.Sprintf("%s: test file has no matching source file %q", rel, source))
			} else {
				return nil, fmt.Errorf("stat %s: %w", sourcePath, err)
			}
		}
	}

	filePath := filepath.Join(root, filepath.FromSlash(rel))
	parsed, err := parser.ParseFile(token.NewFileSet(), filePath, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", rel, err)
	}
	for _, imp := range parsed.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("unquote import in %s: %w", rel, err)
		}
		if !isStandardLibrary(importPath) {
			violations = append(violations, fmt.Sprintf("%s: domain may import only the standard library, found %q", rel, importPath))
		}
	}
	return violations, nil
}

func isStandardLibrary(importPath string) bool {
	first := strings.SplitN(importPath, "/", 2)[0]
	return !strings.Contains(first, ".")
}
