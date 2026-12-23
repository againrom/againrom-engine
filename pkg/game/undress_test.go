package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// undressMission is one machine of a game of two players, seated as player
// seat: hero 7 and hired man 9 of the first, hero 8 of the second and placed
// hero 25 of an enemy. Each holds a weapon of fire and stands nine tenths of
// the way to the next level of its skill.
func undressMission(t *testing.T, seat uint32, script *sim.Script) (*sim.World, *mapWorld) {
	t.Helper()
	const enemy, level = 25, 30
	var r rules.Rules
	from, to := r.SkillXPExtended(level), r.SkillXPExtended(level+1)
	person := func(id sim.EntityID, owner uint32) sim.Entity {
		e := sim.Entity{ID: id, X: int32(id % 16), Y: 3, HP: 20, MaxHP: 20, Owner: owner, Humanoid: true}
		e.Skill[1], e.SkillXP[1] = level, from+(to-from)*9/10
		return e
	}
	placed := person(enemy, 3)
	placed.TypeID = sim.HeroTypeID(false, false)
	var stock []sim.Stock
	for _, id := range []sim.EntityID{7, 8, 9, enemy} {
		stock = append(stock, sim.Stock{ID: id, EquippedItems: [sim.EquipSlots]sim.ItemInstance{shieldWearWeapon(swFlamerCode)}})
	}
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{person(7, 1), person(8, 2), person(9, 1), placed}, script, sim.Relations{}, nil, stock)
	if err != nil {
		t.Fatal(err)
	}
	table := shieldWearTable(t)
	weapon, hero := shieldWearWeaponData(t, table, swFlamerCode), eqHero()
	hero.Skill[1] = level
	set, _ := appearanceUnits()
	set.Classes[1], set.Classes[3] = &terrain.UnitClass{Name: "unarmed"}, &terrain.UnitClass{Name: "swordsman"}
	ms := &Mission{Number: 1, Map: worldFixtureMap(), World: w,
		Party: []mapload.PartyMember{{ID: "hero", Hero: hero, Weapon: weapon, Owner: 1}, {ID: "second", Hero: hero, Weapon: weapon, Owner: 2},
			{ID: "hired", Hero: hero, Weapon: weapon, MercenaryType: 1, Owner: 1}},
		Start: mapload.Start{IDs: []sim.EntityID{7, 8, 9}, Roster: map[sim.EntityID]mapload.PartyMember{enemy: {
			ID: "npc:25", Hero: hero, Weapon: weapon, Body: string(data.BodySwordsman), BodyDir: data.HeroDirHeroes, Class: 3}}}}
	mw := openMission(ms, table, set, worldFixtureViewer(t, ms.Map), missionSource{HeroPictureAddress: appearanceBodyListBytes()}, nil, nil)
	if seat != mw.localSlot {
		mw.bindLocalPage(seat)
	}
	mw.view.SetLocalOwner(seat)
	mw.switchInventorySubject(seat + 6)
	mw.tick()
	for _, id := range []sim.EntityID{7, 8, 9, enemy} {
		mw.recomputeDerived(id)
	}
	mw.tick()
	return w, mw
}

// A script's undress and the player's own unequip leave a person with the same
// numbers and figure, the elemental damage of the weapon gone, and the machines
// of both players hold the same World after either (DIV-6908).
func TestScriptUndressSettlesNumbersAndFigureOfEveryPerson(t *testing.T) {
	var undress, unequip []sim.Command
	var actions []sim.ScriptInstant
	units := []sim.EntityID{7, 8, 9, 25}
	for i, id := range units {
		actions = append(actions, sim.ScriptInstant{Op: int32(scriptprofile.UndressOp), Unit: id, HasUnit: true})
		undress = append(undress, sim.RunInstant(int32(i)))
	}
	for _, id := range units[:2] {
		unequip = append(unequip, sim.Unequip(id, 1))
	}
	script, err := sim.NewScript(nil, actions, nil)
	if err != nil {
		t.Fatal(err)
	}
	run := func(orders []sim.Command) (*sim.World, *mapWorld) {
		w, mw := undressMission(t, 1, script)
		other, second := undressMission(t, 2, script)
		if w.Hash() != other.Hash() {
			t.Fatal("the machines differ before the orders")
		}
		for _, m := range []*mapWorld{mw, second} {
			m.pending = append(m.pending, orders...)
			m.tick()
			m.tick()
			if held, _ := m.invEquipment.Occupied(1); held {
				t.Errorf("the pack window still shows a weapon: %+v", m.invEquipment)
			}
			for _, id := range units[:2] {
				if got := m.chars[id].Weapon; got != "" {
					t.Errorf("the sheet of unit %d still names %q", id, got)
				}
			}
		}
		if w.Hash() != other.Hash() {
			a, _ := w.Entity(7)
			b, _ := other.Entity(7)
			t.Errorf("the machines differ after %d orders: hero 7 is %+v and %+v", len(orders), a, b)
		}
		return w, mw
	}
	armedWorld, _ := undressMission(t, 1, script)
	hand, _ := run(unequip)
	w, mw := run(undress)
	for _, id := range units {
		slots, _ := w.Equipped(id)
		pack, _ := w.Carried(id)
		got, _ := w.Entity(id)
		armed, _ := armedWorld.Entity(id)
		if slots != [sim.EquipSlots]uint16{} || len(pack) != 1 || pack[0] != swFlamerCode {
			t.Errorf("unit %d wears %#x and carries %#x, want nothing worn and the weapon carried", id, slots, pack)
		}
		if armed.SecondaryDamage.Base == 0 || got.SecondaryDamage != (sim.SecondaryDamage{}) {
			t.Errorf("unit %d has elemental damage %+v, had %+v", id, got.SecondaryDamage, armed.SecondaryDamage)
		}
		// Every person has the hero's own statistics; the player's order
		// reaches the two heroes alone.
		want, _ := hand.Entity(min(id, 8))
		numbers := func(e sim.Entity) [5]int32 {
			return [5]int32{e.DamageBase, e.DamageSpread, e.ToHit, e.Defence, e.MaxHP}
		}
		if numbers(got) != numbers(want) || numbers(got) == numbers(armed) || id <= 8 && got.Class != want.Class {
			t.Errorf("unit %d has numbers %v after the script, %v after the unequip, %v armed", id, numbers(got), numbers(want), numbers(armed))
		}
	}
	bare := data.HeroBodyKey(data.HeroDirHeroesLight, data.BodyUnarmed)
	if art := mw.art[25]; art == nil || art.Name != bare {
		t.Errorf("the placed hero is drawn as %+v, want body %s", art, bare)
	}
	if e, _ := w.Entity(25); e.Class != 1 {
		t.Errorf("the placed hero has class %d, want 1", e.Class)
	}
}
