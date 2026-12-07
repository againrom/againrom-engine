package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The registry mission lookup is missionObject alone.
func TestRegistryMissionLookupIsOneBuilder(t *testing.T) {
	dir := filepath.Join("..", "..", "pkg", "game")
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	raw := regexp.MustCompile(`\bdata\.Missions\[`)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if raw.Match(src) {
			t.Errorf("%s reads data.Missions directly; ask missionObject", filepath.Base(file))
		}
	}
}
