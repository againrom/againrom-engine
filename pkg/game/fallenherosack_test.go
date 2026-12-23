package game

import (
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// Each network player's hero drops what he wore and carried on the tick his
// fall ends, not when he is struck down; he returns without it, may take it
// back, drops it again at his next death, and the other player takes it from
// under his body. The purses stay, and neither the later ticks, a decoded copy
// of the world nor the return drop anything more (R2-ENGINE-5075,
// R2-ENGINE-5559). The joined player's hero keeps the rule after his scroll
// of Animate Dead gave him a unit with the host hero's id.
func TestNetworkHeroDropsHisThingsAtDeath(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) { networkDeaths(t, c, false) })
	}
	// A unit of the map takes the first id, and the raise does no damage.
	m := secondCastingBatMission(false)
	m.gate, m.level, m.stances = 2, 1, nil
	m.units = m.units[len(m.units)-1:]
	m.units[0].X = 110<<8 | 0x80
	raise := sessionEndCases()[1]
	raise.mapB = func(*testing.T) []byte { return secondMissionMapOf(128, 128, m) }
	raise.front = func(t *testing.T) *FrontEnd {
		f := secondMissionFrontOf(t, m)
		armed := eqDefsTable(t)
		f.Table.Weapons, f.Table.Shapes, f.Table.Materials = armed.Weapons, armed.Shapes, armed.Materials
		row := f.Table.Spells.(dbCollection)[22].params
		row[16], row[17] = 0, 0
		return f
	}
	t.Run("host raised", func(t *testing.T) { networkDeaths(t, raise, true) })
}

// raiseHost has the joined player's hero raise the host's body.
func raiseHost(t *testing.T, w *sim.World, ids []sim.EntityID) {
	t.Helper()
	ghost := sim.NewActor(sim.ActorDefinition{Class: 69, TypeID: 69, HP: 24, MaxHP: 24, TokenSize: 1}, sim.ActorPlacement{})
	w.DeclareSpellCreatures([]sim.SpellCreature{{Name: "Ghost", Actor: ghost}})
	pack, _ := w.Carried(ids[1])
	scroll := sim.ItemInstance{Code: 0xe02, Kind: 4, Effects: []sim.ItemEffect{{Kind: 41, Operand: 20<<16 | 22}}}
	if !w.CheatAddItem(ids[1], sim.ItemStack{ItemInstance: scroll, Count: 1}) {
		t.Fatal("the scroll is refused")
	}
	host, _ := w.Entity(ids[0])
	caster, _ := w.Entity(ids[1])
	commands := []sim.Command{sim.Damage(ids[0], host.HP+sessionHeroFallHealth)}
	for tick := range 200 {
		if tick == 20 {
			commands = []sim.Command{sim.UseScroll(ids[1], sim.ItemSlot(len(pack)), ids[0])}
		}
		sim.Step(w, commands)
		commands = nil
	}
	// The consumed body stays for the host's return, and the raised unit is
	// another one (R2-ENGINE-5771).
	if e, ok := w.Entity(ids[0]); !ok || e.HP != -10001 || e.TypeID != host.TypeID || e.Owner != host.Owner {
		t.Fatalf("the raised host's body: present %v, health %d, type %d, owner %d", ok, e.HP, e.TypeID, e.Owner)
	}
	if !slices.ContainsFunc(w.Entities(), func(e sim.Entity) bool {
		return e.ID != ids[0] && e.Alive() && e.TypeID == 69 && e.Owner == caster.Owner
	}) {
		t.Fatal("the raise made no unit of the caster's")
	}
}

