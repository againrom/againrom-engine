package game

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The example mod on two machines: record, arrows, the rule by distance, twins,
// a full pack, two hands against a shield, a save and a load, a sale and a drop.
func TestHandSetsSwitchSaveAndMatchOnTwoMachines(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"hands"})
	if err != nil {
		t.Fatal(err)
	}
	var traced []string
	res, err := modrt.Load(entries, "rom1-en", nil, modrt.Options{Report: func(s string) { t.Error(s) },
		Trace: func(s string) { traced = append(traced, s) }})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(ModCheckLines(res), "\n"), "on_weapon: hands/main.star:1") {
		t.Fatal("Check omitted the decision", ModCheckLines(res))
	}
	sword, shield, bow := shieldWearWeapon(eqSwordCode), shieldWearShield(), shieldWearWeapon(swLongbowCode)
	front := func() *FrontEnd {
		f := twoPracticeMaps(t, duelFront(t, 30000, 1, 1), duelMapBytes(), duelMapBytes())
		c := Campaign{Main: []int{10, 20}, Offered: []int{10}, Auto: map[int]int{10: 20}, Chapters: map[int]Chapter{10: {Mission: 10}}}
		f.Campaign, f.Town = resolved(c, nil), NewTown(c)
		f.SetRandomLaunch(42, true, false)
		items := shieldWearTable(t)
		f.Table.Shapes, f.Table.Materials, f.Table.Weapons = items.Shapes, items.Materials, items.Weapons
		f.Table.Shields, f.Table.Armors = items.Shields, items.Armors
		if err := f.SetMods(res.Rules, res.Set, false); err != nil {
			t.Fatal(err)
		}
		return f
	}
	start := func() *FrontEnd {
		f := front()
		party := f.ChargenParty(ui.ChargenResult{Name: "Hands", Choices: []int{0, 0, 1}, Stats: []int{31, 27, 24, 29}})
		party[0].Weapon = nil
		party[0].WornItems = [sim.EquipSlots]sim.ItemInstance{sword, shield}
		party[0].Worn = [sim.EquipSlots]uint16{eqSwordCode, eqShieldCode}
		// A twin of the sword, the bow and a full pack of other things.
		bag := []sim.ItemInstance{sword, bow}
		for k := range 40 {
			bag = append(bag, sim.ItemInstance{Code: 0x0e07, Kind: 3, Price: int32(100 + k),
				Effects: []sim.ItemEffect{{Kind: 6, Operand: uint32(k + 1)}}})
		}
		party[0].CarriedItems, party[0].Carried = bag, nil
		for _, item := range bag {
			party[0].Carried = append(party[0].Carried, item.Code)
		}
		if err := f.App("Hands").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
			t.Fatal(err)
		}
		return f
	}
	a, b := start(), start()
	id := a.live.mission.ids[0]
	held := func(f *FrontEnd) (uint16, uint16) {
		worn, _ := f.live.world.EquippedItems(id)
		return worn[0].Code, worn[1].Code
	}
	codes := func(f *FrontEnd) map[uint16]int {
		worn, _ := f.live.world.EquippedItems(id)
		out := map[uint16]int{}
		stacks, _ := f.live.world.CarriedStacks(id)
		for _, s := range stacks {
			out[s.Code] += int(s.Count)
		}
		for _, v := range worn[:2] {
			if !v.Empty() {
				out[v.Code]++
			}
		}
		return out
	}
	all := codes(a)
	sets := func(f *FrontEnd) [2]sim.HandSetView {
		defer f.live.bindHandRule()()
		return f.live.world.HandSets(id)
	}
	tick := func(cmds ...sim.Command) {
		for _, f := range []*FrontEnd{a, b} {
			f.live.pending = append(f.live.pending, cmds...)
			f.live.tickStep(nil, false)
		}
		if a.live.world.Hash() != b.live.world.Hash() {
			t.Fatal("the machines disagree at tick", a.live.world.Tick())
		}
	}
	order := func(action sim.HandSetAction, set, hand int) {
		tick(sim.HandSetOrder(a.live.localSlot, id, action, set, hand))
	}
	// press runs a button of the window's row on one machine and both obey it.
	row := func(set int) ui.KitRow {
		r, ok := a.kitRow("hands", uint32(id), set)
		if !ok {
			t.Fatal("no row for set", set)
		}
		return r
	}
	press := func(do func()) {
		if do == nil {
			t.Fatal("the button is off")
		}
		do()
		cmds := slices.Clone(a.live.pending)
		a.live.pending = a.live.pending[:0]
		tick(cmds...)
	}
	setting := func(key string, v int32) {
		for i, field := range a.live.world.Rules().LiveFields() {
			if field.Key == key {
				tick(sim.SetHeroSetting(a.live.localSlot, id, int32(i), v))
				return
			}
		}
		t.Fatal("no setting", key)
	}
	expect := func(f *FrontEnd, step string, weapon, off uint16) {
		if w, s := held(f); w != weapon || s != off {
			t.Fatalf("%s: holds %#x/%#x, want %#x/%#x; sets %+v\n%s", step, w, s, weapon, off, sets(f), strings.Join(traced, "\n"))
		}
		if got := codes(f); len(got) != len(all) || got[eqSwordCode] != all[eqSwordCode] || got[eqShieldCode] != all[eqShieldCode] ||
			got[swLongbowCode] != all[swLongbowCode] || got[0x0e07] != all[0x0e07] {
			t.Fatalf("%s: things were made or lost: %v, had %v", step, got, all)
		}
	}
	tick()
	expect(a, "start", eqSwordCode, eqShieldCode)
	raw, _, _ := saveCurrentEffect(t, a)
	if exceedsSAV(raw) || len(a.live.world.SavedHandSets()) != 0 {
		t.Fatal("a mission with no set left the SAV bytes")
	}
	setting("distance", 0)
	press(row(1).Record)
	if r := row(1); !r.Recorded || !r.Worn || r.Clear == nil || len(r.Cells[0].Cell.Info) == 0 || r.Cells[1].Cell.Icon == nil && len(r.Cells[1].Cell.Info) == 0 {
		t.Fatalf("set I row %+v", r)
	}
	// The arrows reach the bow and never the twin's place for the sword in hand.
	for range 6 {
		if sets(a)[1].Weapon.Code == swLongbowCode {
			break
		}
		press(row(2).Cells[0].Next)
	}
	if got := sets(a)[1]; got.Weapon.Code != swLongbowCode || !got.Ready || got.Worn {
		t.Fatalf("arrows: set II is %+v", got)
	}
	// Two hands: the bow takes no shield, and a shield is not offered to it.
	order(sim.HandSetNext, 2, 1)
	if got := sets(a)[1]; !got.Shield.Empty() || got.Weapon.Code != swLongbowCode {
		t.Fatalf("a shield beside a two-handed weapon: %+v", got)
	}
	expect(a, "recording moves nothing", eqSwordCode, eqShieldCode)
	press(row(2).Take)
	expect(a, "take II", swLongbowCode, 0)
	// The marked sword stands apart from its twin, and returns as itself.
	stacks, _ := a.live.world.CarriedStacks(id)
	if n := len(slices.DeleteFunc(stacks, func(s sim.ItemStack) bool { return s.Code != eqSwordCode })); n != 2 {
		t.Fatalf("the sword of set I joined its twin: %d cells", n)
	}
	dealThenLeave(t, a.live, id)
	order(sim.HandSetSwap, 1, 0)
	expect(a, "swap to I", eqSwordCode, eqShieldCode)
	a.live.swapWeapons([]uint32{uint32(id)})
	if len(a.live.pending) != 1 || a.live.pending[0].Kind != sim.KindHandSet {
		t.Fatalf("W queued %+v", a.live.pending)
	}
	b.live.swapWeapons([]uint32{uint32(id)})
	tick()
	expect(a, "W to II", swLongbowCode, 0)

	// A save with sets is SAVX; the loaded game holds the same World and goes on.
	raw, _, _ = saveCurrentEffect(t, b)
	if !exceedsSAV(raw) {
		t.Fatal("sets fit a plain SAV")
	}
	b = front()
	setsBetweenMissions(t, front, start(), raw)
	open, town, err := b.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if err := b.App("Hands loaded").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	assertCurrentWorldEqual(t, a.live.world, b.live.world, "hands")
	order(sim.HandSetTake, 1, 0)
	expect(a, "take I after LOAD", eqSwordCode, eqShieldCode)
	expect(b, "take I after LOAD", eqSwordCode, eqShieldCode)
	// letGo ends the hold of a change by hand, as the end of the fight does.
	letGo := func() {
		t.Helper()
		for _, f := range []*FrontEnd{a, b} {
			rows := f.live.world.SavedHandSets()
			if len(rows) == 0 || rows[0].Hold == 0 {
				t.Fatal("a change by hand is not held", rows)
			}
			for i := range rows {
				rows[i].Hold = 0
			}
			if err := f.live.world.SeatHandSets(rows); err != nil {
				t.Fatal(err)
			}
		}
	}
	letGo()

	// The rule: a far enemy takes the bow, a near one the sword.
	setting("distance", 1)
	enemy := poolEntity(t, a.live.world, 91).ID
	// A blow opens the hostilities. He walks away: the rule waits while he
	// moves, then takes the bow.
	tick(sim.Attack(id, enemy))
	for i := 0; ; i++ {
		if e, _ := a.live.world.Entity(enemy); e.HP < e.MaxHP {
			break
		} else if i == 2000 {
			t.Fatal("no blow landed")
		}
		tick()
	}
	tick(sim.MoveTo(id, sim.CellPoint{X: 26, Y: 16}))
	expect(a, "moving", eqSwordCode, eqShieldCode)
	until := func(step string, weapon uint16) {
		for range 900 {
			tick()
			if w, _ := held(a); w == weapon {
				return
			}
		}
		h, _ := a.live.world.Entity(id)
		e, _ := a.live.world.Entity(enemy)
		t.Fatalf("%s: hero %d,%d enemy %d,%d\n%s", step, h.X, h.Y, e.X, e.Y, strings.Join(traced, "\n"))
	}
	until("far", swLongbowCode)
	expect(a, "far", swLongbowCode, 0)
	tick(sim.Attack(id, enemy))
	until("near", eqSwordCode)
	expect(a, "near", eqSwordCode, eqShieldCode)
	if !slices.ContainsFunc(traced, func(s string) bool { return strings.Contains(s, "on_weapon") && strings.HasSuffix(s, "-> set 2") }) {
		t.Fatal("trace", traced)
	}
	// By his own hand he takes the bow beside the enemy, and the mod leaves it.
	order(sim.HandSetTake, 2, 0)
	for range 60 {
		expect(a, "the bow by hand", swLongbowCode, 0)
		tick()
	}
	letGo()
	until("near again", eqSwordCode)
	setting("distance", 0)
	order(sim.HandSetTake, 2, 0)
	expect(a, "take II", swLongbowCode, 0)

	// A sale of the sword of set I empties its place alone: the shield stays,
	// and the twin does not stand in.
	stacks, _ = a.live.world.CarriedStacks(id)
	marked := sets(a)[0].Weapon
	at := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return sim.StackStateEqual(s, sim.StackItem(marked, 1)) })
	if at < 0 {
		t.Fatal("the sword of set I is not in the pack", stacks)
	}
	for _, f := range []*FrontEnd{a, b} {
		if !f.live.world.TradeCarried(id, []int{at}, nil, 1000) {
			t.Fatal("sale refused")
		}
	}
	tick()
	if got := sets(a); !got[0].Weapon.Empty() || got[0].Shield.Code != eqShieldCode || !got[1].Recorded {
		t.Fatalf("after the sale %+v", got)
	}
	order(sim.HandSetTake, 1, 0)
	if w, s := held(a); w != 0 || s != eqShieldCode {
		t.Fatalf("set I without its sword gave %#x/%#x", w, s)
	}
	order(sim.HandSetTake, 2, 0)
	holdsBow := func() {
		if w, s := held(a); w != swLongbowCode || s != 0 {
			t.Fatalf("the mod took the shield alone: %#x/%#x", w, s)
		}
	}
	holdsBow()
	letGo()
	setting("distance", 1)
	for range 60 {
		tick()
		holdsBow()
	}
	setting("distance", 0)
	// A dropped bow empties set II, and Clear of set I leaves no mark.
	h, _ := a.live.world.Entity(id)
	tick(sim.DropWorn(id, 1, sim.CellPoint{X: h.X, Y: h.Y}))
	tick()
	if got := sets(a); got[1].Recorded || len(a.live.world.SavedHandSets()) != 1 {
		t.Fatalf("after the drop %+v", got)
	}
	order(sim.HandSetClear, 1, 0)
	if rows := a.live.world.SavedHandSets(); len(rows) != 0 {
		t.Fatal("Clear left a mark", rows)
	}
	anotherMemberTakesIt(t)
}

