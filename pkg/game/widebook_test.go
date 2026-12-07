package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// wideBookMod is a mod read by the mod reader that gives game's book 28
// positions and puts spell id at the last one, the bottom row's 14th column.
func wideBookMod(t *testing.T, g rules.SpellGame, id uint16) mod.SpellData {
	t.Helper()
	src := "[global]\nbook_size = 28\n\n[[spell]]\ntarget = \"" + rules.SpellProfile(g)[id-1].Name + "\"\nbook_position = 28\n"
	d, err := mod.ParseSpells("wide", mod.SpellsFile, []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// wideBookTable names the fixture table's spells after game g's profile and
// loads the wide book mod with spell id through the front end.
func wideBookTable(t *testing.T, g rules.SpellGame, id uint16) func(*FrontEnd) {
	return func(f *FrontEnd) {
		rows := slices.Clone(f.Table.Spells.(dbCollection))
		for i := 1; i < len(rows) && i <= len(rules.SpellProfile(g)); i++ {
			rows[i].name = strings.ReplaceAll(rules.SpellProfile(g)[i-1].Name, "_", " ")
		}
		f.Table.Spells = rows
		if err := f.SetModSpells(wideBookMod(t, g, id)); err != nil {
			t.Fatal(err)
		}
	}
}

// wideBookState is the window point of the moved spell's cell, the current
// spell, whether it is armed and the quick-key slots.
type wideBookState struct {
	x, y    int
	current uint32
	armed   bool
	slots   ui.ShortcutSlots
}

// wideBookCaster is the fixture's caster: the first game's mage of map id
// 91, the second game's hero.
func wideBookCaster(t *testing.T, f *FrontEnd) uint32 {
	t.Helper()
	if f.live.world.SpellGame() == rules.SpellGameSecond {
		return uint32(secondMissionActor(t, f.live.world).ID)
	}
	return uint32(poolEntity(t, f.live.world, 91).ID)
}

// wideBookShow selects the caster and opens the book.
func wideBookShow(t *testing.T, f *FrontEnd, a *ui.App, id uint16) wideBookState {
	t.Helper()
	if !f.live.view.SelectUnit(wideBookCaster(t, f)) {
		t.Fatal("the caster is not selectable")
	}
	f.live.push()
	if _, _, err := a.HeadlessSpellPoint(uint32(id)); err != nil {
		loadedSpellKey(t, a, "book")
	}
	x, y, err := a.HeadlessSpellPoint(uint32(id))
	if err != nil {
		t.Fatal(err)
	}
	slots, current, armed := f.live.view.QuickSpellState()
	return wideBookState{x, y, current, armed, slots}
}

// wideBookPlay presses the moved spell's cell and binds it to a quick key.
func wideBookPlay(t *testing.T, f *FrontEnd, a *ui.App, id uint16) wideBookState {
	t.Helper()
	// At 1024x768 the 864-pixel band centres a 556-pixel atlas at x 154; the
	// 14th column's centre is 154+6+13*38+18. Twelve columns end at x 654.
	const lastColumnX = 672
	at := wideBookShow(t, f, a, id)
	if at.x != lastColumnX {
		t.Fatalf("spell %d at position 28 stands at x %d, want the 14th column's %d", id, at.x, lastColumnX)
	}
	loadedSpellTap(t, a, at.x, at.y, "press", "release")
	loadedSpellKey(t, a, "ctrl-f5")
	played := wideBookShow(t, f, a, id)
	if played.current != uint32(id) || !played.armed || !slices.ContainsFunc(played.slots[:], func(s ui.Shortcut) bool { return s.Spell == uint32(id) }) {
		t.Fatalf("after the press and ctrl-f5: %+v", played)
	}
	return played
}

// A mod's 28-position book plays its last cell: the bar has 14 columns,
// the press on position 28 arms its spell, a quick key binds it, and the
// save written then loads to the same cell, arm and key.
func TestAModBookOf28PositionsPlaysItsLastCellThroughSaveInTheFirstGame(t *testing.T) {
	const id = 6 // the fixture mage knows 6 and 26
	with := wideBookTable(t, rules.SpellGameFirst, id)
	f, a := loadedSpellOpen(t, loadedSpellSave(), with)
	before := wideBookPlay(t, f, a, id)
	snapshot, label, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(snapshot, label)
	if err != nil {
		t.Fatal(err)
	}
	g, b := loadedSpellOpen(t, raw, with)
	if after := wideBookShow(t, g, b, id); after != before {
		t.Fatalf("after LOAD %+v, before SAVE %+v", after, before)
	}
}

func TestAModBookOf28PositionsPlaysItsLastCellThroughSaveInTheSecondGame(t *testing.T) {
	const id = 24 // the fixture hero knows 24 and 27
	c := secondMissionContent{font: true, with: wideBookTable(t, rules.SpellGameSecond, id)}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), secondMissionFile(secondMissionFixtureHero(), secondMissionStore(4, 0, -1)), 0o600); err != nil {
		t.Fatal(err)
	}
	f, a := secondMissionLoadOf(t, c, dir, "game0001.sav")
	if f.live.world.SpellGame() != rules.SpellGameSecond {
		t.Fatal("the fixture does not play the second game")
	}
	before := wideBookPlay(t, f, a, id)
	save, _, _ := f.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
	if _, err := save(true); err != nil {
		t.Fatal(err)
	}
	entries, err := secondSaveFiles(dir, "game0001.sav")
	if err != nil || len(entries) != 1 {
		t.Fatalf("saves %v: %v", entries, err)
	}
	g, b := secondMissionLoadOf(t, c, dir, entries[0].Name)
	if after := wideBookShow(t, g, b, id); after != before {
		t.Fatalf("after LOAD %+v, before SAVE %+v", after, before)
	}
}
