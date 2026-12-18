package sim

import (
	"testing"
)

func TestBookCastManaFollowsMageBitNotManaPoolInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		arrow := SpellRule{ID: 1, School: 1, ManaCost: 15, MaxRange: 8, DamageMin: 6, DamageMax: 6, TargetsUnit: true, Damaging: true, Delivery: 1}

		fighter := spEnt(1, 4, 4)
		fighter.Owner, fighter.Humanoid, fighter.ScanRange = SelfSlot, true, 8
		fighter.NativeClass = NativeClass{Present: true, Fighter: true}
		fighter.Mana, fighter.MaxMana = 5, 20
		fighter.KnownSpells = 1 << 1
		fighter.Book = Spellbook{State: BookPresent}
		fighter.Book.Slots[0] = BookSpell{Range: 8, ManaCost: 15}
		victim := spEnt(2, 6, 4)
		victim.Owner, victim.HP, victim.MaxHP = 2, 100, 100
		rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, relationHostile})
		w := spellPowerGameWorld(t, second, 11, []SpellRule{arrow}, rel, nil, fighter, victim)
		spRunCast(w, Cast(1, 2, 1))
		if got := spAt(t, w, 2).HP; got >= 100 {
			t.Fatalf("fighter book cast did not land: victim HP %d", got)
		}
		if got := spAt(t, w, 1).Mana; got != 5 {
			t.Fatalf("fighter book cast debited mana: got %d, want 5", got)
		}

		mage := spEnt(1, 4, 4)
		mage.Owner, mage.Humanoid, mage.ScanRange = SelfSlot, true, 8
		mage.NativeClass = NativeClass{Present: true, Fighter: false}
		mage.Mana, mage.MaxMana = 10, 0
		mage.KnownSpells = 1 << 1
		mage.Book = Spellbook{State: BookPresent}
		mage.Book.Slots[0] = BookSpell{Range: 8, ManaCost: 7}
		w2 := spellPowerGameWorld(t, second, 12, []SpellRule{arrow}, rel, nil, mage, victim)
		spRunCast(w2, Cast(1, 2, 1))
		if got := spAt(t, w2, 2).HP; got >= 100 {
			t.Fatalf("zero-max-mana mage book cast did not land: victim HP %d", got)
		}
		if got := spAt(t, w2, 1).Mana; got != 3 {
			t.Fatalf("zero-max-mana mage mana = %d, want 3", got)
		}
		if reason := w2.BookSpellRefusal(1, 2, 1); reason != refusalNoMana {
			t.Fatalf("second cast at 3 mana refusal = %q, want %q", reason, refusalNoMana)
		}
	})
}

func TestBookCastAwardReadsTableManaCostNotBookCacheInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		heal := SpellRule{ID: 6, School: 5, ManaCost: 40, MaxRange: 8, TargetsUnit: true, Defensive: true, Restorative: true, DamageMin: 4, DamageMax: 4, Delivery: 1}
		teleport := SpellRule{ID: 26, School: 5, ManaCost: 40, MaxRange: 8, Delivery: 1}
		if second {
			heal.ID, teleport.ID = 24, 23
		}
		mage := spMage(1, 4, 4, 60, 100, 100, (1<<heal.ID)|(1<<teleport.ID))
		mage.Owner, mage.GainsXP, mage.TypeID, mage.MainSkill = SelfSlot, true, HumanTypeID, 5
		mage.HP, mage.MaxHP = 50, 100
		mage.NativeClass = NativeClass{Present: true, Fighter: false}
		mage.Book = Spellbook{State: BookPresent}
		*mage.Book.Slot(heal.ID) = BookSpell{Range: 8, ManaCost: 2}
		*mage.Book.Slot(teleport.ID) = BookSpell{Range: 8, ManaCost: 2}
		w := spellPowerGameWorld(t, second, 13, []SpellRule{heal, teleport}, Relations{}, nil, mage)

		spRunCast(w, Cast(1, 1, SpellID(heal.ID)))
		got := spAt(t, w, 1)
		if got.Mana != 98 {
			t.Fatalf("unit cast mana = %d, want 98 (book cache 2)", got.Mana)
		}
		wantUnitXP := mindScales[w.game.skillAward.mind]((40+1)/2, 60)
		if int64(got.SkillXP[5]) != wantUnitXP {
			t.Fatalf("unit cast school XP = %d, want %d from table ManaCost 40 (not book cache 2)", got.SkillXP[5], wantUnitXP)
		}

		spRunCast(w, CastAt(1, SpellID(teleport.ID), CellPoint{X: 5, Y: 4}))
		got = spAt(t, w, 1)
		if got.Mana != 96 {
			t.Fatalf("cell cast mana = %d, want 96", got.Mana)
		}
		wantTotalXP := 2 * mindScales[w.game.skillAward.mind]((40+1)/2, 60)
		if int64(got.SkillXP[5]) != wantTotalXP {
			t.Fatalf("after cell cast school XP = %d, want %d from table ManaCost 40", got.SkillXP[5], wantTotalXP)
		}
	})
}

