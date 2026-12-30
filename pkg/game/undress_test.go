package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// undressMission is one machine of a game of two players, seated as player
// seat: hero 7, companion 10 and hired man 9 of the first, hero 8 of the second and placed
// hero 25 of an enemy. Each holds a weapon of fire and stands nine tenths of
// the way to the next level of its skill.
func undressMission(t *testing.T, seat uint32, script *sim.Script) (*sim.World, *mapWorld) {
	t.Helper()
	w, mw := openUndressMission(t, seat, script)
	mw.tick()
	for _, e := range w.Entities() {
		mw.recomputeDerived(e.ID)
	}
	mw.tick()
	return w, mw
}

func openUndressMission(t *testing.T, seat uint32, script *sim.Script) (*sim.World, *mapWorld) {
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
	for _, id := range []sim.EntityID{7, 8, 9, 10, enemy} {
		stock = append(stock, sim.Stock{ID: id, EquippedItems: [sim.EquipSlots]sim.ItemInstance{shieldWearWeapon(swFlamerCode)}})
	}
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{person(7, 1), person(8, 2), person(9, 1), person(10, 1), placed}, script, sim.Relations{}, nil, stock)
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
			{ID: "hired", Hero: hero, Weapon: weapon, MercenaryType: 1, Owner: 1}, {ID: "companion", Hero: hero, Weapon: weapon, CompanionNPC: 22, Owner: 1}},
		Start: mapload.Start{IDs: []sim.EntityID{7, 8, 9, 10}, Roster: map[sim.EntityID]mapload.PartyMember{enemy: {
			ID: "npc:25", Hero: hero, Weapon: weapon, Body: string(data.BodySwordsman), BodyDir: data.HeroDirHeroes, Class: 3}}}}
	pictures := appearanceBodyListBytes()
	if script != nil {
		rows := strings.Split(string(pictures), "\n")
		rows[data.ItemCode(swFlamerCode).D()-1] = string(data.BodySwordsman)
		pictures = []byte(strings.Join(rows, "\n"))
	}
	mw := openMission(ms, table, set, worldFixtureViewer(t, ms.Map), missionSource{HeroPictureAddress: pictures}, nil, nil)
	if seat != mw.localSlot {
		mw.bindLocalPage(seat)
	}
	mw.view.SetLocalOwner(seat)
	mw.switchInventorySubject(seat + 6)
	return w, mw
}

