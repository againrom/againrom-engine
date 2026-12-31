package game

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// otherCreatureName is the second game's Units row the tests import: a
// creature the first game does not have, at a face past the first game's
// four colour tables.
const otherCreatureName = "Wolf.5"

// otherGameAssets is the install of the other game beside AGAINROM_ASSETS:
// AGAINROM_SECOND_ASSETS, else the sibling folder rom2-<language> of a first
// game or <language> of a second. It skips when there is none.
func otherGameAssets(t *testing.T, root string) string {
	t.Helper()
	other := os.Getenv("AGAINROM_SECOND_ASSETS")
	if base := filepath.Base(root); other == "" && strings.HasPrefix(base, "rom2-") {
		other = filepath.Join(filepath.Dir(root), strings.TrimPrefix(base, "rom2-"))
	} else if other == "" {
		other = filepath.Join(filepath.Dir(root), "rom2-"+base)
	}
	if !InspectInstall(other).Valid() {
		t.Skipf("no install of the second game at %s", other)
	}
	return other
}

// otherCreatureDraft is a first-game mod open in the editor over the install
// with the second game's folder set: mission 20 on a copy of its own map. It
// answers the edits, the mod folder and the second game's.
func otherCreatureDraft(t *testing.T) (s *mapInspectionEdits, dir, other string) {
	t.Helper()
	firstgame.SkipOnSecondGame(t)
	x := installedInspector(t)
	root := x.archives.Root
	other = otherGameAssets(t, root)
	lang := modrt.LanguageFor(BaseID(InspectInstall(root)))
	raw, err := x.archives.Containers.ReadFile("scenario/20.alm")
	if err != nil {
		t.Fatal(err)
	}
	dir = writeEditorMod(t, t.TempDir(), treeModMissions)
	writeTestPlayInput(t, filepath.Join(dir, "maps", lang, "map.alm"), raw)
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(newMapSource(32, 32)); err != nil {
		t.Fatal(err)
	}
	s = firstModMapEdits(t, openInW(t, e.Document().Edits.(*mapInspectionEdits), dir))
	pageStep(t, s, "package", secondGameKey, other)
	return s, dir, other
}

