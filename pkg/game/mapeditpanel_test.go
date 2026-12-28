package game

import (
	"bytes"
	"image"
	"math"
	"slices"
	"strconv"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

func showMapPanel(t *testing.T, e *ui.MapEditor) {
	t.Helper()
	if !e.PanelOpen() {
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlBar, Key: "panel"})
		(&editorClicker{t: t}).click(e, r, ok, "Map")
	}
	if !e.PanelOpen() {
		t.Fatal("Map did not open the panel")
	}
}

func closeMapPanel(t *testing.T, e *ui.MapEditor) {
	t.Helper()
	if e.PanelOpen() {
		_ = e.Key("escape")
	}
	if e.PanelOpen() {
		t.Fatal("Esc did not close the Map panel")
	}
}

// pastNotice presses key and continues past the notice a map with no start
// point or no win gets before test play and a save into a mod, and past the
// window that asks who plays the map, with the party it offers.
func pastNotice(e *ui.MapEditor, key string) error {
	if err := e.Key(key); err != nil || !(e.NoticeOpen() || e.TestPartyOpen()) {
		return err
	}
	return e.Key("enter")
}

// A new map is single-player unless the author asks for multiplayer, and the
// party starts at its centre. Both are the map's first bytes: the map opens
// clean with no history, and differs from the original editor's new map only
// in +0x70, the drop action and the name.
func TestNewMapIsSingleByDefaultWithADropAtTheCentre(t *testing.T) {
	x := &MapInspector{tiles: &terrain.Tileset{}}
	for _, c := range []struct {
		source string
		mode   uint32
		drop   mapload.Cell
	}{
		{"new/80x80", ui.MapModeSingle, mapload.Cell{X: 40, Y: 40}},
		{"new/80x80" + ui.NewMapMultiplayer, ui.MapModeMultiplayer, mapload.Cell{X: 40, Y: 40}},
		{"new/32x48", ui.MapModeSingle, mapload.Cell{X: 16, Y: 24}},
	} {
		d, err := x.Open(c.source)
		if err != nil {
			t.Fatalf("%s: %v", c.source, err)
		}
		s := d.Edits.(*mapInspectionEdits)
		m, err := s.model.Map()
		if err != nil {
			t.Fatal(err)
		}
		if m.Meta.Word70 != c.mode || !slices.Equal(mapload.DropCells(m), []mapload.Cell{c.drop}) {
			t.Errorf("%s: +0x70 %d drops %v, want %d %v", c.source, m.Meta.Word70, mapload.DropCells(m), c.mode, c.drop)
		}
		if s.Dirty() || s.CanUndo() {
			t.Errorf("%s: a new map opens dirty %v or with history %v", c.source, s.Dirty(), s.CanUndo())
		}
		spec, _, err := newMapSpec(c.source, alm.FirstFormat)
		if err != nil {
			t.Fatal(err)
		}
		want, err := mapedit.NewMap(spec)
		if err != nil {
			t.Fatal(err)
		}
		if err := want.SetWord70(c.mode); err != nil {
			t.Fatal(err)
		}
		if err := want.SetDropCell(uint32(c.drop.X), uint32(c.drop.Y)); err != nil {
			t.Fatal(err)
		}
		if err := want.SetEncodedName([]byte("New map")); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(s.model.Bytes(), want.Bytes()) {
			t.Errorf("%s: the bytes differ from the original new map with the mode, the drop cell and the name", c.source)
		}
		// The new map has no win: its report names it endless, and only that.
		rows := s.Report()
		if len(rows) != 1 || rows[0].Rule != ui.RuleVictory {
			t.Errorf("%s: report %+v", c.source, rows)
		}
	}
	if _, _, err := newMapSpec("new/80x80/single", alm.FirstFormat); err == nil {
		t.Fatal("an unknown mode suffix was accepted")
	}
}

