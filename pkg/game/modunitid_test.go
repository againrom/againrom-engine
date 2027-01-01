package game

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// A unit's id a mod keeps in its memory names the same unit after SAVE and a
// cold LOAD, in a mission begun here and in one loaded from an original file,
// and no later unit takes a number that was given. Units that came and left
// leave holes in the numbers, so units numbered anew would answer to others.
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
			field := func(key string) int32 {
				i := slices.IndexFunc(r.Rules.LiveFields(), func(f rules.LiveField) bool { return f.State && f.Key == key })
				if i < 0 {
					t.Fatalf("the mod has no memory %q", key)
				}
				return int32(i)
			}
			// who is a unit by what LOAD does not number.
			who := func(w *sim.World, id sim.EntityID) string {
				e, ok := w.Entity(id)
				if !ok {
					return "nobody"
				}
				return fmt.Sprintf("the unit at %d,%d, health %d of %d, player %d, type %d, map unit %d", e.X, e.Y, e.HP, e.MaxHP, e.Owner, e.TypeID, e.MapUnitID)
			}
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
				c, err := mapload.CreatureOfRow(tc.creature, f.Table, mapload.DifficultyNormal)
				if err != nil {
					t.Fatal(err)
				}
				hero, _ := w.Entity(f.live.mission.ids[0])
				c.Actor.Owner = hero.Owner
				id, err := w.CheatSummon(c.Actor, c.Pack, c.Worn, hero.X+3, hero.Y)
				if err != nil {
					t.Fatal(err)
				}
				if id != next+3 {
					t.Fatalf("the new unit has the number %d, want %d", id, next+3)
				}
				f.live.rememberCreatedActor(id, c.Name)
				f.live.tick()
				w, ids[made] = f.live.world, id
				last = id + 2
				w.ReserveEntityIDs([]sim.EntityID{last}) // two more came and left
				want := map[string]string{}
				for key, id := range ids {
					if !w.SetStateValue(0, field(key), int32(id)) {
						t.Fatalf("the memory %q refused the number %d", key, id)
					}
					if want[key] = who(w, id); want[key] == "nobody" {
						t.Fatalf("%s: no unit has the number %d before the SAVE", key, id)
					}
				}
				raw := globalsSave(t, f, true)
				f = load(t, under(t, tc.cold(t), r), raw)
				for key, id := range ids {
					kept := sim.EntityID(f.live.world.LiveValue(0, field(key)))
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
	}
}