func TestSecondGameStaffStoneCurseCallsNoAwardSlot(t *testing.T) {
	t.Parallel()

	stone := secondRow(SpellRule{ID: 18, School: 4, ManaCost: 50, TargetsUnit: true, MaxRange: 5, SpellDuration: 10})
	caster := itemTrainingCaster(stone.ID, 4)
	caster.Owner, caster.MainSkill = SelfSlot, 4
	caster.NativeClass = NativeClass{Present: true, Fighter: false}
	victim := spEnt(2, 1, 0)
	victim.Owner, victim.XPValue, victim.HP, victim.MaxHP = 3, 200, 100, 100
	rel := engRel(t, [3]uint32{SelfSlot, 3, relationHostile}, [3]uint32{3, SelfSlot, relationHostile})
	w := spellPowerGameWorld(t, true, 1, []SpellRule{stone}, rel, nil, caster, victim)
	w.entities[0].Facing = w.headingBetween(w.entities[0], w.entities[1])

	before := spAt(t, w, 1).SkillXP[4]
	orders := []Command{Attack(1, 2)}
	for n := 0; n < 30 && !w.stoneCursed(1); n++ {
		Step(w, orders)
		orders = nil
	}
	if !w.stoneCursed(1) {
		t.Fatal("second-game staff Stone Curse did not attach")
	}
	if got := spAt(t, w, 1).SkillXP[4]; got != before {
		t.Fatalf("second-game staff Stone Curse paid %d Earth XP, want 0 (R2-ENGINE-2257)", got-before)
	}
}

