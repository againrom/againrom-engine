package game

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A unit's id a mod keeps in its memory names the same unit after SAVE and a
// cold LOAD, in a mission begun here and in one loaded from an original file,
// and no later unit takes a number that was given. Units that came and left
// leave holes in the numbers, so units numbered anew would answer to others.
// A unit a script takes off the map is in no SAVE, whoever brought him: the
// map, a file or play. All others stay, and the next SAVE says the same.
func TestAUnitIDInModMemoryNamesTheSameUnitAfterLoad(t *testing.T) {
	memory := func(t *testing.T, base string) modrt.Result {
		t.Helper()
		mods := liveMod(t, practiceSettings, "def on_training(e): pass\n")
		body := ""
		for _, key := range []string{"hero", "placed", "first", "second"} {
			body += "[" + key + "]\nscope='mission'\ntype='int'\nmin=-1\nmax=1000000\ndefault=-1\n"
		}
		plantFile(t, filepath.Join(mods[0].Dir, mod.StateName), body)
		r, err := modrt.Load(mods, base, nil, modrt.Options{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	under := func(t *testing.T, f *FrontEnd, r modrt.Result) *FrontEnd {
		t.Helper()
		if err := f.SetMods(r.Rules, r.Set, false); err != nil {
			t.Fatal(err)
		}
		return f
	}
	load := func(t *testing.T, f *FrontEnd, raw []byte) *FrontEnd {
		t.Helper()
		app := f.App("unit ids")
		app.Layout(1024, 768)
		open, town, err := f.RestoreOriginal(raw)
		if err != nil || town || open == nil {
			t.Fatalf("mission LOAD: town %v, %v", town, err)
		}
		if err := app.OpenMission(open); err != nil {
			t.Fatal(err)
		}
		return f
	}
	firstFile := func(t *testing.T) *FrontEnd {
		f := itemMutationFront(t, 1)
		f.Table.Units.(dbCollection)[1].params[4] = 200
		return f
	}
	second := func(side int) secondMissionContent {
		c := secondGuardMission()
		c.side, c.terrain = side, true
		c.creatures = map[int]dbEntry{2: secondMageMission().creatures[4]}
		return c
	}
	// who is a unit by what LOAD does not number.
	who := func(w *sim.World, id sim.EntityID) string {
		e, ok := w.Entity(id)
		if !ok {
			return "nobody"
		}
		return fmt.Sprintf("the unit at %d,%d, health %d of %d, player %d, type %d, map unit %d", e.X, e.Y, e.HP, e.MaxHP, e.Owner, e.TypeID, e.MapUnitID)
	}
	field := func(t *testing.T, r modrt.Result, key string) int32 {
		t.Helper()
		i := slices.IndexFunc(r.Rules.LiveFields(), func(f rules.LiveField) bool { return f.State && f.Key == key })
		if i < 0 {
			t.Fatalf("the mod has no memory %q", key)
		}
		return int32(i)
	}
	// summon makes a unit of the Units row in play beside the hero.
	summon := func(t *testing.T, f *FrontEnd, row int) sim.EntityID {
		t.Helper()
		w := f.live.world
		c, err := mapload.CreatureOfRow(row, f.Table, mapload.DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		hero, _ := w.Entity(f.live.mission.ids[0])
		c.Actor.Owner = hero.Owner
		id, err := w.CheatSummon(c.Actor, c.Pack, c.Worn, hero.X+3, hero.Y)
		if err != nil {
			t.Fatal(err)
		}
		f.live.rememberCreatedActor(id, c.Name)
		return id
	}
	begun, loaded := second(128), second(0)
	begun.costs, loaded.units = true, nil
	for _, tc := range []struct {
		name, base string
		creature   int // the Units row of the units made in play
		start      func(t *testing.T, r modrt.Result) *FrontEnd
		cold       func(t *testing.T) *FrontEnd
	}{
		{"rom1 begun here", "rom1-en", 1, startPracticeMission,
			func(t *testing.T) *FrontEnd { return livePracticeFront(t, modrt.Result{}) }},
		{"rom1 original file", "rom1-en", 1, func(t *testing.T, r modrt.Result) *FrontEnd {
			return load(t, under(t, firstFile(t), r), itemMutationFile(t, itemMutationFront(t, 1), false))
		}, firstFile},
		{"rom2 begun here", "rom2-en", 2, func(t *testing.T, r modrt.Result) *FrontEnd {
			f, app, screen, _ := secondBagFrontOf(t, nil, begun)
			secondBagEnter(t, under(t, f, r), app, screen)
			return f
		}, func(t *testing.T) *FrontEnd { return secondMissionFrontOf(t, begun) }},
		{"rom2 original file", "rom2-en", 2, func(t *testing.T, r modrt.Result) *FrontEnd {
			return load(t, under(t, secondMissionFrontOf(t, loaded), r), secondMissionFile(secondMissionRealHero(), secondMissionWholeStore(4, 0, -1)))
		}, func(t *testing.T) *FrontEnd { return secondMissionFrontOf(t, loaded) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := memory(t, tc.base)
			f := tc.start(t, r)
			for range 4 {
				f.live.tick()
			}
			ids := map[string]sim.EntityID{"hero": f.live.mission.ids[0]}
			for _, e := range f.live.world.Entities() {
				if _, found := ids["placed"]; !found && e.Alive() && e.MapUnitID != 0 && !slices.Contains(f.live.mission.ids, e.ID) {
					ids["placed"] = e.ID
				}
			}
			var last sim.EntityID // the highest number given so far
			for _, made := range []string{"first", "second"} {
				w := f.live.world
				next, ok := w.NextEntityID()
				if !ok || next <= last {
					t.Fatalf("the next unit gets the number %d after %d", next, last)
				}
				w.ReserveEntityIDs([]sim.EntityID{next + 2}) // three units came and left
				id := summon(t, f, tc.creature)
				if id != next+3 {
					t.Fatalf("the new unit has the number %d, want %d", id, next+3)
				}
				f.live.tick()
				w, ids[made] = f.live.world, id
				last = id + 2
				w.ReserveEntityIDs([]sim.EntityID{last}) // two more came and left
				want := map[string]string{}
				for key, id := range ids {
					if !w.SetStateValue(0, field(t, r, key), int32(id)) {
						t.Fatalf("the memory %q refused the number %d", key, id)
					}
					if want[key] = who(w, id); want[key] == "nobody" {
						t.Fatalf("%s: no unit has the number %d before the SAVE", key, id)
					}
				}
				raw := globalsSave(t, f, true)
				f = load(t, under(t, tc.cold(t), r), raw)
				for key, id := range ids {
					kept := sim.EntityID(f.live.world.LiveValue(0, field(t, r, key)))
					if kept != id {
						t.Errorf("SAVE %q: the memory %q holds %d, want %d", made, key, kept, id)
					}
					if got := who(f.live.world, kept); got != want[key] {
						t.Errorf("SAVE %q: %s, number %d, was %s and is %s", made, key, kept, want[key], got)
					}
				}
				if got := f.live.mission.ids[0]; got != ids["hero"] {
					t.Errorf("SAVE %q: the hero has the number %d, want %d", made, got, ids["hero"])
				}
			}
			if next, ok := f.live.world.NextEntityID(); !ok || next <= last {
				t.Errorf("after the LOAD the next unit gets the number %d, given before; the last was %d", next, last)
			}
		})
		t.Run(tc.name+", units removed", func(t *testing.T) {
			r := memory(t, tc.base)
			var leave []sim.EntityID
			r.Rules = r.Rules.WithDecision(rules.MissionSecond, rules.Decision{Calls: 1, Decide: func(e rules.Event, over bool) int64 {
				if over {
					return 0
				}
				for _, id := range leave {
					unit := rules.Target{Recipient: rules.Recipient{ID: uint32(id)}}
					if refused, err := e.Act.RemoveUnit(unit); refused != "" || err != nil {
						t.Errorf("the unit %d is not removed: %q, %v", id, refused, err)
					}
					if refused, err := e.Act.RemoveUnit(unit); refused != "unit" || err != nil {
						t.Errorf("the unit %d is removed twice: %q, %v", id, refused, err)
					}
				}
				leave = nil
				return 0
			}})
			f := tc.start(t, r)
			for range 4 {
				f.live.tick()
			}
			hero := f.live.mission.ids[0]
			stays, filed, spawned := summon(t, f, tc.creature), summon(t, f, tc.creature), summon(t, f, tc.creature)
			var placed []sim.EntityID
			for _, e := range f.live.world.Entities() {
				if e.Alive() && e.MapUnitID != 0 && !slices.Contains(f.live.mission.ids, e.ID) {
					placed = append(placed, e.ID)
				}
			}
			// First the map's own unit and one of play leave, then those a SAVE
			// of ours brought back.
			rounds := [2][]sim.EntityID{{spawned}, {filed}}
			for i := range min(len(placed), 2) {
				rounds[i] = append(rounds[i], placed[i])
			}
			for n, gone := range rounds {
				w := f.live.world
				var left []sim.EntityID
				var keys []uint32
				for _, e := range w.Entities() {
					if !slices.Contains(gone, e.ID) {
						left = append(left, e.ID)
					} else if k := e.SourceBinding.Identity; k != 0 {
						keys = append(keys, k)
					}
				}
				player, _ := w.Entity(hero)
				sacks, gold := len(w.Sacks()), w.Balance(player.Owner)
				leave = gone
				for i := 0; leave != nil; i++ {
					if i == 200 {
						t.Fatal("no second of the mission came")
					}
					f.live.tick()
				}
				w = f.live.world
				if got := unitLines(w, who); len(got) != len(left) {
					t.Fatalf("round %d: %d units stand, want %d: %v", n, len(got), len(left), got)
				}
				for _, id := range left {
					if _, ok := w.Entity(id); !ok {
						t.Errorf("round %d: the unit %d left too", n, id)
					}
				}
				if len(w.Sacks()) != sacks || w.Balance(player.Owner) != gold {
					t.Errorf("round %d: a removed unit left %d sacks and %d gold", n, len(w.Sacks())-sacks, w.Balance(player.Owner)-gold)
				}
				for key, id := range map[string]sim.EntityID{"hero": hero, "first": stays} {
					if !w.SetStateValue(0, field(t, r, key), int32(id)) {
						t.Fatalf("the memory %q refused the number %d", key, id)
					}
				}
				want, wantSacks := unitLines(w, who), len(w.Sacks())
				first := globalsSave(t, f, true)
				f = load(t, under(t, tc.cold(t), r), first)
				w = f.live.world
				if got := unitLines(w, who); !slices.Equal(got, want) {
					t.Errorf("round %d: after the LOAD stand\n%v\nwant\n%v", n, got, want)
				}
				if len(w.Sacks()) != wantSacks || w.Balance(player.Owner) != gold {
					t.Errorf("round %d: after the LOAD %d sacks, %d gold; want %d, %d", n, len(w.Sacks()), w.Balance(player.Owner), wantSacks, gold)
				}
				for key, id := range map[string]sim.EntityID{"hero": hero, "first": stays} {
					if kept := sim.EntityID(w.LiveValue(0, field(t, r, key))); kept != id || who(w, kept) == "nobody" {
						t.Errorf("round %d: the memory %q holds %d, %s; want %d", n, key, kept, who(w, kept), id)
					}
				}
				if next, ok := w.NextEntityID(); !ok || next <= slices.Max(gone) {
					t.Errorf("round %d: the next unit gets the number %d; %v were given", n, next, gone)
				}
				one, two := savedUnits(t, first, keys), savedUnits(t, globalsSave(t, f, true), keys)
				if !slices.Equal(one, two) {
					t.Errorf("round %d: the SAVE holds\n%v\nand the SAVE after its LOAD\n%v", n, one, two)
				}
			}
		})
	}
}

// The familiar of the example stands beside the hero, and is gone without a
// body when its time ends, in both games. Played on or saved in the middle and
// loaded, it leaves at the same tick.
func TestTheFamiliarLeavesAfterItsTime(t *testing.T) {
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"familiar"})
	if err != nil {
		t.Fatal(err)
	}
	squirrel := secondMageMission().creatures[4]
	squirrel.name = "Squirrel.1"
	content := secondGuardMission()
	content.terrain, content.costs, content.creatures = true, true, map[int]dbEntry{2: squirrel}
	first := func(t *testing.T, r modrt.Result) *FrontEnd {
		f := livePracticeFront(t, r)
		f.Table.Units.(dbCollection)[1].name = squirrel.name
		return f
	}
	for _, tc := range []struct {
		base        string
		start, cold func(t *testing.T, r modrt.Result) *FrontEnd
	}{
		{"rom1-en", func(t *testing.T, r modrt.Result) *FrontEnd {
			f := first(t, r)
			party := f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
			if err := f.App("familiar").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
				t.Fatal(err)
			}
			return f
		}, first},
		{"rom2-en", func(t *testing.T, r modrt.Result) *FrontEnd {
			f, app, screen, _ := secondBagFrontOf(t, nil, content)
			if err := f.SetMods(r.Rules, r.Set, false); err != nil {
				t.Fatal(err)
			}
			secondBagEnter(t, f, app, screen)
			return f
		}, func(t *testing.T, r modrt.Result) *FrontEnd {
			f := secondMissionFrontOf(t, content)
			if err := f.SetMods(r.Rules, r.Set, false); err != nil {
				t.Fatal(err)
			}
			return f
		}},
	} {
		t.Run(tc.base, func(t *testing.T) {
			r, err := modrt.Load(mods, tc.base, nil, modrt.Options{Report: func(s string) { t.Error(s) }})
			if err != nil || len(r.PageErrors) != 0 {
				t.Fatal(err, r.PageErrors)
			}
			memory := func(f *FrontEnd, key string) int32 {
				i := slices.IndexFunc(r.Rules.LiveFields(), func(f rules.LiveField) bool { return f.State && f.Key == key })
				return f.live.world.LiveValue(0, int32(i))
			}
			// play goes on until the familiar leaves, and tells the tick.
			play := func(f *FrontEnd, pet sim.EntityID) uint64 {
				units, sacks := len(f.live.world.Entities()), len(f.live.world.Sacks())
				for range 1000 {
					f.live.tick()
					if _, stands := f.live.world.Entity(pet); stands {
						continue
					}
					if memory(f, "left") != 0 || len(f.live.world.Entities()) != units-1 || len(f.live.world.Sacks()) != sacks {
						t.Fatal("the familiar left", memory(f, "left"), "seconds too early, or not alone")
					}
					return f.live.world.Tick()
				}
				t.Fatal("the familiar stays")
				return 0
			}
			f := tc.start(t, r)
			for i := 0; memory(f, "left") == 0; i++ {
				if i == 200 {
					t.Fatal("no familiar came")
				}
				f.live.tick()
			}
			pet := sim.EntityID(memory(f, "pet"))
			hero, _ := f.live.world.Entity(f.live.mission.ids[0])
			if e, stands := f.live.world.Entity(pet); !stands || e.Owner != hero.Owner || max(e.X-hero.X, hero.X-e.X, e.Y-hero.Y, hero.Y-e.Y) != 1 {
				t.Fatalf("the familiar %d is not beside the hero: %+v", pet, e)
			}
			for range 100 {
				f.live.tick()
			}
			raw := globalsSave(t, f, true)
			cold := tc.cold(t, r)
			open, town, err := cold.RestoreOriginal(raw)
			if err != nil || town {
				t.Fatal("mission LOAD", town, err)
			}
			app := cold.App("familiar again")
			app.Layout(1024, 768)
			if err := app.OpenMission(open); err != nil {
				t.Fatal(err)
			}
			if on, loaded := play(f, pet), play(cold, pet); on != loaded {
				t.Fatal("played on he leaves at tick", on, "and after the LOAD at", loaded)
			}
		})
	}
}

// unitLines are the units of w, each with what he wears and carries.
func unitLines(w *sim.World, who func(*sim.World, sim.EntityID) string) (out []string) {
	for _, e := range w.Entities() {
		line := fmt.Sprintf("%d: %s, wears", e.ID, who(w, e.ID))
		worn, _ := w.EquippedItems(e.ID)
		for _, it := range worn {
			line += fmt.Sprintf(" %x", it.Code)
		}
		pack, _ := w.CarriedStacks(e.ID)
		for _, it := range pack {
			line += fmt.Sprintf(", carries %d of %x", it.Count, it.Code)
		}
		out = append(out, line)
	}
	return out
}

// savedUnits are the units of a SAVE by class and key, the sizes of their
// Groups, the cells that name one, and the counts of the dead and the Sacks.
// None of them may have a key of gone.
func savedUnits(t *testing.T, raw []byte, gone []uint32) (out []string) {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	named := func(what string, key uint32) {
		if slices.Contains(gone, key) {
			t.Errorf("the SAVE still has %s of the removed unit %x", what, key)
		}
		out = append(out, fmt.Sprintf("%s %x", what, key))
	}
	for i := range doc.Objects {
		o := &doc.Objects[i]
		if o.Class == "Unit" || o.Class == "Human" || o.Class == "Humanoid" {
			key, err := savedStructureValue(o, "Identity")
			if err != nil {
				t.Fatal(err)
			}
			named("the "+o.Class, key)
		}
	}
	for _, p := range doc.Players {
		for _, g := range doc.Objects[p-1].Groups {
			n := 0
			for _, refs := range g.RefSlots {
				n += len(refs.Objects)
			}
			out = append(out, fmt.Sprintf("a Group of %d", n))
		}
	}
	for _, c := range doc.World.Cells {
		for _, key := range [2]uint32{c.GroundActor, c.AirActor} {
			if key != 0 {
				named(fmt.Sprintf("the cell %x", c.Cell), key)
			}
		}
	}
	slices.Sort(out)
	return append(out, fmt.Sprintf("%d dead, %d Sacks", len(doc.DeadActors), len(doc.World.Sacks)))
}
