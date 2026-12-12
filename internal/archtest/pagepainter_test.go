package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPagePainterNamesNoCharacterFrame(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"load_draw.go", "load_window.go", "widgetscroll.go"} {
		b, err := os.ReadFile(filepath.Join(root, "pkg", "ui", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range []string{"CharacterFrame", "paintCharacterPage"} {
			if strings.Contains(string(b), word) {
				t.Errorf("pkg/ui/%s names %s: the character page is page data", name, word)
			}
		}
	}
}
