package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStarterSettingsRowsHaveOneBuilder(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "cmd", "starter", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("cmd/starter has no source; the scan guards nothing")
	}
	y := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := readSource(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		y += strings.Count(src, "case rowSetting:")
	}
	if y != 1 {
		t.Errorf("a line of the settings has %d builders in cmd/starter, want 1", y)
	}
}
