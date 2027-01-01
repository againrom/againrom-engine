package game

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// keptPasses loads a save with its mod off, saves and loads it twice so, then
// turns the mod on: the list opens at the first LOAD of each state alone.
func keptPasses(t *testing.T, raw []byte, kept, back []ui.ModMismatchRow, pass func(raw []byte, on bool) (again []byte, err error)) {
	t.Helper()
	for i, p := range []struct {
		on   bool
		want []ui.ModMismatchRow
	}{{false, kept}, {false, nil}, {true, back}, {true, nil}} {
		again, err := pass(raw, p.on)
		var rows []ui.ModMismatchRow
		if err != nil {
			rows = modLoadRows(t, err)
		}
		if !slices.Equal(rows, p.want) {
			t.Fatalf("LOAD %d with the mod on %v lists %+v, want %+v", i+1, p.on, rows, p.want)
		}
		raw = again
	}
}

// fightAndSave sets the hero and the map's unit of player 3 on the units that
// came back, and those on them. The loaded file has no record of the returned
// ones, and a SAVE in the fight still opens in cold with every target.
func fightAndSave(t *testing.T, f, cold *FrontEnd, back []sim.Entity) {
	t.Helper()
	hero, foe := f.live.mission.ids[0], poolEntity(t, f.live.world, 92).ID
	f.live.pending = append(f.live.pending, sim.SetRelation(3, sim.SelfSlot, 3, 1), sim.SetRelation(sim.SelfSlot, 3, 3, 1))
	for _, e := range back {
		enemy := foe
		if e.Owner == 3 {
			enemy = hero
		}
		f.live.pending = append(f.live.pending, sim.Attack(enemy, e.ID), sim.Attack(e.ID, enemy))
	}
	for range 4 {
		f.live.tick()
	}
	// The numbers of the units are the file's: they are told by their cells.
	aims := func(w *sim.World) (out [][4]int32) {
		for _, e := range w.Entities() {
			if id, kind, ok := e.RequestedAttackTarget(); ok && kind == sim.AttackTargetUnit {
				v, _ := w.Entity(id)
				out = append(out, [4]int32{e.X, e.Y, v.X, v.Y})
			}
		}
		slices.SortFunc(out, func(a, b [4]int32) int { return slices.Compare(a[:], b[:]) })
		return out
	}
	w := f.live.world
	want := aims(w)
	for _, id := range []sim.EntityID{hero, foe} {
		e, _ := w.Entity(id)
		if at, _, ok := e.RequestedAttackTarget(); !ok || !slices.ContainsFunc(back, func(b sim.Entity) bool { return b.ID == at }) {
			t.Fatalf("unit %d aims at no returned unit: %+v", id, e)
		}
	}
	open, town, err := cold.RestoreOriginal(globalsSave(t, f, true))
	if err != nil || town || open == nil {
		t.Fatalf("the LOAD of a fight: town %v, %v", town, err)
	}
	if err := cold.App("fight").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if got := aims(cold.live.world); !slices.Equal(got, want) {
		t.Fatalf("after the LOAD they aim %v, want %v", got, want)
	}
}

// shootAndSave lets the hero and the map's unit of player 3 shoot at made, who
// was made since the LOAD, and him at them. Each tick is saved until he lies
// dead with his things on the ground. The saves with the shots in flight and
// after the fall open with every shot at its target and the things there.
func shootAndSave(t *testing.T, f *FrontEnd, cold func() *FrontEnd, made sim.EntityID) {
	t.Helper()
	const potion, falls, last = 0x0e02, 8, 200
	hero, foe := f.live.mission.ids[0], poolEntity(t, f.live.world, 92).ID
	f.live.world.CheatGod(hero) // his fall would end the mission
	if !f.live.world.CheatAddItem(made, sim.PlainStack(potion, 2)) {
		t.Fatalf("unit %d took no potions", made)
	}
	shoot := func(from, at sim.EntityID) {
		x, y, _ := f.live.world.ProjectilePoint(from)
		if _, ok := f.live.world.ReleaseCast(sim.CastRecord{Caster: from, Picture: 1, Phases: 1, X: x, Y: y, Target: at, HasTarget: true, Segments: 40}); !ok {
			t.Fatalf("no shot flies from %d at %d", from, at)
		}
	}
	// The shots at the living, by the cells of their targets.
	shots := func(w *sim.World) (out [][2]int32) {
		for _, d := range w.SavedWorldEffectDrivers().Projectiles {
			if e, ok := w.Entity(d.Target); ok && e.Alive() && d.HasTarget && !d.Retired && !d.TargetDetached {
				out = append(out, [2]int32{e.X, e.Y})
			}
		}
		slices.SortFunc(out, func(a, b [2]int32) int { return slices.Compare(a[:], b[:]) })
		return out
	}
	opens := func(raw []byte, want [][2]int32, sacks int) {
		t.Helper()
		g := cold()
		open, town, err := g.RestoreOriginal(raw)
		if err != nil || town || open == nil {
			t.Fatalf("the LOAD of a shot: town %v, %v", town, err)
		}
		if err := g.App("shots").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		if got := shots(g.live.world); !slices.Equal(got, want) || g.live.world.SackCount() != sacks {
			t.Fatalf("after the LOAD the shots aim at %v and %d sacks lie, want %v and %d", got, g.live.world.SackCount(), want, sacks)
		}
	}
	lay := f.live.world.SackCount()
	for tick := range last {
		if tick == 0 || tick == falls {
			shoot(hero, made)
			shoot(foe, made)
			shoot(made, hero)
		}
		if e, ok := f.live.world.Entity(made); tick == falls && ok && e.Alive() {
			headlessDamage(t, f.live.world, made, e.HP+10) // a body leaves its things at -10
		}
		f.live.tick()
		raw, w := globalsSave(t, f, true), f.live.world
		if tick == 1 {
			if len(shots(w)) < 3 {
				t.Fatalf("the shots in flight are %v", shots(w))
			}
			opens(raw, shots(w), w.SackCount())
		}
		if e, stands := w.Entity(made); tick >= falls && (!stands || !e.Alive()) && w.SackCount() > lay {
			opens(raw, shots(w), w.SackCount())
			return
		}
	}
	t.Fatalf("unit %d dropped nothing in %d ticks", made, last)
}

