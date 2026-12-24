package game

import (
	"errors"
	"path/filepath"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// Save accepts rows whose maps are drafts only.
func TestSaveAcceptsAnotherMissionsDraftOnlyMap(t *testing.T) {
	f, e, spare, dir := makeMapEditor(t, "")
	files := spare.workspace.Project.Files
	raw := spare.model.Bytes()
	files["maps/fresh1.alm"] = raw
	files["maps/fresh2.alm"] = raw
	for _, rel := range []string{"maps/fresh1.alm", "maps/fresh2.alm"} {
		if _, err := spare.SetWorkspaceField("package", "makemission", rel); err != nil {
			t.Fatal(rel, err)
		}
	}
	saveMod(t, e)
	d := reopened(t, f, dir)
	for _, rel := range []string{"maps/fresh1.alm", "maps/fresh2.alm"} {
		if _, ok := rowOf(d, rel); !ok {
			t.Fatalf("the saved mod has no row for %s", rel)
		}
	}
}

// An unreadable held file refuses the project.
func TestModDocumentHoldsAFileThatDoesNotParseAsItIs(t *testing.T) {
	for _, rel := range []string{mod.SpeakersFile, mod.TownsFile} {
		dir := t.TempDir()
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(rel)), []byte("[[ not toml"))
		m := &editorMod{id: "m", dir: dir}
		d, err := m.document()
		if err != nil {
			t.Fatalf("%s: a file that does not parse kept the mod from opening: %v", rel, err)
		}
		if held := d.Files[rel]; string(held) != "[[ not toml" && string(d.TownsSource) != "[[ not toml" {
			t.Fatalf("%s: the file is not held as it is: %q %q", rel, held, d.TownsSource)
		}
	}
}

// Publish packs a missionless mod opened with no map.
func TestPublishPacksAModOpenedWithNoMapOpen(t *testing.T) {
	x, e := noMapEditor(t)
	if err := e.Key("package"); err != nil {
		t.Fatal(err)
	}
	s := x.modHost()
	if _, err := s.SetWorkspaceField("package", "folder-open", snowFieldMod(t, nil)); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := s.SetWorkspaceField("package", "output", out); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "title", "Snow Field Edited"); err != nil {
		t.Fatal(err)
	}
	var ask *ui.WorkspaceConfirmation
	if _, err := s.SetWorkspaceField("package", "publish", ""); !errors.As(err, &ask) || ask.Action != "publish-save" {
		t.Fatalf("Publish of unsaved changes answered %v", err)
	}
	if _, err := s.SetWorkspaceField("package", "publish-save", "confirmed"); err != nil {
		t.Fatalf("Publish refused: %v", err)
	}
	if got, _ := filepath.Glob(filepath.Join(out, "mod-*.res")); len(got) != 1 {
		t.Fatalf("published %v", got)
	}
}