func networkDeaths(t *testing.T, c sessionCase, raised bool) {
	f, seats := networkPair(t, c)
	w := f.live.world
	ids := f.live.mission.ids
	step := func(ticks int, commands ...sim.Command) {
		for range ticks {
			sim.Step(w, commands)
			commands = nil
		}
	}
	// A pickup sends the quest document of the first game's hero to the
	// starting hero (questDocuments), so the document is not compared.
	document := func(code uint16) bool { return code == uint16(data.QuestDocumentCode) }
	holds := func(id sim.EntityID) []uint16 {
		var codes []uint16
		stacks, _ := w.CarriedStacks(id)
		for _, s := range stacks {
			for range s.Count {
				codes = append(codes, s.Code)
			}
		}
		worn, _ := w.EquippedItems(id)
		for _, item := range worn {
			if !item.Empty() {
				codes = append(codes, item.Code)
			}
		}
		slices.Sort(codes)
		return slices.DeleteFunc(codes, document)
	}
	for i, seat := range seats {
		if !w.CheatAddGold(seat, uint32(100+i)) {
			t.Fatal("purse fixture refused")
		}
		for _, code := range []uint16{0xe01, eqSwordCode} {
			if !w.CheatAddItem(ids[i], sim.ItemStack{ItemInstance: sim.PlainItem(code), Count: 1}) {
				t.Fatalf("item %#x refused", code)
			}
		}
		pack, _ := w.Carried(ids[i])
		step(1, sim.Equip(ids[i], sim.ItemSlot(len(pack)-1), 1))
		if worn, _ := w.EquippedItems(ids[i]); worn[0].Code != eqSwordCode {
			t.Fatalf("hero %d wears %+v, want the sword", ids[i], worn[0])
		}
	}
	purses := [2]uint32{w.Purse(seats[0]), w.Purse(seats[1])}
	if raised {
		raiseHost(t, w, ids)
	}
	for i, id := range ids {
		if raised && i == 0 {
			continue
		}
		had := holds(id)
		for death := 1; death <= 2; death++ {
			hero, _ := w.Entity(id)
			// The session pass adds sacks of its own elsewhere on the map.
			lying := func() (sim.Sack, bool) {
				sacks := w.Sacks()
				at := slices.IndexFunc(sacks, func(s sim.Sack) bool { return s.X == hero.X && s.Y == hero.Y })
				if at < 0 {
					return sim.Sack{}, false
				}
				s := sacks[at]
				slices.Sort(s.Items)
				s.Items = slices.DeleteFunc(s.Items, document)
				return s, true
			}
			requireSack := func(when string) {
				t.Helper()
				if s, ok := lying(); !ok || s.Gold != 0 || !slices.Equal(s.Items, had) || len(holds(id)) != 0 {
					t.Fatalf("seat %d death %d %s: sack %+v and %v on the hero, want %v in the sack", seats[i], death, when, s, holds(id), had)
				}
			}
			step(1, sim.Damage(id, hero.HP+sessionHeroFallHealth))
			fall := 1
			for ; fall < 100; fall++ {
				if _, ok := lying(); ok {
					break
				}
				step(1)
			}
			// The body is torn down on the pass after its dwell runs out (MOVE-133).
			// The first game's fixture row states no dying time.
			if fall != int(hero.DyingTime)+1 || c.name == base.ROM2EN && fall != 9 {
				t.Fatalf("seat %d death %d: the sack lies after %d ticks of a fall of %d", seats[i], death, fall, hero.DyingTime)
			}
			requireSack("at the death")
			b, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			back := *w
			if err := back.UnmarshalBinary(b); err != nil {
				t.Fatal(err)
			}
			// The session names its heroes to every World; no byte form holds them.
			back.SetMainHeroes(ids)
			back.SetBuildingVisits(true, ids)
			step(300)
			for range 300 {
				sim.Step(&back, nil)
			}
			if back.Hash() != w.Hash() {
				t.Fatalf("seat %d death %d: the decoded world went its own way", seats[i], death)
			}
			requireSack("after the wait")
			taker := ids[1-i]
			if death == 1 || raised {
				taker = id
				step(1, sim.ReturnHero(id, sim.CellPoint{X: hero.X + 4, Y: hero.Y}))
				if e, _ := w.Entity(id); !e.Alive() {
					t.Fatalf("seat %d: the hero did not return", seats[i])
				}
				requireSack("after the return")
			}
			want := append(holds(taker), had...)
			slices.Sort(want)
			step(1, sim.PickUp(taker, sim.CellPoint{X: hero.X, Y: hero.Y}))
			for tick := 0; tick < returnWait; tick++ {
				if _, ok := lying(); !ok {
					break
				}
				step(1)
			}
			if got := holds(taker); !slices.Equal(got, want) {
				t.Fatalf("seat %d death %d: hero %d holds %v after the pickup, want %v", seats[i], death, taker, got, want)
			}
		}
		// The pickup sent the document to the body; he returns with it.
		sent, _ := w.CarriedStacks(id)
		step(1, sim.ReturnHero(id, sim.CellPoint{X: 20, Y: 20}))
		back, _ := w.CarriedStacks(id)
		if e, ok := w.Entity(id); !ok || !e.Alive() || len(back) != len(sent) {
			t.Fatalf("seat %d: in the world %v, alive %v, holding %d stacks after the return, want %d", seats[i], ok, e.Alive(), len(back), len(sent))
		}
		if got := [2]uint32{w.Purse(seats[0]), w.Purse(seats[1])}; got != purses {
			t.Fatalf("purses %v, want %v", got, purses)
		}
	}
}
