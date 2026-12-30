package game

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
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
		f := duelFront(t, 30000, 1, 1)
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
		if r := row(2); !r.Pending || r.ReservePrevious[0] != nil || r.ReserveTake != nil || r.Reverse != nil {
			t.Fatal("a second order was available before the first ran")
		}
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
	before := a.live.world.Hash()
	if first, second := row(1), row(2); !first.Active || first.Recorded || len(first.Cells[0].Cell.Info) != 0 || second.Active || second.ReserveNext[1] != nil || before != a.live.world.Hash() {
		t.Fatal("reading the initial pair changed the equipment or enabled an empty shield slot")
	}
	press(row(2).ReservePrevious[0])
	if r := row(2); !r.Pair.TwoHanded || r.ReserveTake == nil || r.ReserveNext[1] != nil || !row(1).Worn {
		t.Fatal("the spare bow needs a two-handed cell and a recorded first set")
	}
	press(row(1).Reverse)
	if !row(2).Active || row(1).Active {
		t.Fatal("reversing the numbers lost the active pair")
	}
	expect(a, "numbering", eqSwordCode, eqShieldCode)
	press(row(1).ReserveTake)
	expect(a, "reserve", swLongbowCode, 0)
	press(row(2).ReserveTake)
	expect(a, "back", eqSwordCode, eqShieldCode)
	press(row(2).Clear)
	press(row(1).ReserveTake)
	expect(a, "reserve with no second set", swLongbowCode, 0)
	press(func() {
		a.live.swapWeapons([]uint32{uint32(id)})
	})
	expect(a, "W restores the old hands", eqSwordCode, eqShieldCode)
	press(row(1).Clear)
	press(row(2).Clear)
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
	setting("distance", 0)
	order(sim.HandSetTake, 2, 0)
	expect(a, "take II", swLongbowCode, 0)

	// A sale of the sword of set I empties it; the twin does not stand in.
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
	if got := sets(a); got[0].Recorded || !got[1].Recorded {
		t.Fatalf("after the sale %+v", got)
	}
	order(sim.HandSetTake, 1, 0)
	if w, _ := held(a); w != swLongbowCode {
		t.Fatal("a twin stood in for the sold sword", w)
	}
	// A dropped bow empties set II, and clearing leaves no mark: a plain SAV.
	h, _ := a.live.world.Entity(id)
	tick(sim.DropWorn(id, 1, sim.CellPoint{X: h.X, Y: h.Y}))
	tick()
	if got := sets(a); got[1].Recorded || len(a.live.world.SavedHandSets()) != 0 {
		t.Fatalf("after the drop %+v", got)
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

	party := mapload.CarryRoster(mw.mission.party, mw.world, mw.mission.ids, nil)
	var cells []uint32
	for _, s := range party[0].Carry.OrderedStacks {
		if s.Code == eqSwordCode {
			cells = append(cells, s.Count)
		}
		if s.Instance().HandMark() != 0 {
			t.Fatal("a mark left the mission", s)
		}
	}
	if !slices.Equal(cells, []uint32{2}) {
		t.Fatal("twins left the mission apart", cells)
	}
}
