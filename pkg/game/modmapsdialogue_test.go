package game

import (
	"path/filepath"
	"slices"
	"testing"
)

// A map added from a folder brings its dialogue folder with its pages, and
// the mod's one placement rule files both beside the map in maps/.
func TestFolderMapBringsItsDialogues(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"m10.almx", "m10.dialogs/dialogue.toml", "m10.text/ru/event01.txt"} {
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(name)), []byte("x"))
	}
	names, err := folderNames(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(names, "m10.dialogs/dialogue.toml") || !slices.Contains(names, "m10.text/ru/event01.txt") {
		t.Fatalf("folder names %v", names)
	}
}
