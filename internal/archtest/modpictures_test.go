package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestModPicturesDecodeInOnePlace holds the mod pictures to one decoder: in
// the mod files of pkg/game, a PNG, a BMP or an unnamed image is decoded only
// in modpicture.go.
func TestModPicturesDecodeInOnePlace(t *testing.T) {
	dir := filepath.Join(moduleRootForTest(t), "pkg", "game")
	var names []string
	for _, pattern := range []string{"mod*.go", "mapeditormod*.go"} {
		m, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, m...)
	}
	for _, name := range names {
		base := filepath.Base(name)
		if base == "modpicture.go" || strings.HasSuffix(base, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range []string{"png.Decode(", "bmp.Decode", "image.Decode("} {
			if strings.Contains(string(src), call) {
				t.Errorf("%s decodes a picture with %s; mod pictures decode in modpicture.go", base, call)
			}
		}
	}
}