// anotherMemberTakesIt: in a town one member lays his recorded weapon on the
// table and another, who has a set with its twin, takes it.
func anotherMemberTakesIt(t *testing.T) {
	t.Helper()
	f := shopSaveFixture(t, 1, 1)
	for i, mark := range []uint32{7, 8} {
		unit := cityMemberStacks(f.Carried[i], f.Table)[0].Instance()
		cityShopSetTestPack(t, f, i, sim.StackItem(unit.WithHandMark(mark), 1))
		f.Carried[i].HandSets[0][0] = mark
	}
	cityShopGraph(t, f)
	s := f.TownScreen().(*townScreen)
	shopSaveStage(t, s, 0, 0, true)
	s.shopMember = 1
	if action := s.shopOffTable(0, true); len(f.Shop.table) != 0 {
		t.Fatal("the other member took nothing:", action.Msg)
	}
	for _, g := range []*FrontEnd{f, cityShopColdLoad(t, f)} {
		var marks []uint32
		for _, c := range cityMemberStacks(g.Carried[1], g.Table) {
			marks = append(marks, c.Instance().HandMark())
		}
		slices.Sort(marks)
		if len(cityMemberStacks(g.Carried[0], g.Table)) != 0 || !slices.Equal(marks, []uint32{0, 8}) || g.Carried[1].HandSets != (sim.HandMarks{{8, 0}}) {
			t.Fatal("the taken weapon", marks, g.Carried[1].HandSets)
		}
		if g != f && g.Carried[0].HandSets != (sim.HandMarks{}) {
			t.Fatal("the giver's set still names it", g.Carried[0].HandSets)
		}
	}
}

