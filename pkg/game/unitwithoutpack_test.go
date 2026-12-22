package game

import (
	"bytes"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The leading selected unit decides whose pack shows, and nothing else: a hero
// re-derived by an equip has the same World whether he, a hire or a stranger
// is selected when the order lands.
func TestOnlyAUnitWithAPackIsTheInventorySubject(t *testing.T) {
	const hero, ally, hire, stranger = 7, 8, 9, 10
	table := shieldWearTable(t)
	var states [][]byte
	for _, selected := range []uint32{hero, ally, hire, stranger} {
		w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
			[]sim.Entity{
				{ID: hero, X: 3, Y: 3, HP: 20, MaxHP: 20, Owner: sim.SelfSlot},
				{ID: ally, X: 5, Y: 3, HP: 20, MaxHP: 20, Owner: sim.SelfSlot},
				{ID: hire, X: 3, Y: 5, HP: 20, MaxHP: 20, Owner: sim.SelfSlot},
				{ID: stranger, X: 5, Y: 5, HP: 20, MaxHP: 20, Owner: 8},
			}, nil, sim.Relations{}, []sim.Sack{{X: 3, Y: 3, Gold: 40}},
			[]sim.Stock{{ID: hero, ItemInstances: []sim.ItemInstance{shieldWearWeapon(eqSwordCode)}}})
		if err != nil {
			t.Fatal(err)
		}
		m := worldFixtureMap()
		v := worldFixtureViewer(t, m)
		ms := &Mission{Number: 1, Map: m, World: w,
			Party: []mapload.PartyMember{{Hero: eqHero()}, {Hero: eqHero()}, {Hero: eqHero(), MercenaryType: 1}},
			Start: mapload.Start{IDs: []sim.EntityID{hero, ally, hire}}}
		mw := openMission(ms, table, nil, v, missionSource{}, nil, nil)
		swapFrames(mw, 1)
		if !v.SelectUnit(hero) {
			t.Fatal("the hero is not selectable")
		}
		mw.refreshInventorySelection()
		if !mw.invSubjectSet || mw.invSubject.ID != hero || len(mw.invCodes) != 1 {
			t.Fatalf("the hero shows subject %d, set %v, pack %v", mw.invSubject.ID, mw.invSubjectSet, mw.invCodes)
		}
		mw.enqueueEquip(0)
		if len(mw.pending) != 1 {
			t.Fatal("no equip is queued")
		}

		if !v.SelectUnit(selected) {
			// A stranger the player cannot select still reaches the builder.
			mw.switchInventorySubject(selected)
		} else {
			mw.refreshInventorySelection()
		}
		wantPack := selected == hero || selected == ally
		if mw.invSubject.ID != selected || mw.invSubjectSet != wantPack || mw.invSubject.NoPack == wantPack {
			t.Errorf("unit %d: subject %d, set %v, no pack %v", selected, mw.invSubject.ID, mw.invSubjectSet, mw.invSubject.NoPack)
		}
		if !wantPack {
			queued := len(mw.pending)
			mw.enqueueEquip(0)
			mw.enqueueUnequip(1)
			mw.enqueueDrop(false, 0, 1, 1, true)
			mw.enqueueGoldDrop(ui.GoldDrop{Amount: 1, AtSubject: true})
			mw.grab(0, 0, 0, ui.GrabUnderfoot)
			if len(mw.pending) != queued {
				t.Errorf("unit %d without a pack queued %+v", selected, mw.pending[queued:])
			}
		}
		swapFrames(mw, 3)
		if weapon, _ := swapHeld(t, w, hero); weapon != eqSwordCode {
			t.Fatalf("unit %d: the queued equip did not land", selected)
		}
		state, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		states = append(states, state)
		if !bytes.Equal(state, states[0]) {
			t.Errorf("selecting unit %d changed the World", selected)
		}
	}
}
