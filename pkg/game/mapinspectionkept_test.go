package game

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// keptMapFixture is a mod with one row whose map holds units, open in the
// editor with the graph shown, and spare maps no row names.
func keptMapFixture(t *testing.T) (*MapInspector, *mapInspectionEdits, string) {
	t.Helper()
	f, e := graphFixtureIn(t, "english", nil, []string{"Ford", "Ambush", "Vault"})
	f.x.table = companionTable(t)
	f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return testPlayRegistry(), nil })
	dir := writeEditorMod(t, t.TempDir(), graphEditableRows)
	model, err := mapedit.NewMap(alm.DefaultNewMap())
	if err != nil {
		t.Fatal(err)
	}
	for i := range 12 {
		if _, err := placeNewUnit(model, image.Pt(10+2*i, 12), [2]uint32{}, 0); err != nil {
			t.Fatal(err)
		}
	}
	writeFileAll(t, filepath.Join(dir, "maps", "first.alm"), model.Bytes())
	for _, name := range []string{"a.alm", "b.alm"} {
		writeFileAll(t, filepath.Join(dir, "maps", name), synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: name}))
	}
	if err := f.x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	if f.x.mod.refusal != "" || f.x.mod.contextIssue != "" {
		t.Fatalf("open: %s %s", f.x.mod.refusal, f.x.mod.contextIssue)
	}
	if err := e.Open(filepath.Join(dir, "maps", "first.alm")); err != nil {
		t.Fatal(err)
	}
	showGraph(t, e)
	s := e.Document().Edits.(*mapInspectionEdits)
	if len(s.CampaignGraph().Nodes) == 0 {
		t.Fatal("no graph")
	}
	return f.x, s, dir
}

// decodesDuring is how many times each map was decoded while do ran.
func decodesDuring(do func()) map[string]int {
	counts := map[string]int{}
	stop := alm.ObserveOpens(func(b []byte) { counts[string(b)]++ })
	defer stop()
	do()
	return counts
}

// One document build decodes the open map at most once, whatever its records
// ask of it.
func TestMapInspectionDocumentDecodesTheMapOnce(t *testing.T) {
	x, s, _ := keptMapFixture(t)
	for what, change := range map[string]func(*mapedit.Editor) error{
		"as opened": func(*mapedit.Editor) error { return nil },
		"edited":    func(m *mapedit.Editor) error { return m.SetField(mapedit.KindUnit, 0, "group", 41) },
	} {
		m := s.model.Clone()
		if err := change(m); err != nil {
			t.Fatal(err)
		}
		counts := decodesDuring(func() {
			d, err := x.inspectModel(m, s.source, s.workspace)
			if err != nil || len(d.Records) < 12 {
				t.Fatalf("%s: %v", what, err)
			}
		})
		if n := counts[string(m.Bytes())]; n > 1 {
			t.Errorf("%s: the document decoded its map %d times", what, n)
		}
	}
}

// Make mission decodes no unchanged map: not the open one, whose document it
// does not change, and no row's again. A map changed on disk is read again.
func TestMakeMissionDecodesEachUnchangedMapAtMostOnce(t *testing.T) {
	_, s, dir := keptMapFixture(t)
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, "maps", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	open, a, b := read("first.alm"), read("a.alm"), read("b.alm")
	make := func(name string) map[string]int {
		t.Helper()
		return decodesDuring(func() {
			if _, err := s.SetWorkspaceField("package", "makemission", "maps/"+name); err != nil {
				t.Fatal(err)
			}
			s.CampaignGraph()
			if !bytes.Equal(s.flowImage, s.workspaceImage) {
				t.Fatal("the draft is refused")
			}
		})
	}
	first := make("a.alm")
	if first[open] != 0 || first[a] > 1 || first[b] > 1 {
		t.Errorf("the first: open %d, made %d, other %d decodes", first[open], first[a], first[b])
	}
	changed := synth.ALM(synth.ALMOptions{Width: 32, Height: 24, Name: "changed"})
	if next := make("b.alm"); next[open] != 0 || next[a] != 0 || next[b] > 1 {
		t.Errorf("the next: open %d, made before %d, made %d decodes", next[open], next[a], next[b])
	}
	writeFileAll(t, filepath.Join(dir, "maps", "a.alm"), changed)
	again := decodesDuring(func() {
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
		s.CampaignGraph()
	})
	if again[open] != 0 || again[string(changed)] == 0 {
		t.Errorf("after a change on disk: open %d, changed %d decodes", again[open], again[string(changed)])
	}
}