// packCell is one cell of a town pack: its thing, count and mark.
type packCell struct {
	code        uint16
	count, mark uint32
}

func packCells(f *FrontEnd) (out []packCell) {
	for _, s := range cityMemberStacks(f.Carried[0], f.Table) {
		out = append(out, packCell{s.Code, s.Count, s.Instance().HandMark()})
	}
	return out
}

// setsWithoutTheirMod opens a save of a mission and one of a town with the mod
// off, twice, and with it on again. The sets name the same things each time.
func setsWithoutTheirMod(t *testing.T, front func() *FrontEnd, mission, town []byte) {
	t.Helper()
	for _, raw := range [][]byte{mission, town} {
		want := ""
		for i, on := range []bool{true, false, false, true} {
			f := front()
			if !on {
				if err := f.SetMods(rules.Default(), mod.Set{Base: f.ModSet().Base}, false); err != nil {
					t.Fatal(err)
				}
			}
			open, inTown, err := f.RestoreOriginal(raw)
			modsWentOff(t, err)
			got, none := "", false
			if inTown {
				got, none = fmt.Sprint(f.Carried[0].HandSets, packCells(f)), f.Carried[0].HandSets == (sim.HandMarks{})
				raw = globalsSave(t, f, false)
			} else {
				if err := f.App("Hands without their mod").OpenMission(open); err != nil {
					t.Fatal(err)
				}
				rows := f.live.world.SavedHandSets()
				got, none = fmt.Sprint(rows), len(rows) == 0
				raw, _, _ = saveCurrentEffect(t, f)
			}
			if i == 0 {
				want = got
			}
			if none || got != want {
				t.Fatalf("LOAD %d with the mod on %v, town %v, holds the sets %s, want %s", i+1, on, inTown, got, want)
			}
		}
	}
}

