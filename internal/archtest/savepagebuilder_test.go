package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var savePageRowKey = regexp.MustCompile(`\bSavePageProfile\s*:`)

// TestSavePageRowIsSetByItsConstructorOnly states that a page takes its row
// through ui.NewSavePage: no production file sets the SavePageProfile field
// in a literal except the constructor's own file.
func TestSavePageRowIsSetByItsConstructorOnly(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatalf("module root not found from %s: %v", wd, err)
	}
	seen := false
	list, err := sourceList(root, shippedGo, "pkg")
	for _, f := range list {
		path := filepath.Join(root, filepath.FromSlash(f.Rel))
		data := f.Src
		if filepath.Base(path) == "savepage.go" {
			seen = strings.Contains(string(data), "func NewSavePage(") || seen
			continue
		}
		if savePageRowKey.Match(data) {
			t.Errorf("%s sets SavePageProfile in a literal; use ui.NewSavePage", path)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Fatal("ui.NewSavePage not found in savepage.go")
	}
}
