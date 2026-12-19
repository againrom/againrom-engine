package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The editor face converts UTF-8 to the font once. Only the face's encoder and
// font measurement may call faceEncode; any other call hands ui font bytes that
// the face would convert a second time (Russian triples read as UTF-8 and
// turn into "?").
func TestEditorTextReachesUIAsUTF8(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "mapinspection.go" || f == "mapinspectiondialogue.go" || f == "mapmessagepages.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), ".faceEncode") {
			t.Errorf("%s calls faceEncode: hand ui UTF-8 and let the editor face convert it", f)
		}
	}
}
