package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A mod id is admitted in one function, admitModID. Outside it, no production
// code in pkg/game restates the folder-name rule, and only the base dump, which
// names a folder of its own, asks mod.ValidID directly.
func TestModIDAdmissionHasOneStatement(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "pkg", "game", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no pkg/game files: %v", err)
	}
	for _, f := range files {
		base := filepath.Base(f)
		if strings.HasSuffix(base, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		if n := strings.Count(src, "hostFolderName("); n > 0 && base != "mapeditorworkbench.go" {
			t.Errorf("%s calls hostFolderName; mod ids go through admitModID", base)
		} else if n > 2 {
			t.Errorf("%s calls hostFolderName %d times; only admitModID may", base, n-1)
		}
		if strings.Contains(src, "mod.ValidID(") && base != "mapeditorworkbench.go" && base != "basedump.go" {
			t.Errorf("%s calls mod.ValidID; mod ids go through admitModID", base)
		}
	}
}