func TestHumanKillValueStaysStoredUntilItemRefreshInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		killer := spEnt(1, 4, 4)
		killer.Owner, killer.Humanoid, killer.GainsXP, killer.TypeID = SelfSlot, true, true, HumanTypeID
		killer.XPSlot, killer.MainSkill, killer.Mind = 1, 1, 30
		killer.Skill[1], killer.SkillXP[1] = 20, skillXPFor(20)
		killer.NativeClass = NativeClass{Present: true, Fighter: true}

		victim := spEnt(2, 5, 4)
		victim.Owner, victim.Humanoid, victim.GainsXP, victim.TypeID = 3, true, true, HumanTypeID
		victim.XPSlot, victim.MainSkill, victim.Mind = 1, 1, 30
		victim.Skill[1], victim.SkillXP[1] = 10, 20000
		victim.XPValue = HumanExperienceValue(victim.SkillXP) // 200
		victim.NativeClass = NativeClass{Present: true, Fighter: true}

		rel := engRel(t, [3]uint32{SelfSlot, 3, relationHostile}, [3]uint32{3, SelfSlot, relationHostile})
		w := spellPowerGameWorld(t, second, 17, nil, rel, nil, killer, victim)

		w.awardSkill(1, 0, 50000, -1)
		if got := w.entities[1].ExperienceValue(); got != 200 {
			t.Fatalf("after skill award ExperienceValue = %d, want stored 200", got)
		}
		if live := HumanExperienceValue(w.entities[1].SkillXP); live <= 200 {
			t.Fatalf("victim did not gain skill XP: live %d", live)
		}

		killWithoutRefresh := cloneWorld(t, w)
		killWithoutRefresh.entities[1].HP = -1
		killWithoutRefresh.entities[1].HasKillCredit, killWithoutRefresh.entities[1].KillCreditSource = true, 1
		before := killWithoutRefresh.entities[0].SkillXP[1]
		killWithoutRefresh.processKillCredit(1)
		wantStored := mindScales[killWithoutRefresh.game.skillAward.mind](200/2, 30)
		if got := int64(killWithoutRefresh.entities[0].SkillXP[1] - before); got != wantStored {
			t.Fatalf("kill without refresh paid %d, want %d from stored +0x1c 200", got, wantStored)
		}

		equipWorld := cloneWorld(t, w)
		ring := ItemInstance{Code: 0x0901, Kind: 1, Price: 10, Effects: []ItemEffect{{Kind: 2, Operand: 1}}}
		equipWorld.carried[1] = []ItemStack{StackItem(ring, 1)}
		Step(equipWorld, []Command{Equip(2, 0, EquipSlot(5))})
		if got := equipWorld.equipment[1][4].Code; got != ring.Code {
			t.Fatalf("equip left slot 5 code %#x, want %#x", got, ring.Code)
		}
		if got := equipWorld.entities[1].ExperienceValue(); got != 200 {
			t.Fatalf("after equip ExperienceValue = %d, want stored 200", got)
		}
		Step(equipWorld, []Command{Unequip(2, EquipSlot(5))})
		if !equipWorld.equipment[1][4].Empty() {
			t.Fatal("unequip left slot 5 occupied")
		}
		if got := equipWorld.entities[1].ExperienceValue(); got != 200 {
			t.Fatalf("after unequip ExperienceValue = %d, want stored 200", got)
		}
		if live := HumanExperienceValue(equipWorld.entities[1].SkillXP); live <= 200 {
			t.Fatalf("victim lost skill XP across equipment change: live %d", live)
		}

		w.carried[1] = []ItemStack{StackItem(testPotion(ItemEffect{Kind: 6, Operand: 10}), 1)}
		if !w.UseCarriedPotion(2, 0) {
			t.Fatal("potion use refused")
		}
		wantRefreshed := HumanExperienceValue(w.entities[1].SkillXP)
		if got := w.entities[1].ExperienceValue(); got != wantRefreshed || got <= 200 {
			t.Fatalf("after potion use ExperienceValue = %d, want refreshed %d", got, wantRefreshed)
		}
		w.entities[1].HP = -1
		w.entities[1].HasKillCredit, w.entities[1].KillCreditSource = true, 1
		before = w.entities[0].SkillXP[1]
		w.processKillCredit(1)
		wantAfter := mindScales[w.game.skillAward.mind](int64(wantRefreshed)/2, 30)
		if got := int64(w.entities[0].SkillXP[1] - before); got != wantAfter {
			t.Fatalf("kill after potion refresh paid %d, want %d from refreshed +0x1c %d", got, wantAfter, wantRefreshed)
		}
	})
}

