package game

import (
	"bytes"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// fameGlobal is the fixture mods' one global: id 3, named fame, starting
// at initial.
func fameGlobal(modID string, initial int32) mod.GlobalData {
	return mod.GlobalData{Globals: []mod.Global{{RowHead: mod.RowHead{Mod: modID, File: mod.GlobalsFile, Line: 1}, ID: 3, Name: "fame", Initial: initial}}}
}

// offerFameStore is a campaign store holding fame at v for mod modID.
func offerFameStore(modID string, v int32) modGlobalStore {
	return globalKind.with(modGlobalStore{}, modID, []sim.ScriptGlobal{{ID: 3, Value: v}})
}

// globalTownFront is the first game's layer front with mod m's towns file
// set over the declarations of declared.
func globalTownFront(t *testing.T, towns string, declared mod.GlobalData) (*FrontEnd, error) {
	t.Helper()
	dir := t.TempDir()
	writeTownMod(t, dir, "m", towns)
	f := layerFront(t)
	if f.Table == nil {
		f.Table = &mapload.Table{}
	}
	f.Table.Mods.Globals = declared
	_, err := f.SetModTowns(runTownMods(t, dir, "m").Towns)
	return f, err
}

// On the first game a shop row that names a global is offered while the
// global holds, read when the list is built: at the declared initial, then
// as the campaign store changes; while it fails the row is not offered and
// cannot be taken. A school row with no condition is offered at every value.
func TestFirstGameOfferRowShowsWhileItsGlobalHolds(t *testing.T) {
	f, err := globalTownFront(t, "[[shop]]\ntown = 1\nchapter = 30\nmission = 31\nglobal = { id = 3, cmp = 4, value = 2 }\n"+
		"[[school]]\ntown = 1\nchapter = 30\nmission = 41\n", fameGlobal("m", 2))
	if err != nil {
		t.Fatal(err)
	}
	tw := NewTown(f.Campaign.Value())
	tw.Arrive()
	for _, step := range []struct {
		store modGlobalStore
		shop  []int
	}{{nil, []int{31}}, {offerFameStore("m", 1), nil}, {offerFameStore("m", 3), []int{31}}, {offerFameStore("m", -1), nil}, {offerFameStore("other", 5), []int{31}}} {
		tw.globals = step.store
		if got := offerMissions(tw.Offers(TownShop)); !slices.Equal(got, step.shop) {
			t.Fatalf("store %v: the shop offers %v, want %v", step.store, got, step.shop)
		}
		if got := offerMissions(tw.Offers(TownSchool)); !slices.Equal(got, []int{41}) {
			t.Fatalf("store %v: the school offers %v, want the unconditioned 41", step.store, got)
		}
	}
	tw.globals = offerFameStore("m", 0)
	if m, ok := tw.Take(TownShop, 0); ok {
		t.Fatalf("the shop gave %d while fame is 0", m)
	}
	tw.globals = offerFameStore("m", 2)
	if m, ok := tw.Take(TownShop, 0); !ok || m != 31 {
		t.Fatalf("the shop gave %d %v while fame is 2", m, ok)
	}
	if _, err := globalTownFront(t, "[[shop]]\ntown = 1\nchapter = 30\nmission = 31\nglobal = { id = 9 }\n", fameGlobal("m", 0)); err == nil ||
		!strings.Contains(err.Error(), `data/towns.toml:1`) || !strings.Contains(err.Error(), `global 9 is not a global mod "m" declares`) {
		t.Fatalf("an undeclared global: %v", err)
	}
}

// globalInnFront is the second game's town front with the inn rows of src,
// mod inn's, over fame declared at 0, standing in town 2 at stage 30.
func globalInnFront(t *testing.T, src string) *FrontEnd {
	t.Helper()
	_, offers, err := mod.ParseTowns("inn", mod.TownsFile, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	f, _, _ := secondModFront(t, 2108)
	f.Table = secondDollTable()
	f.Table.Mods.Globals = fameGlobal("inn", 0)
	if _, err := f.SetModTowns(mod.TownData{Offers: offers}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := f.RestoreOriginal(secondTownSave(t)); err != nil || !ok {
		t.Fatal(ok, err)
	}
	c := f.Town.second
	c.current, c.available = partyPlace{placeTown, 2}, []partyPlace{{placeTown, 2}}
	c.bank[768] = 30
	return f
}

// innShows reports whether f's inn offers NPC record 2108's topic 31 talk.
func innShows(f *FrontEnd) bool {
	c := (destinationTownCampaign{t: f.TownScreen().(*townScreen)}).bank()
	o, ok := c.innWord(2108)
	return ok && o.topic == 31
}

// On the second game an inn row that names a global is offered while the
// global holds and leaves the inn when it fails; the same row with no
// condition is offered at every value, and the town SAV holds the same bytes
// with and without the condition.
func TestSecondGameInnRowShowsWhileItsGlobalHolds(t *testing.T) {
	const plain = "[[inn]]\ntopic = 31\nnpc = 2108\nwon = []\n"
	gated := globalInnFront(t, plain+"global = { id = 3, cmp = 0, value = 1 }\n")
	free := globalInnFront(t, plain)
	for _, step := range []struct {
		value int32
		shown bool
	}{{0, false}, {1, true}, {2, false}, {1, true}} {
		gated.Town.globals, free.Town.globals = offerFameStore("inn", step.value), offerFameStore("inn", step.value)
		if got := innShows(gated); got != step.shown {
			t.Fatalf("fame %d: the conditioned row shown %t, want %t", step.value, got, step.shown)
		}
		if !innShows(free) {
			t.Fatalf("fame %d: the row with no condition is not shown", step.value)
		}
	}
	save := func(f *FrontEnd) []byte {
		t.Helper()
		s, label, err := f.Snapshot(false)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if !bytes.Equal(save(gated), save(free)) {
		t.Fatal("the town SAV of the conditioned row differs from the one without the condition")
	}
}

// fameFiles are a mod's globals file declaring fame and a main.star that
// adds it beside the missions and towns.
var fameFiles = [][2]string{
	{mod.GlobalsFile, "[[global]]\nid = 3\nname = \"fame\"\n"},
	{"main.star", "def init(game, settings):\n    game.data.add(\"data/missions.toml\")\n    game.data.add(\"data/globals.toml\")\n"},
}

// pickGlobalCondition sets the selected hand-out's global by its name fame,
// the comparison by its word and the value, each one draft step.
func pickGlobalCondition(t *testing.T, s *mapInspectionEdits) {
	t.Helper()
	field := func(key string) ui.InspectionField {
		t.Helper()
		f, ok := handoutFieldOf(s, key)
		if !ok {
			t.Fatalf("no field %s in %v", key, s.handoutFields())
		}
		return f
	}
	choice := func(f ui.InspectionField, label string) string {
		t.Helper()
		i := slices.IndexFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Label == plainText(label) })
		if i < 0 {
			t.Fatalf("field %s has no choice %q: %v", f.Key, label, f.Choices)
		}
		return strconv.FormatInt(f.Choices[i].Value, 10)
	}
	if _, ok := handoutFieldOf(s, "globalcmp"); ok {
		t.Fatal("the comparison shows before a global is picked")
	}
	for _, edit := range []struct {
		key   string
		value func() string
	}{
		{"global", func() string { return choice(field("global"), "fame") }},
		{"globalcmp", func() string { return choice(field("globalcmp"), s.inspector.word("editor.cmp.4")) }},
		{"globalvalue", func() string { return "2" }},
	} {
		steps := len(s.undoWorkspace)
		if _, err := s.SetWorkspaceField("handout", edit.key, edit.value()); err != nil || len(s.undoWorkspace) != steps+1 {
			t.Fatalf("%s: %v, not one draft step", edit.key, err)
		}
	}
	scan := s.references(s.workspace).globalUsers()
	if scan.err != nil {
		t.Fatal(scan.err)
	}
	if users := scan.byID[3]; len(users) == 0 {
		t.Fatalf("the Globals page names fame's users %v, want the offer row", users)
	}
}

// The hand-out form of either game picks the global by name and the
// comparison by word; the saved towns file holds the condition by id, and
// the reopened form shows the name.
func TestOfferFormWritesTheGlobalConditionByName(t *testing.T) {
	want := func(modID string) town.OfferGlobal { return town.OfferGlobal{Mod: modID, ID: 3, Cmp: 4, Value: 2} }
	for _, entry := range []string{"english", "russian"} {
		t.Run("first game "+entry, func(t *testing.T) {
			_, s, dir := handoutEditFixture(t, entry, "", fameFiles...)
			pick := rowPick(town.OfferKey{Table: town.SchoolTable, Town: 1, Chapter: 30, Topic: 32})
			if _, err := s.SetWorkspaceField("handout", "select", pick); err != nil {
				t.Fatal(err)
			}
			pickGlobalCondition(t, s)
			if _, err := s.SaveIntoMod(); err != nil {
				t.Fatal(err)
			}
			_, rows, err := mod.ParseTowns("ambush", mod.TownsFile, []byte(tree(t, dir)[mod.TownsFile]))
			i := slices.IndexFunc(rows, func(r mod.OfferRecord) bool { return r.Table == town.SchoolTable })
			if err != nil || i < 0 || rows[i].Row.Global() != want("ambush") {
				t.Fatalf("saved rows %+v: %v", rows, err)
			}
		})
	}
	t.Run("second game", func(t *testing.T) {
		root := t.TempDir()
		writeInnMod(t, root, "inn", "[[inn]]\ntopic = 31\nnpc = 2108\nstages = [30]\n")
		dir := filepath.Join(root, "inn")
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(fameFiles[0][0])), []byte(fameFiles[0][1]))
		writeFileAll(t, filepath.Join(dir, "main.star"), []byte("def init(game, settings):\n    game.data.add(\"data/towns.toml\")\n    game.data.add(\"data/globals.toml\")\n"))
		s := innEditor(t, dir)
		pick := rowPick(town.OfferKey{Table: town.InnTable, NPC: 2108, Topic: 31})
		if _, err := s.SetWorkspaceField("handout", "select", pick); err != nil {
			t.Fatal(err)
		}
		pickGlobalCondition(t, s)
		if _, err := s.SaveIntoMod(); err != nil {
			t.Fatal(err)
		}
		_, rows, err := mod.ParseTowns("inn", mod.TownsFile, []byte(tree(t, dir)[mod.TownsFile]))
		if err != nil || len(rows) != 1 || rows[0].Row.Global() != want("inn") || !slices.Equal(rows[0].Row.Stages, []int{30}) {
			t.Fatalf("saved rows %+v: %v", rows, err)
		}
		again := innEditor(t, dir)
		if _, err := again.SetWorkspaceField("handout", "select", pick); err != nil {
			t.Fatal(err)
		}
		f, ok := handoutFieldOf(again, "global")
		if !ok || f.Value != 3 || !slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == 3 && c.Label == "fame" }) {
			t.Fatalf("the reopened form shows %+v", f)
		}
	})
}

// handoutFieldOf is field key of s's selected hand-out; false when the form
// shows none.
func handoutFieldOf(s *mapInspectionEdits, key string) (ui.InspectionField, bool) {
	fields := s.handoutFields()
	if i := slices.IndexFunc(fields, func(f ui.InspectionField) bool { return f.Key == key }); i >= 0 {
		return fields[i], true
	}
	return ui.InspectionField{}, false
}
