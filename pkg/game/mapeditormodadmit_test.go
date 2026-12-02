package game

import (
	"path/filepath"
	"testing"
)

// The same bad id, and the same bad folder name, get the same refusal whether a
// save, New mod or an unpack asks, and whether the id is typed into the form.
func TestModFolderRoutesRefuseTheSameIDAndFolderAlike(t *testing.T) {
	x, e := noMapEditor(t)
	mods := filepath.Join(t.TempDir(), "mods")
	x.testPlay.ModsFolder = mods
	if err := e.Key("package"); err != nil {
		t.Fatal(err)
	}
	host := x.modHost().(*mapInspectionEdits)
	for _, id := range []string{"trailing.", "con", TestPlayModID, "Upper", "a b", ""} {
		_, _, saveErr := x.admitModFolder(modFolderTarget{Dir: filepath.Join(mods, id), ID: id, Owned: true})
		_, _, unpackErr := x.admitModFolder(modFolderTarget{Dir: filepath.Join(mods, id), ID: id})
		if saveErr == nil || unpackErr == nil || saveErr.Error() != unpackErr.Error() {
			t.Fatalf("id %q: save %v, unpack %v", id, saveErr, unpackErr)
		}
		if err := x.checkModID(id); err == nil || err.Error() != saveErr.Error() {
			t.Fatalf("id %q: checkModID %v, save %v", id, err, saveErr)
		}
		host.workspace.Package.ID, host.workspace.Package.Title = id, "Title"
		host.workspace.Package.Manifest.ID, host.workspace.Package.Manifest.Title = id, "Title"
		_, newErr := host.createNewMod()
		if newErr == nil || newErr.Error() != saveErr.Error() {
			t.Fatalf("id %q: new mod %v, save %v", id, newErr, saveErr)
		}
	}
	_, _, saveErr := x.admitModFolder(modFolderTarget{Dir: filepath.Join(mods, "other"), ID: "fine", Owned: true})
	_, _, unpackErr := x.admitModFolder(modFolderTarget{Dir: filepath.Join(mods, "other"), ID: "fine"})
	if saveErr == nil || unpackErr == nil || saveErr.Error() != unpackErr.Error() {
		t.Fatalf("folder name: save %v, unpack %v", saveErr, unpackErr)
	}
}
