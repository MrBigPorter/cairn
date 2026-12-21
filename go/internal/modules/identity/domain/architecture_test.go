package identity

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestDomainPackagesStayFrameworkAndModuleIndependent(t *testing.T) {
	packages := []struct {
		dir       string
		forbidden []string
	}{
		{dir: ".", forbidden: []string{"github.com/MrBigPorter/cairn/go/internal/modules/im/domain", "github.com/gin-gonic/gin", "github.com/jackc/pgx/v5", "github.com/MrBigPorter/cairn/go/internal/platform/config"}},
		{dir: "../../im/domain", forbidden: []string{"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain", "github.com/gin-gonic/gin", "github.com/jackc/pgx/v5", "github.com/MrBigPorter/cairn/go/internal/platform/config"}},
	}
	for _, pkg := range packages {
		entries, err := os.ReadDir(pkg.dir)
		if err != nil {
			t.Fatalf("read dir %s: %v", pkg.dir, err)
		}
		fset := token.NewFileSet()
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(fset, filepath.Join(pkg.dir, entry.Name()), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", entry.Name(), err)
			}
			for _, imp := range parsed.Imports {
				path, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatalf("unquote import %s: %v", imp.Path.Value, err)
				}
				if strings.Contains(strings.Split(path, "/")[0], ".") {
					t.Errorf("%s imports non-stdlib package %q; domain must stay framework and IO independent", entry.Name(), path)
				}
				for _, banned := range pkg.forbidden {
					if path == banned {
						t.Errorf("%s imports forbidden package %q", entry.Name(), path)
					}
				}
			}
		}
	}
}