// setsBetweenMissions wins the mission of the save mission, where set I lies in
// the pack beside a twin of its sword. The sets go through a town, its save and
// load, into the next mission and its restart. A mission with no weapon decision
// starts with none. A party with no set, plain, writes the SAV of before.
func setsBetweenMissions(t *testing.T, front func() *FrontEnd, plain *FrontEnd, mission []byte) {
	t.Helper()
	win := func(f *FrontEnd) {
		t.Helper()
		ms := f.live.mission.state
		if next, line := f.FinishMissionWithRoster(10, ms.Party, ms.World, ms.Start.IDs, ms.Start.Roster); next != 20 {
			t.Fatalf("the win answered %d: %s", next, line)
		}
		f.endLive()
		f.Town.open = true
	}
	win(plain)
	if raw := globalsSave(t, plain, false); exceedsSAV(raw) {
		t.Fatal("a town with no set left the SAV bytes")
	}
	f := front()
	open, town, err := f.RestoreOriginal(mission)
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if err := f.App("Hands won").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	win(f)
	marks, cells := f.Carried[0].HandSets, packCells(f)
	twins := func(cells []packCell) (counts []uint32) {
		for _, c := range cells {
			if c.code == eqSwordCode {
				counts = append(counts, c.count)
			}
		}
		return counts
	}
	if marks[0][0] == 0 || marks[0][1] == 0 || marks[1][0] == 0 || marks[1][1] != 0 || !slices.Equal(twins(cells), []uint32{1, 1}) {
		t.Fatal("the town lost a set", marks, cells)
	}
	raw := globalsSave(t, f, false)
	if !exceedsSAV(raw) {
		t.Fatal("sets in a town fit a plain SAV")
	}
	setsWithoutTheirMod(t, front, mission, raw)
	// The second LOAD reads what the first one wrote. The last mission starts
	// under the mod with its weapon decision taken away.
	for _, decides := range []bool{true, true, false} {
		cold := front()
		if _, town, err := cold.RestoreOriginal(raw); err != nil || !town {
			t.Fatal("town LOAD", town, err)
		}
		if got := packCells(cold); cold.Carried[0].HandSets != marks || !slices.Equal(got, cells) {
			t.Fatalf("the town LOAD holds %v %v, want %v %v", cold.Carried[0].HandSets, got, marks, cells)
		}
		raw = globalsSave(t, cold, false)
		if !decides {
			cold.Table.Rules = cold.Table.Rules.WithDecision(rules.Weapon, rules.Decision{})
		}
		if err := cold.App("Hands next").OpenMission(cold.MissionOpener(20)); err != nil {
			t.Fatal(err)
		}
		w, id := cold.live.world, cold.live.mission.ids[0]
		stacks, _ := w.CarriedStacks(id)
		var counts []uint32
		for _, s := range stacks {
			if s.Code == eqSwordCode {
				counts = append(counts, s.Count)
			}
		}
		if !decides {
			if len(w.SavedHandSets()) != 0 || !slices.Equal(counts, []uint32{2}) {
				t.Fatal("a mission with no weapon decision holds sets", w.SavedHandSets(), counts)
			}
			continue
		}
		entered := w.SavedHandSets()
		if len(entered) != 3 || entered[0].Hold != 0 || !slices.Equal(counts, []uint32{1, 1}) {
			t.Fatal("the next mission lost a set", entered, counts)
		}
		saved, _, _ := saveCurrentEffect(t, cold)
		again := front()
		open, town, err := again.RestoreOriginal(saved)
		if err != nil || town {
			t.Fatal("LOAD of the next mission", town, err)
		}
		if err := again.App("Hands next loaded").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		assertCurrentWorldEqual(t, w, again.live.world, "hands of the next mission")
		// He clears a set and starts the mission anew with both.
		cold.live.pending = append(cold.live.pending, sim.HandSetOrder(cold.live.localSlot, id, sim.HandSetClear, 2, 0))
		cold.live.tickStep(nil, false)
		if len(w.SavedHandSets()) != 2 {
			t.Fatal("Clear", w.SavedHandSets())
		}
		dest, line, reopen := cold.continuity(20, cold.live.mission.state, cold.live.advanceNotice)(ui.NoticeRestart)
		if dest != ui.NoticeToMission || reopen == nil {
			t.Fatal("restart", dest, line)
		}
		if err := cold.App("Hands anew").OpenMission(reopen); err != nil {
			t.Fatal(err)
		}
		if got := cold.live.world.SavedHandSets(); !slices.Equal(got, entered) {
			t.Fatal("the restart holds", got, "want", entered)
		}
	}
}