// The Map panel's facts state the map, and reading them and the report writes
// nothing.
func TestMapFactsStateTheMapAndWriteNothing(t *testing.T) {
	o := cleanOptions()
	o.Name, o.Description = "Bridge", "Hold the bridge."
	lose := scriptNode{label: "Mission failed", opcode: scriptOpLose, id: 50}
	vip := scriptNode{label: "Protect", opcode: scriptCheckVIP, id: 60, values: []uint32{10}, tags: []uint32{scriptUnitParam}}
	o.Type7Payload = scriptPayloadWithDrop([]scriptNode{lose}, []scriptNode{vip})
	m := built(t, o, nil, nil)
	before := m.Bytes()
	s := &mapInspectionEdits{inspector: checkInspector(), model: m, source: "x", saved: before}
	f := s.MapFacts()
	want := ui.InspectionMapFacts{Name: "Bridge", Description: "Hold the bridge.", Players: 1, Sides: 1,
		Drops: []image.Point{{X: 16, Y: 16}}, Wins: []string{"Win"}, Protects: 1}
	if f.Name != want.Name || f.Description != want.Description || f.Mode != 0 || f.Players != 1 || f.Sides != 1 ||
		!slices.Equal(f.Drops, want.Drops) || !slices.Equal(f.Wins, want.Wins) || len(f.Losses) != 0 || f.Protects != 1 {
		t.Fatalf("facts %+v", f)
	}
	_ = s.Report()
	if !bytes.Equal(m.Bytes(), before) || m.CanUndo() || s.Dirty() {
		t.Fatal("the panel's facts or the report wrote the map")
	}
}

// Two players are one side when each names the other an ally.
func TestMapSidesJoinMutualAllies(t *testing.T) {
	g := func(rel ...uint16) alm.Group {
		var x alm.Group
		copy(x.Relation[:], rel)
		return x
	}
	for _, c := range []struct {
		name   string
		groups []alm.Group
		want   int
	}{
		{"none", nil, 0},
		{"two hostile", []alm.Group{g(2, 1), g(1, 2)}, 2},
		{"two allied", []alm.Group{g(2, 2), g(2, 2)}, 1},
		{"one-way ally", []alm.Group{g(2, 2), g(1, 2)}, 2},
		{"a chain of three", []alm.Group{g(2, 2, 1), g(2, 2, 2), g(1, 2, 2)}, 1},
	} {
		if got := mapSides(c.groups, math.MaxUint16, alliedRelation); got != c.want {
			t.Errorf("%s: %d sides, want %d", c.name, got, c.want)
		}
	}
}

// The metadata's +0x70 and +0x74 fields have the names and the ranges of the
// original's dialog, 1 to 50 and 1 to 9999, and a value a map holds outside
// them stays (ALM-DLGINFO-290).
func TestMapPlayersAndLevelFieldsHaveARangeAndKeepAnotherValue(t *testing.T) {
	_, e := workspaceFixture(t)
	w := e.Document().Edits.(ui.InspectionWorkspace)
	for _, c := range []struct {
		key, label  string
		most        int
		word        func(*alm.Map) uint32
		outsideWord func(*mapedit.Editor, uint32) error
	}{
		{ui.ModeFieldKey, "Recommended players", 50, func(m *alm.Map) uint32 { return m.Meta.Word70 }, (*mapedit.Editor).SetWord70},
		{"74", "Minimum level", 9999, func(m *alm.Map) uint32 { return m.Meta.Word74 }, (*mapedit.Editor).SetWord74},
	} {
		i := slices.IndexFunc(w.WorkspaceFields("metadata"), func(f ui.InspectionField) bool { return f.Key == c.key })
		if i < 0 || w.WorkspaceFields("metadata")[i].Label != c.label {
			t.Fatalf("no field %q of the word %s", c.label, c.key)
		}
		d, err := w.SetWorkspaceField("metadata", c.key, strconv.Itoa(c.most))
		if err != nil {
			t.Fatal(err)
		}
		if m, _ := alm.Open(d.SourceBytes); c.word(m) != uint32(c.most) {
			t.Fatalf("%s holds %d, want %d", c.label, c.word(m), c.most)
		}
		for _, v := range []int{0, c.most + 1} {
			if _, err := w.SetWorkspaceField("metadata", c.key, strconv.Itoa(v)); err == nil {
				t.Fatalf("%s took %d", c.label, v)
			}
		}
		if err := c.outsideWord(w.(*mapInspectionEdits).model, 70000); err != nil {
			t.Fatal(err)
		}
		if _, err := w.SetWorkspaceField("metadata", c.key, "70000"); err != nil {
			t.Fatalf("%s refuses the value the map holds: %v", c.label, err)
		}
	}
}
