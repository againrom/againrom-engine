package game

import (
	"math"
	"testing"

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
