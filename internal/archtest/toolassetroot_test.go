package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestToolsTakeTheAssetRootFromTheOneResolver holds the program tier to the
// one asset root precedence: no cmd file discovers an install or looks one up
// by an opened file itself; they pass their sources to game.FindAssetRoot.
func TestToolsTakeTheAssetRootFromTheOneResolver(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatalf("module root not found from %s: %v", wd, err)
	}
	banned := []string{"game.DiscoverAssetRoot(", "game.InstallHolding(", "game.ProcessDirs("}
	list, err := sourceList(root, shippedGo, "cmd")
	for _, f := range list {
		path := filepath.Join(root, filepath.FromSlash(f.Rel))
		src := f.Src
		for _, call := range banned {
			if strings.Contains(string(src), call) {
				t.Errorf("%s calls %s: take the root through game.FindAssetRoot", path, call)
			}
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}