// What an off mod's save holds is named as kept, stays through SAVEs without
// the mod and comes back once with it, to its holder and its place.
func TestASaveKeepsWhatAnOffModHolds(t *testing.T) {
	const extra = "extra"
	for _, name := range []string{"pack", "guest", "stack", "hand", "layer", "foe", "corpse", "sack"} {
		t.Run("mission "+name, func(t *testing.T) {
			front := func() *FrontEnd { return globalsMillFront(t, globalsMillFolder) }
			f := front()
			if name == "hand" {
				f = currentArchiveFixture(t)
				front = func() *FrontEnd { return itemMutationFront(t, 1) }
				if err := f.SetMods(f.Table.Rules, modTestSet(150), false); err != nil {
					t.Fatal(err)
				}
			} else {
				openExtendedMission(t, f, 40)
			}
			off := f.ModSet()
			on := off
			on.Mods = append(slices.Clone(off.Mods), mod.SetEntry{ID: extra, Version: "1", Digest: "e"})
			w, hero := f.live.world, f.live.mission.ids[0]
			actor, who := hero, cmp.Or(f.live.mission.party[0].Name, f.live.shownName(hero))
			item := mapload.ModItem{Mod: extra, Key: "ring", Code: 0x0e71, StandInCode: 0x0e02}
			kind, count, added := ui.ModMismatchItemPack, uint32(1), true
			back := ui.ModMismatchRow{Kind: kind, Fate: ui.ModFateReturned, Who: who, Mod: extra, What: item.Key}
			switch name {
			case "stack":
				count = 3
				added = w.CheatAddItem(hero, sim.PlainStack(item.Code, count))
			case "hand":
				stock := sim.Stock{ID: hero}
				stock.EquippedItems[0] = shieldWearWeapon(swGreatswordCode)
				added = w.ReplaceStock(stock)
				item.Code, item.Row = swGreatswordCode, uint8(data.ItemCode(swGreatswordCode).D())
				item.StandInCode, item.StandInRow = item.Code, item.Row
				kind, back.Kind = ui.ModMismatchItemWorn, ui.ModMismatchItemWorn
			case "layer":
				item.Position = mod.WearPosition{Key: "cloak", Slot: sim.EquipSlots + 1}
				added = w.SetPositions(hero, []sim.Position{{Key: "cloak", Slot: item.Position.Slot, Item: sim.PlainItem(item.Code)}})
				kind, back.Kind = ui.ModMismatchItemWorn, ui.ModMismatchItemWorn
			case "foe":
				i := slices.IndexFunc(w.Entities(), func(e sim.Entity) bool { return !slices.Contains(f.live.mission.ids, e.ID) })
				if i < 0 {
					t.Fatal("no other actor")
				}
				e := w.Entities()[i]
				actor = e.ID
				who = cmp.Or(f.live.shownName(actor), sourceActorDefinitionName(f.Table, e.SourceBinding), "a unit")
				back.Who = who
				added = w.CheatAddItem(actor, sim.PlainStack(item.Code, 1))
			case "corpse":
				actor, who, back.Who = 77, "a unit", "a unit"
				if err := w.ImportCurrentTerminalActors([]sim.CurrentTerminalActor{{ID: actor, HP: -601, Stage: 4, Cell: 0x0f0f, MaxHP: 31, MaxHPPresent: true}}); err != nil {
					t.Fatal(err)
				}
				body := sim.BodyEntity(raiseSAVBody(actor, sim.DecayBones, -601, 0))
				body.X, body.Y, body.MaxHP, body.TokenSize, body.Capacity = 15, 15, 31, 1, data.UnitCapacity()
				if err := w.RestoreDeadBodies([]sim.DeadBody{{ID: actor, Body: &body, Carried: []sim.ItemStack{sim.PlainStack(item.Code, 1)}}}); err != nil {
					t.Fatal(err)
				}
			default:
				added = w.CheatAddItem(hero, sim.PlainStack(item.Code, 1))
				if name == "pack" || name == "guest" || !added {
					break
				}
				// The sack held nothing else, so it is gone with the thing, and
				// the first hero gets it back.
				e, _ := w.Entity(hero)
				pack, _ := w.CarriedStacks(hero)
				slot := slices.IndexFunc(pack, func(s sim.ItemStack) bool { return s.Code == item.Code })
				sim.Step(w, []sim.Command{sim.DropCarried(hero, sim.ItemSlot(slot), sim.CellPoint{X: e.X, Y: e.Y})})
				kind, who, added = ui.ModMismatchGround, "", len(w.Sacks()) == 1
			}
			if !added {
				t.Fatal("the fixture did not take the thing")
			}
			f.Table.Mods.Items, f.Table.Mods.Set = []mapload.ModItem{item}, on
			// held counts the thing over every place of the World that can hold it.
			held := func(w *sim.World) (n uint32, worn bool) {
				packs := [][]sim.ItemStack{}
				for _, e := range w.Entities() {
					pack, _ := w.CarriedStacks(e.ID)
					packs = append(packs, pack)
					hands, _ := w.EquippedItems(e.ID)
					things := hands[:]
					for _, p := range w.Positions(e.ID) {
						things = append(things, p.Item)
					}
					for _, it := range things {
						if it.Code == item.Code {
							n, worn = n+1, e.ID == actor
						}
					}
				}
				for _, b := range w.DeadBodies() {
					packs = append(packs, b.Carried)
				}
				for _, s := range slices.Concat(packs...) {
					if s.Code == item.Code {
						n += s.Count
					}
				}
				for _, s := range w.Sacks() {
					for _, code := range s.Items {
						if code == item.Code {
							n++
						}
					}
				}
				return n, worn
			}
			if n, _ := held(w); n != count {
				t.Fatalf("the fixture holds %d things, want %d", n, count)
			}
			backs := []ui.ModMismatchRow{back}
			if name == "guest" {
				backs = nil
			}
			keptPasses(t, globalsSave(t, f, true), []ui.ModMismatchRow{{Kind: kind, Fate: ui.ModFateKept, Who: who, Mod: extra, What: item.Key}}, backs,
				func(raw []byte, enabled bool) ([]byte, error) {
					g := front()
					g.Table.Rules, g.Table.Mods.Set, g.Table.Mods.Items = f.Table.Rules, off, nil
					want := uint32(0)
					if enabled {
						g.Table.Mods.Set, g.Table.Mods.Items, want = on, []mapload.ModItem{item}, count
					}
					open, town, listed := g.RestoreOriginal(raw)
					if town || open == nil {
						t.Fatalf("mission LOAD: town %v, %v", town, listed)
					}
					if err := g.App("kept things").OpenMission(open); err != nil {
						t.Fatal(err)
					}
					if name == "guest" {
						// Its holder waits in another mission: it stays put away here.
						want = 0
						if k := g.Town.kept; k == nil || len(k.Things) != 1 {
							t.Fatalf("with the mod on %v the save keeps %+v", enabled, k)
						}
						g.Town.kept = &keptPart{Things: slices.Clone(g.Town.kept.Things)}
						g.Town.kept.Things[0].Member, g.Town.kept.Things[0].Guest = "npc:23", "extra/far"
					}
					n, worn := held(g.live.world)
					if n != want || enabled && worn != (back.Kind == ui.ModMismatchItemWorn) {
						t.Fatalf("with the mod on %v the mission holds %d things, worn %v; want %d", enabled, n, worn, want)
					}
					return globalsSave(t, g, true), listed
				})
		})
	}
	// The units of dragonClass leave without the mod. Two that share a map
	// number are both built from their records alone. Those of a script have no
	// map number: the player ordered two of the mod's and one of the game's,
	// and two of the mod's of another owner stand in one Group.
	const dragonClass = poolFixtureClass + 1
	unit := func(id uint16, class int16, x uint32) synth.ALMUnit {
		return synth.ALMUnit{X: x<<8 | 128, Y: 16<<8 | 128, UnitID: id, ClassID: class}
	}
	foe := unit(92, poolFixtureClass, 28)
	foe.Owner = 3
	for name, units := range map[string][]synth.ALMUnit{
		"creature":              {unit(91, dragonClass, 15), unit(92, poolFixtureClass, 18)},
		"creatures of a script": {unit(91, dragonClass, 15), foe},
		"creatures":             {unit(94, dragonClass, 12), unit(94, poolFixtureClass, 15), unit(95, dragonClass, 18), unit(95, poolFixtureClass, 21), unit(91, poolFixtureClass, 24)},
	} {
		for _, bare := range []bool{false, true} {
			t.Run(fmt.Sprintf("mission %s, records alone %v", name, bare), func(t *testing.T) {
				m := extendedScriptMap(t, units)
				// The row names a text of the mod, which the list shows.
				dir := t.TempDir()
				writeModText(t, dir, mod.StringsFile("en"), "\"creature_dragon\" = \"Ice Dragon\"\n")
				words := classWords([]mod.Creature{{RowHead: mod.RowHead{Dir: dir}, Key: "dragon", Name: "creature_dragon"}, {Key: "wolf", Name: "Wolf.5"}}, "en",
					func(c mod.Creature) (mod.RowHead, string, string) { return c.RowHead, c.Key, c.Name })
				if words["wolf"] != "Wolf.5" {
					t.Fatalf("a name as written reads %q", words["wolf"])
				}
				front := func(enabled bool) *FrontEnd {
					f := extendedScriptFront(t, m)
					if enabled {
						rows := f.Table.Units.(dbCollection)
						f.Table.Units = append(slices.Clone(rows), dbEntry{name: "dragon", params: data.WithUnitKeyPair(rows[1].params, dragonClass, 0)})
						f.Table.Mods.Set = mod.Set{Mods: []mod.SetEntry{{ID: extra, Version: "1", Digest: "e"}}}
						f.Table.Mods.UnitNames = classNames(map[int]keyStatement{dragonClass: {extra, "dragon"}},
							map[int]mapload.ModCreature{len(rows): {Key: "dragon"}}, words)
					}
					return f
				}
				dragons := func(w *sim.World) []sim.Entity {
					return slices.DeleteFunc(w.Entities(), func(e sim.Entity) bool { return e.TypeID != dragonClass })
				}
				f := front(true)
				w := openExtendedMission(t, f, 40)
				if name == "creatures of a script" {
					hero, _ := w.Entity(f.live.mission.ids[0])
					last, other := f.Table.Units.Len()-1, uint32(3)
					if w.HumanOwner(other) || !w.HumanOwner(hero.Owner) {
						t.Fatalf("the hero is of player %d", hero.Owner)
					}
					var orders []sim.Command
					for i, v := range []struct {
						row        int
						owner, tag uint32
					}{{last, hero.Owner, 1}, {last, hero.Owner, 1}, {1, hero.Owner, 1}, {last, other, 2}, {last, other, 2}} {
						c, err := mapload.CreatureOfRow(v.row, f.Table, mapload.DifficultyNormal)
						if err != nil {
							t.Fatal(err)
						}
						c.Actor.Owner = v.owner
						id, err := w.CheatSummon(c.Actor, c.Pack, c.Worn, 23+2*int32(i), 25)
						if err != nil {
							t.Fatal(err)
						}
						f.live.rememberCreatedActor(id, c.Name)
						orders = append(orders, sim.GroupStance(id, sim.OrderStandGround, v.tag))
					}
					f.live.pending = append(f.live.pending, orders...)
					f.live.tick()
					w = f.live.world
				}
				was, all := dragons(w), len(w.Entities())
				const potion = 0x0e02
				if len(was) == 0 || !w.CheatAddItem(was[0].ID, sim.PlainStack(potion, 2)) {
					t.Fatal("no creature took the potions")
				}
				view := f.live.view.SaveApplication()
				view.Selection = []uint32{uint32(was[0].ID), uint32(f.live.mission.ids[0])}
				view.Groups[1] = view.Selection[:1]
				if err := f.live.view.RestoreSaveApplication(view); err != nil {
					t.Fatal(err)
				}
				raw := globalsSave(t, f, true)
				if bare {
					raw = hiredActorWithoutSupplement(t, raw)
				}
				row := ui.ModMismatchRow{Kind: ui.ModMismatchCreature, Fate: ui.ModFateKept, Mod: extra, What: "Ice Dragon"}
				if len(was) > 1 {
					row.What = fmt.Sprintf("Ice Dragon x%d", len(was))
				}
				back := row
				back.Fate = ui.ModFateReturned
				var last []byte
				pass := func(raw []byte, enabled bool) ([]byte, error) {
					g := front(enabled)
					open, town, listed := g.RestoreOriginal(raw)
					if town || open == nil {
						t.Fatalf("mission LOAD: town %v, %v", town, listed)
					}
					if err := g.App("kept creature").OpenMission(open); err != nil {
						t.Fatal(err)
					}
					now := dragons(g.live.world)
					if !enabled {
						view := g.live.view.SaveApplication()
						hero := []uint32{uint32(g.live.mission.ids[0])}
						if len(now) != 0 || len(g.live.world.Entities()) != all-len(was) || !slices.Equal(view.Selection, hero) || len(view.Groups[1]) != 0 {
							t.Fatalf("without the mod %d creatures of %d units stand, selected %v and %v, want the hero %v alone",
								len(now), len(g.live.world.Entities()), view.Selection, view.Groups[1], hero)
						}
						last = globalsSave(t, g, true)
						return last, listed
					}
					if len(now) != len(was) || len(g.live.world.Entities()) != all {
						t.Fatalf("%d creatures of %d units came back, want %d of %d", len(now), len(g.live.world.Entities()), len(was), all)
					}
					for _, old := range was {
						i := slices.IndexFunc(now, func(e sim.Entity) bool { return e.MapUnitID == old.MapUnitID && e.X == old.X && e.Y == old.Y })
						if i < 0 || now[i].HP != old.HP || now[i].Owner != old.Owner {
							t.Fatalf("creature %d came back as %+v", old.MapUnitID, now)
						}
						pack, _ := g.live.world.CarriedStacks(now[i].ID)
						if first := old.ID == was[0].ID; first != (len(pack) == 1) || first && (pack[0].Code != potion || pack[0].Count != 2) {
							t.Fatalf("creature %d came back with %v", old.MapUnitID, pack)
						}
					}
					last = globalsSave(t, g, true)
					if name == "creatures of a script" {
						fightAndSave(t, g, front(true), now)
					}
					if name == "creatures of a script" && listed != nil {
						// At this LOAD alone they came back: the next file has their records.
						again := func() *FrontEnd { return front(true) }
						shootAndSave(t, g, again, now[len(now)-1].ID)
						c, err := mapload.CreatureOfRow(1, g.Table, mapload.DifficultyNormal)
						if err != nil {
							t.Fatal(err)
						}
						c.Actor.Owner = 3
						id, err := g.live.world.CheatSummon(c.Actor, c.Pack, c.Worn, 30, 20)
						if err != nil {
							t.Fatal(err)
						}
						g.live.rememberCreatedActor(id, c.Name)
						shootAndSave(t, g, again, id)
					}
					return last, listed
				}
				for range 2 {
					keptPasses(t, raw, []ui.ModMismatchRow{row}, []ui.ModMismatchRow{back}, pass)
					raw = last
				}
			})
		}
	}
	t.Run("mission building", func(t *testing.T) {
		f, snapshot, w, _, _ := currentBuildingRootCandidate(t, true)
		withLoadedCellPlanes(t, f, w)
		off := f.ModSet()
		on := off
		on.Mods = append(slices.Clone(off.Mods), mod.SetEntry{ID: extra, Version: "1", Digest: "e"})
		named := func(n int) map[int]mapload.ModClassName {
			return map[int]mapload.ModClassName{n: {Mod: extra, Key: "hut"}}
		}
		f.Table.Mods.Set, f.Table.Mods.BuildingNames = on, named(1)
		kind := 1 // the mod gives the class another number at each LOAD with it
		snapshot.modNames = f.namesOfMission(f.live.mission.state)
		snapshot.World, _ = w.MarshalBinary()
		raw, err := f.ExportCurrentSave(snapshot, "kept building")
		if err != nil {
			t.Fatal(err)
		}
		row := ui.ModMismatchRow{Kind: ui.ModMismatchBuilding, Fate: ui.ModFateKept, Mod: extra, What: "hut x2"}
		back := row
		back.Fate = ui.ModFateReturned
		keptPasses(t, raw, []ui.ModMismatchRow{row}, []ui.ModMismatchRow{back}, func(raw []byte, enabled bool) ([]byte, error) {
			g, table := cellStateFront(t), *f.Table
			table.Mods.Set, table.Mods.BuildingNames = off, nil
			if enabled {
				kind++
				edited := on
				edited.Mods = slices.Clone(on.Mods)
				edited.Mods[len(edited.Mods)-1].Version = strconv.Itoa(kind)
				table.Mods.Set, table.Mods.BuildingNames = edited, named(kind)
			}
			g.Campaign, g.Table = f.Campaign, &table
			open, town, listed := g.RestoreOriginal(raw)
			if town || open == nil {
				t.Fatalf("mission LOAD: town %v, %v", town, listed)
			}
			if err := g.App("kept building").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			var health []uint16
			for _, s := range g.live.world.Structures() {
				if s.Col != 18 || s.Row != 19 || int(s.Kind) != kind {
					t.Fatalf("building %d stands at %d,%d, want number %d", s.Kind, s.Col, s.Row, kind)
				}
				health = append(health, s.Field42)
			}
			if enabled && !slices.Equal(health, []uint16{31, 43}) || !enabled && len(health) != 0 {
				t.Fatalf("with the mod on %v the buildings have health %v", enabled, health)
			}
			return globalsSave(t, g, true), listed
		})
	})
	t.Run("orders that wait at a building", func(t *testing.T) {
		const leaves, stays = 1, 2
		f, snapshot, w, live, _ := currentBuildingRootCandidate(t, true, func(live []sim.Structure, source []sim.SavedStructure) {
			live[1].Kind, source[1].Kind, source[1].Token0E = stays, stays, stays
		})
		withLoadedCellPlanes(t, f, w)
		off := f.ModSet()
		on := off
		on.Mods = append(slices.Clone(off.Mods), mod.SetEntry{ID: extra, Version: "1", Digest: "e"})
		names := map[int]mapload.ModClassName{leaves: {Mod: extra, Key: "hut"}}
		f.Table.Mods.Set, f.Table.Mods.BuildingNames = on, names
		snapshot.modNames = f.namesOfMission(f.live.mission.state)
		member := func(w *sim.World) sim.EntityID {
			all := w.Entities()
			i := slices.IndexFunc(all, func(e sim.Entity) bool { return e.X == 15 && e.Y == 15 })
			if i < 0 {
				t.Fatal("the unit with the orders is not on the map")
			}
			return all[i].ID
		}
		unit := member(w)
		snapshot.Residue.PendingQueue = &SnapshotPendingQueue{Ignored: make([]bool, 3), Commands: []sim.Command{
			sim.AttackStructure(unit, live[0].ID), sim.UseStructure(unit, live[0].ID), sim.AttackStructure(unit, live[1].ID),
		}}
		snapshot.World, _ = w.MarshalBinary()
		raw, err := f.ExportCurrentSave(snapshot, "orders at buildings")
		if err != nil {
			t.Fatal(err)
		}
		row := ui.ModMismatchRow{Kind: ui.ModMismatchBuilding, Fate: ui.ModFateKept, Mod: extra, What: "hut"}
		back := row
		back.Fate = ui.ModFateReturned
		keptPasses(t, raw, []ui.ModMismatchRow{row}, []ui.ModMismatchRow{back}, func(raw []byte, enabled bool) ([]byte, error) {
			g, table := cellStateFront(t), *f.Table
			table.Mods.Set, table.Mods.BuildingNames = off, nil
			if enabled {
				table.Mods.Set, table.Mods.BuildingNames = on, names
			}
			g.Campaign, g.Table = f.Campaign, &table
			open, town, listed := g.RestoreOriginal(raw)
			if town || open == nil {
				t.Fatalf("mission LOAD: town %v, %v", town, listed)
			}
			if err := g.App("orders at buildings").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			stand := map[uint16]sim.StructureID{}
			for _, s := range g.live.world.Structures() {
				stand[uint16(s.Kind)] = s.ID
			}
			if _, returned := stand[leaves]; returned != enabled || len(stand) != len(g.live.world.Structures()) {
				t.Fatalf("with the mod on %v the buildings are %v", enabled, stand)
			}
			// An order at the building that left names nothing, and still does
			// once it is back. The World ends such an attack without a target,
			// as it does one at a unit that left; the visit is ignored.
			const nothing = ^sim.StructureID(0)
			unit := member(g.live.world)
			want := []sim.Command{sim.AttackStructure(unit, nothing), sim.UseStructure(unit, nothing), sim.AttackStructure(unit, stand[stays])}
			if got := g.live.pending; !slices.Equal(got, want) || !slices.Equal(g.live.pendingIgnored, []bool{false, true, false}) {
				t.Fatalf("with the mod on %v the orders are %+v, ignored %v, want %+v", enabled, got, g.live.pendingIgnored, want)
			}
			return globalsSave(t, g, true), listed
		})
	})
	t.Run("a mission begun anew", func(t *testing.T) {
		unit := sim.EntityID(0)
		at := keptHolder{Mission: 10, Unit: &unit}
		his := keptThing{keptHolder: keptHolder{Mission: 10, Member: "hero"}, modMarkItem: modMarkItem{Mod: extra, Key: "ring"}, Count: 1}
		part := &keptPart{Things: []keptThing{his, {keptHolder: at, modMarkItem: his.modMarkItem, Count: 1}},
			Spells: []keptSpell{{keptHolder: at, Spell: 2}}, Units: []keptUnit{{keptHolder: at, Mod: extra, Key: "dragon"}},
			Buildings: []keptBuilding{{Mission: 10, Mod: extra, Key: "hut"}}}
		town := &Town{kept: part}
		if err := seatKeptPart(carrierSeat{r: missionRequest{n: 10, town: town, snap: &Snapshot{}}}); err != nil || town.kept != part {
			t.Fatal("a mission resumed drops what is kept", err)
		}
		if err := seatKeptPart(carrierSeat{r: missionRequest{n: 10, town: town}}); err != nil || town.kept == nil || len(town.kept.Things) != 1 ||
			town.kept.Things[0].Member != "hero" || len(town.kept.Spells)+len(town.kept.Units)+len(town.kept.Buildings) != 0 {
			t.Fatalf("a mission begun anew keeps %+v: %v", town.kept, err)
		}
		// A row that does not read is left out, and the others stay.
		b, err := json.Marshal(part)
		if err != nil {
			t.Fatal(err)
		}
		b = append([]byte(`{"units":[{"mod":"extra","key":"odd","hp":"many"}],`), bytes.Replace(b, []byte(`"units"`), []byte(`"others"`), 1)[1:]...)
		var read keptPart
		if err := json.Unmarshal(b, &read); err != nil || len(read.Things) != 2 || len(read.Buildings) != 1 || len(read.Units) != 0 ||
			!slices.Equal(read.unread, []modMarkItem{{Mod: extra, Key: "odd"}}) {
			t.Fatalf("read %+v: %v", read, err)
		}
	})
	t.Run("mission memory", func(t *testing.T) {
		on := loadPracticeMemory(t, practiceMemory)
		f := startPracticeMission(t, on)
		w, hero := f.live.world, f.live.mission.ids[0]
		if !w.SetStateValue(0, 1, 1) || !w.SetStateValue(0, 2, 6) || !w.SetStateValue(hero, 3, 2) {
			t.Fatal("could not set mission, campaign and hero memory")
		}
		raw, _, _ := saveCurrentEffect(t, f)
		state := ui.ModMismatchRow{Kind: ui.ModMismatchState, Mod: on.Set.Mods[0].ID}
		kept, back := state, state
		kept.Fate, back.Fate = ui.ModFateKept, ui.ModFateReturned
		keptPasses(t, raw, []ui.ModMismatchRow{kept}, []ui.ModMismatchRow{back}, func(raw []byte, enabled bool) ([]byte, error) {
			r := modrt.Result{Rules: rules.Default()}
			if enabled {
				r = on
			}
			g := livePracticeFront(t, r)
			open, town, listed := g.RestoreOriginal(raw)
			if town || open == nil {
				t.Fatalf("mission LOAD: town %v, %v", town, listed)
			}
			if err := g.App("kept memory").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			for i, want := range []int32{1, 6, 2} {
				if !enabled {
					break // the rules without the mod have no such fields
				}
				if got := g.live.world.LiveValue(g.live.mission.ids[0], int32(i+1)); got != want {
					t.Errorf("field %d is %d, want %d", i+1, got, want)
				}
			}
			again, _, _ := saveCurrentEffect(t, g)
			return again, listed
		})
	})
	t.Run("mission spell", func(t *testing.T) {
		const ice = 29
		res, err := modrt.Load([]mod.Entry{mod.Load(spellRowsMod(t, nil, "Ice_Missile"))}, "rom1-en", nil, modrt.Options{})
		if err != nil {
			t.Fatal(err)
		}
		load := func(raw []byte, enabled bool) (*FrontEnd, error) {
			g := itemMutationFront(t, 1)
			rows := slices.Clone(g.Table.Spells.(dbCollection))
			for len(rows) <= len(rules.SpellProfile(rules.SpellGameFirst)) {
				rows = append(rows, dbEntry{name: "spell", params: slices.Clone(rows[1].params)})
			}
			g.Table.Spells = rows
			var set mod.Set
			if enabled {
				set = res.Set
				if err := g.SetModSpells(res.Data.Spells); err != nil {
					t.Fatal(err)
				}
			}
			if err := g.SetMods(rules.Default(), set, false); err != nil {
				t.Fatal(err)
			}
			open, town, listed := g.RestoreOriginal(raw)
			if town || open == nil {
				t.Fatalf("mission LOAD: town %v, %v", town, listed)
			}
			if err := g.App("kept spells").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			return g, listed
		}
		f, err := load(globalsSave(t, currentArchiveFixture(t), true), true)
		if err != nil {
			t.Fatal(err)
		}
		w, hero, learned := f.live.world, f.live.mission.ids[0], 0
		// A scroll of the spell lies on the ground, alone in its sack.
		scroll := sim.ItemInstance{Code: 0x0e02, Kind: 4, Price: 10, Effects: []sim.ItemEffect{{Kind: sim.ItemEffectCast, Operand: ice | 5<<16}}}
		teaches := func(it sim.ItemInstance) bool {
			id, _, ok := sim.ScrollSpell(it)
			return ok && id == ice
		}
		sacks := len(w.Sacks())
		if !w.CheatAddItem(hero, sim.StackItem(scroll, 1)) {
			t.Fatal("the hero takes no scroll")
		}
		e, _ := w.Entity(hero)
		pack, _ := w.CarriedStacks(hero)
		slot := slices.IndexFunc(pack, func(s sim.ItemStack) bool { return teaches(s.Instance()) })
		sim.Step(w, []sim.Command{sim.DropCarried(hero, sim.ItemSlot(slot), sim.CellPoint{X: e.X, Y: e.Y})})
		if len(w.Sacks()) != sacks+1 {
			t.Fatal("the scroll did not reach the ground")
		}
		var kept, back []ui.ModMismatchRow
		units := slices.Clone(f.live.mission.ids)
		for _, e := range w.Entities() {
			if !slices.Contains(units, e.ID) {
				units = append(units, e.ID)
			}
		}
		for _, id := range units {
			if !w.CheatSpell(id, ice) {
				if id == hero {
					t.Fatal("the hero learns no brought spell")
				}
				continue
			}
			learned++
			row := ui.ModMismatchRow{Kind: ui.ModMismatchSpell, Fate: ui.ModFateKept, Who: f.live.holderName(id, 0), What: "Ice_Missile"}
			if !slices.Contains(kept, row) {
				kept = append(kept, row)
				row.Fate = ui.ModFateReturned
				back = append(back, row)
			}
		}
		kept = append(kept, ui.ModMismatchRow{Kind: ui.ModMismatchSpell, Fate: ui.ModFateKept, Who: "the ground", What: "Ice_Missile"})
		keptPasses(t, globalsSave(t, f, true), kept, back, func(raw []byte, enabled bool) ([]byte, error) {
			g, listed := load(raw, enabled)
			n, want, scrolls, held := 0, 0, 0, 0
			for _, e := range g.live.world.Entities() {
				if e.KnownSpells&(1<<ice) != 0 {
					n++
				}
				pack, _ := g.live.world.CarriedStacks(e.ID)
				for _, s := range pack {
					if teaches(s.Instance()) {
						scrolls += int(s.Count)
					}
				}
			}
			for _, s := range g.live.world.Sacks() {
				for _, it := range s.ItemInstances {
					if teaches(it) {
						scrolls++
					}
				}
			}
			if enabled {
				want, held = learned, 1
			}
			if n != want || scrolls != held {
				t.Fatalf("with the mod on %v %d units know the spell, want %d; %d scrolls, want %d", enabled, n, want, scrolls, held)
			}
			return globalsSave(t, g, true), listed
		})
	})
	// The rows beside the records lose a gone spell and a gone unit as the
	// engine document does, and keep the rest.
	t.Run("mission rows", func(t *testing.T) {
		const ice, foe, caster = 29, 6, 5
		f := currentArchiveFixture(t)
		hero := f.live.mission.ids[0]
		f.live.castRun[hero], f.live.swing[hero] = castRun{span: 12, spell: ice}, 3
		doc, err := sav.DecodeDocumentData(globalsSave(t, f, true))
		if err != nil {
			t.Fatal(err)
		}
		run := func(id sim.EntityID, spell uint16) SnapshotCastRun {
			return SnapshotCastRun{Entity: id, Left: 9, Span: 12, Swing: 3, Spell: spell}
		}
		order := func(id sim.EntityID, spell sim.SpellID) sim.Command { return sim.Cast(id, caster, spell) }
		scroll := sim.ItemInstance{Code: 0x0e02, Kind: 4, Price: 10, Effects: []sim.ItemEffect{{Kind: sim.ItemEffectCast, Operand: ice | 5<<16}}}
		rows := &currentMissionRows{
			Screen:  &missionScreen{Runs: []SnapshotCastRun{run(caster, ice), run(foe, 1)}, DeathAges: []currentDeathAge{{Entity: foe, Age: 4}, {Entity: 7, Age: 9}}},
			Waiting: &missionWaiting{Orders: []sim.Command{order(caster, ice), sim.Autocast(foe, 1), order(foe, 1), order(caster, 1)}},
			Actions: &sim.MissionActions{Units: []sim.MissionAction{{Scrolls: []sim.ScrollCast{{Caster: caster, Item: scroll}}}}},
		}
		src := &originalSource{campaign: &originalCampaignDecode{}, missionDocument: &SnapshotSAVDocument{Document: &doc}, mission: rows}
		src.mods.loss.things = map[int]sim.ItemStack{}
		if err := src.takeSavedSpells(&doc, townSpells{game: rules.SpellGameFirst, gone: 1 << ice}); err != nil {
			t.Fatal(err)
		}
		a, err := readCurrentActions(&doc)
		if err != nil {
			t.Fatal(err)
		}
		if len(a.Runs) != 1 || a.Runs[0].Spell != 0 || a.Runs[0].Swing != 3 {
			t.Errorf("the engine document has the casts %+v", a.Runs)
		}
		if want := []SnapshotCastRun{run(caster, 0), run(foe, 1)}; !slices.Equal(rows.Screen.Runs, want) {
			t.Errorf("the rows have the casts %+v, want %+v", rows.Screen.Runs, want)
		}
		if len(rows.Waiting.Orders) != 3 || src.mods.loss.ending != 1<<ice {
			t.Errorf("%d orders wait, and the spells %#x end; want 3 and the scroll that is read", len(rows.Waiting.Orders), src.mods.loss.ending)
		}
		ms := &Mission{waiting: rows.Waiting, screen: rows.Screen}
		ms.unbindTaken([]sim.EntityID{foe}, nil)
		if s := ms.screen; len(s.Runs) != 1 || s.Runs[0].Entity != caster || len(s.DeathAges) != 1 || s.DeathAges[0].Age != 9 {
			t.Errorf("without the unit the screen is %+v", s)
		}
		// An order that lists its units stands, and names nobody for the unit.
		if o := ms.waiting.Orders; len(o) != 2 || o[0].Entity != noUnit || o[1].Entity != caster {
			t.Errorf("without the unit the orders %+v wait", o)
		}
	})
	// A member the rows alone hold goes by the classes and the item codes that
	// the mods have now, and a thing no mod brings leaves him.
	t.Run("a member of the rows alone", func(t *testing.T) {
		const oldClass, newClass, newRow, oldCup, newCup, vase = 900, 901, 3, 0x0e71, 0x0e75, 0x0e72
		m := &mapload.PartyMember{ID: "hire:4", Temporary: true, CampaignHire: 4, CampaignUnit: true, DefinitionRow: 2, Class: oldClass,
			Carried: []uint16{oldCup, vase}, CarriedItems: []sim.ItemInstance{{Code: oldCup}, {Code: vase}}}
		rows := &currentMissionRows{Apart: []currentMissionMember{{Member: currentPartyMember{Member: m}}}}
		visitMissionClasses(nil, nil, rows, func(s classSite) {
			if s.id == oldClass {
				s.set(newClass, newRow)
			}
		})
		if m.Class != newClass || m.DefinitionRow != newRow {
			t.Errorf("the member is of the class %d and the row %d", m.Class, m.DefinitionRow)
		}
		load := &modMarkLoad{codes: &recordCodes{
			names: map[uint16]modMarkName{oldCup: {Code: oldCup, Mod: "extra", Key: "cup"}, vase: {Code: vase, Mod: "extra", Key: "vase"}},
			items: []mapload.ModItem{{Mod: "extra", Key: "cup", Code: newCup, StandInCode: 0x0e02}}}}
		load.moveRowCodes(rows)
		if len(m.CarriedItems) != 1 || m.CarriedItems[0].Code != newCup || !slices.Equal(m.Carried, []uint16{newCup}) {
			t.Errorf("the member carries %+v and %#x, want the cup alone as %#x", m.CarriedItems, m.Carried, newCup)
		}
	})
	t.Run("second game's town pack", func(t *testing.T) {
		f, _, _ := secondCampaignFixtureFiles(t, false)
		f.Table = identityDollTable()
		items := []mapload.ModItem{{Mod: "extra", Key: "cup", Code: 0x0e71, StandInCode: 0x0e02}, {Mod: "extra", Key: "vase", Code: 0x0e72, StandInCode: 0x0e02}}
		on := mod.Set{Mods: []mod.SetEntry{{ID: "extra", Version: "1", Digest: "e"}}}
		f.Table.Mods.Items, f.Table.Mods.Set = items, on
		cup, vase := sim.PlainItem(items[0].Code), sim.PlainItem(items[1].Code)
		f.Carried = []mapload.PartyMember{{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true, CarriedItems: []sim.ItemInstance{cup, cup, vase}}}
		c := secondShopSample()
		c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}}, secondTownSquare
		f.Town.second, f.Town.gold = c, 500
		*c.heroBag() = nil
		var kept, back []ui.ModMismatchRow
		for _, item := range items {
			row := ui.ModMismatchRow{Kind: ui.ModMismatchItemPack, Fate: ui.ModFateKept, Who: "Aldor", Mod: item.Mod, What: item.Key}
			kept = append(kept, row)
			row.Fate = ui.ModFateReturned
			back = append(back, row)
		}
		keptPasses(t, exportTown(t, f), kept, back, func(raw []byte, enabled bool) ([]byte, error) {
			g, _, _ := secondCampaignFixtureFiles(t, false)
			g.Table = identityDollTable()
			var want []uint16
			if enabled {
				g.Table.Mods.Items, g.Table.Mods.Set, want = items, on, []uint16{cup.Code, cup.Code, vase.Code}
			}
			_, town, listed := g.RestoreOriginal(raw)
			if !town {
				t.Fatal("town LOAD", listed)
			}
			// The town keeps his pack in the campaign's bag. What he has is the
			// bag with his own record, and a thing in both counts twice.
			held := func() (codes []uint16) {
				for _, code := range slices.Concat(modTownCodes(g, g.Carried[secondHeroIndex(g.Carried)].ID), shopMemberCodes(*g.Town.second.heroBag())) {
					if code == cup.Code || code == vase.Code {
						codes = append(codes, code)
					}
				}
				return codes
			}
			if got := held(); !slices.Equal(got, want) {
				t.Errorf("with the mod on %v the hero holds %#x, want %#x", enabled, got, want)
			}
			again := exportTown(t, g)
			// He takes the bag into a mission.
			g.partyItems(g.Table).leaveLocation()
			if got := held(); !slices.Equal(got, want) || len(*g.Town.second.heroBag()) != 0 {
				t.Errorf("with the mod on %v the hero sets off with %#x, want %#x; the bag holds %d", enabled, got, want, len(*g.Town.second.heroBag()))
			}
			return again, listed
		})
	})
	t.Run("second game's hired creature", func(t *testing.T) {
		const druid = "MercenaryDruid70"
		keyed := keyedHireTable(t)
		on := mod.Set{Mods: []mod.SetEntry{{ID: "extra", Version: "1", Digest: "e"}}}
		front := func(enabled bool) *FrontEnd {
			g, _, _ := secondCampaignFixtureFiles(t, false)
			table := *keyed
			if table.Mods.Set = on; !enabled {
				table.Mods.Set = mod.Set{}
				table.Units = slices.DeleteFunc(slices.Clone(keyed.Units.(dbCollection)), func(e dbEntry) bool { return e.name == druid })
			}
			g.Table = &table
			return g
		}
		f := front(true)
		c := secondShopSample()
		c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}}, secondTownSquare
		c.bank[secondHireSelection+2], c.bank[secondHireAvailability+2] = 1, 1
		f.Town.second, f.Town.gold = c, 500
		*c.heroBag() = nil
		sets := func(g *FrontEnd) []mapload.PartyMember {
			party, err := recordSecondEntry(g.Carried, g.Town, g.Table)
			if err != nil {
				t.Fatal(err)
			}
			return party
		}
		f.Carried = []mapload.PartyMember{{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}}
		if f.Carried = sets(f); len(f.Carried) != 2 || f.Carried[1].Name != druid {
			t.Fatalf("the fixture hires %+v", f.Carried)
		}
		mapload.NameParty(f.Carried)
		f.Town.settleCityGroups(f.Carried)
		kept := []ui.ModMismatchRow{{Kind: ui.ModMismatchHire, Fate: ui.ModFateKept, What: druid}}
		keptPasses(t, exportTown(t, f), kept, nil, func(raw []byte, enabled bool) ([]byte, error) {
			g := front(enabled)
			_, town, listed := g.RestoreOriginal(raw)
			if !town || len(g.Carried) != 1 {
				t.Fatalf("town LOAD %v holds %d people: %v", town, len(g.Carried), listed)
			}
			if party := sets(g); enabled != (len(party) == 2 && party[1].Name == druid) || !enabled && len(party) != 1 {
				t.Errorf("with the mod on %v the party sets off as %+v", enabled, party)
			}
			return exportTown(t, g), listed
		})
	})
	t.Run("town pack", func(t *testing.T) {
		f := currentTrainingCity(t)
		set := modTestSet(150)
		items := []mapload.ModItem{{Mod: set.Mods[0].ID, Key: "x", Code: 0x0e01, StandInCode: 0x0e02}, {Mod: set.Mods[0].ID, Key: "a", Code: 0x0e03, StandInCode: 0x0e02}}
		f.Table.Mods.Items = items
		if err := f.SetMods(rules.Default(), set, false); err != nil {
			t.Fatal(err)
		}
		held := func(g *FrontEnd, id string) []uint16 {
			return slices.DeleteFunc(modTownCodes(g, id), func(code uint16) bool {
				return !slices.ContainsFunc(items, func(m mapload.ModItem) bool { return m.Code == code })
			})
		}
		var kept, back []ui.ModMismatchRow
		packs := map[string][]uint16{}
		// A new thing enters one pack at its head and the other last.
		for i, at := range []sim.PackIndex{1, 0} {
			f.Carried[i].StorePackAt(at)
			for _, item := range items {
				modTownBuy(t, f, i, item.Code)
			}
			p := f.Carried[i]
			pack := held(f, p.ID)
			if len(pack) != 2 || pack[0] == pack[1] || p.PackAt() != at {
				t.Fatalf("%s holds %#x with place %d, want both things and place %d", p.ID, pack, p.PackAt(), at)
			}
			packs[p.ID] = pack
			for _, code := range pack {
				item := items[slices.IndexFunc(items, func(m mapload.ModItem) bool { return m.Code == code })]
				row := ui.ModMismatchRow{Kind: ui.ModMismatchItemPack, Fate: ui.ModFateKept, Who: f.Carried[i].Name, Mod: item.Mod, What: item.Key}
				if slices.Contains(kept, row) {
					continue // one name, one row
				}
				kept = append(kept, row)
				row.Fate = ui.ModFateReturned
				back = append(back, row)
			}
		}
		if slices.Equal(packs[f.Carried[0].ID], packs[f.Carried[1].ID]) {
			t.Fatalf("both packs hold %#x, want two orders", packs[f.Carried[0].ID])
		}
		keptPasses(t, modTownSave(t, f), kept, back, func(raw []byte, enabled bool) ([]byte, error) {
			g := modTownFront(t, f, nil, mod.Set{}, rules.Default())
			if enabled {
				g = modTownFront(t, f, f.Table.Mods.Items, set, rules.Default())
			}
			_, town, listed := g.RestoreOriginal(raw)
			if !town {
				t.Fatal("town LOAD", listed)
			}
			for _, p := range f.Carried[:2] {
				var want []uint16
				if enabled {
					want = packs[p.ID]
				}
				if got := held(g, p.ID); !slices.Equal(got, want) {
					t.Errorf("with the mod on %v %s holds %#x, want %#x", enabled, p.ID, got, want)
				}
			}
			return modTownSave(t, g), listed
		})
	})
	made := mod.Set{Base: "rom1-en", Mods: []mod.SetEntry{{ID: "m", Version: "1.0.0", Digest: "abc", Rest: mod.NoRest, Materials: true}}}
	// The things of an own material stand as those of its base while its mod is
	// off. Meanwhile one of the stack is put on, and in the mission another is lost.
	material := func(t *testing.T, inTown bool, raw []byte, sword, piece uint16, open func(set mod.Set, items []mapload.ModItem) (*FrontEnd, sim.EntityID), save func(*FrontEnd) []byte) {
		const count = 3
		row := ui.ModMismatchRow{Kind: ui.ModMismatchMaterial, Fate: ui.ModFateKept, Mod: "m", What: "damascus"}
		back := row
		back.Fate = ui.ModFateReturned
		pass, left := 0, count
		keptPasses(t, raw, []ui.ModMismatchRow{row}, []ui.ModMismatchRow{back}, func(raw []byte, enabled bool) ([]byte, error) {
			now, items, own := mod.Set{Base: made.Base}, []mapload.ModItem(nil), uint16(0)
			if enabled {
				// Another material came before it meanwhile.
				now, own = modFilesEdited(made), 2
				items = []mapload.ModItem{{Mod: "m", Key: "glass", Own: 1}, {Mod: "m", Key: "damascus", Own: 2}}
			}
			g, id := open(now, items)
			opener, town, listed := g.RestoreOriginal(raw)
			if town != inTown {
				t.Fatalf("LOAD: town %v, %v", town, listed)
			}
			var worn, pack []sim.ItemInstance
			if town {
				hands := mapload.MemberItemEquipment(g.Carried[0], g.Table)
				worn, pack = hands[:], mapload.MemberCarriedItems(g.Carried[0], g.Table)
			} else {
				if err := g.App("kept material").OpenMission(opener); err != nil {
					t.Fatal(err)
				}
				hands, _ := g.live.world.EquippedItems(id)
				worn = hands[:]
				pack, _ = g.live.world.CarriedItems(id)
			}
			if worn[0].Code != sword || worn[0].Own != own {
				t.Errorf("with the mod on %v the hand holds %#x of material %d, want %#x of %d", enabled, worn[0].Code, worn[0].Own, sword, own)
			}
			n := 0
			for _, it := range slices.Concat(worn, pack) {
				if it.Code == piece && it.Own == own {
					n++
				}
			}
			if n != left {
				t.Errorf("with the mod on %v the member has %d pieces of material %d, want %d: %+v, %+v", enabled, n, own, left, worn, pack)
			}
			if pass++; pass == 2 && !town {
				i := slices.IndexFunc(pack, func(it sim.ItemInstance) bool { return it.Code == piece })
				hands, _ := g.live.world.EquippedItems(id)
				pack[i+1], hands[0] = hands[0], pack[i+1]
				if !g.live.world.ReplaceStock(sim.Stock{ID: id, ItemInstances: slices.Delete(pack, i, i+1), EquippedItems: hands}) {
					t.Fatal("the fixture did not lose a piece")
				}
				left, sword = left-1, piece
			} else if pass == 2 {
				s := g.TownScreen().(*townScreen)
				s.room = roomShop
				at := -1
				for i := range 12 {
					if k := s.packStack(i); k >= 0 && k < len(s.shopPackStacks()) && s.shopPackStacks()[k].Code == piece {
						at = i
						break
					}
				}
				if a := s.shopEquipFromPack(at); a.Msg != "worn" {
					t.Fatal(a.Msg)
				}
			}
			return save(g), listed
		})
	}
	materials := []mapload.ModItem{{Mod: "m", Key: "damascus", Own: 1}}
	under := func(t *testing.T, f *FrontEnd, set mod.Set, items []mapload.ModItem) {
		t.Helper()
		f.Table.Mods.Items = items
		if err := f.SetMods(f.Table.Rules, set, false); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("mission material", func(t *testing.T) {
		m := firstWeaponMemoryMission(t)
		sword, great := m.held, m.other
		sword.Own, great.Own = 1, 1
		stock := sim.Stock{ID: m.id, ItemInstances: []sim.ItemInstance{great, great, great}}
		stock.EquippedItems[0] = sword
		if !m.f.live.world.ReplaceStock(stock) {
			t.Fatal("the fixture member has no stock")
		}
		under(t, m.f, made, materials)
		material(t, false, m.save(t, m.f), sword.Code, great.Code, func(set mod.Set, items []mapload.ModItem) (*FrontEnd, sim.EntityID) {
			g := itemMutationFront(t, 1)
			under(t, g, set, items)
			return g, m.id
		}, func(g *FrontEnd) []byte { return m.save(t, g) })
	})
	t.Run("town material", func(t *testing.T) {
		city, room, helm := ownMaterialCity(t, 3)
		under(t, city, made, materials)
		sword := mapload.ItemInstanceFromCode(eqSwordCode, city.Table)
		sword.Own = 1
		if action := room.shopWearItemInto(1, sword); action.Msg != "" {
			t.Fatal(action.Msg)
		}
		if worn := mapload.MemberItemEquipment(city.Carried[0], city.Table); worn[0].Code != sword.Code || worn[0].Own != 1 {
			t.Fatalf("the fixture wears %+v", worn[0])
		}
		material(t, true, cityProjectionSave(t, city), sword.Code, helm.Code, func(set mod.Set, items []mapload.ModItem) (*FrontEnd, sim.EntityID) {
			return modTownFront(t, city, items, set, city.Table.Rules), 0
		}, func(g *FrontEnd) []byte { return cityProjectionSave(t, g) })
	})
	t.Run("the town and the main mission are gone", func(t *testing.T) {
		f := currentTrainingCity(t)
		whole := saveCampaign()
		towns := whole
		towns.Towns = travelBook(t, travelCatalog)
		f.Campaign = resolved(towns, nil)
		if err := f.SetMods(rules.Default(), modTestSet(150), false); err != nil {
			t.Fatal(err)
		}
		if _, town, err := f.RestoreOriginal(modTownSave(t, f)); err != nil || !town || !f.Town.selectTownState(2) {
			t.Fatal("the party does not stand in the second town", town, err)
		}
		raw, was := modTownSave(t, f), f.Town.Chapter()
		left := whole
		gone := func(n int) bool { return n == was }
		left.Main, left.Offered = slices.DeleteFunc(slices.Clone(whole.Main), gone), slices.DeleteFunc(slices.Clone(whole.Offered), gone)
		if len(left.Main) != 1 || len(whole.Main) != 2 {
			t.Fatalf("the fixture stands at main mission %d of %v", was, whole.Main)
		}
		// The catalogue holds a name in the install's alphabet; the row reads
		// it as letters and leaves out the full stop it ends with.
		port, err := encodeSaveLabel("Порт.", f.textSelector())
		if err != nil {
			t.Fatal(err)
		}
		home := travelBook(t, travelCatalog)
		home.catalog.Towns = slices.Clone(home.catalog.Towns[:1])
		home.catalog.Towns[0].Name = port
		for name, book := range map[string]*townBook{"1": left.Towns, "Порт": home} {
			left.Towns = book
			f.Campaign = resolved(left, nil)
			g := modTownFront(t, f, nil, mod.Set{}, rules.Default())
			_, town, err := g.RestoreOriginal(raw)
			want := []ui.ModMismatchRow{
				{Kind: ui.ModMismatchMain, What: strconv.Itoa(was), Current: strconv.Itoa(left.Main[0])},
				{Kind: ui.ModMismatchTownMoved, What: "2", Current: name},
			}
			if rows := modLoadRows(t, err); !town || !slices.Equal(rows, want) || g.Town.townID() != 1 || g.Town.Chapter() != left.Main[0] {
				t.Fatalf("town %v, id %d, chapter %d, rows %+v, want %+v", town, g.Town.townID(), g.Town.Chapter(), rows, want)
			}
		}
	})
}

