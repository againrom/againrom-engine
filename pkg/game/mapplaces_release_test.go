package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// placesNear is an open cell beside the structure s of w for each of two
// heroes.
func placesNear(s sim.Structure) []mapload.Cell {
	return []mapload.Cell{{X: s.Col + 1, Y: s.Row + int32(s.Height)}, {X: s.Col, Y: s.Row + int32(s.Height)}}
}

// On the install's own multiplayer maps the use of a saving place writes the
// hero with what he carries, and two heroes buy in one visit of a Shop, each
// into his own pack.
func TestReleaseMapPlacesSaveTheHeroAndSellToTwo(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	c := sessionCases()[0]
	saved, sold := 0, 0
	for _, kinds := range [][]uint16{{66}, {34, 35}} {
		probe := releaseFront(t)
		maps, _ := MultiplayerMaps(probe.Maps, probe.files().multiplayerMaps)
		for _, m := range maps {
			f := releaseFront(t)
			f.SetDeterministicFrames(true)
			dir := filepath.Join(t.TempDir(), "characters")
			path := filepath.Join(dir, c.dir, c.file)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, c.record(t), 0o600); err != nil {
				t.Fatal(err)
			}
			enter := func(cells ...mapload.Cell) (*ui.App, []sim.EntityID) {
				app := f.App("places")
				app.Layout(640, 480)
				f.townUI = f.TownScreen().(*townScreen)
				app.SetTown(f.townUI)
				_, ids := placesEnter(t, f, app, dir, c.file, m.Source, cells...)
				return app, ids
			}
			enter()
			structures := f.live.world.Structures()
			k := slices.IndexFunc(structures, func(s sim.Structure) bool { return slices.Contains(kinds, s.Kind) })
			if k < 0 {
				t.Logf("%s: no structure of kinds %v", m.Source, kinds)
				continue
			}
			place := structures[k]
			app, ids := enter(placesNear(place)...)
			w := f.live.world
			if !w.CheatAddItem(ids[0], sim.StackItem(sim.PlainItem(0x0e01), 3)) || !w.CheatAddGold(sessionSeat, 500000) {
				t.Fatal("the fixture was refused")
			}
			f.live.useStructure(uint32(ids[0]), uint32(place.ID))
			if place.Kind == 66 {
				// The entry has posted the line once; the inn posts it again.
				line := f.live.view.Words().SaveAcknowledgement
				placesStep(t, app, "saved line on "+m.Source, func() bool {
					n := 0
					for _, l := range f.live.view.MessageLines() {
						if l.Text == line {
							n++
						}
					}
					return line != "" && n >= 2
				})
				got, err := f.readStoredCharacter(CharacterStore{Dir: dir}, firstCharacterFiles, c.file)
				if err != nil || got.items == nil || got.purse != w.Balance(sessionSeat) {
					t.Fatalf("%s: the file holds %+v, %v", m.Source, got, err)
				}
				var in, have []uint16
				for _, s := range got.items.carried {
					in = append(in, s.Code, uint16(s.Count))
				}
				stacks, _ := w.CarriedStacks(ids[0])
				for _, s := range stacks {
					have = append(have, s.Code, uint16(s.Count))
				}
				if !slices.Equal(in, have) || len(have) == 0 {
					t.Fatalf("%s: the file's hero carries %x, the map's %x", m.Source, in, have)
				}
				saved++
				t.Logf("%s: kind %d at %d,%d saved a hero carrying %x and %d gold, line %q", m.Source, place.Kind, place.Col, place.Row, in, got.purse, line)
				continue
			}
			s := f.townUI
			placesStep(t, app, "Shop page on "+m.Source, s.MissionShopOpen)
			var bought [2]uint16
			for i, id := range ids {
				if i > 0 {
					s.click(ui.ShopControlPickerNext, 0)
				}
				if s.visit.shown() != id || !s.visit.trades(id) {
					t.Fatalf("%s: the page shows %d, want %d near the Shop", m.Source, s.visit.shown(), id)
				}
				shelf := slices.IndexFunc(s.deal().shelves[:], func(items []ShopItem) bool { return len(items) > 0 })
				if shelf < 0 {
					t.Fatalf("%s: the Shop has no goods", m.Source)
				}
				rack := slices.IndexFunc(s.rack()[:], func(r shopRack) bool { return r.stocked && r.shelf == ShopShelf(shelf) })
				s.click(ui.ShopControlShelfPick, rack)
				before := placesPack(t, f, id)
				// A bought-out good keeps its shelf cell, empty.
				_, goods := s.shelfGrid()
				cell := slices.IndexFunc(goods, func(item ShopItem) bool { return item.Count > 0 })
				s.ShopClick(ui.ShopControl{Kind: ui.ShopControlShelfCell, Index: cell - s.shelfBase})
				if len(s.deal().Table()) != 1 {
					t.Fatalf("%s: nothing went on the table from shelf %d", m.Source, shelf)
				}
				bought[i] = uint16(s.deal().Table()[0].ShopItem.Code)
				s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 1})
				after := placesPack(t, f, id)
				if len(after) != len(before)+1 || !slices.Contains(after, bought[i]) {
					t.Fatalf("%s: hero %d bought %04x into %x, had %x", m.Source, i, bought[i], after, before)
				}
			}
			sold++
			t.Logf("%s: shop kind %d at %d,%d sold %04x and %04x", m.Source, place.Kind, place.Col, place.Row, bought[0], bought[1])
		}
	}
	if saved == 0 || sold == 0 {
		t.Fatalf("%d saving places and %d shops used", saved, sold)
	}
}
