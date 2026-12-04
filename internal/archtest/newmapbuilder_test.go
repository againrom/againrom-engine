package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNewMapFormsAreDataUnderOneBuilder keeps a new map's per-format
// differences as rows of data: the form struct holds no function field, and
// the editor's new-map and brush code reads no panel line by a string key.
func TestNewMapFormsAreDataUnderOneBuilder(t *testing.T) {
	read := func(parts ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	form := read("pkg", "formats", "alm", "newmap.go")
	at := strings.Index(form, "type newMapForm struct {")
	if at < 0 {
		t.Fatal("newmap.go has no newMapForm")
	}
	body := form[at : at+strings.Index(form[at:], "\n}")]
	if strings.Contains(body, "func(") {
		t.Error("newMapForm holds a function field: a format's difference is data")
	}
	if n := len(regexp.MustCompile(`(?m)^func NewMap\(`).FindAllString(form, -1)); n != 1 {
		t.Errorf("newmap.go has %d NewMap builders, want 1", n)
	}
	for _, name := range []string{"mapinspectionnew.go", "mapinspectionbrush.go", "mapinspectionpanel.go"} {
		if strings.Contains(read("pkg", "game", name), `panelOff["`) {
			t.Errorf("%s reads a panel line by a string key", name)
		}
	}
}