// The kept document is the one a build gives, after a map edit, its Undo, an
// owner renamed, a mod closed and opened and a change of language.
func TestMapInspectionKeptDocumentShowsEachChange(t *testing.T) {
	x, s, dir := keptMapFixture(t)
	shown := func(what string, d *ui.InspectionDocument, err error) *ui.InspectionDocument {
		t.Helper()
		if err != nil || d == nil {
			t.Fatalf("%s: %v", what, err)
		}
		fresh, err := x.inspectModel(s.model.Clone(), s.source, s.workspace)
		if err != nil {
			t.Fatal(err)
		}
		for name, pair := range map[string][2]any{
			"records": {d.Records, fresh.Records}, "bytes": {d.SourceBytes, fresh.SourceBytes},
			"targets": {d.Script.Targets, fresh.Script.Targets}, "notice": {d.ScriptNotice, fresh.ScriptNotice},
			"facts": {[]any{d.Name, d.Width, d.Height, d.Source, d.Playable, d.Drops}, []any{fresh.Name, fresh.Width, fresh.Height, fresh.Source, fresh.Playable, fresh.Drops}},
		} {
			if !reflect.DeepEqual(pair[0], pair[1]) {
				t.Errorf("%s: the %s are not the map's", what, name)
			}
		}
		return d
	}
	// again is the document a mod row gives, built of nothing new.
	again := func(what string) *ui.InspectionDocument {
		t.Helper()
		var d *ui.InspectionDocument
		var err error
		counts := decodesDuring(func() { d, err = s.project(s.model) })
		if len(counts) != 0 {
			t.Errorf("%s: the document is decoded again", what)
		}
		return shown(what+", again", d, err)
	}
	before := again("opened")
	if d := again("twice"); d == before || d.Script == before.Script {
		t.Error("two documents handed out share what their owner writes")
	}
	differs := func(what string, d *ui.InspectionDocument) {
		t.Helper()
		if reflect.DeepEqual(d.Records, before.Records) {
			t.Errorf("%s: the records are the ones before", what)
		}
	}

	d, err := s.SetField(ui.KindUnit, 0, "group", 41)
	differs("a map edit", shown("a map edit", d, err))
	again("a map edit")
	d, err = s.Undo()
	if shown("Undo", d, err); !reflect.DeepEqual(d.Records, before.Records) {
		t.Error("Undo: the records are not the ones before")
	}
	d, err = s.SetTextField(ui.KindPlayer, 0, "name", "Renamed")
	differs("an owner renamed", shown("an owner renamed", d, err))
	again("an owner renamed")

	// A mod row changes nothing the document reads: the row is in the project
	// and the document is the same.
	counts := decodesDuring(func() { d, err = s.SetWorkspaceField("package", "makemission", "maps/a.alm") })
	if shown("a row made", d, err); counts[string(s.model.Bytes())] != 0 {
		t.Error("a row made: the open map is decoded again")
	}
	x.archives.Base.Profile.Language = "russian"
	was := d
	d, err = s.SetWorkspaceField("package", "makemission", "maps/b.alm")
	if shown("a language", d, err); reflect.DeepEqual(d.Records, was.Records) {
		t.Error("a language: the records are the ones before")
	}
	x.archives.Base.Profile.Language = "english"

	globals := func(d *ui.InspectionDocument) int { return len(d.Script.Targets[ui.ScriptGlobalParameter]) }
	if globals(d) == 0 {
		t.Fatal("the mod offers no global")
	}
	d, err = s.closeMod(true)
	if shown("the mod closed", d, err); globals(d) != 0 {
		t.Error("the mod closed: its globals stand")
	}
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	d, err = s.project(s.model)
	if shown("the mod opened", d, err); globals(d) == 0 {
		t.Error("the mod opened: no globals")
	}
}
