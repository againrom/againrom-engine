package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/herokind"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// Random terrain runs on a second-game map: the tile plane changes inside the
// band, one undo gives the map back.
func TestSecondMapRandomTerrainRuns(t *testing.T) {
	_, host, _ := secondBrushHost(t)
	before := host.model.Bytes()
	d, err := host.RandomTerrain(3)
	if err != nil || d == nil {
		t.Fatalf("random terrain on a second-game map: %v", err)
	}
	if bytes.Equal(host.model.Bytes(), before) {
		t.Fatal("random terrain wrote no tile")
	}
	if _, err := host.Undo(); err != nil || !bytes.Equal(host.model.Bytes(), before) {
		t.Fatalf("one undo did not give the map back: %v", err)
	}
}

// A second-game unit's override section lists the health and maximum health
// words of its record and no other row; a value written reads back from the
// map and shows beside the definition's.
func TestSecondUnitOverridesAreHealthAndMaximumHealth(t *testing.T) {
	x := secondTestInspector(t)
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	if got := firstOverrides.keys; len(got) <= 2 {
		t.Fatalf("the first game's rows are %v", got)
	}
	unit := 1
	lines := func(doc *ui.InspectionDocument) string {
		var out []string
		for _, l := range recordByKind(t, doc, ui.KindUnit, unit).Lines {
			out = append(out, l.Text)
		}
		return strings.Join(out, "\n")
	}
	unit = 0
	if text := lines(d); !strings.Contains(text, x.inspectionUTF8(x.word("editor.unit.overrides"))) || !strings.Contains(text, x.inspectionUTF8(x.word("editor.unit.override.none"))) {
		t.Fatalf("the section of a unit with no override reads:\n%s", text)
	}
	var doc *ui.InspectionDocument
	unit = 1
	for _, f := range []struct {
		key, shown string
		want       int64
	}{{"hp", "Health 90", 90}, {"hpmax", "Maximum health 120", 120}} {
		if doc, err = host.SetField(ui.KindUnit, 1, f.key, f.want); err != nil {
			t.Fatalf("%s: %v", f.key, err)
		}
		if v, err := host.model.FieldValue(mapedit.KindUnit, 1, f.key); err != nil || v != f.want {
			t.Fatalf("%s reads back %d, %v", f.key, v, err)
		}
		if text := lines(doc); !strings.Contains(text, f.shown+" (template ") {
			t.Fatalf("the section lacks %q after %s:\n%s", f.shown, f.key, text)
		}
	}
	text := lines(doc)
	heading := x.inspectionUTF8(x.word("editor.unit.overrides"))
	if at := strings.Index(text, heading); at < 0 {
		t.Fatalf("no override section:\n%s", text)
	} else {
		text = text[at:]
	}
	for _, key := range firstOverrides.keys {
		if key == "hp" || key == "hpmax" {
			continue
		}
		if strings.Contains(text, x.overrideName(key)+" ") {
			t.Fatalf("the section offers %q:\n%s", key, text)
		}
	}
	if !strings.Contains(text, x.inspectionUTF8(x.word("editor.second.unit.override.note"))) {
		t.Fatalf("the section lacks the second game's note:\n%s", text)
	}
}

