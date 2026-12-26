package game

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// DIV-748
func TestASaveWithWornThingsThatHaveNoPlaceLoadsThemIntoThePack(t *testing.T) {
	// loadOne loads dir's game0001.sav through the app and answers the rows of
	// the notice window, or the message line where the app has no window.
	loadOne := func(t *testing.T, f *FrontEnd, dir string) (*ui.App, SaveStore, []string) {
		t.Helper()
		app := f.App("worn-pack")
		app.SetWords(ui.AuthoredWords(), loadNoticeFont(), nil)
		app.Layout(1024, 768)
		store := SaveStore{Dir: t.TempDir()}
		save, list, load := f.SaveSeams(store, OriginalStore{Dir: dir}, nil)
		app.SetSaveSeams(save, list, load)
		label := ""
		for _, row := range list() {
			if row.Name == "game0001.sav" || row.Name == localOriginalSaveToken("game0001.sav") {
				label = row.Label
			}
		}
		if err := headlessOpenLoad(app); err != nil {
			t.Fatal(err)
		}
		if err := app.HeadlessActivate(label); err != nil {
			t.Fatal(err)
		}
		var said []string
		if window, open := app.HeadlessModMismatch(); open {
			said = append([]string{window.Title}, window.Rows...)
			if err := app.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
		} else if m := app.HeadlessMessage(); m != "" {
			said = []string{m}
		}
		if app.Screen() != ui.ScreenMap || f.live == nil {
			t.Fatalf("load stayed at %s: %s", app.Screen(), app.HeadlessMessage())
		}
		return app, store, said
	}
	// pageSave saves what loadOne opened through the save page.
	pageSave := func(t *testing.T, f *FrontEnd, app *ui.App, store SaveStore) []byte {
		t.Helper()
		if err := app.HeadlessKey("escape"); err != nil {
			t.Fatal(err)
		}
		if err := app.HeadlessGameMenuAction("save"); err != nil {
			t.Fatal(err)
		}
		entries, err := store.List()
		if err != nil || len(entries) != 1 {
			t.Fatalf("SAVE: %v %v: %s", entries, err, app.HeadlessMessage())
		}
		raw, err := os.ReadFile(filepath.Join(store.Dir, entries[0].Name))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(t *testing.T, raw []byte) string {
		t.Helper()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	// again loads raw in a fresh program: the same state, and no notice.
	again := func(t *testing.T, fresh *FrontEnd, was *sim.World, raw []byte) {
		t.Helper()
		_, _, said := loadOne(t, fresh, write(t, raw))
		// Every actor holds the same things, worn and packed.
		for _, e := range was.Entities() {
			worn, _ := was.EquippedItems(e.ID)
			pack, _ := was.CarriedStacks(e.ID)
			wornNow, _ := fresh.live.world.EquippedItems(e.ID)
			packNow, _ := fresh.live.world.CarriedStacks(e.ID)
			if !reflect.DeepEqual(worn, wornNow) || !reflect.DeepEqual(pack, packNow) {
				t.Fatalf("actor %d holds %+v %+v after SAVE, held %+v %+v", e.ID, wornNow, packNow, worn, pack)
			}
		}
		if strings.Contains(strings.Join(said, "\n"), "found no place") {
			t.Fatalf("second LOAD spoke again: %q", said)
		}
	}

	// Owner 1 is the player's side, owner 2 is not: his things move unnamed.
	for name, owner := range map[string]uint32{"first game": 1, "first game, another side": 2} {
		t.Run(name, func(t *testing.T) {
			piece := func(class string, code, count uint16) *holdingFixtureItem {
				return &holdingFixtureItem{class: class, code: code, count: count, kind: 1, price: 7, weight: 6,
					effects: []sim.ItemEffect{{Kind: 8, Mode: 1, Operand: 0x03c00064}}}
			}
			holdings := &holdingFixture{humanoid: true, shield: piece("Armor", 0x0201, 1)}
			holdings.worn[0] = piece("Armor", 0x0302, 1)
			holdings.worn[5] = piece("Armor", 0x0605, 3)
			actor := &poolFixtureActor{mapID: 91, cell: 0x0605, hp: 7, maxHP: 31, holdings: holdings}
			front := func() *FrontEnd { return currentPoolFixtureFrontOwned(t, owner, 91) }
			f := front()
			// The player's side is the first Player record.
			players := []*poolFixturePlayer{{}, {groups: [][]*poolFixtureActor{{actor}}}}
			if owner == 1 {
				players = []*poolFixturePlayer{{groups: [][]*poolFixtureActor{{actor}}}, {}}
			}
			app, store, said := loadOne(t, f, write(t, savedContainer(poolFixtureBody(players, nil))))
			e := poolEntity(t, f.live.world, 91)
			worn, _ := f.live.world.EquippedItems(e.ID)
			carried, _ := f.live.world.CarriedStacks(e.ID)
			if worn[0].Code != 0 || worn[1].Code != 0 || worn[5].Code != 0x0605 {
				t.Fatalf("worn %+v", worn)
			}
			for code, count := range map[uint16]uint32{0x0201: 1, 0x0302: 1, 0x0605: 2} {
				i := slices.IndexFunc(carried, func(s sim.ItemStack) bool { return s.Code == code })
				if i < 0 || carried[i].Count != count || len(carried[i].Effects) != 1 {
					t.Fatalf("code %#x count %d is not in the pack: %+v", code, count, carried)
				}
			}
			text := strings.Join(said, "\n")
			if owner == 1 && (strings.Count(text, "found no place") != 3 || !strings.Contains(text, " x2")) {
				t.Fatalf("notice %q", said)
			}
			if owner != 1 && strings.Contains(text, "found no place") {
				t.Fatalf("another side's things were named: %q", said)
			}
			was := f.live.world
			fresh := front()
			again(t, fresh, was, pageSave(t, f, app, store))
			assertCurrentWorldEqual(t, was, fresh.live.world, "second LOAD")
		})
	}

	t.Run("second game", func(t *testing.T) {
		content := secondMissionEventContent()
		_, _, raw := startSecondMissionFixture(t, content)
		changed := false
		raw = editSecondRecordsOnly(t, raw, func(doc *sav.DocumentData) {
			for i := range doc.Objects {
				o := &doc.Objects[i]
				if changed || o.Class != "Armor" {
					continue
				}
				for k := range o.Values {
					if o.Values[k].Name == "F42" {
						o.Values[k].Value, changed = 3, true
					}
				}
			}
		})
		if !changed {
			t.Fatal("the fixture record holds no armour")
		}
		front := func() *FrontEnd {
			f := secondMissionFrontOf(t, content)
			secondMageItems(f)
			secondBuildingCellTable(f)
			return f
		}
		f := front()
		app, _, said := loadOne(t, f, write(t, raw))
		if text := strings.Join(said, "\n"); !strings.Contains(text, " x2") || !strings.Contains(text, "found no place") {
			t.Fatalf("notice %q", said)
		}
		was := f.live.world
		again(t, front(), was, secondPageSave(t, f, app))
	})

	// The hero of a save of our own wears a potion in the shield place.
	t.Run("second game, a save of ours", func(t *testing.T) {
		content := secondMissionEventContent()
		potion := secondBagPotion.Clone()
		potion.Weight, potion.WeightPresent = 3, true
		front := func(f *FrontEnd) *FrontEnd {
			secondMageItems(f)
			secondBuildingCellTable(f)
			return f
		}
		f, app, screen, _ := secondBagFrontOf(t, []sim.ItemInstance{potion, secondBagArmour}, content)
		front(f)
		secondBagEnter(t, f, app, screen)
		hero := f.live.world.Entities()[slices.IndexFunc(f.live.world.Entities(), func(e sim.Entity) bool {
			pack, _ := f.live.world.CarriedStacks(e.ID)
			return slices.ContainsFunc(pack, func(s sim.ItemStack) bool { return s.Code == potion.Code })
		})]
		of := func(w *sim.World) (sim.ItemInstance, []sim.ItemStack) {
			worn, _ := w.EquippedItems(hero.ID)
			pack, _ := w.CarriedStacks(hero.ID)
			return worn[1], pack
		}
		_, pack := of(f.live.world)
		at := slices.IndexFunc(pack, func(s sim.ItemStack) bool { return s.Code == potion.Code })
		sim.Step(f.live.world, []sim.Command{sim.Equip(hero.ID, sim.ItemSlot(at), 2)})
		shield, left := of(f.live.world)
		if shield.Code != potion.Code {
			t.Fatalf("shield place holds %+v", shield)
		}
		raw := secondPageSave(t, f, app)
		f = front(secondMissionFrontOf(t, content))
		app, _, said := loadOne(t, f, write(t, raw))
		if text := strings.Join(said, "\n"); !strings.Contains(text, "found no place") {
			t.Fatalf("notice %q", said)
		}
		shield, pack = of(f.live.world)
		if !shield.Empty() || len(pack) != len(left)+1 || pack[len(left)].Code != potion.Code || pack[len(left)].Count != 1 {
			t.Fatalf("shield place %+v, pack %+v, had %+v", shield, pack, left)
		}
		again(t, front(secondMissionFrontOf(t, content)), f.live.world, secondPageSave(t, f, app))
	})
}
