package archtest

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestModCharactersUseTheKindAndRowWriter(t *testing.T) {
	writer, err := readSource("../../pkg/mod/characterwrite.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(writer), "writeRowFile(") {
		t.Fatal("characters must use the shared row file writer")
	}
	for _, dir := range []string{"../../pkg/mod", "../../pkg/game"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			src, err := readSource(file)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(src), `[[character]]\n`) {
				t.Errorf("%s emits character tables outside the shared row writer", file)
			}
		}
	}
}
