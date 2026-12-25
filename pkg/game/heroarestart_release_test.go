package game

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// restartedHero is the installed game started anew over the character folder
// dir, with its only hero on the first network map that takes him.
func restartedHero(t *testing.T, dir string) (*FrontEnd, *ui.App) {
	t.Helper()
	f := guestFront(t, t.TempDir())
	app := f.App("restart")
	app.Layout(1024, 768)
	files := f.characterFiles(CharacterStore{Dir: dir, Now: sessionNow})
	rows, left := files.List()
	if len(rows) != 1 || left != "" {
		t.Fatalf("the hero list holds %v, %q", rows, left)
	}
	for _, m := range files.Maps(rows[0].Name) {
		if open, err := files.Enter(rows[0].Name, m.Source); err == nil {
			if err := app.OpenMission(open); err != nil {
				t.Fatal(err)
			}
			return f, app
		}
	}
	t.Fatal("no network map takes the hero")
	return nil, nil
}

// wholeHero is all a network hero earns and owns.
func wholeHero(t *testing.T, f *FrontEnd) (sim.Entity, []sim.ItemInstance, [sim.EquipSlots]sim.ItemInstance) {
	t.Helper()
	w, id := f.live.world, f.live.mission.ids[0]
	e, _ := w.Entity(id)
	items, _ := w.CarriedItems(id)
	worn, _ := w.EquippedItems(id)
	for _, list := range [][]sim.ItemInstance{items, worn[:]} {
		for i := range list {
			// A loaded item states its weight; the word is no fact of the item.
			list[i].ObjectID, list[i].LoadedWord = 0, 0
		}
	}
	return e, recorded(items), [sim.EquipSlots]sim.ItemInstance(recorded(worn[:]))
}

// A new mage of the installed game reads books on a network map and leaves by
// the menu; a new process starts him with the spells he learned, his
// experience, statistics, money and things. So does one after a program that
// ended while he lay dead, but for the things in his sack, and one after he left
// with a thing only the extended file holds.
func TestReleaseNetworkHeroIsWholeAfterARestart(t *testing.T) {
	f := guestFront(t, t.TempDir())
	dir := filepath.Join(t.TempDir(), "characters")
	if _, err := f.storeCharacter(CharacterStore{Dir: dir}, ui.ChargenResult{Name: "Learner", Choices: []int{0, 1, 1}, Stats: []int{18, 24, 31, 27}}); err != nil {
		t.Fatal(err)
	}
	f, app := restartedHero(t, dir)
	start, _, _ := wholeHero(t, f)
	learned := 0
	for spell := uint16(1); spell < 30 && learned < 4; spell++ {
		if start.KnownSpells&(1<<spell) != 0 {
			continue
		}
		book := mapload.ItemInstanceFromCode(0x0e17, f.Table)
		book.Kind, book.Effects = 5, []sim.ItemEffect{{Kind: 42, Operand: uint32(spell)}}
		if !f.live.world.CheatAddItem(start.ID, sim.StackItem(book, 1)) {
			t.Fatal("a book was refused")
		}
		stacks, _ := f.live.world.CarriedStacks(start.ID)
		f.live.enqueueEquip(len(stacks) - 1)
		f.live.tick()
		if e, _, _ := wholeHero(t, f); e.KnownSpells&(1<<spell) != 0 {
			learned++
		}
	}
	if learned != 4 {
		t.Fatalf("the hero read %d books", learned)
	}
	if !f.live.world.CheatAddGold(f.live.localSlot, 250) {
		t.Fatal("the gold was refused")
	}
	leave := func() { sessionExit(t, f, app) }
	for _, end := range []struct {
		name  string
		leave func()
		file  string
	}{
		{"left", leave, f.files().characters.ext},
		{"fallen", func() { returnFall(t, f, f.live.mission.ids[0]) }, f.files().characters.ext},
		{"extended", func() {
			charm := mapload.ItemInstanceFromCode(eqSwordCode, f.Table)
			charm.Effects = []sim.ItemEffect{{Kind: shopstock.CastKind, Operand: shopstock.PackCast(shopstock.CastOnStruck(8), 40)}}
			if !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(charm, 1)) {
				t.Fatal("the charm was refused")
			}
			leave()
		}, f.files().characters.extended()},
	} {
		before, items, worn := wholeHero(t, f)
		purse := f.live.world.Purse(f.live.localSlot)
		end.leave()
		entries, err := os.ReadDir(filepath.Join(dir, f.files().characters.dir))
		if err != nil || len(entries) != 1 || filepath.Ext(entries[0].Name()) != end.file {
			t.Fatalf("%s: the folder holds %v, %v; want one %s", end.name, entries, err, end.file)
		}
		f, app = restartedHero(t, dir)
		after, backItems, backWorn := wholeHero(t, f)
		if after.KnownSpells != before.KnownSpells || after.SkillXP != before.SkillXP || after.Skill != before.Skill || after.MaxHP != before.MaxHP && end.name != "fallen" ||
			after.Mind != before.Mind || after.Spirit != before.Spirit || f.live.world.Purse(f.live.localSlot) != purse {
			t.Errorf("%s: the hero came back knowing %#x with %d gold as %+v, want %#x, %d and %+v",
				end.name, after.KnownSpells, f.live.world.Purse(f.live.localSlot), after, before.KnownSpells, purse, before)
		}
		if end.name == "left" && (len(backItems) != len(items) || len(items) != 0 && !reflect.DeepEqual(backItems, items) || !reflect.DeepEqual(backWorn, worn)) {
			t.Errorf("the hero came back with %+v and %+v, want %+v and %+v", backItems, backWorn, items, worn)
		}
		if end.name == "extended" && len(backItems) != len(items)+1 {
			t.Errorf("the hero came back with %+v and no charm", backItems)
		}
	}
}
