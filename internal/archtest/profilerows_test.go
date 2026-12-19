package archtest

import (
	"os"
	"path/filepath"
	"testing"
)

// TestGameProfileRowsNameEveryField states that the first- and second-game
// rows in newGameProfile each name every gameProfile field.
func TestGameProfileRowsNameEveryField(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "pkg", "sim", "gameprofile.go")
	violations, err := CheckGameProfileRows(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		t.Error(v)
	}
}