func TestItemCastEmptyOrNonSpellFirstEffectDropsItemWithoutCastingInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		arrow := SpellRule{ID: 1, School: 1, ManaCost: 3, MaxRange: 8, DamageMin: 10, DamageMax: 10, TargetsUnit: true, Damaging: true}
		caster := spEnt(1, 2, 2)
		caster.Owner = SelfSlot
		victim := spEnt(2, 4, 2)
		victim.Owner = 2
		rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, relationHostile})

		for _, tc := range []struct {
			name   string
			item   ItemInstance
			atCell bool
		}{
			{"empty_effects_unit", ItemInstance{Code: 0x0e10, Kind: 4, Price: 50}, false},
			{"empty_effects_cell", ItemInstance{Code: 0x0e10, Kind: 4, Price: 50}, true},
			{"non_castspell_first_with_later_castspell", ItemInstance{Code: 0x0e10, Kind: 4, Price: 50,
				Effects: []ItemEffect{{Kind: 6, Operand: 10}, {Kind: 41, Operand: 1 | 50<<16}}}, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := spellPowerGameWorld(t, second, 21, []SpellRule{arrow}, rel, nil, caster, victim)
				w.carried[0] = []ItemStack{StackItem(tc.item, 2)}
				cmd := UseScroll(1, 0, 2)
				if tc.atCell {
					cmd = UseScrollAt(1, 0, CellPoint{X: 4, Y: 2})
				}
				Step(w, []Command{cmd})
				if len(w.ScrollCasts()) != 0 {
					t.Fatalf("started a scroll cast for %s: %+v", tc.name, w.ScrollCasts())
				}
				stacks, _ := w.CarriedStacks(1)
				if len(stacks) != 1 || stacks[0].Count != 1 {
					t.Fatalf("pack after %s = %+v, want 1 unit taken and not returned", tc.name, stacks)
				}
			})
		}

		w := spellPowerGameWorld(t, second, 22, []SpellRule{arrow}, rel, nil, caster, victim)
		validScroll := ItemInstance{Code: 0x0e10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 1 | 50<<16}}}
		w.carried[0] = []ItemStack{StackItem(validScroll, 1)}
		Step(w, []Command{UseScrollAt(1, 0, CellPoint{X: 4, Y: 2})})
		stacks, _ := w.CarriedStacks(1)
		if len(w.ScrollCasts()) != 0 || len(stacks) != 1 || stacks[0].Count != 1 {
			t.Fatalf("cell cast of unit-only scroll lost item or started cast: stacks=%+v casts=%+v", stacks, w.ScrollCasts())
		}

		// R2-ENGINE-4318: the second game's item-cast arm accepts a bag weapon
		// with castSpell first, runs its cast, and clears it at release without
		// returning it to the bag; the first game refuses non-scroll kinds.
		wWeap := spellPowerGameWorld(t, second, 23, []SpellRule{arrow}, rel, nil, caster, victim)
		weap := ItemInstance{Code: 0x0101, Kind: 2, Price: 100, Effects: []ItemEffect{{Kind: 41, Operand: 1 | 50<<16}}}
		wWeap.carried[0] = []ItemStack{StackItem(weap, 1)}
		Step(wWeap, []Command{UseScroll(1, 0, 2)})
		if !second {
			if len(wWeap.ScrollCasts()) != 0 {
				t.Fatalf("first game accepted non-scroll weapon cast: %+v", wWeap.ScrollCasts())
			}
			return
		}
		if len(wWeap.ScrollCasts()) != 1 {
			t.Fatalf("second game refused bag weapon item cast: %+v", wWeap.ScrollCasts())
		}
		for tick := 0; tick < 60 && len(wWeap.ScrollCasts()) > 0; tick++ {
			Step(wWeap, nil)
		}
		bagAfter, _ := wWeap.CarriedStacks(1)
		if len(wWeap.ScrollCasts()) != 0 || len(bagAfter) != 0 || wWeap.entities[1].HP >= victim.HP {
			t.Fatalf("after weapon item cast: casts=%+v bag=%+v victimHP=%d", wWeap.ScrollCasts(), bagAfter, wWeap.entities[1].HP)
		}
	})
}