// dealThenLeave asks, of a pack with a recorded sword behind its twin: does a
// packet keep both, which one a Shop page sells, and what leaves the mission.
func dealThenLeave(t *testing.T, mw *mapWorld, id sim.EntityID) {
	t.Helper()
	stacks, _ := mw.world.CarriedStacks(id)
	worn, _ := mw.world.EquippedItems(id)
	guard := sim.DealGuard{Carried: stacks, Equipped: worn, CheckEq: true}
	wire, err := encodeNetFrame(TurnPacket{Trades: map[uint32]sim.TradeDeal{1: {Guard: &guard}}})
	if err != nil {
		t.Fatal(err)
	}
	back, err := decodeNetFrame(wire[4:])
	if err != nil || !reflect.DeepEqual(back.Trades[1].Guard.Carried, stacks) {
		t.Fatal("the packet lost a mark", err)
	}

	// The page gives up one sword of the spare's cell and keeps every other
	// unit as its lots hold them.
	spare := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return s.Code == eqSwordCode && s.Instance().HandMark() == 0 })
	mine := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return s.Code == eqSwordCode && s.Instance().HandMark() != 0 })
	if spare < 0 || mine < spare {
		t.Fatal("cells", spare, mine, stacks)
	}
	var held []sim.ItemInstance
	for k, s := range stacks {
		for range s.Count {
			if k != spare {
				held = append(held, shopItemFromInstance(s.Instance(), 1).Instance())
			}
		}
	}
	rule := &visitRule{view: sameItemView, world: sameItemWorld}
	sold, bought := shopDealDiff(stacks, held, nil, rule, mw.mission.table, nil)
	if !slices.Equal(sold, []int{spare}) || len(bought) != 0 {
		t.Fatal("the page sold", sold, "bought", bought, "spare", spare, "recorded", mine)
	}

	// The sets go home with the hero. A character who leaves the campaign takes
	// no mark, and his twins lie together.
	party := mapload.CarryRoster(mw.mission.party, mw.world, mw.mission.ids, nil)
	swords := func() (cells, marks []uint32) {
		for _, s := range party[0].Carry.OrderedStacks {
			if s.Code == eqSwordCode {
				cells, marks = append(cells, s.Count), append(marks, s.Instance().HandMark())
			}
		}
		return cells, marks
	}
	cells, marks := swords()
	if m := party[0].HandSets[0][0]; m == 0 || !slices.Equal(cells, []uint32{1, 1}) || !slices.Equal(marks, []uint32{0, m}) {
		t.Fatal("the sword of set I left the mission as", cells, marks, party[0].HandSets)
	}
	units := len(party[0].Carry.ItemInstances)
	mapload.ForgetHandSets(party)
	if cells, marks = swords(); party[0].HandSets != (sim.HandMarks{}) || !slices.Equal(cells, []uint32{2}) || marks[0] != 0 || len(party[0].Carry.ItemInstances) != units {
		t.Fatal("the export holds", cells, marks, party[0].HandSets)
	}
}
