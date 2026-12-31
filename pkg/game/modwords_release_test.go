package game

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/witness"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// A mod's building and the spell it brings are shown by the words of their
// name keys, in the names the card and the book read.
func TestReleaseModNamesShowTheirWords(t *testing.T) {
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS")
	}
	second := strings.HasPrefix(InspectInstall(root).BaseID(), "rom2")
	dir := writeNamedEditorMod(t, t.TempDir(), "names", "\n")
	write := func(rel string, body []byte) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestPlayInput(t, path, body)
	}
	write("mod.toml", []byte(strings.NewReplacer(`"ambush"`, `"names"`, `["rom1"]`, `["rom1", "rom2"]`).Replace(editorModManifest)))
	write("data/structures.toml", []byte("[[structure]]\nkey = \"fire\"\nname = \"structure_fire\"\npicture = \"assets/fire.png\"\nwidth = 1\nheight = 1\n"))
	write("assets/fire.png", witness.Bytes(t, image.NewRGBA(image.Rect(0, 0, 32, 32))))
	write("text/en/strings.toml", []byte("\"structure_fire\" = \"Signal fire\"\n\"spell_dart\" = \"Frost dart\"\n"))
	if !second {
		writeSpellRows(t, dir, nil, "Ice_Missile")
		rows, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.SpellsFile)))
		if err != nil {
			t.Fatal(err)
		}
		write(mod.SpellsFile, append(rows, "name = \"spell_dart\"\n"...))
	}

	f := otherCreatureFront(t, dir)
	found := false
	for id, c := range f.Structures.Classes {
		if c != nil && c.Name == "structure_fire" {
			found = f.Words.BuildingNames[id] == "Signal fire"
		}
	}
	if !found {
		t.Error("the card's name line of the mod's building is not its word")
	}
	if !second {
		n, ok := mapload.ModSpellNumber(f.Table, "Ice_Missile")
		if got := broughtSpellName(f.Table, int(n)); !ok || got != "Frost dart" {
			t.Errorf("the brought spell shows %q", got)
		}
	}
}
