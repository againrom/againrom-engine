package archtest

import (
	"io/fs"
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
	err = filepath.WalkDir(filepath.Join(root, "pkg"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if filepath.Base(path) == "savepage.go" {
			seen = strings.Contains(string(data), "func NewSavePage(") || seen
			return nil
		}
		if savePageRowKey.Match(data) {
			t.Errorf("%s sets SavePageProfile in a literal; use ui.NewSavePage", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Fatal("ui.NewSavePage not found in savepage.go")
	}
}
