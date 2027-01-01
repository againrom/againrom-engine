package game

import (
	"math"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

func TestSquadRefundAboveSignedMoneySurvivesTownSave(t *testing.T) {
	f, fresh := cityRosterFixture(t, 3)
	price := 1_000_000 - f.Town.Gold()
	f.Town.gold = math.MaxInt32
	if _, ok := f.TownScreen().(*townScreen).toggleMercenary(3); !ok || price <= 0 || f.Town.Gold() != math.MaxInt32+price {
		t.Fatal("dismissal", price, f.Town.Gold())
	}
	raw := cityProjectionSave(t, f)
	cold := cityProjectionLoad(t, raw, fresh)
	if saveExtOf(raw) != ".savx" || cold.Town.Gold() != math.MaxInt32+price {
		t.Fatal("refund after LOAD", saveExtOf(raw), cold.Town.Gold())
	}
	if !cold.Town.spend(price) || cold.Town.Gold() != math.MaxInt32 {
		t.Fatal("spend after LOAD", cold.Town.Gold())
	}
	for _, gold := range []int{math.MaxInt32, -100} {
		cold.Town.gold = gold
		raw = cityProjectionSave(t, cold)
		if got := cityProjectionLoad(t, raw, fresh).Town.Gold(); got != gold || saveExtOf(raw) != ".sav" {
			t.Fatal("ordinary balance", gold, got, saveExtOf(raw))
		}
	}
}

func TestMissionBalanceAndEntryGoldSurviveSeparately(t *testing.T) {
	f, _ := purseFixture(t)
	w := f.live.world
	w.SetPurse(sim.SelfSlot, math.MaxInt32)
	w.CheatAddGold(sim.SelfSlot, 1)
	f.live.refreshPack()
	if got := inventoryGold(f.live.invSubject); got != 1<<31 {
		t.Fatal("purse preview", got)
	}
	raw, doc, _ := saveCurrentEffect(t, f)
	if saveExtOf(raw) != ".savx" || purseSavedMoney(t, doc, sim.SelfSlot) != math.MaxInt32 {
		t.Fatal("mission money", saveExtOf(raw))
	}
	cold := openCurrentEffectSave(t, f, raw)
	if gold := cold.live.world.Balance(sim.SelfSlot); gold != 1<<31 {
		t.Fatal("first mission LOAD", gold)
	}

	content := secondMissionContent{side: 128}
	f, app, screen, _ := secondBagFrontOf(t, nil, content)
	secondMageItems(f)
	secondBuildingCellTable(f)
	const entry = 1<<32 + 73
	f.Town.gold = entry
	secondBagEnter(t, f, app, screen)
	slot := f.live.localSlot
	if gold := f.live.world.Balance(slot); gold != entry {
		t.Fatal("mission entry", gold)
	}
	f.live.world.CheatAddGold(slot, 27)
	snap, _, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = f.ExportCurrentSave(snap, "balance")
	if err != nil || saveExtOf(raw) != ".savx" {
		t.Fatal("second mission SAVE", err)
	}
	cold, _ = loadSecondMissionFixture(t, content, raw)
	if gold := cold.live.world.Balance(slot); gold != entry+27 || cold.Town.Gold() != entry {
		t.Fatal("second mission LOAD", gold, cold.Town.Gold())
	}
	assertCurrentWorldEqual(t, f.live.world, cold.live.world, "wide balance")
	cold.Town.camp.TransitionRewards = map[int]int{10: 11}
	reward := cold.Town.camp.Reward(10)
	secondBagWin(t, cold, 10)
	if cold.Town.Gold() != entry+27+reward {
		t.Fatal("mission return", cold.Town.Gold(), reward)
	}
}

func TestWideSackMergeSurvivesSaveAndPickup(t *testing.T) {
	const amount = 2*math.MaxInt32 + 9
	for _, bound := range []bool{false, true} {
		var f *FrontEnd
		var hero sim.EntityID
		var initial int64
		if bound {
			f, _, _ = sackObjectsOpen(t, nil)
			hero = newGroupActors(t, f.live.world)[newGroupA].ID
			initial = 23
		} else {
			f, _ = purseFixture(t)
			hero = f.live.mission.ids[0]
		}
		w := f.live.world
		e, _ := w.Entity(hero)
		at := sim.CellPoint{X: e.X, Y: e.Y}
		w.SetBalance(e.Owner, amount)
		for _, part := range []uint32{math.MaxInt32, math.MaxInt32, 9} {
			f.live.pending = append(f.live.pending, sim.DropGold(e.Owner, part, at))
		}
		f.live.tick()
		want := initial + amount
		sacks := w.Sacks()
		if len(sacks) != 1 || (sacks[0].ObjectID != 0) != bound || sacks[0].Gold != want || w.Balance(e.Owner) != 0 {
			t.Fatal("merged ground", bound, sacks, w.Balance(e.Owner))
		}
		w.PruneGroupsForSave()
		raw, doc, _ := saveCurrentEffect(t, f)
		if gold, _ := purseSavedSacks(doc, t); saveExtOf(raw) != ".savx" || len(gold) != 1 || gold[0] != math.MaxInt32 {
			t.Fatal("ground SAVE", bound, saveExtOf(raw), gold)
		}
		var cold *FrontEnd
		if bound {
			cold = currentCursorCold(t, doc, f)
		} else {
			cold = openCurrentEffectSave(t, f, raw)
		}
		w = cold.live.world
		if s := w.Sacks(); len(s) != 1 || s[0].Gold != want || s[0].ObjectID != sacks[0].ObjectID {
			t.Fatal("ground LOAD", bound, s)
		}
		if err := w.TakeSack(hero, at.X, at.Y); err != nil || w.Balance(e.Owner) != want || w.SackCount() != 0 {
			t.Fatal("pickup", bound, err, w.Balance(e.Owner))
		}
	}
}

// Money above 32 bits comes through a mission of the second game by the rows,
// for each Player and for a sack on the ground, with the copy and without it.
func TestWideGoldOfASecondMissionHasRows(t *testing.T) {
	content := secondGuardMission()
	f, app, screen, _ := secondBagFrontOf(t, nil, content)
	secondBagEnter(t, f, app, screen)
	w, slot := f.live.world, f.live.localSlot
	hero, _ := w.Entity(f.live.mission.ids[0])
	const purse, dropped, foe = int64(1) << 34, 2*math.MaxInt32 + 5, int64(1)<<33 + 1
	if !w.SetBalance(slot, purse) || !w.SetBalance(2, foe) {
		t.Fatal("the World takes no wide balance")
	}
	for _, part := range []uint32{math.MaxInt32, math.MaxInt32, 5} {
		f.live.pending = append(f.live.pending, sim.DropGold(slot, part, sim.CellPoint{X: hero.X, Y: hero.Y}))
	}
	f.live.tick()
	raw := savedMission(t, f)
	if ext := saveExtOf(raw); ext != ".savx" {
		t.Fatal("the SAVE is a", ext)
	}
	for name, file := range map[string][]byte{"whole": raw, "a damaged copy": withoutEngineLeaf(t, raw)} {
		cold := secondMissionLoadBytesOf(t, content, file)
		got := cold.live.world
		if s := got.Sacks(); len(s) != 1 || s[0].Gold != dropped || got.Balance(slot) != purse-dropped || got.Balance(2) != foe {
			t.Fatalf("%s: sacks %+v, balances %d and %d", name, s, got.Balance(slot), got.Balance(2))
		}
		assertMissionWorldEqual(t, w, got, "wide gold, "+name)
	}
}

// A cell with a unit and no cell record gets a record in our file and is
// without one again after its LOAD. The original's file states the hero's cell.
func TestMissionCellWithoutARecordStaysWithoutOne(t *testing.T) {
	install := secondMissionContent{terrain: true}
	original := secondMissionStatedFile(t, secondMissionRealHero())
	f, _, _ := secondMissionLoadFileOf(t, install, original)
	w := f.live.world
	hero := secondMissionActor(t, w)
	key := uint16(hero.Y)<<8 | uint16(hero.X)
	recorded := func(w *sim.World) bool {
		_, cells, _, _ := w.SavedActorMotions()
		return slices.ContainsFunc(cells, func(c sim.SavedActorCell) bool { return c.Cell == key })
	}
	stated := func(w *sim.World) bool {
		return slices.ContainsFunc(w.SavedCellRecords(), func(c sim.SavedCellRecord) bool { return c.Cell == key })
	}
	if _, planes := w.SavedCellPlanes(); !planes {
		t.Fatal("the mission has no cell planes")
	}
	if !recorded(w) || !stated(w) {
		t.Fatalf("the hero's cell has slots %v and a record %v before the removal", recorded(w), stated(w))
	}
	if err := restoreUnrecorded(w, []uint16{key}, nil, nil, nil); err != nil || recorded(w) || stated(w) {
		t.Fatal("the record stays:", err)
	}
	raw := savedMission(t, f)
	if doc, err := sav.DecodeDocumentData(raw); err != nil || !slices.ContainsFunc(doc.World.Cells, func(c sav.DocumentCellData) bool { return c.Cell == key }) {
		t.Fatal("our file has no record of the hero's cell:", err)
	}
	for name, file := range map[string][]byte{"whole": raw, "a damaged copy": withoutEngineLeaf(t, raw)} {
		cold := secondMissionLoadBytesOf(t, install, file).live.world
		if recorded(cold) || stated(cold) {
			t.Errorf("%s: the LOAD gives the cell a record", name)
		}
		assertMissionWorldEqual(t, w, cold, "a cell without a record, "+name)
	}

	// The same cell with its slots and without a record.
	f, _, _ = secondMissionLoadFileOf(t, install, original)
	w = f.live.world
	if err := restoreUnrecorded(w, nil, nil, []uint16{key}, nil); err != nil || stated(w) || !recorded(w) {
		t.Fatal("the slots stay with a record or are gone:", err)
	}
	cold := secondMissionLoadBytesOf(t, install, withoutEngineLeaf(t, savedMission(t, f))).live.world
	if stated(cold) || !recorded(cold) {
		t.Errorf("the LOAD gives a record %v and slots %v, want slots alone", stated(cold), recorded(cold))
	}

	// The same cell with its record and without slots.
	f, _, _ = secondMissionLoadFileOf(t, install, original)
	w = f.live.world
	if err := restoreUnrecorded(w, nil, nil, nil, []uint16{key}); err != nil || !stated(w) || recorded(w) {
		t.Fatal("the record stays with slots or is gone:", err)
	}
	cold = secondMissionLoadBytesOf(t, install, withoutEngineLeaf(t, savedMission(t, f))).live.world
	if !stated(cold) || recorded(cold) {
		t.Errorf("the LOAD gives a record %v and slots %v, want a record alone", stated(cold), recorded(cold))
	}
}
