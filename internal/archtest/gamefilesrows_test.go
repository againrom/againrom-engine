package archtest

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFilesAndEditRowsNameEveryField states that the first- and second-game
// files rows each name every gameFiles field. The map editor's rows hold no
// one-game flag any more, so the files rows are the whole of it.
func TestFilesAndEditRowsNameEveryField(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	violations, err := CheckGameFilesRows(filepath.Join(root, "pkg", "game", "gamefiles.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		t.Error(v)
	}
}