func TestChargesOnlyPotionAppliesOnceAndDeletesItemInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		potion := testPotion(ItemEffect{Kind: 6, Mode: uint8(EffectCharges), Operand: uint32(30) | (5<<4)<<16})
		actor := spEnt(1, 2, 2)
		actor.Owner, actor.HP, actor.MaxHP = SelfSlot, 40, 100
		w := spellPowerGameWorld(t, second, 31, nil, Relations{}, nil, actor)
		w.carried[0] = []ItemStack{StackItem(potion, 1)}

		Step(w, []Command{UsePotion(1, 0)})
		if got := spAt(t, w, 1).HP; got != 70 {
			t.Fatalf("charges-only health potion HP = %d, want 70", got)
		}
		if len(w.ActiveEffects()) != 0 {
			t.Fatalf("charges-only potion stored attachment: %+v", w.ActiveEffects())
		}
		if stacks, _ := w.CarriedStacks(1); len(stacks) != 0 {
			t.Fatalf("charges-only potion was not deleted: %+v", stacks)
		}

		dead := spEnt(1, 2, 2)
		dead.Owner, dead.HP, dead.MaxHP = SelfSlot, 0, 100
		wDead := spellPowerGameWorld(t, second, 32, nil, Relations{}, nil, dead)
		wDead.carried[0] = []ItemStack{StackItem(potion, 1)}
		Step(wDead, []Command{UsePotion(1, 0)})
		if got := spAt(t, wDead, 1).HP; got != 0 {
			t.Fatalf("downed drinker HP = %d, want 0", got)
		}
		if stacks, _ := wDead.CarriedStacks(1); len(stacks) != 1 || stacks[0].Count != 1 {
			t.Fatalf("downed drinker lost potion: %+v", stacks)
		}
	})
}

func TestChargesOnlyStatSpellRepeatsUnrecordedAndRecomputeBoundsInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		buff := SpellRule{
			ID: 5, School: 1, ManaCost: 3, MaxRange: 8, TargetsUnit: true, Defensive: true, Delivery: 1,
			EffectKind: EffectMind, EffectMode: EffectCharges, EffectMagnitude: 15, EffectDuration: 0,
		}
		caster := spMage(1, 4, 4, 60, 100, 100, 1<<5)
		caster.Owner = SelfSlot
		target := spEnt(2, 5, 4)
		target.Owner, target.Humanoid, target.TypeID, target.Mind = SelfSlot, true, HumanTypeID, 30
		target.NativeClass = NativeClass{Present: true, Fighter: true}
		w := spellPowerGameWorld(t, second, 41, []SpellRule{buff}, Relations{}, nil, caster, target)

		spRunCast(w, Cast(1, 2, 5))
		got := spAt(t, w, 2)
		if got.Mind != 45 || got.NativeBasis.Modifier[2] != 15 || len(w.ActiveEffects()) != 0 {
			t.Fatalf("after 1st cast: Mind=%d mod=%d attached=%d, want 45/15/0", got.Mind, got.NativeBasis.Modifier[2], len(w.ActiveEffects()))
		}

		spRunCast(w, Cast(1, 2, 5))
		got = spAt(t, w, 2)
		if got.Mind != 60 || got.NativeBasis.Modifier[2] != 30 || len(w.ActiveEffects()) != 0 {
			t.Fatalf("after 2nd cast: Mind=%d mod=%d attached=%d, want 60/30/0", got.Mind, got.NativeBasis.Modifier[2], len(w.ActiveEffects()))
		}

		for range 3 {
			spRunCast(w, Cast(1, 2, 5))
		}
		got = spAt(t, w, 2)
		if got.Mind != 100 || got.NativeBasis.Modifier[2] != 75 {
			t.Fatalf("at 5th cast: Mind=%d mod=%d, want 100/75", got.Mind, got.NativeBasis.Modifier[2])
		}
		for range 4 {
			spRunCast(w, Cast(1, 2, 5))
		}
		got = spAt(t, w, 2)
		mod := byte(135)
		wantCap := w.rules.StatClamp() + int32(int8(mod))
		if got.NativeBasis.Modifier[2] != mod || got.Mind != wantCap {
			t.Fatalf("after modifier wrap: Mind=%d mod=%d, want %d/135", got.Mind, got.NativeBasis.Modifier[2], wantCap)
		}

		savedTarget := spEnt(2, 5, 4)
		savedTarget.Owner, savedTarget.Humanoid, savedTarget.TypeID, savedTarget.Mind = SelfSlot, true, HumanTypeID, 30
		savedTarget.NativeClass = NativeClass{Present: true, Fighter: true}
		ws := spellPowerGameWorld(t, second, 42, []SpellRule{buff}, Relations{}, nil, caster, savedTarget)
		payload := &SavedEffect{Class: "Effect", E0C: 5, E3C: 3, E3D: uint8(EffectCharges), E40: uint32(15) | (3<<4)<<16}
		ws.applyFrozenPoint(0, 1, buff, payload)
		ws.applyFrozenPoint(0, 1, buff, payload)
		sg := spAt(t, ws, 2)
		if sg.Mind != 60 || sg.NativeBasis.Modifier[2] != 30 || len(ws.ActiveEffects()) != 0 {
			t.Fatalf("saved continuation charges-only Mind=%d mod=%d attached=%d, want 60/30/0", sg.Mind, sg.NativeBasis.Modifier[2], len(ws.ActiveEffects()))
		}
	})
}