// otherCreatureMod is that mod with the second game's row otherCreatureName
// placed on the map as a player's unit and the mod saved. It answers the mod
// folder, the placed cell and the inspector it was made in.
func otherCreatureMod(t *testing.T) (string, image.Point, *mapInspectionEdits) {
	t.Helper()
	s, dir, other := otherCreatureDraft(t)
	x := s.inspector
	step := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity")
	head := plainText(x.word("editor.unit.groups.othergame"))
	g := slices.IndexFunc(step.Groups, func(g ui.InspectionChoiceGroup) bool { return g.Head == head })
	if g < 0 || len(step.Groups[g].Values) == 0 {
		t.Fatalf("the Units palette has no group %q: %+v", head, step.Groups)
	}
	var value int64
	for _, c := range step.Choices {
		if c.Label == otherCreatureName && slices.Contains(step.Groups[g].Values, c.Value) {
			value = c.Value
		}
	}
	if value == 0 {
		t.Fatalf("the other game's group lists no %s", otherCreatureName)
	}
	otherCreatureNote(t, s, other, len(step.Groups[g].Values))
	if pic := s.NewRecordPreview(ui.KindUnit, "identity", value); pic == nil || pic.Bounds().Empty() {
		t.Fatalf("%s has no palette picture", otherCreatureName)
	}
	view, err := s.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	units := len(view.Units)
	var cell image.Point
	placed, last := false, error(nil)
	for y := 20; y < 60 && !placed; y++ {
		for x := 20; x < 60 && !placed; x++ {
			cell = image.Pt(x, y)
			_, last = s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindUnit, HasCell: true, Cell: cell,
				Values: []ui.InspectionFieldValue{{Key: "identity", Value: value}}})
			placed = last == nil
		}
	}
	if !placed {
		t.Fatalf("no cell took %s: %v", otherCreatureName, last)
	}
	if _, err := s.SetFields(ui.KindUnit, units, []ui.InspectionFieldValue{{Key: "owner", Value: 1}}); err != nil {
		t.Fatal(err)
	}
	// A second placement reuses the row.
	if _, err := s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindUnit, HasCell: true, Cell: cell.Add(image.Pt(0, 2)),
		Values: []ui.InspectionFieldValue{{Key: "identity", Value: value}}}); err != nil {
		t.Fatal(err)
	}
	rows, err := mod.ParseCreatures("ambush", mod.CreaturesFile, s.workspace.Project.Files[mod.CreaturesFile])
	if err != nil || len(rows.Creatures) != 1 {
		t.Fatalf("the placements wrote %+v, %v", rows, err)
	}
	r := rows.Creatures[0]
	if r.Name != otherCreatureName || !strings.HasPrefix(r.Origin, "second-game:") || r.Face != 1 || len(r.Class) == 0 || len(r.Stats) != s.unitRowWidth() {
		t.Fatalf("the written row %+v", r)
	}
	files := s.workspace.Project.Files
	for _, rel := range append([]string{r.Sheet, r.InfoPicture, filepath.ToSlash(filepath.Join(filepath.Dir(r.Sheet), mod.CreaturePaletteName(1)))}, r.Sounds...) {
		if rel != "" && len(files[rel]) == 0 {
			t.Fatalf("the placement copied no %s", rel)
		}
	}
	if !slices.ContainsFunc(r.Sounds, func(s string) bool { return s != "" }) {
		t.Fatalf("the row carries no sound: %v", r.Sounds)
	}
	if again := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity"); slices.ContainsFunc(again.Groups, func(g ui.InspectionChoiceGroup) bool {
		return g.Head != head && slices.ContainsFunc(g.Values, func(v int64) bool {
			id, ok := s.inspector.identityOf(v)
			return ok && id.Kind == mapload.UnitCreature && s.inspector.table.Units.EntryName(id.Row) == otherCreatureName
		})
	}) {
		t.Fatal("the written row lists outside the other game's group")
	}
	saveOpenMod(t, s)
	return dir, cell, s
}

// otherCreatureNote checks that the mod page's Сведения line on the other
// game's folder counts the creatures the Units palette offers.
func otherCreatureNote(t *testing.T, s *mapInspectionEdits, other string, creatures int) {
	t.Helper()
	x := s.inspector
	structures, objects := s.otherGameCounts()
	want := plainText(fmt.Sprintf(x.word("editor.mod.second-game.added"), x.baseName(InspectInstall(other).BaseID()), structures, objects, creatures))
	if note := pageField(t, s, "package", secondGameKey+".info"); len(note.Lines) != 1 || note.Lines[0].Text != want {
		t.Fatalf("the Сведения line %+v, want %q", note.Lines, want)
	}
}

