package game

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/savedclass"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// modAreaGame is one game's mission in which a mage casts a Fire Ball that a
// mod's area_duration makes a lasting area. No cell layer holds such an area.
type modAreaGame struct {
	name  string
	start func(t *testing.T) *FrontEnd
	cast  func(f *FrontEnd)
	step  func(f *FrontEnd)
	// reload is a SAVE of f and a cold LOAD of the file change makes of it.
	reload func(t *testing.T, f *FrontEnd, change func([]byte) []byte) *FrontEnd
	// rows are the policies of the lying areas in the file's leaf.
	rows func(a *currentActionData) []*sim.CurrentAreaPolicy
	drop func(a *currentActionData)
}

func firstModAreaGame() modAreaGame {
	return modAreaGame{
		name: "first game",
		start: func(t *testing.T) *FrontEnd {
			f := castOrderFront(t)
			p := f.Table.Spells.(dbCollection)[2].params
			p[1], p[2], p[5], p[6], p[7] = 5, 1, 2, 20, 16
			p[8], p[9], p[11], p[16], p[17] = 3, 1, 6, 2, 2
			actors := f.live.world.Entities()
			actors[0].KnownSpells, actors[1].HP = 1<<2, actors[1].MaxHP
			w, err := sim.NewSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, nil, actors, nil, mapload.SpellRules(f.Table))
			if err != nil {
				t.Fatal(err)
			}
			startFixtureWorld(t, f, insertFixtureRuntimeIDs(w))
			return f
		},
		cast: func(f *FrontEnd) {
			sim.Step(f.live.world, []sim.Command{sim.CastAt(1, 2, sim.CellPoint{X: 12, Y: 10})})
		},
		step: func(f *FrontEnd) { sim.Step(f.live.world, nil) },
		reload: func(t *testing.T, f *FrontEnd, change func([]byte) []byte) *FrontEnd {
			raw, _, _ := saveCurrentEffect(t, f)
			if change != nil {
				raw = change(raw)
			}
			return openCurrentEffectSave(t, f, raw)
		},
		rows: func(a *currentActionData) (out []*sim.CurrentAreaPolicy) {
			for i := range a.NativeAreas {
				out = append(out, &a.NativeAreas[i].Policy)
			}
			return out
		},
		drop: func(a *currentActionData) { a.NativeAreas = nil },
	}
}

// secondModAreaGame LOADs a file whole, or by its records and rows alone.
func secondModAreaGame(bare bool) modAreaGame {
	content := func() secondMissionContent {
		c := secondSpellRootContent()
		p := c.spells[2].params
		p[9], p[11], p[16], p[17] = 2, 2, 2, 2
		// The mana cost and the Defensive that the hero's book holds.
		p[1], p[18] = 10, 0
		return c
	}
	name := "second game"
	if bare {
		name += ", records and rows"
	}
	return modAreaGame{
		name: name,
		start: func(t *testing.T) *FrontEnd {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), secondMissionFile(secondSpellRootHero(), secondMissionWholeStore(8, 1, 6)), 0o600); err != nil {
				t.Fatal(err)
			}
			f, _ := secondMissionLoadOf(t, content(), dir, "game0001.sav")
			return f
		},
		cast: func(f *FrontEnd) {
			for _, e := range f.live.world.Entities() {
				if f.live.world.HumanOwner(e.Owner) {
					f.live.pending = append(f.live.pending, sim.CastAt(e.ID, 2, sim.CellPoint{X: e.X + 2, Y: e.Y}))
				}
			}
			f.live.tick()
		},
		step: func(f *FrontEnd) { f.live.tick() },
		reload: func(t *testing.T, f *FrontEnd, change func([]byte) []byte) *FrontEnd {
			dir := t.TempDir()
			save, _, _ := f.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
			if _, err := save(true); err != nil {
				t.Fatalf("SAVE: %v", err)
			}
			entries, err := secondSaveFiles(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("the SAVE wrote %d files, %v", len(entries), err)
			}
			path := filepath.Join(dir, entries[0].Name)
			if bare {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				raw = withoutEngineLeaf(t, raw)
				if change != nil {
					raw = change(raw)
				}
				if err := os.WriteFile(path, raw, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cold, _ := secondMissionLoadOf(t, content(), dir, entries[0].Name)
			return cold
		},
		rows: func(a *currentActionData) (out []*sim.CurrentAreaPolicy) {
			for i := range a.Mission.Spells.Areas {
				out = append(out, &a.Mission.Spells.Areas[i].Policy)
			}
			return out
		},
		drop: func(a *currentActionData) { a.Mission.Spells.Areas = nil },
	}
}