func TestManaPotionRestoresLivingFighterManaWithoutMageGateInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		manaPotion := testPotion(ItemEffect{Kind: 9, Operand: 30})

		srcFighter := spEnt(1, 2, 2)
		srcFighter.Owner, srcFighter.Humanoid, srcFighter.HP, srcFighter.MaxHP = SelfSlot, true, 50, 100
		srcFighter.Mana, srcFighter.MaxMana, srcFighter.Capacity = 10, 50, 300
		srcFighter.ActorLoad = ActorLoad{Present: true, ContainerPresent: true, Source: SourceActor{
			Class: 2, Fighter: true, TypeID: uint16(HumanTypeID),
			Stats: [14]uint16{20, 20, 20, 20, 10, 0, 0, 300, 50, 100, 100, 10, 50, 100},
		}}
		wSrc := spellPowerGameWorld(t, second, 51, nil, Relations{}, nil, srcFighter)
		wSrc.BindSourceDerive(func(s SourceActor, _ int32, _ Rules) (SourceActor, error) { return s, nil })
		wSrc.carried[0] = []ItemStack{StackItem(manaPotion, 2)}
		Step(wSrc, []Command{UsePotion(1, 0)})
		if got := spAt(t, wSrc, 1).Mana; got != 40 {
			t.Fatalf("source fighter mana after 1st potion = %d, want 40", got)
		}
		Step(wSrc, []Command{UsePotion(1, 0)})
		if got := spAt(t, wSrc, 1).Mana; got != 50 {
			t.Fatalf("source fighter mana after 2nd potion = %d, want capped 50", got)
		}
		if stacks, _ := wSrc.CarriedStacks(1); len(stacks) != 0 {
			t.Fatalf("source fighter retained mana potion: %+v", stacks)
		}

		zeroPool := spEnt(1, 2, 2)
		zeroPool.Owner, zeroPool.Humanoid, zeroPool.HP, zeroPool.MaxHP = SelfSlot, true, 50, 100
		zeroPool.Mana, zeroPool.MaxMana = -10, 0
		zeroPool.NativeClass = NativeClass{Present: true, Fighter: true}
		wZero := spellPowerGameWorld(t, second, 52, nil, Relations{}, nil, zeroPool)
		wZero.carried[0] = []ItemStack{StackItem(manaPotion, 1)}
		Step(wZero, []Command{UsePotion(1, 0)})
		if got := spAt(t, wZero, 1).Mana; got != 0 {
			t.Fatalf("zero-max fighter mana = %d, want min(-10+30, 0) = 0", got)
		}
		if stacks, _ := wZero.CarriedStacks(1); len(stacks) != 0 {
			t.Fatalf("zero-max fighter retained mana potion: %+v", stacks)
		}

		downed := spEnt(1, 2, 2)
		downed.Owner, downed.Humanoid, downed.HP, downed.MaxHP = SelfSlot, true, 0, 100
		downed.Mana, downed.MaxMana = 10, 50
		downed.NativeClass = NativeClass{Present: true, Fighter: true}
		wDown := spellPowerGameWorld(t, second, 53, nil, Relations{}, nil, downed)
		wDown.carried[0] = []ItemStack{StackItem(manaPotion, 1)}
		Step(wDown, []Command{UsePotion(1, 0)})
		if got := spAt(t, wDown, 1).Mana; got != 10 {
			t.Fatalf("downed fighter mana = %d, want unchanged 10", got)
		}
		if stacks, _ := wDown.CarriedStacks(1); len(stacks) != 1 || stacks[0].Count != 1 {
			t.Fatalf("downed fighter lost mana potion: %+v", stacks)
		}
	})
}

