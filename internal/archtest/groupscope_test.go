package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGroupScopeIsReadInOnePlace keeps a map unit group one key: the format
// row's group scope is read by the key function of pkg/game, and the
// document's scope by the key function of pkg/ui. No other source file reads
// either.
func TestGroupScopeIsReadInOnePlace(t *testing.T) {
	allowed := map[string][]string{
		"groupsOfOwner": {"mapeditrow.go", "mapinspectiongroups.go"},
		"groupsOfMap":   {"mapeditrow.go", "mapinspectiongroups.go"},
		"GroupsByOwner": {"mapeditor.go", "mapeditorgroups.go", "mapinspection.go"},
		"FreeGroup()":   {"mapinspectiongroups.go"},
	}
	for _, dir := range []string{"game", "ui"} {
		files, err := filepath.Glob(filepath.Join("..", "..", "pkg", dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			base := filepath.Base(path)
			for word, homes := range allowed {
				ok := false
				for _, h := range homes {
					ok = ok || h == base
				}
				if !ok && strings.Contains(string(src), word) {
					t.Errorf("%s/%s reads the group scope through %q; the key function is its one reader", dir, base, word)
				}
			}
		}
	}
}
