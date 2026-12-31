package game

import (
	"cmp"
	"slices"
	"strconv"
	"testing"

	"againrom/pkg/data"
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

// What an off mod's save holds is named as kept, stays through SAVEs without
// the mod and comes back once with it, to its holder and its place.
func TestASaveKeepsWhatAnOffModHolds(t *testing.T) {
	const extra = "extra"
	for _, name := range []string{"pack", "stack", "hand", "layer", "foe", "corpse", "sack"} {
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
				if name == "pack" || !added {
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
			keptPasses(t, globalsSave(t, f, true), []ui.ModMismatchRow{{Kind: kind, Fate: ui.ModFateKept, Who: who, Mod: extra, What: item.Key}}, []ui.ModMismatchRow{back},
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
					n, worn := held(g.live.world)
					if n != want || enabled && worn != (back.Kind == ui.ModMismatchItemWorn) {
						t.Fatalf("with the mod on %v the mission holds %d things, worn %v; want %d", enabled, n, worn, want)
					}
					return globalsSave(t, g, true), listed
				})
		})
	}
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
		f.Campaign = resolved(left, nil)
		g := modTownFront(t, f, nil, mod.Set{}, rules.Default())
		_, town, err := g.RestoreOriginal(raw)
		want := []ui.ModMismatchRow{
			{Kind: ui.ModMismatchMain, What: strconv.Itoa(was), Current: strconv.Itoa(left.Main[0])},
			{Kind: ui.ModMismatchTownMoved, What: "2", Current: cmp.Or(chapterTownEntry.Name, "1")},
		}
		if rows := modLoadRows(t, err); !town || !slices.Equal(rows, want) || g.Town.townID() != 1 || g.Town.Chapter() != left.Main[0] {
			t.Fatalf("town %v, id %d, chapter %d, rows %+v, want %+v", town, g.Town.townID(), g.Town.Chapter(), rows, want)
		}
	})
}