// assertModAreaWorldEqual asks for one hash, or for no field that differs but
// those the comparison of its game leaves out.
func assertModAreaWorldEqual(t *testing.T, live, cold *sim.World, cut string) {
	t.Helper()
	if live.Hash() != cold.Hash() {
		assertCurrentWorldEqual(t, live, cold, cut)
	}
}

func modAreas(t *testing.T, w *sim.World) []sim.AreaSaveState {
	t.Helper()
	areas, err := w.NativeAreaSaveStates()
	if err != nil {
		t.Fatal(err)
	}
	return areas
}

// until steps f until ready holds.
func (g modAreaGame) until(t *testing.T, f *FrontEnd, ready func(*sim.World) bool) {
	t.Helper()
	for n := 0; !ready(f.live.world); n++ {
		if n == 400 {
			t.Fatal("the cast never came to it")
		}
		g.step(f)
	}
}

// lying is a mission whose Fire Ball has burnt for five steps.
func (g modAreaGame) lying(t *testing.T) *FrontEnd {
	t.Helper()
	f := g.start(t)
	g.cast(f)
	g.until(t, f, func(w *sim.World) bool { return len(modAreas(t, w)) == 1 })
	for range 5 {
		g.step(f)
	}
	if a := modAreas(t, f.live.world); len(a) != 1 || a[0].Mode != sim.AreaModeCloud || len(a[0].Cells) == 0 {
		t.Fatalf("no lasting Fire Ball lies: %+v", a)
	}
	return f
}

// ofAScript is a mission whose script has cast three: a Fire Ball that burns
// on the hero, one in flight, and one that waits for the next step.
func (g modAreaGame) ofAScript(t *testing.T) *FrontEnd {
	t.Helper()
	f := g.start(t)
	w := f.live.world
	heroes := w.Entities()
	hero := heroes[slices.IndexFunc(heroes, func(e sim.Entity) bool { return w.HumanOwner(e.Owner) })]
	on := rules.SpellPlace{Unit: rules.Target{Recipient: rules.Recipient{ID: uint32(hero.ID)}}, OnUnit: true}
	beside := rules.SpellPlace{X: hero.X + 4, Y: hero.Y}
	cast := func(e rules.Event, at rules.SpellPlace) {
		if why, err := e.Act.CastSpell(rules.SpellCast{Spell: "Fire_Ball", From: on, At: at}); why != "" || err != nil {
			t.Error("the script casts no Fire Ball:", why, err)
		}
	}
	flies, waits := false, false
	w.SetRules(w.Rules().WithDecision(rules.MissionSecond, rules.Decision{Calls: 1, Decide: func(e rules.Event, over bool) int64 {
		if !over && len(w.CellEffects()) != 0 && !flies {
			flies = true
			cast(e, beside)
		} else if !over && len(w.CellEffects())+w.PendingSpellDeliveries() == 0 {
			cast(e, on)
		}
		return 0
	}}).WithDecision(rules.BeforeDamage, rules.Decision{Calls: 99, Decide: func(e rules.Event, over bool) int64 {
		if !over && flies && !waits && w.PendingSpellDeliveries() != 0 {
			waits = true
			cast(e, beside)
		}
		return rules.Missed
	}}))
	g.until(t, f, func(w *sim.World) bool { return len(w.ScriptCasts()) != 0 })
	c, a := w.ScriptCasts()[0], modAreas(t, w)
	d := w.NativeSpellDeliverySaveStates()
	if !c.Script || c.Source != hero.ID || !c.HasSource || len(a) != 1 || !a[0].Policy.Script || len(d) != 1 || !d[0].Policy.Script {
		t.Fatalf("the spells of the script: waiting %+v, lying %+v, in flight %+v", c, a, d)
	}
	return f
}

// telling makes the scripts of f write what they are told into log.
func telling(f *FrontEnd, log *[]string) {
	r := f.live.world.Rules().WithDecision(rules.MissionSecond, rules.Decision{})
	for _, kind := range []rules.EventKind{rules.BeforeDamage, rules.Damage, rules.SpellHit} {
		r = r.WithDecision(kind, rules.Decision{Calls: 99, Decide: func(e rules.Event, _ bool) int64 {
			*log = append(*log, fmt.Sprintf("%d %s %s: %d by %d, %d", kind, e.Cause, e.Spell, e.Enemy.ID, e.Hero.ID, e.Damage))
			if kind == rules.BeforeDamage {
				return rules.Missed
			}
			return 0
		}})
	}
	f.live.world.SetRules(r)
}

