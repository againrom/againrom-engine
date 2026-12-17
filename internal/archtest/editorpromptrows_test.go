package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorPromptsAreRowsNotArms(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatalf("module root not found from %s: %v", wd, err)
	}
	for _, name := range []string{"mapeditorwindow.go", "mapeditorkeys.go"} {
		raw, err := os.ReadFile(filepath.Join(root, "pkg", "ui", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, arm := range []string{"case promptCopyLayers", "case promptPictureCrop", "case promptLeave", "case promptNotice", "case promptDelete"} {
			if strings.Contains(string(raw), arm) {
				t.Errorf("pkg/ui/%s has %q; add a row to promptTable in mapeditorprompts.go", name, arm)
			}
		}
	}
}
