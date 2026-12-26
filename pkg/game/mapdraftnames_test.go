package game

import (
	"bytes"
	"slices"
	"testing"

	"againrom/pkg/mod"
)

func TestMapDraftNamesFollowTheCompanionRule(t *testing.T) {
	d := &editorModDocument{Files: map[string][]byte{}}
	for _, n := range []string{
		"maps/Crypt.alm", "maps/crypt.variables", "maps/Crypt.Variables",
		"maps/crypt.text/en/a.txt", "maps/Crypt.TEXT/en/b.txt", "maps/crypt.text/en/deep/c.txt", "maps/crypt.text/ru/d.txt",
		"extra/e.txt", "extra/deep/f.txt", "maps/other.variables", "maps/crypt.textual/g.txt",
	} {
		d.Files[n] = []byte("x")
	}
	got := (&MapInspector{}).mapDraftNames(d, mod.Mission{Map: "maps/Crypt.alm", Texts: "Extra"})
	want := []string{
		"extra/e.txt", "maps/Crypt.Variables", "maps/Crypt.TEXT/en/b.txt", "maps/Crypt.alm",
		"maps/crypt.text/en/a.txt", "maps/crypt.text/en/deep/c.txt", "maps/crypt.text/ru/d.txt", "maps/crypt.variables",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("drafts %v, want %v", got, want)
	}
}

func TestMissionDraftsStaySeparateUntilFirstPlacement(t *testing.T) {
	s := editorEdits(t, &MapInspector{}, "scenario/20.alm")
	d := &editorModDocument{Missions: []mod.Mission{{Key: "first"}, {Key: "second"}}, Files: map[string][]byte{}}
	w := &editorWorkspaceState{Project: d}
	for i, m := range d.Missions {
		d.Selected = i
		w.Pages = map[string][]byte{"event01.txt": []byte(m.Key)}
		w.Dialogues = map[string][]byte{"elder": []byte(m.Key)}
		w.Variables = mapVariables{1: {Cell: 1, Label: m.Key}}
		s.syncModDocument(w, nil, nil, true)
	}
	if len(d.Files) != 8 {
		t.Fatalf("two maps and their companions share drafts: %d files", len(d.Files))
	}
	for i, m := range d.Missions {
		d.Selected = i
		s.openDialogues(w, s.source)
		if got := string(w.Dialogues["elder"]); got != m.Key {
			t.Fatalf("mission %s read dialogue %q", m.Key, got)
		}
		names := s.inspector.mapDraftNames(d, m)
		if len(names) != 4 {
			t.Fatalf("%s drafts: %v", m.Key, names)
		}
		to := mod.PlaceMission(m.Key, false)
		if !d.placeDrafts(m, to.Map) {
			t.Fatalf("no drafts for %s", m.Key)
		}
		for _, name := range []string{to.Pages(s.inspector.pageLanguage()) + "/event01.txt", to.Dialogs() + "/elder.toml", to.Labels()} {
			if !bytes.Contains(d.Files[name], []byte(m.Key)) {
				t.Fatalf("%s got %q", name, d.Files[name])
			}
		}
		if left := s.inspector.mapDraftNames(d, m); len(left) != 0 {
			t.Fatalf("unplaced drafts for %s: %v", m.Key, left)
		}
	}
}