// A script's undress and the player's own unequip leave a person with the same
// numbers and figure, the elemental damage of the weapon gone, and the machines
// of both players hold the same World after either (DIV-6908).
func TestScriptUndressSettlesNumbersAndFigureOfEveryPerson(t *testing.T) {
	var undress, unequip, wear, equip []sim.Command
	var actions []sim.ScriptInstant
	units := []sim.EntityID{7, 8, 9, 10, 25}
	for i, id := range units {
		actions = append(actions, sim.ScriptInstant{Op: int32(scriptprofile.UndressOp), Unit: id, HasUnit: true})
		undress = append(undress, sim.RunInstant(int32(i)))
	}
	for _, id := range units[:2] {
		unequip = append(unequip, sim.Unequip(id, 1))
		equip = append(equip, sim.Equip(id, 0, 1).ForItem(shieldWearWeapon(swFlamerCode)))
	}
	for _, id := range units {
		wear = append(wear, sim.RunInstant(int32(len(actions))))
		actions = append(actions, sim.ScriptInstant{Op: scriptprofile.WearOp, Unit: id, HasUnit: true, Item: swFlamerCode, HasItem: true})
	}
	script, err := sim.NewExtendedScript(sim.ScriptROM1, 100, nil, actions, nil)
	if err != nil {
		t.Fatal(err)
	}
	numbers := func(e sim.Entity) [5]int32 {
		return [5]int32{e.DamageBase, e.DamageSpread, e.ToHit, e.Defence, e.MaxHP}
	}
	run := func(orders, again []sim.Command) (*sim.World, *mapWorld) {
		w, mw := undressMission(t, 1, script)
		other, second := undressMission(t, 2, script)
		if w.Hash() != other.Hash() {
			t.Fatal("the machines differ before the orders")
		}
		step := func(cmds []sim.Command, armed bool) {
			t.Helper()
			for _, m := range []*mapWorld{mw, second} {
				m.pending = append(m.pending, cmds...)
				m.tick()
				if held, _ := m.invEquipment.Occupied(1); held != armed {
					t.Errorf("pack window shows a weapon %t, want %t", held, armed)
				}
				for _, id := range units[:2] {
					if got := m.chars[id].Weapon; (got != "") != armed {
						t.Errorf("sheet of hero %d names %q, want armed %t", id, got, armed)
					}
				}
			}
			if w.Hash() != other.Hash() {
				a, _ := w.Entity(7)
				b, _ := other.Entity(7)
				t.Fatalf("machines differ at tick %d: hero 7 is %+v and %+v", w.Tick(), a, b)
			}
		}
		checkNext := func(armed bool) {
			t.Helper()
			first := w.Entities()
			step(nil, armed)
			for _, a := range first {
				b, ok := w.Entity(a.ID)
				if !ok || numbers(a) != numbers(b) || a.Class != b.Class || a.SecondaryDamage != b.SecondaryDamage {
					t.Fatalf("unit %d changed on the idle tick: %+v then %+v", a.ID, a, b)
				}
			}
		}
		step(orders, false)
		checkNext(false)
		if len(again) > 0 {
			step(again, true)
			checkNext(true)
		}
		return w, mw
	}
	armedWorld, _ := undressMission(t, 1, script)
	hand, _ := run(unequip, nil)
	w, mw := run(undress, nil)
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
		if numbers(got) != numbers(want) || got.MaxHP != armed.MaxHP || id <= 8 && got.Class != want.Class {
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

	hand, _ = run(unequip, equip)
	w, mw = run(undress, wear)
	for _, id := range units {
		got, _ := w.Entity(id)
		want, _ := hand.Entity(min(id, 8))
		pack, _ := w.Carried(id)
		if len(pack) != 0 || w.WornAt(id, 1).Code != swFlamerCode || numbers(got) != numbers(want) || got.SecondaryDamage.Base == 0 || got.SecondaryDamage != want.SecondaryDamage || id <= 8 && got.Class != want.Class {
			t.Errorf("unit %d wears %x and carries %x, numbers %v vs %v, damage %+v vs %+v", id, w.WornAt(id, 1).Code, pack, numbers(got), numbers(want), got.SecondaryDamage, want.SecondaryDamage)
		}
	}
	if e, _ := w.Entity(25); e.Class != 3 || mw.art[25] == nil || mw.art[25].Name == bare {
		t.Errorf("placed hero class %d, art %+v", e.Class, mw.art[25])
	}

	t.Run("shield after death and return", func(t *testing.T) {
		const id = 8
		shield := shieldWearShield()
		give := sim.ScriptInstant{Op: sim.ScriptInstantAddItem, Unit: id, HasUnit: true, Item: shield.Code, HasItem: true}
		put := give
		put.Op = scriptprofile.WearOp
		program, err := sim.NewExtendedScript(sim.ScriptROM1, 100, nil, []sim.ScriptInstant{give, put}, nil)
		if err != nil {
			t.Fatal(err)
		}
		a, first := openUndressMission(t, 1, program)
		b, second := openUndressMission(t, 2, program)
		for seat, m := range []*mapWorld{first, second} {
			if tracked, ok := m.trackedMember(); !ok || tracked != sim.EntityID(seat+7) {
				t.Fatalf("seat %d tracks %d", seat+1, tracked)
			}
			for _, actor := range units {
				member, ok := m.wornRecord(actor)
				if !ok || !member.WeaponMaterialized || m.world.WornAt(actor, 1).Empty() {
					t.Fatalf("seat %d missed the opening weapon of %d", seat+1, actor)
				}
			}
			m.world.DeclareScriptItems(map[uint16]sim.ItemInstance{shield.Code: shield})
			m.world.SetMainHeroes([]sim.EntityID{id})
		}
		step := func(cmds ...sim.Command) {
			t.Helper()
			for _, m := range []*mapWorld{first, second} {
				m.pending = append(m.pending, cmds...)
				m.tick()
			}
			if a.Hash() != b.Hash() {
				t.Fatalf("worlds differ at tick %d", a.Tick())
			}
		}
		step(sim.TerminalKill(id))
		for range returnWait {
			if a.WornAt(id, 1).Empty() {
				break
			}
			step()
		}
		if fallen, ok := a.Entity(id); !ok || !fallen.CorpseDecayed || !a.WornAt(id, 1).Empty() {
			t.Fatal("the hero did not leave his weapon at death")
		}
		step(sim.ReturnHero(id, sim.CellPoint{X: 30, Y: 30}))
		if hero, ok := a.Entity(id); !ok || !hero.Alive() {
			t.Fatal("the hero did not return")
		}
		step(sim.RunInstant(0), sim.RunInstant(1))
		left, _ := a.CarriedStacks(id)
		right, _ := b.CarriedStacks(id)
		if len(left) != 0 || !slices.EqualFunc(left, right, sim.StackStateEqual) {
			t.Fatalf("shield made a weapon in the pack: %v, %v", left, right)
		}
		for _, world := range []*sim.World{a, b} {
			requireShieldWearInstance(t, "returned hero", world.WornAt(id, 2), shield)
			if !world.WornAt(id, 1).Empty() {
				t.Fatal("the starting weapon appeared again")
			}
		}
	})

	for _, hands := range []int32{-1, 2} {
		table := shieldWearTable(t)
		row := eqWeaponRowHands("Sword", data.SkillBlade, 10, 20, 5, 3, 2, 7, 4, hands)
		row.Params[data.SutableForColumn] = 0
		table.Weapons = dbCollection{{}, {name: row.Name, params: row.Params}}
		worn, _, start, err := mapload.HumanRowEquipment([]string{row.Name}, false, table)
		if err != nil || start == nil || !worn[0].Empty() {
			t.Fatalf("expected a drawn starting weapon, got %v, %v, %v", start, worn[0], err)
		}
		shield := shieldWearShield()
		put := sim.ScriptInstant{Op: scriptprofile.WearOp, Unit: 7, HasUnit: true, Item: shield.Code, HasItem: true}
		takeOff := sim.ScriptInstant{Op: scriptprofile.UndressOp, Unit: 7, HasUnit: true}
		program, err := sim.NewExtendedScript(sim.ScriptROM1, 100, nil, []sim.ScriptInstant{put, takeOff}, nil)
		if err != nil {
			t.Fatal(err)
		}
		open := func() *mapWorld {
			t.Helper()
			w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
				[]sim.Entity{{ID: 7, X: 3, Y: 3, HP: 20, MaxHP: 20, Humanoid: true}}, program, sim.Relations{}, nil,
				[]sim.Stock{{ID: 7, ItemInstances: []sim.ItemInstance{shield}, EquippedItems: worn}})
			if err != nil {
				t.Fatal(err)
			}
			return equipMission(t, w, 7, eqHero(), start, table)
		}
		player, scripted := open(), open()
		player.enqueueEquip(0)
		scripted.pending = append(scripted.pending, sim.RunInstant(0))
		player.tick()
		scripted.tick()
		got, _ := scripted.world.EquippedItems(7)
		want, _ := player.world.EquippedItems(7)
		pack, _ := scripted.world.CarriedStacks(7)
		expected, _ := player.world.CarriedStacks(7)
		a, _ := scripted.world.Entity(7)
		b, _ := player.world.Entity(7)
		requireShieldWearInstance(t, "scripted shield", got[1], shield)
		if got[0].Empty() != (hands == 2) || !itemEquipmentStateEqual(got, want) ||
			!slices.EqualFunc(pack, expected, sim.StackStateEqual) || numbers(a) != numbers(b) || scripted.currentWeaponFallbackActive() {
			t.Fatalf("hands %d: script %v %v %v, player %v %v %v", hands, got, pack, numbers(a), want, expected, numbers(b))
		}
		scripted.pending = append(scripted.pending, sim.RunInstant(1), sim.RunInstant(0))
		scripted.tick()
		pack, _ = scripted.world.CarriedStacks(7)
		requireShieldWearInstance(t, "worn again", scripted.world.WornAt(7, 2), shield)
		if !scripted.world.WornAt(7, 1).Empty() || len(pack) != 1 || pack[0].Code != start.Code.Word() || pack[0].Count != 1 || scripted.currentWeaponFallbackActive() {
			t.Fatalf("hands %d: after undress and wear, weapon %v, pack %v", hands, scripted.world.WornAt(7, 1), pack)
		}
	}

	for _, game := range weaponMemoryGames {
		t.Run(game.name, func(t *testing.T) {
			m := game.open(t)
			live := m.f.live
			world := live.world
			item := shieldWearWeapon(swFlamerCode)
			item.Effects = []sim.ItemEffect{{Kind: 15, Operand: 4}}
			world.DeclareScriptItems(map[uint16]sim.ItemInstance{item.Code: item})
			table := *live.mission.table
			table.Shapes, table.Materials, table.Weapons, table.Shields, table.Armors = m.table.Shapes, m.table.Materials, m.table.Weapons, m.table.Shields, m.table.Armors
			live.mission.table = &table
			put := sim.ScriptInstant{Op: scriptprofile.WearOp, Unit: m.id, HasUnit: true, Item: item.Code, HasItem: true}
			give := put
			give.Op = sim.ScriptInstantAddItem
			strip := sim.ScriptInstant{Op: scriptprofile.UndressOp, Unit: m.id, HasUnit: true}
			program, err := sim.NewExtendedScript(world.Script().Dialect(), 100, nil, []sim.ScriptInstant{give, put, strip}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := world.RestoreScriptProgram(program); err != nil {
				t.Fatal(err)
			}
			live.pending = append(live.pending, sim.RunInstant(0), sim.RunInstant(1))
			live.tick()
			requireShieldWearInstance(t, "before save", world.WornAt(m.id, 1), item)
			before, _ := world.Entity(m.id)
			pack, _ := world.CarriedStacks(m.id)
			back := m.reload(t, m.save(t, m.f)).live
			id := back.mission.ids[0]
			requireShieldWearInstance(t, "after load", back.world.WornAt(id, 1), item)
			after, _ := back.world.Entity(id)
			got, _ := back.world.CarriedStacks(id)
			if m.second {
				pack, got = withoutNumbers(pack), withoutNumbers(got)
			}
			if !slices.EqualFunc(pack, got, sim.StackStateEqual) || numbers(before) != numbers(after) || before.SecondaryDamage != after.SecondaryDamage {
				t.Errorf("pack %+v became %+v, numbers %v became %v, damage %+v became %+v", pack, got, numbers(before), numbers(after), before.SecondaryDamage, after.SecondaryDamage)
			}
			live.pending = append(live.pending, sim.RunInstant(2))
			live.tick()
			if !world.WornAt(m.id, 1).Empty() {
				t.Fatal("the script left the weapon on")
			}
			bare := m.reload(t, m.save(t, m.f)).live
			hero := bare.mission.ids[0]
			member := bare.missionPartyMember(hero)
			if member == nil || !member.WeaponMaterialized || !bare.world.WornAt(hero, 1).Empty() || bare.currentWeaponFallbackActive() {
				t.Fatal("the empty hand lost its weapon history on load")
			}
		})
	}
}

// withoutNumbers is stacks without the numbers of things: the records of the
// second game have none.
func withoutNumbers(stacks []sim.ItemStack) []sim.ItemStack {
	out := slices.Clone(stacks)
	for i := range out {
		out[i].ObjectID = 0
	}
	return out
}
