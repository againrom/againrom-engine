package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestModStoresShareOneBuilder keeps every per-campaign mod store on the one
// modStore builder: no mod data file clones its own map, builds its own mark
// map or writes its own restore.
func TestModStoresShareOneBuilder(t *testing.T) {
	for _, name := range []string{"modglobals.go", "modregisters.go"} {
		src, err := os.ReadFile(filepath.Join("..", "..", "pkg", "game", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"maps.Clone", "map[string][]modMark", "func restoreMod", "func carryMod", "map[string][]sim."} {
			if strings.Contains(string(src), bad) {
				t.Errorf("%s holds %q: a mod store goes through modStore and modKind in modstore.go", name, bad)
			}
		}
	}
}