// A Fire Ball that a mod makes a lasting area goes on after SAVE and LOAD as in
// the run without one, whether it lies, flies or is about to land. So do those
// of a script, and the scripts are told of them the same: they are asked about
// the harm and hear of no damage and no hit. Without its row it costs that area
// alone.
func TestAModsLastingAreaWithoutACellLayerSurvivesSaveAndLoad(t *testing.T) {
	flight := func(released bool) func(t *testing.T, g modAreaGame) *FrontEnd {
		return func(t *testing.T, g modAreaGame) *FrontEnd {
			f := g.start(t)
			g.cast(f)
			g.until(t, f, func(w *sim.World) bool {
				d := w.NativeSpellDeliverySaveStates()
				return len(d) == 1 && d[0].Released == released
			})
			if !released {
				g.step(f)
			}
			return f
		}
	}
	cases := []struct {
		name string
		at   func(t *testing.T, g modAreaGame) *FrontEnd
		only bool // the first game's alone: the second mage's area is short
		tell bool // the scripts of both runs are listened to
	}{
		{"in flight", flight(false), false, false},
		{"released", flight(true), false, false},
		{"lying", func(t *testing.T, g modAreaGame) *FrontEnd { return g.lying(t) }, false, false},
		{"of a script", func(t *testing.T, g modAreaGame) *FrontEnd { return g.ofAScript(t) }, false, true},
		{"two over each other", func(t *testing.T, g modAreaGame) *FrontEnd {
			f := g.lying(t)
			g.cast(f)
			g.until(t, f, func(w *sim.World) bool { return len(modAreas(t, w)) == 2 })
			return f
		}, true, false},
	}
	for i, g := range []modAreaGame{firstModAreaGame(), secondModAreaGame(false), secondModAreaGame(true)} {
		for _, tc := range cases {
			if tc.only && i != 0 {
				continue
			}
			t.Run(g.name+"/"+tc.name, func(t *testing.T) {
				live := tc.at(t, g)
				cold, lain := g.reload(t, live, nil), false
				var told, loaded []string
				if tc.tell {
					telling(live, &told)
					telling(cold, &loaded)
				}
				for n := 0; ; n++ {
					want, got := live.live.world, cold.live.world
					cut := fmt.Sprintf("step %d", n)
					if a, b := modAreas(t, want), modAreas(t, got); !reflect.DeepEqual(a, b) {
						t.Fatalf("%s: the loaded areas %+v, the live %+v", cut, b, a)
					}
					if a, b := want.PendingSpellDeliveries(), got.PendingSpellDeliveries(); a != b {
						t.Fatalf("%s: %d spells in flight after the LOAD, %d without it", cut, b, a)
					}
					if a, b := want.ScriptCasts(), got.ScriptCasts(); !slices.Equal(a, b) {
						t.Fatalf("%s: the loaded casts %+v, the live %+v", cut, b, a)
					}
					assertModAreaWorldEqual(t, want, got, cut)
					lies := len(want.CellEffects()) != 0
					if lain = lain || lies; lain && !lies {
						break
					}
					if n == 400 {
						t.Fatal("the area never ends")
					}
					if n == 10 {
						cold = g.reload(t, cold, nil)
						if tc.tell {
							telling(cold, &loaded)
						}
					}
					g.step(live)
					g.step(cold)
				}
				for n := range 3 {
					g.step(live)
					g.step(cold)
					assertModAreaWorldEqual(t, live.live.world, cold.live.world, fmt.Sprintf("step %d after the end", n+1))
				}
				ask := fmt.Sprintf("%d script Fire_Ball: ", rules.BeforeDamage)
				if !slices.Equal(told, loaded) || (len(told) != 0) != tc.tell || slices.ContainsFunc(told, func(s string) bool { return !strings.HasPrefix(s, ask) }) {
					t.Fatalf("the scripts are told %q, after the LOAD %q", told, loaded)
				}
			})
		}
	}
	// With the mod off a Fire Ball burns on as it lies. A spell the mod brought
	// ends as it is loaded, and nothing of it comes back.
	for _, brought := range []bool{false, true} {
		g := firstModAreaGame()
		t.Run(fmt.Sprintf("%s/mod off, a spell of the mod %v", g.name, brought), func(t *testing.T) {
			live := g.lying(t)
			live.Table.Mods.Set = mod.Set{Mods: []mod.SetEntry{{ID: "extra", Version: "1", Digest: "e"}}}
			raw, doc, _ := saveCurrentEffect(t, live)
			want, kept := modAreas(t, live.live.world), []ui.ModMismatchRow(nil)
			if brought {
				number, _ := rules.BroughtSpellNumber(rules.SpellGameFirst, "Ice_Missile")
				for i := range doc.Objects {
					if doc.Objects[i].Class == savedclass.AreaEffectName {
						savedObjectSetValue(&doc.Objects[i], "T0C", uint32(number))
					}
				}
				var err error
				if raw, err = sav.EncodeDocumentData(doc); err != nil {
					t.Fatal(err)
				}
				want, kept = nil, []ui.ModMismatchRow{{Kind: ui.ModMismatchCast, What: "Ice_Missile"}}
			}
			keptPasses(t, raw, kept, nil, g.modOff(t, live, func(t *testing.T, got []sim.AreaSaveState) {
				if len(got) != len(want) {
					t.Fatalf("%d areas lie after the LOAD, want %d", len(got), len(want))
				}
				for i, a := range got {
					if b := want[i]; a.Spell != b.Spell || a.Remaining != b.Remaining || !slices.Equal(a.Cells, b.Cells) {
						t.Fatalf("the area lies as %+v, want %+v", a, b)
					}
				}
			}))
		})
	}
	for _, g := range []modAreaGame{firstModAreaGame(), secondModAreaGame(true)} {
		t.Run(g.name+"/no row", func(t *testing.T) {
			g.withoutRow(t, func(a *currentActionData) {
				if len(g.rows(a)) != 1 {
					t.Fatalf("the file holds %d area rows, want one", len(g.rows(a)))
				}
				g.drop(a)
			})
		})
		t.Run(g.name+"/a row off the map", func(t *testing.T) {
			g.withoutRow(t, func(a *currentActionData) {
				rows := g.rows(a)
				if len(rows) != 1 || len(rows[0].RingCells) == 0 {
					t.Fatalf("the area row names no cell: %+v", rows)
				}
				rows[0].RingCells = []uint16{0xffff}
			})
		})
	}
}

