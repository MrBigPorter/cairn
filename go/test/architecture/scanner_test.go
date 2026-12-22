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

var allowedPlatformConcerns = map[string]bool{
	"apperror":       true,
	"response":       true,
	"httpx":          true,
	"requestcontext": true,
	"requestid":      true,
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
		if isDomainDirectory(dirRel) {
			domainViolations, err := validateDomainFile(root, rel)
			if err != nil {
				return err
			}
			violations = append(violations, domainViolations...)
		}
		modelViolations, err := validateModelImports(root, rel)
		if err != nil {
			return err
		}
		violations = append(violations, modelViolations...)
		moduleViolations, err := validateModuleImports(root, rel)
		if err != nil {
			return err
		}
		violations = append(violations, moduleViolations...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for dirRel := range seenDirs {
		violations = append(violations, validateDirectories(dirRel, goFileDirs[dirRel])...)
	}
	sort.Strings(violations)
	return violations, nil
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
		return []string{fmt.Sprintf("%s: legacy gateway directory is not allowed; place code under internal/modules or internal/apps", dirRel)}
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
	if bannedDomainFileNames[fileName] {
		violations = append(violations, fmt.Sprintf("%s: prohibits generic domain file name %q; name the file after its aggregate or concept", rel, base))
	}

	if strings.HasSuffix(base, "_test.go") && base != "architecture_test.go" {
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

const internalImportPrefix = "github.com/MrBigPorter/cairn/go/internal/"

func validateModelImports(root, rel string) ([]string, error) {
	filePath := filepath.Join(root, filepath.FromSlash(rel))
	parsed, err := parser.ParseFile(token.NewFileSet(), filePath, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", rel, err)
	}
	importerDir := path.Dir(rel)
	modelModule, isModel := repositoryModelModule(importerDir)
	var violations []string
	for _, imp := range parsed.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("unquote import in %s: %w", rel, err)
		}
		if module, ok := modelImportModule(importPath); ok {
			if !allowedModelImporter(importerDir, module) {
				violations = append(violations, fmt.Sprintf(
					"%s: repository model %q may be imported only by %s repository",
					rel, importPath, module,
				))
			}
			continue
		}
		if isModel && strings.HasPrefix(importPath, internalImportPrefix+"modules/"+modelModule+"/") {
			violations = append(violations, fmt.Sprintf(
				"%s: repository model must not import module package %q",
				rel, importPath,
			))
		}
	}
	return violations, nil
}

func repositoryModelModule(dirRel string) (string, bool) {
	segments := strings.Split(dirRel, "/")
	if len(segments) < 4 || segments[0] != "modules" {
		return "", false
	}
	if segments[len(segments)-2] != "repository" || segments[len(segments)-1] != "model" {
		return "", false
	}
	return segments[1], true
}

func modelImportModule(importPath string) (string, bool) {
	if !strings.HasPrefix(importPath, internalImportPrefix) {
		return "", false
	}
	rel := strings.TrimPrefix(importPath, internalImportPrefix)
	segments := strings.Split(rel, "/")
	if len(segments) == 4 && segments[0] == "modules" && segments[2] == "repository" && segments[3] == "model" {
		return segments[1], true
	}
	return "", false
}

func allowedModelImporter(importerDir, module string) bool {
	targetRepository := "modules/" + module + "/repository"
	if importerDir == targetRepository {
		return true
	}
	if strings.HasPrefix(importerDir, targetRepository+"/") && !strings.HasPrefix(importerDir, targetRepository+"/model") {
		return true
	}
	return false
}

func validateModuleImports(root, rel string) ([]string, error) {
	importerDir := path.Dir(rel)
	importerModule, importerLayer := moduleLocation(importerDir)
	if importerModule == "" {
		return nil, nil
	}
	filePath := filepath.Join(root, filepath.FromSlash(rel))
	parsed, err := parser.ParseFile(token.NewFileSet(), filePath, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", rel, err)
	}
	var violations []string
	for _, imp := range parsed.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("unquote import in %s: %w", rel, err)
		}
		if !strings.HasPrefix(importPath, internalImportPrefix) {
			continue
		}
		importRel := strings.TrimPrefix(importPath, internalImportPrefix)
		segments := strings.Split(importRel, "/")
		if len(segments) < 2 || segments[0] != "modules" {
			continue
		}
		targetModule := segments[1]
		if targetModule == importerModule {
			continue
		}
		if importerLayer == "adapter" && importRel == "modules/"+targetModule+"/domain" {
			continue
		}
		violations = append(violations, fmt.Sprintf(
			"%s: cross-module import %q is forbidden; only modules/<provider>/adapter may import another module's domain",
			rel, importPath,
		))
	}
	return violations, nil
}

func moduleLocation(dirRel string) (module, layer string) {
	segments := strings.Split(dirRel, "/")
	if len(segments) < 3 || segments[0] != "modules" {
		return "", ""
	}
	return segments[1], segments[2]
}