// The second game's Objects kinds are the plain buildings of its loader: not
// a Shop, an Inn, a Pointer or the two kinds of their own.
func TestSecondObjectKindsAreThePlainBuildings(t *testing.T) {
	in := func(id int32) ui.Palette {
		p, _ := editorPalette(structurePaletteInput(&terrain.StructureClass{ID: id}, true, secondEditorTables))
		return p
	}
	for _, id := range []int32{1, 5, 11, 48, 145, 255} {
		if in(id) != ui.PaletteObjects {
			t.Errorf("kind %d is not listed in Objects", id)
		}
	}
	for _, id := range []int32{0x21, 0x22, 0x23, 0x25, 0x43, 0x46, 0x4b, 0x5d, 0x63, 0x69, 0x6f, 0x71} {
		if in(id) == ui.PaletteObjects {
			t.Errorf("kind %#x is listed in Objects", id)
		}
	}
	for _, id := range []int32{15, 16, 28, 29, 66, 76, 77} {
		p, _ := editorPalette(structurePaletteInput(&terrain.StructureClass{ID: id, Usable: true}, true, secondEditorTables))
		if p != ui.PaletteStructures {
			t.Errorf("usable kind %d with a state arm lists in palette %v, not Structures", id, p)
		}
	}
	for id := int32(1); id <= 255; id++ {
		if id == 27 {
			continue
		}
		if p, _ := editorPalette(structurePaletteInput(&terrain.StructureClass{ID: id}, true, firstEditorTables)); p == ui.PaletteObjects {
			t.Errorf("the first game lists kind %d in Objects", id)
		}
	}
}

// The "for" choice stays off on a second-game map and its word says the limit
// belongs to the item's data row.
func TestSecondItemSuitsBelongToTheDataRow(t *testing.T) {
	second := filesOf(base.GameROM2).editorTables
	if len(second.itemSuits) != 0 || second.suitsNone() != "editor.items.for.datarow" {
		t.Fatalf("second-game suits %v, word %q", second.itemSuits, second.suitsNone())
	}
	x := secondTestInspector(t)
	if x.editorTables().suitsNone() != "editor.items.for.datarow" || strings.HasPrefix(x.word("editor.items.for.datarow"), "editor.") {
		t.Fatal("the open second-game install does not give the data row word")
	}
	if first := filesOf(base.GameROM1).editorTables; first.suitsNone() != "editor.tables.none" || len(first.itemSuits) != 3 {
		t.Fatalf("first-game suits %v, word %q", first.itemSuits, first.suitsNone())
	}
}

// A test play on a second-game map answers a line that says the game holds
// no companion list and offers the party window; a first-game map's line is
// the plain one.
func TestSecondTestPlayLineNamesTheMissingCompanionList(t *testing.T) {
	_, host, _ := secondBrushHost(t)
	line := host.testPlayLine("allods2.exe", 7)
	if !strings.Contains(line, host.inspector.word("editor.testplay.nocompanions")) || !strings.Contains(line, "7") {
		t.Fatalf("the second game's line is %q", line)
	}
	if _, ok := ui.Seam[ui.InspectionTestPlayParty](host); !ok {
		t.Fatal("the second game offers no party window")
	}
	first := openNewHost(t, "new/32x32")
	if plain := first.testPlayLine("allods.exe", 7); plain != fmt.Sprintf(first.inspector.word("editor.testplay.opened"), "allods.exe", 7) {
		t.Fatalf("the first game's line is %q", plain)
	}
}