// modOff LOADs raw as a player whose mod is on or off does, and SAVEs it. Off,
// Fire Ball burns no ground. held is asked for the areas after the LOAD.
func (g modAreaGame) modOff(t *testing.T, source *FrontEnd, held func(*testing.T, []sim.AreaSaveState)) func([]byte, bool) ([]byte, error) {
	return func(raw []byte, on bool) ([]byte, error) {
		f, table := currentPoolFixtureFront(t, 91, 92), *source.Table
		if !on {
			spells := slices.Clone(table.Spells.(dbCollection))
			spells[2].params = slices.Clone(spells[2].params)
			spells[2].params[11] = 0
			table.Spells, table.Mods.Set = spells, mod.Set{}
		}
		f.Table, f.Humans = &table, source.Humans
		open, town, listed := f.RestoreOriginal(raw)
		if town || open == nil {
			t.Fatalf("mission LOAD: town %v, %v", town, listed)
		}
		if err := f.App("area of a mod").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		held(t, modAreas(t, f.live.world))
		if a, b := len(source.live.world.Entities()), len(f.live.world.Entities()); a != b {
			t.Fatalf("%d units after the LOAD, %d before it", b, a)
		}
		again, _, a := saveCurrentEffect(t, f)
		if len(a.NativeAreas) != len(modAreas(t, f.live.world)) {
			t.Fatalf("the file holds %d area rows for %d areas", len(a.NativeAreas), len(modAreas(t, f.live.world)))
		}
		return again, listed
	}
}

// changedAreaRows is raw with its leaf changed.
func changedAreaRows(t *testing.T, raw []byte, change func(*currentActionData)) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	leaf, held, err := sav.NativeActions(doc.State)
	if err != nil || !held {
		t.Fatalf("the file holds no rows: %v", err)
	}
	a, err := decodeCurrentActions(leaf)
	if err != nil {
		t.Fatal(err)
	}
	change(a)
	if leaf, err = json.Marshal(a); err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeActions(&doc.State, leaf); err != nil {
		t.Fatal(err)
	}
	out, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// withoutRow LOADs a lying area whose row change takes or spoils: the file
// opens, the area ends, and the mission saves again before and after its end.
func (g modAreaGame) withoutRow(t *testing.T, change func(*currentActionData)) {
	t.Helper()
	live := g.lying(t)
	cold := g.reload(t, live, func(raw []byte) []byte { return changedAreaRows(t, raw, change) })
	for step := range 3 {
		for _, a := range modAreas(t, cold.live.world) {
			if step != 0 || len(a.Cells) != 0 {
				t.Fatalf("step %d: the area without its row lies on: %+v", step, a)
			}
		}
		cold = g.reload(t, cold, nil)
		g.step(cold)
	}
	if a, b := len(live.live.world.Entities()), len(cold.live.world.Entities()); a != b {
		t.Fatalf("%d units after the LOAD, %d before it", b, a)
	}
}