func heldOfMaterial(t *testing.T, g *FrontEnd) string {
	t.Helper()
	worn, pack := mapload.MemberItemEquipment(g.Carried[0], g.Table), mapload.MemberCarriedItems(g.Carried[0], g.Table)
	s := "worn"
	for i, w := range worn {
		if w.Code != 0 {
			s += fmt.Sprintf(" %d:%#x/%d", i+1, w.Code, w.Own)
		}
	}
	s += " pack"
	for _, p := range pack {
		s += fmt.Sprintf(" %#x/%d", p.Code, p.Own)
	}
	return s
}

// ownMaterialCity is a town whose hero has n helms of an own material in his pack.
func ownMaterialCity(t *testing.T, n uint32) (*FrontEnd, *townScreen, sim.ItemInstance) {
	t.Helper()
	city, room := shopRoom(t, nil)
	city.Town.open = true
	hero := &city.Carried[0]
	hero.ID, hero.Name, hero.StartingHero, hero.PlayerCharacter, hero.Profile.Fighter = "hero", "Hero", true, true, true
	hero.Hero = data.NewHero(data.Spread{Body: 25, Reaction: 25, Mind: 25, Spirit: 25}, 1)
	helm := city.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, city, ShelfArmour)].Instance()
	helm.Own = 1
	cityShopSetTestPack(t, city, 0, sim.StackItem(helm, n))
	cityShopGraph(t, city)
	return city, room, helm
}