func TestUseScrollOnNonScrollItemConsumesNothing(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		actor := spEnt(1, 2, 2)
		actor.Owner, actor.HP, actor.MaxHP = SelfSlot, 40, 100
		w := spellPowerGameWorld(t, second, 71, nil, Relations{}, nil, actor)
		// The second game admits a non-scroll cast-spell item and consumes an
		// item whose first effect is not castSpell; this non-scroll item's
		// castSpell names no spell, so both games refuse it before taking it.
		potion := testPotion(ItemEffect{Kind: 41, Operand: 0})
		w.carried[0] = []ItemStack{StackItem(potion, 3)}
		Step(w, []Command{UseScroll(1, 0, 1)})
		after, _ := w.CarriedStacks(1)
		if len(after) != 1 || after[0].Count != 3 || spAt(t, w, 1).HP != 40 {
			t.Fatalf("potion stack after UseScroll: %v, HP %d", after, spAt(t, w, 1).HP)
		}
	})
}

func TestWornKindNineManaItemNeedsAPoolAndStopsAtTheMaximum(t *testing.T) {
	t.Parallel()

	for _, maxMana := range []int32{0, 30} {
		e := Entity{Humanoid: true, HP: 50, MaxHP: 50, Mana: max(maxMana-5, 0), MaxMana: maxMana, NativeClass: NativeClass{Present: true, Fighter: true}}
		item := ItemInstance{Effects: []ItemEffect{{Kind: 9, Operand: 20}}}
		applyEquipmentItemState(&e, ItemInstance{}, item, nil)
		if e.Mana != maxMana {
			t.Fatalf("MaxMana %d: fighter wearing a kind-9 item holds Mana %d, want %d", maxMana, e.Mana, maxMana)
		}
	}
}

func TestChargesOnlyStatPotionClampsThroughTheDeriveCeiling(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		second bool
		want   int32
	}{{false, 51}, {true, 71}} {
		actor := spEnt(1, 2, 2)
		actor.Owner, actor.HP, actor.MaxHP = SelfSlot, 40, 100
		actor.Humanoid, actor.TypeID, actor.Mind = true, HumanTypeID, 70
		actor.NativeClass = NativeClass{Present: true, Fighter: true}
		w := spellPowerGameWorld(t, tc.second, 61, nil, Relations{}, nil, actor)
		w.carried[0] = []ItemStack{StackItem(testPotion(ItemEffect{Kind: 3, Mode: uint8(EffectCharges), Operand: 1}), 1)}
		Step(w, []Command{UsePotion(1, 0)})
		if got := spAt(t, w, 1).Mind; got != tc.want {
			t.Fatalf("second game %v: Mind %d, want %d", tc.second, got, tc.want)
		}
	}
}

func TestCreatureBookCastPaysManaOnlyWithTheMageBit(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		flags   uint8
		affords bool
		mana    int32
	}{{2, true, 5}, {6, false, 5}} {
		e := Entity{HP: 50, MaxHP: 50, Mana: 5, MaxMana: 50}
		e.ActorLoad = ActorLoad{Present: true, ContainerPresent: true, Source: SourceActor{Class: 1, Fighter: true}}
		e.SourceBinding = SourceBinding{Class: GeneratedUnitBinding, ClassFlags: tc.flags}
		rule := SpellRule{ID: 1, ManaCost: 20}
		if got := bookAffords(e, rule); got != tc.affords {
			t.Fatalf("flags %d affords %v, want %v", tc.flags, got, tc.affords)
		}
		if tc.affords {
			debitBook(&e, rule)
		}
		if e.Mana != tc.mana {
			t.Fatalf("flags %d mana after debit %d, want %d", tc.flags, e.Mana, tc.mana)
		}
	}
}
