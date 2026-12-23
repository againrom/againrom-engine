package game

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/launch"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
)

// A map no file of the open mod holds plays under a made row, saved or with
// unsaved edits, and leaves the project and the map's file as they were.
func TestTestPlayPlaysAMapOutsideTheOpenMod(t *testing.T) {
	f, e, spare, dir := makeMapEditor(t, "ru")
	p := filepath.Join(t.TempDir(), "outside.alm")
	raw := spare.model.Bytes()
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(p); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	before, rows := tree(t, dir), len(s.workspace.Project.Missions)
	started := func(what string) {
		t.Helper()
		n := len(f.started)
		line, err := s.TestPlay()
		if err != nil || len(f.started) != n+1 {
			t.Fatalf("%s: %q, %v", what, line, err)
		}
		args := f.started[n]
		if at := slices.Index(args, "-"+launch.Mission.Flag); at < 0 || args[at+1] == "0" {
			t.Fatalf("%s: no mission in %q", what, args)
		}
		d := s.workspace.Project
		if d.Selected != -1 || d.Loose != "" || len(d.Missions) != rows {
			t.Fatalf("%s changed the project: %d %q %d rows", what, d.Selected, d.Loose, len(d.Missions))
		}
	}
	started("the saved map")
	n := len(f.started)
	if line, err := s.testPlayWith(s.workspace.Project.Missions[0].Party, 0); err != nil || len(f.started) != n+1 || !s.testPlayTakesParty() {
		t.Fatalf("a chosen party: %q, %v", line, err)
	}
	if err := s.model.SetCell(mapedit.GridRaw, mapedit.GridAltitude, 1, 1, 7); err != nil {
		t.Fatal(err)
	}
	edited, err := s.mapBytes(mapSaveBare)
	if err != nil || bytes.Equal(edited, raw) {
		t.Fatal("the edit left the map as it was", err)
	}
	started("the edited map")
	c, err := s.newTestPlayCopy(edited, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	row, _, err := c.compose()
	if err != nil || row.Number <= 0 || !bytes.Equal(c.files[row.Map], edited) {
		t.Fatalf("the copy's row: %d %q, %v", row.Number, row.Map, err)
	}
	if disk, err := os.ReadFile(p); err != nil || !bytes.Equal(disk, raw) {
		t.Fatal("test play wrote the map's file", err)
	}
	if after := tree(t, dir); len(after) != len(before) || after[mod.MissionsFile] != before[mod.MissionsFile] {
		t.Fatal("test play wrote the mod's folder")
	}

	// A selected mission whose number was cleared answers in the editor's words.
	d := s.workspace.Project
	d.Selected = 0
	s.workspace.Package = modPackageSpec(d.Missions[0], s.workspace.Package)
	s.workspace.Package.Number = 0
	line, err := s.TestPlay()
	if err == nil || strings.Contains(err.Error(), "refused") || !strings.Contains(err.Error(), "впишите номер") {
		t.Fatalf("a mission with no number: %q, %v", line, err)
	}
	t.Log(err)
	d.Missions[0].Off = true
	if _, err = s.TestPlay(); err == nil || !strings.Contains(err.Error(), "«Миссии»") {
		t.Fatalf("a mission that is off: %v", err)
	}
	t.Log(err)
}