// F5 on a second-game map of the installed game offers the heroes the game's
// new-game screen offers, read from its generator description, and starts the
// game with the hero the party window chose.
func TestSecondMapTestPlayOffersTheInstallHeroesAndStartsWithTheChosenOne(t *testing.T) {
	x := installedInspector(t)
	if x.installGame() != base.GameROM2 {
		t.Skip("requires a second-game install")
	}
	probe := ""
	for _, entry := range x.Maps {
		if entry.Err != nil || !entry.FromArchive {
			continue
		}
		if source := ui.MapSourceKey(ui.SourceScenario, entry.Source); sourceMission(source) > 0 {
			probe = source
			break
		}
	}
	if probe == "" {
		t.Fatal("the install holds no scenario map")
	}
	started := &[][]string{}
	profile := t.TempDir()
	game := filepath.Join(t.TempDir(), "allods2.exe")
	if err := os.WriteFile(game, []byte("program"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := x.archives.Root
	x.SetTestPlay(TestPlayHost{
		Profile: func() (RuntimeProfile, error) {
			return ResolveRuntimeProfile(filepath.Join(profile, "saves"), "", "", root)
		},
		Game: game,
		Start: func(program string, args []string) error {
			*started = append(*started, append([]string{program}, args...))
			return nil
		},
	})
	l := GeneratorDescription(x.archives.Base.Profile)
	if l == nil {
		t.Fatal("the second game's install names no generator")
	}
	offered := herokind.Set(0)
	for _, h := range l.PreCreate.Heroes {
		offered |= herokind.SetOf(herokind.Of(h.Class != 0, h.Sex != 0))
	}
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(probe); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if err := s.prepareWorkspace(); err != nil {
		t.Fatal(err)
	}
	for h := range ui.TestPlayHeroes {
		cards := s.TestPlayCards(h)
		if offered.Holds(herokind.Kind(h)) {
			if len(cards) == 0 || !cards[0].Hero {
				t.Fatalf("%s: the party window offers %d cards for %s", probe, len(cards), herokind.Kind(h))
			}
		} else if cards != nil {
			t.Fatalf("%s: the party window offers %d cards for %s the install does not start", probe, len(cards), herokind.Kind(h))
		}
	}
	chosen := herokind.Kind(ui.TestPlayHeroes - 1)
	for !offered.Holds(chosen) && chosen > 0 {
		chosen--
	}
	if err := e.Key("testplay"); err != nil || !e.TestPartyOpen() {
		t.Fatalf("F5 on %s: %v, party window %t", probe, err, e.TestPartyOpen())
	}
	button, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPromptButton, N: 1})
	if !ok {
		t.Fatal("the party window has no hero kind button")
	}
	for i := 0; e.TestPartyHero() != chosen.Index(); i++ {
		if i == ui.TestPlayHeroes {
			t.Fatalf("the party window never shows %s", chosen)
		}
		partyPressAt(e, button)
	}
	if err := e.Key("enter"); err != nil || len(*started) != 1 {
		t.Fatalf("Start with %s: %v, launches %d", chosen, err, len(*started))
	}
	args := (*started)[0]
	if at := slices.Index(args, "-hero"); at < 0 || at+1 >= len(args) || args[at+1] != chosen.Word() {
		t.Fatalf("launch %q does not start %s", args, chosen)
	}
	if at := slices.Index(args, "-mission"); at < 0 || at+1 >= len(args) || args[at+1] != strconv.Itoa(sourceMission(probe)) {
		t.Fatalf("launch %q does not open mission %d", args, sourceMission(probe))
	}
}