// otherSecondGameMod checks a second-game mod with the first game's folder
// set: its map places a creature by a server id a written row does not carry,
// so the Units palette offers no creature of the first game and the Сведения
// line counts none.
func otherSecondGameMod(t *testing.T, x *MapInspector) {
	t.Helper()
	other := otherGameAssets(t, x.archives.Root)
	dir := writeEditorMod(t, t.TempDir(), "")
	manifest := filepath.Join(dir, "mod.toml")
	b, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(strings.Replace(string(b), `applies-to = ["rom1"]`, `applies-to = ["rom2"]`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(newMapSource(32, 32)); err != nil {
		t.Fatal(err)
	}
	s := openInW(t, e.Document().Edits.(*mapInspectionEdits), dir)
	pageStep(t, s, "package", secondGameKey, other)
	head := plainText(x.word("editor.unit.groups.othergame"))
	step := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity")
	if slices.ContainsFunc(step.Groups, func(g ui.InspectionChoiceGroup) bool { return g.Head == head }) {
		t.Fatalf("a second-game mod lists the group %q", head)
	}
	otherCreatureNote(t, s, other, 0)
}

// otherCreatureFront is a front end over the install with the mod at dir
// applied, as the game's launch applies it.
func otherCreatureFront(t *testing.T, dir string) *FrontEnd {
	t.Helper()
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(entries, BaseID(InspectInstall(os.Getenv("AGAINROM_ASSETS"))), nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetMods(res.Rules, res.Set, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SetModData(res.Data); err != nil {
		t.Fatal(err)
	}
	return f
}

// A first-game mod with the second game's folder set lists the second game's
// creatures in a group of their own with their pictures; placing one writes
// the mod's creature row and copies its sheet, colour table, portrait and
// sounds once, and a second placement reuses the row. The saved mod opens
// with the second game's folder gone: the creature lists with its picture,
// and the game's launch draws it, sounds it and finds its Units row. The
// Сведения line counts the creatures the palette offers: none on a
// second-game mod.
func TestPlacingAnOtherGamesCreatureWritesItsModRowAndTheModKeepsItWithoutThatGame(t *testing.T) {
	if root := os.Getenv("AGAINROM_ASSETS"); root != "" && strings.HasPrefix(InspectInstall(root).BaseID(), "rom2") {
		otherSecondGameMod(t, installedInspector(t))
		return
	}
	dir, _, _ := otherCreatureMod(t)
	moved := filepath.Join(t.TempDir(), "ambush")
	if err := os.CopyFS(moved, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(moved, "mod.toml")
	b, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, secondGameKey) {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(manifest, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	// The mod's word for the creature, which every card shows.
	const word = "Probe Beast"
	texts := filepath.Join(moved, "text", "en", "strings.toml")
	held, err := os.ReadFile(texts)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(texts), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(texts, fmt.Appendf(held, "\n%q = %q\n", otherCreatureName, word), 0o644); err != nil {
		t.Fatal(err)
	}

	x := installedInspector(t)
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(newMapSource(32, 32)); err != nil {
		t.Fatal(err)
	}
	s := openInW(t, e.Document().Edits.(*mapInspectionEdits), moved)
	step := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity")
	var value int64
	for _, c := range step.Choices {
		if id, ok := x.identityOf(c.Value); ok && id.Kind == mapload.UnitCreature && x.table.Units.EntryName(id.Row) == otherCreatureName {
			value = c.Value
			if !strings.Contains(c.Label, word) || !strings.Contains(c.Also, otherCreatureName) {
				t.Errorf("the palette lists %q, found by %q, want the mod's word found by the key too", c.Label, c.Also)
			}
		}
	}
	rows, err2 := s.heldRows(nil, s.characterNames, mod.CreaturesFile)
	if err2 != nil || len(rows.Creatures.Creatures) != 1 || !strings.HasPrefix(creatureHead(rows.Creatures.Creatures[0]), word+" (") {
		t.Errorf("the mod's list of creatures: %+v, %v", rows.Creatures.Creatures, err2)
	}
	if value == 0 || s.NewRecordPreview(ui.KindUnit, "identity", value) == nil {
		t.Fatalf("the mod opened without the second game lists no %s with its picture", otherCreatureName)
	}

	f := otherCreatureFront(t, moved)
	row := -1
	for i := f.Table.Units.Len() - 1; i >= 0; i-- {
		if f.Table.Units.EntryName(i) == otherCreatureName {
			row = i
			break
		}
	}
	typeID, face, ok := data.UnitKeyPair(f.Table.Units.EntryParams(row))
	if row < 0 || !ok || face != 1 {
		t.Fatalf("the launch's Units table has no row %s", otherCreatureName)
	}
	if names := f.Words.UnitNames; int(typeID) >= len(names) || names[typeID] != word {
		t.Errorf("the card's name line of class %d is not the mod's word", typeID)
	}
	class := f.Units.Classes[typeID]
	if class == nil || len(class.TierFrames(1)) != len(class.Frames) || class.Corpse != class || class.Portrait == "" {
		t.Fatalf("the launch draws class %d as %+v", typeID, class)
	}
	if classPortrait(f.Archives.Containers, class, 1, map[string]*image.RGBA{}) == nil {
		t.Fatal("the creature's portrait does not load")
	}
	sound := f.SoundClasses[typeID]
	played := 0
	for _, slot := range sound.Slots {
		if slot != 0 {
			if _, ok := f.SoundBank.Sample(int(slot)); !ok {
				t.Fatalf("sound slot %d does not decode", slot)
			}
			played++
		}
	}
	if played == 0 {
		t.Fatal("the creature has no sound")
	}
	if _, err := data.NewUnitDef(otherCreatureName, f.Table.Units.EntryParams(row)); err != nil {
		t.Fatal(err)
	}
}

// The placed creature plays in the mod's mission: it takes its Units row,
// walks where its owner sends it, and a SAVE and LOAD in the modded game
// keep it where it stands with its class, type and health, and it walks on.
func TestAnOtherGamesCreatureOfAModPlaysAndSurvivesSaveAndLoad(t *testing.T) {
	dir, _, _ := otherCreatureMod(t)
	f := otherCreatureFront(t, dir)
	app := f.App("other game creature")
	app.Layout(1024, 768)
	party := f.ChargenParty(ui.ChargenResult{Name: "Guest", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := app.OpenMission(f.MissionOpenerWith(20, party)); err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 16 && f.live.mission.open; k++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	first := firstFreeCreatureID(releaseFront(t).Units, releaseFront(t).Table.Units)
	var wolf sim.Entity
	for _, e := range f.live.world.Entities() {
		if int(e.TypeID) >= first && e.Owner == sim.SelfSlot && e.Alive() {
			wolf = e
			break
		}
	}
	if wolf.ID == 0 {
		t.Fatalf("mission 20 holds no placed %s of the player", otherCreatureName)
	}
	def, err := data.NewUnitDef(otherCreatureName, f.Table.Units.EntryParams(func() int {
		for i := f.Table.Units.Len() - 1; i >= 0; i-- {
			if typeID, _, ok := data.UnitKeyPair(f.Table.Units.EntryParams(i)); ok && typeID == wolf.TypeID {
				return i
			}
		}
		return 0
	}()))
	if err != nil || wolf.MaxHP != def.HealthMax {
		t.Fatalf("the creature has %d health, its row %d (%v)", wolf.MaxHP, def.HealthMax, err)
	}
	walk := func(x *FrontEnd, to sim.CellPoint) sim.Entity {
		t.Helper()
		x.live.pending = append(x.live.pending, sim.MoveTo(wolf.ID, to))
		for i := 0; i < 200; i++ {
			x.live.tick()
		}
		return releaseEntity(t, x.live, wolf.ID)
	}
	moved := walk(f, sim.CellPoint{X: wolf.X - 3, Y: wolf.Y})
	if moved.X == wolf.X && moved.Y == wolf.Y {
		t.Fatalf("the creature stands at (%d,%d) after its order", moved.X, moved.Y)
	}
	store := SaveStore{Dir: t.TempDir()}
	name, _ := deadPatrolSave(t, f, store)
	g := otherCreatureFront(t, dir)
	_, _, load := g.SaveSeams(store, OriginalStore{}, nil)
	open, town, err := load(localOriginalSaveToken(name))
	if err != nil || town {
		t.Fatalf("LOAD of %s: town=%t %v", name, town, err)
	}
	if err := g.App("other game creature reload").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	back := releaseEntity(t, g.live, wolf.ID)
	if back.TypeID != moved.TypeID || back.Class != moved.Class || back.X != moved.X || back.Y != moved.Y || back.HP != moved.HP {
		t.Fatalf("LOAD has the creature %+v, SAVE had %+v", back, moved)
	}
	if again := walk(g, sim.CellPoint{X: moved.X + 2, Y: moved.Y}); again.X == back.X && again.Y == back.Y {
		t.Fatal("the loaded creature does not walk")
	}
}