func twoModSet(ids ...string) mod.Set {
	s := mod.Set{Base: "rom1-en"}
	for _, id := range ids {
		s.Mods = append(s.Mods, mod.SetEntry{ID: id, Version: "1.0.0", Digest: "abc" + id, Rest: mod.NoRest, Materials: id == "b"})
	}
	return s
}

// A thing of one mod in the material of another is whole again whichever comes
// back first.
func TestAThingGetsTheMaterialOfAnotherModBack(t *testing.T) {
	for _, order := range [][]string{{"", "a", "a", "ab"}, {"", "b", "ab"}, {"", "ab"}} {
		city, _, helm := ownMaterialCity(t, 1)
		items := func(on string) []mapload.ModItem {
			var out []mapload.ModItem
			if strings.Contains(on, "a") {
				out = append(out, mapload.ModItem{Mod: "a", Key: "helm", Code: helm.Code, Row: uint8(data.ItemCode(helm.Code).D()), StandInCode: helm.Code, StandInRow: uint8(data.ItemCode(helm.Code).D())})
			}
			if strings.Contains(on, "b") {
				out = append(out, mapload.ModItem{Mod: "b", Key: "damascus", Own: 1})
			}
			return out
		}
		city.Table.Mods.Items = items("ab")
		if err := city.SetMods(city.Table.Rules, twoModSet("a", "b"), false); err != nil {
			t.Fatal(err)
		}
		raw := cityProjectionSave(t, city)
		whole := heldOfMaterial(t, city)
		for i, on := range order {
			g := modTownFront(t, city, items(on), twoModSet(strings.Split(on, "")...), city.Table.Rules)
			_, town, err := g.RestoreOriginal(raw)
			if !town {
				t.Fatal(err)
			}
			if got := heldOfMaterial(t, g); on == "ab" && got != whole {
				t.Errorf("order %q: the hero has %s, want %s", order, got, whole)
			}
			// The material waits on: it is told at the LOAD that gives the thing back alone.
			if on == "a" && i == 1 && !slices.Contains(modLoadRows(t, err), ui.ModMismatchRow{Kind: ui.ModMismatchMaterial, Fate: ui.ModFateKept, Mod: "b", What: "damascus"}) || on == "a" && i == 2 && err != nil {
				t.Errorf("order %q, LOAD %d: %v", order, i+1, err)
			}
			raw = cityProjectionSave(t, g)
		}
	}
}