// F5 on a second-game map opens the party window with the hero card alone,
// since the game's npc.reg holds no npc record (R2-ENGINE-247). The chosen
// hero is written into the replacing test mission with its party, and the
// campaign check warns of what the test copy cannot admit instead of
// refusing the test play.
func TestSecondMapTestPlayOffersTheHeroChoice(t *testing.T) {
	x, dir, _ := secondProject(t)
	started := &[][]string{}
	profile := t.TempDir()
	game := filepath.Join(t.TempDir(), "allods2.exe")
	if err := os.WriteFile(game, []byte("program"), 0o644); err != nil {
		t.Fatal(err)
	}
	x.archives.Root = t.TempDir()
	x.SetTestPlay(TestPlayHost{
		Profile: func() (RuntimeProfile, error) {
			return ResolveRuntimeProfile(filepath.Join(profile, "saves"), "", "", x.archives.Root)
		},
		Game: game,
		Start: func(program string, args []string) error {
			*started = append(*started, append([]string{program}, args...))
			return nil
		},
	})
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(filepath.Join(dir, "map1.alm")); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if err := s.prepareWorkspace(); err != nil {
		t.Fatal(err)
	}
	if err := e.Key("testplay"); err != nil {
		t.Fatal(err)
	}
	if !e.TestPartyOpen() {
		t.Fatalf("F5 on a second-game map asked no party window: %q", e.Message())
	}
	cards := s.TestPlayCards(herokind.MaleFighter.Index())
	if len(cards) != 1 || !cards[0].Hero {
		t.Fatalf("the party window offers %d cards, want the hero alone", len(cards))
	}
	line, err := s.TestPlayParty(herokind.MaleFighter.Index(), []ui.TestPlayMember{tpm(true, false, false, false)})
	if err != nil {
		t.Fatalf("test play with the chosen hero: %v", err)
	}
	if len(*started) != 1 {
		t.Fatalf("Start launched %q", *started)
	}
	args := (*started)[0]
	if at := slices.Index(args, "-hero"); at < 0 || at+1 >= len(args) || args[at+1] != herokind.MaleFighter.Word() {
		t.Fatalf("launch %q lacks the chosen hero", args)
	}
	folder := filepath.Join(profile, TestPlayModID, "ambush")
	src, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(mod.MissionsFile)))
	if err != nil {
		t.Fatal(err)
	}
	d, err := mod.ParseMissions("ambush", mod.MissionsFile, src, nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(d.Missions, func(m mod.Mission) bool { return m.Number == 5 })
	if at < 0 {
		t.Fatalf("the test mod declares no mission 5: %+v", d.Missions)
	}
	if m := d.Missions[at]; m.Kind != mod.MissionReplace || !strings.HasSuffix(m.Map, "map1.alm") || m.MainParty ||
		len(m.Party) != 1 || !m.Party[0].Hero {
		t.Fatalf("the test mod declares %+v", m)
	}
	if !strings.Contains(line, x.word("editor.testplay.nocompanions")) {
		t.Fatalf("the started line %q lacks the companion note", line)
	}
}

// The first game's rows keep their values: the whole override block, the one
// Objects kind, the three suits and the plain test play line.
func TestFirstGameEditorRowsKeepTheirContent(t *testing.T) {
	row := editRows[alm.FirstFormat]
	if row.overrides != firstOverrides || row.testNoteWord != "" || !slices.Equal(firstOverrides.keys, overrideKeys) || firstOverrides.absent["hpmax"] != 0 || firstOverrides.absent["hp"] != -1 {
		t.Fatalf("the first game's row: %+v", row)
	}
	if got := filesOf(base.GameROM1).editorTables.objectKinds; !slices.Equal(got, []int32{27}) {
		t.Fatalf("first-game Objects kinds %v", got)
	}
}

func TestSecondEditorOffersChangeReportAndGroupedEdits(t *testing.T) {
	_, host, _ := secondBrushHost(t)
	_, store := ui.Seam[ui.InspectionStore](host)
	_, clip := ui.Seam[ui.InspectionClipTriggers](host)
	_, group := ui.Seam[ui.InspectionEditGroup](host)
	if !store || !clip || !group {
		t.Fatalf("seams offered: store %v, clip triggers %v, edit group %v", store, clip, group)
	}
	doc, err := host.project(host.model)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := host.Stored(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Tiles) != 32*32 || len(stored.Altitudes) != 32*32 || len(stored.Overlay) != 32*32 {
		t.Fatalf("stored planes: %d tiles, %d heights, %d objects", len(stored.Tiles), len(stored.Altitudes), len(stored.Overlay))
	}
	editable := map[ui.RecordRef]bool{}
	for _, r := range doc.Records {
		if _, ok := editKinds[r.Kind]; ok {
			editable[ui.RecordRef{Kind: r.Kind, Index: r.Index}] = true
		}
	}
	if len(editable) == 0 || len(stored.Records) != len(editable) {
		t.Fatalf("stored %d record entries for %d editable records", len(stored.Records), len(editable))
	}
	_, refusals, err := host.GroupEdits([]func() error{func() error { return nil }}, true)
	if err != nil || slices.ContainsFunc(refusals, func(e error) bool { return e != nil }) {
		t.Fatalf("dry group: err %v, refusals %v", err, refusals)
	}
}
