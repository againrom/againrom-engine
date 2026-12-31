package game

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// scrollStage is what the scrolls in use do, without the numbers of their
// items, the ground their spells burnt, and what every unit wears and carries.
func scrollStage(f *FrontEnd) string {
	var b strings.Builder
	for _, c := range f.live.world.ScrollCasts() {
		fmt.Fprintf(&b, "%d at %d %d/%d cell %v started %v waits %v held %v before %v spent %v fan %v left %d: %#04x %v\n", c.Caster, c.Target, c.X, c.Y,
			c.AtCell, c.Started, c.Queued, c.Held, c.BeforeRestore, c.Spent, c.FanPrepared, c.Remaining, c.Item.Code, c.Item.Effects)
	}
	return fmt.Sprintf("%sburnt %v\n%s", b.String(), f.live.world.ScorchedCells(), missionThings(f))
}

// A mission saved with a scroll in use goes on from the file's records as the
// one played: the same cast at the same step, the item in the pack where the
// played one has it, and the next SAVE works. A file without the row of its
// scroll opens and saves, and a row that does not fit costs its reader alone.
func TestSecondMissionFileKeepsAScrollInUse(t *testing.T) {
	sword, potion := sim.PlainItem(eqSwordCode), sim.ItemInstance{Code: 0x0e01, Kind: 3, Price: 20, Effects: []sim.ItemEffect{{Kind: 6, Operand: 30}}}
	slow := sim.ItemInstance{Code: 0x0e02, Kind: 4, Price: 40, Effects: []sim.ItemEffect{{Kind: sim.ItemEffectCast, Operand: 29 | 5<<16}}}
	ground := sim.ItemInstance{Code: 0x0e02, Kind: 4, Price: 40, Effects: []sim.ItemEffect{{Kind: sim.ItemEffectCast, Operand: 2 | 5<<16}}}
	// A Fire Ball strikes at once and leaves burnt ground, no lasting area.
	ball := make([]int32, 19)
	ball[1], ball[4], ball[6], ball[8], ball[9], ball[16], ball[17] = 1, 2, 10, 2, 1, 1, 3
	content := secondGuardMission()
	content.spells = map[int]dbEntry{2: {name: "ball", params: ball}}
	content.with = func(f *FrontEnd) {
		defs := eqDefsTable(t)
		f.Table.Shapes, f.Table.Materials = actorItemModeScale("Common"), actorItemModeScale("Iron")
		f.Table.Weapons, f.Table.Shields, f.Table.Armors = defs.Weapons, defs.Shields, defs.Armors
		secondBagPotionTable(f)
	}
	begin := func() *FrontEnd {
		f, app, screen, _ := secondBagFrontOf(t, nil, content)
		for member, items := range [][]sim.ItemInstance{{potion, slow, slow, ground}, {slow, potion}} {
			m := mapload.CloneParty(f.Carried[member : member+1])[0]
			m.WornItems, m.Worn = [sim.EquipSlots]sim.ItemInstance{}, [sim.EquipSlots]uint16{}
			m.WornItems[0], m.Worn[0] = sword, sword.Code
			var ok bool
			if f.Carried[member], ok = memberWithPack(m, items, f.Table, true); !ok {
				t.Fatalf("member %d takes no things", member)
			}
		}
		secondBagEnter(t, f, app, screen)
		return f
	}
	load := func(raw []byte) *FrontEnd {
		return secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, raw))
	}
	order := func(f *FrontEnd, c ...sim.Command) { f.live.pending = append(f.live.pending, c...) }
	// read is the order of member to read item at himself, at the farthest unit
	// or, for the ground scroll, at a cell beside him.
	read := func(f *FrontEnd, member int, item sim.ItemInstance, far bool) sim.Command {
		w, id := f.live.world, f.live.mission.ids[member]
		stacks, _ := w.CarriedStacks(id)
		k := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return s.Code == item.Code && slices.Equal(s.Effects, item.Effects) })
		if k < 0 {
			t.Fatalf("unit %d has no scroll %v in\n%s", id, item.Effects, missionThings(f))
		}
		me, _ := w.Entity(id)
		if item.Effects[0] == ground.Effects[0] {
			return sim.UseScrollAt(id, sim.ItemSlot(k), sim.CellPoint{X: me.X + 3, Y: me.Y}).ForItem(stacks[k].Instance())
		}
		target, most := id, int32(0)
		for _, e := range w.Entities() {
			if d := max(e.X-me.X, me.X-e.X, e.Y-me.Y, me.Y-e.Y); far && e.Alive() && d > most {
				target, most = e.ID, d
			}
		}
		return sim.UseScroll(id, sim.ItemSlot(k), target).ForItem(stacks[k].Instance())
	}
	until := func(f *FrontEnd, name string, is func(sim.ScrollCast) bool, count int) {
		t.Helper()
		for range 200 {
			f.live.tick()
			if casts := f.live.world.ScrollCasts(); len(casts) == count && slices.ContainsFunc(casts, is) {
				return
			}
		}
		t.Fatalf("%s: the scrolls never came to it:\n%s", name, scrollStage(f))
	}
	started := func(c sim.ScrollCast) bool { return c.Started }
	waits := func(c sim.ScrollCast) bool { return !c.Started }

	var walking, both []byte
	for _, tc := range []struct {
		name  string
		first func(f *FrontEnd) []sim.Command
		// second is a scroll the hero reads in the wind-up of the first.
		second bool
		count  int
		is     func(sim.ScrollCast) bool
		// off is an order after LOAD that calls the scroll off.
		off bool
	}{
		{"on the way", func(f *FrontEnd) []sim.Command { return []sim.Command{read(f, 0, slow, true)} }, false, 1, waits, false},
		{"called off on the way", func(f *FrontEnd) []sim.Command { return []sim.Command{read(f, 0, slow, true)} }, false, 1, waits, true},
		{"wind-up", func(f *FrontEnd) []sim.Command { return []sim.Command{read(f, 0, slow, false)} }, false, 1, started, false},
		{"at a cell", func(f *FrontEnd) []sim.Command { return []sim.Command{read(f, 0, ground, false)} }, false, 1, func(c sim.ScrollCast) bool { return c.AtCell }, false},
		{"held behind a cast", func(f *FrontEnd) []sim.Command { return []sim.Command{read(f, 0, slow, false)} }, true, 2, func(c sim.ScrollCast) bool { return c.Queued && c.Held }, false},
		{"spent behind a cast", func(f *FrontEnd) []sim.Command { return []sim.Command{read(f, 0, slow, false)} }, true, 1, func(c sim.ScrollCast) bool { return c.Spent }, false},
		{"two readers", func(f *FrontEnd) []sim.Command {
			return []sim.Command{read(f, 0, slow, false), read(f, 1, slow, false)}
		}, false, 2, started, false},
	} {
		f := begin()
		order(f, tc.first(f)...)
		if tc.second {
			until(f, tc.name, started, 1)
			order(f, read(f, 0, slow, false))
		}
		until(f, tc.name, tc.is, tc.count)
		raw := savedMission(t, f)
		cold := load(raw)
		assertMissionWorldEqual(t, f.live.world, cold.live.world, tc.name+": LOAD")
		cold = load(savedMission(t, cold))
		assertMissionWorldEqual(t, f.live.world, cold.live.world, tc.name+": SAVE and LOAD again")
		switch tc.name {
		case "on the way":
			walking = raw
		case "two readers":
			both = raw
		}
		if tc.off {
			for _, run := range []*FrontEnd{f, cold} {
				order(run, sim.GroupStance(run.live.mission.ids[0], sim.OrderStandGround, 4))
			}
		}
		for tick := range 60 {
			f.live.tick()
			cold.live.tick()
			if got, want := scrollStage(cold), scrollStage(f); got != want {
				t.Fatalf("%s: %d steps after LOAD\n%s\nwant\n%s", tc.name, tick+1, got, want)
			}
		}
		if tc.name == "at a cell" && len(cold.live.world.ScorchedCells()) == 0 {
			t.Errorf("%s: the ball burnt no ground", tc.name)
		}
		if tc.off {
			if n := len(cold.live.world.ScrollCasts()); n != 0 {
				t.Errorf("%s: %d scrolls are still in use", tc.name, n)
			}
			items, _ := cold.live.world.CarriedItems(cold.live.mission.ids[0])
			items = slices.DeleteFunc(items, func(it sim.ItemInstance) bool { return !slices.Equal(it.Effects, slow.Effects) })
			if len(items) != 2 {
				t.Errorf("%s: the pack holds %d scrolls, want both", tc.name, len(items))
			}
		}
		savedMission(t, cold)
	}

	// edited is raw with other rows of the units who use scrolls.
	edited := func(raw []byte, edit func(a *sim.MissionActions, readers []*sim.MissionAction)) []byte {
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		leaf, _, err := sav.NativeActions(doc.State)
		if err != nil {
			t.Fatal(err)
		}
		a, err := readMissionRows(leaf)
		if err != nil {
			t.Fatal(err)
		}
		var readers []*sim.MissionAction
		for i := range a.Mission.Actions.Units {
			if m := &a.Mission.Actions.Units[i]; len(m.Scrolls) != 0 {
				readers = append(readers, m)
			}
		}
		edit(a.Mission.Actions, readers)
		if err := writeTownRows(&doc, a); err != nil {
			t.Fatal(err)
		}
		if raw, err = sav.EncodeDocumentData(doc); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	cast := sim.ScriptCast{FromX: 30, FromY: 30, Spell: 29, Power: 5, AtUnit: true}
	cold := load(edited(walking, func(a *sim.MissionActions, readers []*sim.MissionAction) {
		if len(readers) != 1 {
			t.Fatalf("%d units use scrolls, want 1", len(readers))
		}
		readers[0].Scrolls = nil
		cast.Target = readers[0].Actor.Entity
		a.Scripts = []sim.ScriptCast{cast}
	}))
	hero := cold.live.mission.ids[0]
	if e, _ := cold.live.world.Entity(hero); e.PendingOrder != (sim.PendingOrder{}) || e.HasTarget || len(cold.live.world.ScrollCasts()) != 0 {
		t.Errorf("a file without its scroll: the hero has the order %+v, walks %v, scrolls %v", e.PendingOrder, e.HasTarget, cold.live.world.ScrollCasts())
	}
	// A cast of the map's script that waits goes the same way.
	cast.Target = hero
	for _, run := range []*FrontEnd{cold, load(savedMission(t, cold))} {
		if got := run.live.world.ScriptCasts(); !slices.Equal(got, []sim.ScriptCast{cast}) {
			t.Errorf("the casts of the script are %+v, want %+v", got, cast)
		}
	}
	for range 60 {
		cold.live.tick()
	}
	savedMission(t, cold)

	cold = load(edited(both, func(_ *sim.MissionActions, readers []*sim.MissionAction) {
		if len(readers) != 2 {
			t.Fatalf("%d units use scrolls, want 2", len(readers))
		}
		readers[0].Scrolls[0].X = -1
	}))
	if casts := cold.live.world.ScrollCasts(); len(casts) != 1 {
		t.Errorf("a row that does not fit leaves the scrolls %+v, want the other reader's", casts)
	}
	savedMission(t, cold)
}
