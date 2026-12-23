package game

import (
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A pack drag on the page of a map Shop moves the element in the World too,
// with the insert index the drag stores; an item of price 0 stays off the
// table; a unit offered and put back stands where the page shows it; and an
// element the page does not show keeps its place.
func TestMapShopPageKeepsPackPlacesInTheWorld(t *testing.T) {
	const potion, unpriced, hidden = 0x0e46, 0x0e47, 0x0e4f
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			v := visitEnter(t, c,
				sim.ItemStack{ItemInstance: sim.ItemInstance{Code: eqMaceCode, Kind: 2, Price: 40}, Count: 1},
				sim.ItemStack{ItemInstance: sim.ItemInstance{Code: potion, Kind: 3, Price: 83}, Count: 2},
				sim.ItemStack{ItemInstance: sim.ItemInstance{Code: unpriced, Kind: 3}, Count: 1},
				sim.ItemStack{ItemInstance: sim.PlainItem(hidden), Count: 1})
			s, w := v.f.townUI, v.f.live.world
			s.shop.shown = nil
			hides := !slices.Contains(s.shopPackItems(), hidden)
			stacks, _ := w.CarriedStacks(v.hero)
			hiddenAt := slices.IndexFunc(stacks, func(st sim.ItemStack) bool { return st.Code == hidden })
			same := func(act string) []uint16 {
				t.Helper()
				page := s.shopPackItems()
				world, _ := w.Carried(v.hero)
				stacks, _ := w.CarriedStacks(v.hero)
				index := w.PackIndex(v.hero)
				if hides {
					if stacks[hiddenAt].Code != hidden {
						t.Fatalf("%s: the hidden element left place %d of %x", act, hiddenAt, world)
					}
					world = slices.DeleteFunc(world, func(code uint16) bool { return code == hidden })
					if index != 0 && int(index-1) > hiddenAt {
						index--
					}
				}
				if !slices.Equal(world, page) {
					t.Fatalf("%s: world pack %x, page %x", act, world, page)
				}
				if shown := s.sess.Carried[0].PackAt(); index != shown {
					t.Fatalf("%s: world index %d, page %d", act, index, shown)
				}
				return page
			}
			cell := func(code uint16) ui.ShopControl {
				t.Helper()
				k := slices.IndexFunc(s.shopPackStacks(), func(st sim.ItemStack) bool { return st.Code == code })
				if k < 0 {
					t.Fatalf("no pack cell shows %x", code)
				}
				return ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(k)}
			}
			before := slices.Clone(same("open"))
			s.ShopDrag(cell(unpriced), cell(eqMaceCode))
			after := slices.Clone(same("drag"))
			if slices.Equal(before, after) {
				t.Fatalf("the drag left the pack %x", after)
			}
			for _, st := range s.shopPackStacks() {
				if price := s.shopItemValue(st.Instance()); st.Code == unpriced && price != 0 {
					t.Fatalf("the fixture's unpriced item costs %d", price)
				}
			}
			table := ui.ShopControl{Kind: ui.ShopControlTableCell}
			s.ShopDrag(cell(unpriced), table)
			if page := same("offer of price 0"); !slices.Equal(page, after) || len(s.deal().Table()) != 0 {
				t.Fatalf("an item of price 0 left the pack: %x, table %+v", page, s.deal().Table())
			}
			s.ShopDrag(cell(eqMaceCode), table)
			if len(s.deal().Table()) != 1 {
				t.Fatal("the mace is not on the table")
			}
			s.ShopDrag(table, cell(potion))
			if page := same("return"); !slices.Contains(page, eqMaceCode) || len(page) != len(after) {
				t.Fatalf("the return left %x of %x", page, after)
			}
		})
		t.Run(c.name+"/net", func(t *testing.T) { placesFastNet(t, c) })
	}
}

// placesFastNet makes a pack move, a sale and a purchase in a network session
// before any of them settles: each is judged on the pack the former ones leave.
func placesFastNet(t *testing.T, c sessionCase) {
	const stocked = 0x0e00 | 70
	f, _, ids := placesShop(t, c, ShopItem{Code: stocked, Price: 83, Count: 4}, []uint16{eqMaceCode, eqSwordCode},
		mapload.Cell{X: 24, Y: 24}, mapload.Cell{X: 22, Y: 22})
	mw, s, a := f.live, f.townUI, ids[0]
	if err := mw.attachLockstep(sim.SelfSlot, NewLoopbackTransport([]uint32{sim.SelfSlot}).Endpoint(sim.SelfSlot)); err != nil {
		t.Fatal(err)
	}
	before, purse := slices.Clone(placesPack(t, f, a)), mw.world.Purse(sim.SelfSlot)
	cell := func(code uint16) ui.ShopControl {
		return ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(slices.Index(placesPackCodes(s), code))}
	}
	s.ShopDrag(cell(eqSwordCode), cell(eqMaceCode))
	moved := placesPackCodes(s)
	offer(s, s.packCell(slices.Index(moved, eqSwordCode)))
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 2})
	sold := placesPackCodes(s)
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlShelfCell, Index: 0})
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 1})
	page, gold := placesPackCodes(s), uint32(s.sess.Town.gold)
	if held, _ := missionShopPack(f, a); slices.Equal(moved, before) || slices.Contains(sold, eqSwordCode) || !slices.Contains(page, stocked) || !slices.Equal(held, before) {
		t.Fatalf("packs %x, moved %x, sold %x, bought %x, world %x", before, moved, sold, page, held)
	}
	for range 4 {
		if ticks, _ := mw.tryLockstepTurn(); ticks == 0 {
			t.Fatal("no turn ran")
		}
		mw.refreshPlayerPages()
	}
	if got := placesPack(t, f, a); !slices.Equal(got, page) || mw.world.PackIndex(a) != s.sess.Carried[0].PackAt() {
		t.Fatalf("the settled deals left %x at %d, the page had %x at %d", got, mw.world.PackIndex(a), page, s.sess.Carried[0].PackAt())
	}
	if got := mw.world.Purse(sim.SelfSlot); got != gold || gold == purse || mw.pageFor(sim.SelfSlot).pagePending != 0 {
		t.Fatalf("purse %d, page %d, before %d", got, gold, purse)
	}
}
