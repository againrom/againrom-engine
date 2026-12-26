package sim

import (
	"encoding/json"
	"testing"
)

func spellPowerGameWorld(t *testing.T, second bool, seed uint64, spells []SpellRule, rel Relations, structures []Structure, ents ...Entity) *World {
	t.Helper()
	var script *Script
	if second {
		var err error
		if script, err = newScript(ScriptROM2, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		for i := range spells {
			spells[i] = secondRow(spells[i])
		}
	}
	w, err := NewStructuredWorld(seed, Bounds{Width: 32, Height: 32}, ModeCanonical,
		Terrain{}, ents, script, rel, nil, nil, spells, GhostTemplate{}, structures)
	if err != nil {
		t.Fatalf("NewStructuredWorld: %v", err)
	}
	if second {
		w.SetRules(w.rules.WithClassStatCaps())
	}
	return w
}

func runBothSpellGames(t *testing.T, fn func(t *testing.T, second bool)) {
	t.Helper()
	for _, tc := range []struct {
		name   string
		second bool
	}{
		{"first_game", false},
		{"second_game", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fn(t, tc.second)
		})
	}
}

func TestSecondGameDamageFillAndPoisonChopInBinary64(t *testing.T) {
	t.Parallel()

	arrow := secondRow(SpellRule{ID: 1, DamageMin: 5, DamageMax: 15, TargetsUnit: true, Damaging: true})
	if lo, hi := SpellDamagePair(testSecondGame, Rules{}, arrow, 20); lo != 8 || hi != 24 {
		t.Fatalf("second game power 20 damage = %d..%d, want 8..24", lo, hi)
	}
	whole := secondRow(SpellRule{ID: 26, DamageMin: 27, DamageMax: 54, TargetsUnit: true, Damaging: true})
	if lo, hi := SpellDamagePair(testSecondGame, Rules{}, whole, 255); lo != 256 || hi != 513 {
		t.Fatalf("second game power 255 damage = %d..%d, want the whole 256..513", lo, hi)
	}
	poison := secondRow(SpellRule{ID: 6, Area: true, Distribution: 3, EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 128})
	w := spSecondWorld(t, 1, []SpellRule{poison}, spEnt(1, 2, 2))
	for _, tc := range []struct {
		mag, power, want int32
	}{
		{-2, 22, -2},
		{-2, 23, -3},
		{-2, 45, -4},
		{-3, 60, -6},
	} {
		r := poison
		r.EffectMagnitude = tc.mag
		if _, got, _, _ := w.pointEffect(0, r, tc.power); got != tc.want {
			t.Fatalf("second game poison(%d, P=%d) = %d, want %d", tc.mag, tc.power, got, tc.want)
		}
	}
}

func TestSecondGameNegativeResistanceRaisesDrainLifeAndStoneCurse(t *testing.T) {
	t.Parallel()

	drain := secondRow(SpellRule{ID: 26, School: 5, ManaCost: 5, MaxRange: 8, DamageMin: 9, DamageMax: 9, TargetsUnit: true})
	for _, tc := range []struct {
		astral int32
		want   int32
	}{
		{0, 10},
		{-50, 15},
		{-100, 20},
	} {
		caster := spMage(1, 4, 4, 30, 50, 50, 1<<26)
		caster.Owner, caster.HP = 1, 20
		victim := spEnt(2, 5, 4)
		victim.Owner, victim.HP, victim.Protection[4] = 2, 100, tc.astral
		w := spellPowerGameWorld(t, true, 7, []SpellRule{drain}, engRel(t, [3]uint32{1, 2, relationHostile}, [3]uint32{2, 1, relationHostile}), nil, caster, victim)
		w.ordinaryEffect(0, 1, drain, 0)
		lost := 100 - w.entities[1].HP
		if lost != tc.want {
			t.Fatalf("second game Drain Life at Astral %d took %d HP, want %d", tc.astral, lost, tc.want)
		}
	}
	stone := secondRow(SpellRule{ID: 18, School: 4, ManaCost: 5, MaxRange: 8, TargetsUnit: true, SpellDuration: 10})
	for _, tc := range []struct {
		earth int32
		want  uint16
	}{
		{0, 240},
		{-50, 360},
		{-100, 480},
	} {
		target := spEnt(1, 4, 4)
		target.Protection[3] = tc.earth
		w := spSecondWorld(t, 7, []SpellRule{stone}, target)
		if _, _, dur, _ := w.pointEffect(0, stone, 50); dur != tc.want {
			t.Fatalf("second game Stone Curse at Earth %d = %d ticks, want %d", tc.earth, dur, tc.want)
		}
	}
}

func TestFireArrowSkipsDamageOnOwnerlessUnitInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		arrow := SpellRule{ID: 1, School: 1, ManaCost: 3, MaxRange: 10, DamageMin: 10, DamageMax: 10, TargetsUnit: true, Damaging: true, Delivery: 2, EffectSpeed: 200}
		blast := SpellRule{ID: 2, School: 1, ManaCost: 3, MaxRange: 10, DamageMin: 10, DamageMax: 10, Area: true, Distribution: 2, Radius: 1, AreaDuration: 1, Damaging: true}
		caster := spMage(1, 4, 4, 30, 50, 50, (1<<1)|(1<<2))
		caster.Owner = 1
		ownerless := spEnt(2, 6, 4)
		ownerless.Owner = 0
		owned := spEnt(3, 4, 6)
		owned.Owner = 2
		rel := engRel(t, [3]uint32{1, 2, relationHostile}, [3]uint32{2, 1, relationHostile})
		w := spellPowerGameWorld(t, second, 11, []SpellRule{arrow, blast}, rel, nil, caster, ownerless, owned)

		spRunCast(w, Cast(1, 2, 1))
		for range 40 {
			Step(w, nil)
		}
		if got := spAt(t, w, 2).HP; got != 100 {
			t.Fatalf("Fire Arrow damaged ownerless target to %d HP, want 100", got)
		}

		spRunCast(w, Cast(1, 3, 1))
		for range 40 {
			Step(w, nil)
		}
		if got := spAt(t, w, 3).HP; got >= 100 {
			t.Fatalf("Fire Arrow left owned target at %d HP, want damage", got)
		}

		spRunCast(w, CastAt(1, 2, CellPoint{X: 6, Y: 4}))
		for range 20 {
			Step(w, nil)
		}
		if got := spAt(t, w, 2).HP; got >= 100 {
			t.Fatalf("Fire Ball left ownerless target at %d HP, want area damage", got)
		}
	})
}

func TestElementalProtectionLeavesNonHumanoidLiveResistanceUnchangedInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		protID := uint16(5)
		if second {
			protID = 4
		}
		prot := SpellRule{ID: protID, School: 1, ManaCost: 3, MaxRange: 8, TargetsUnit: true, Defensive: true,
			EffectKind: EffectProtectionFire, EffectMode: EffectDuration, SpellDuration: 10}
		arrow := SpellRule{ID: 1, School: 1, ManaCost: 3, MaxRange: 8, DamageMin: 20, DamageMax: 20, TargetsUnit: true, Damaging: true, Delivery: 1}
		caster := spMage(1, 4, 4, 80, 100, 100, (1<<protID)|(1<<1))
		caster.Owner = 1
		monster := spEnt(2, 5, 4)
		monster.Owner, monster.Humanoid, monster.Protection[0] = 1, false, 10
		monster.NativeBasis = monster.NativeBasis.WithModifier([64]byte{}).WithModifierWord(48, 7)
		hero := spEnt(3, 6, 4)
		hero.Owner, hero.Humanoid, hero.Protection[0] = 1, true, 10
		w := spellPowerGameWorld(t, second, 13, []SpellRule{prot, arrow}, Relations{}, nil, caster, monster, hero)
		protRow, _ := w.findSpell(uint32(protID))
		arrowRow, _ := w.findSpell(1)

		w.ordinaryEffect(0, 1, protRow, 60)
		w.ordinaryEffect(0, 2, protRow, 60)
		if got, ok := w.entities[1].protectionWord(EffectProtectionFire); !ok || got != 37 {
			t.Fatalf("creature Fire modifier = %d, known %t, want 7 + 30", got, ok)
		}
		if got := w.entities[1].Protection[0]; got != 10 {
			t.Fatalf("non-humanoid live Fire protection = %d, want unchanged 10", got)
		}
		if got := w.entities[2].Protection[0]; got <= 10 {
			t.Fatalf("humanoid live Fire protection = %d, want > 10", got)
		}
		w.ordinaryEffect(0, 1, arrowRow, 0)
		w.ordinaryEffect(0, 2, arrowRow, 0)
		monsterLoss := 100 - w.entities[1].HP
		heroLoss := 100 - w.entities[2].HP
		if monsterLoss <= heroLoss {
			t.Fatalf("fire damage monster %d vs hero %d, want monster to take more (unprotected live word)", monsterLoss, heroLoss)
		}
		if i, ok := effectIndex(w.attached, monster.ID, protID); !ok || !w.removeAttachedAt(i) {
			t.Fatal("could not end creature protection")
		}
		if got, ok := w.entities[1].protectionWord(EffectProtectionFire); !ok || got != 7 || w.entities[1].Protection[0] != 10 {
			t.Fatalf("after expiry modifier = %d, known %t, resistance = %d, want 7 and 10", got, ok, w.entities[1].Protection[0])
		}
	})
}

func TestHealZeroRegenSkipsBeforeRollAndCapsAtDeficitInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		healID := uint16(6)
		if second {
			healID = 24
		}
		heal := SpellRule{ID: healID, School: 5, ManaCost: 5, MaxRange: 8, DamageMin: 10, DamageMax: 20, TargetsUnit: true, Restorative: true}
		caster := spMage(1, 4, 4, 30, 100, 100, 1<<healID)
		caster.Owner = 1
		siege := spEnt(2, 5, 4)
		siege.Owner, siege.HP, siege.MaxHP, siege.HealthRegenPeriod = 1, 40, 100, 0
		fallen := spEnt(3, 6, 4)
		fallen.Owner, fallen.HP, fallen.MaxHP, fallen.HealthRegenPeriod = 1, -5, 100, 10000
		overfull := spEnt(4, 4, 5)
		overfull.Owner, overfull.HP, overfull.MaxHP, overfull.HealthRegenPeriod = 1, 120, 100, 10000
		dead := spEnt(5, 5, 5)
		dead.Owner, dead.HP, dead.MaxHP, dead.HealthRegenPeriod, dead.Decay = 1, -10, 100, 10000, DecayBones
		w := spellPowerGameWorld(t, second, 17, []SpellRule{heal}, Relations{}, nil, caster, siege, fallen, overfull, dead)
		healRow, _ := w.findSpell(uint32(healID))

		rngBefore := w.rng
		w.ordinaryEffect(0, 1, healRow, 0)
		if w.entities[1].HP != 40 || w.rng != rngBefore {
			t.Fatalf("zero-regen Heal changed HP=%d or RNG=%v (want 40 and %v)", w.entities[1].HP, w.rng, rngBefore)
		}

		w.ordinaryEffect(0, 2, healRow, 0)
		if w.entities[2].HP <= 0 || !w.entities[2].Alive() {
			t.Fatalf("fallen -5 target after Heal: HP=%d alive=%v, want revived", w.entities[2].HP, w.entities[2].Alive())
		}

		w.ordinaryEffect(0, 3, healRow, 0)
		if w.entities[3].HP != 100 {
			t.Fatalf("overfull target (120/100) after Heal: HP=%d, want 100 (capped at MaxHP-HP)", w.entities[3].HP)
		}

		w.ordinaryEffect(0, 4, healRow, 0)
		if w.entities[4].HP != -10 {
			t.Fatalf("dead -10 target after Heal: HP=%d, want -10", w.entities[4].HP)
		}
	})
}

func TestPrismaticSpraySignedItemPowerAndHighBookPowerInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		sprayID := uint16(14)
		if second {
			sprayID = 11
		}
		spray := SpellRule{ID: sprayID, School: 3, ManaCost: 10, MaxRange: 8, DamageMin: 5, DamageMax: 10, TargetsUnit: true, Damaging: true, Delivery: 2, EffectSpeed: 200}
		if second {
			spray = secondRow(spray)
		}
		for _, tc := range []struct {
			power int32
			want  int
		}{
			{0, 2}, {19, 2}, {20, 3}, {99, 6}, {100, 7}, {170, 7}, {255, 7}, {300, 7},
			{-19, 2}, {-20, 1}, {-39, 1}, {-40, 0}, {-60, 0},
		} {
			if got := spray.RayLimit(tc.power); got != tc.want {
				t.Fatalf("RayLimit(%d) = %d, want %d", tc.power, got, tc.want)
			}
		}

		mkScroll := func(power int16) ItemInstance {
			op := uint32(sprayID) | uint32(uint16(power))<<16
			return ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: op}}}
		}
		for _, tc := range []struct {
			power    int16
			wantHits int
		}{
			{-20, 1},
			{-40, 0},
			{300, 2},
		} {
			id, gotPow, ok := ScrollSpell(mkScroll(tc.power))
			if !ok || id != sprayID || gotPow.Signed != int32(tc.power) {
				t.Fatalf("ScrollSpell(power=%d) = (%d, %d, %v), want (%d, %d, true)", tc.power, id, gotPow, ok, sprayID, tc.power)
			}
			caster := spMage(1, 4, 4, 30, 50, 50, 0)
			caster.Owner, caster.AttackCharge, caster.AttackRelax = 1, 6, 2
			e1 := spEnt(2, 6, 4)
			e1.Owner = 2
			e2 := spEnt(3, 6, 5)
			e2.Owner = 2
			rel := engRel(t, [3]uint32{1, 2, relationHostile}, [3]uint32{2, 1, relationHostile})
			w := spellPowerGameWorld(t, second, 19, []SpellRule{spray}, rel, nil, caster, e1, e2)
			w.carried[0] = []ItemStack{StackItem(mkScroll(tc.power), 1)}
			Step(w, []Command{UseScroll(1, 0, 2)})
			for range 60 {
				Step(w, nil)
			}
			hits := 0
			if spAt(t, w, 2).HP < 100 {
				hits++
			}
			if spAt(t, w, 3).HP < 100 {
				hits++
			}
			if hits != tc.wantHits {
				t.Fatalf("scroll Prismatic Spray power %d hit %d enemies, want %d", tc.power, hits, tc.wantHits)
			}
		}
	})
}

func TestScrollPrismaticSprayAppliesFanAtAdmissionInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		sprayID := uint16(14)
		if second {
			sprayID = 11
		}
		spray := SpellRule{ID: sprayID, School: 3, ManaCost: 10, MaxRange: 8, DamageMin: 5, DamageMax: 5, TargetsUnit: true, Damaging: true, Delivery: 2, EffectSpeed: 200}
		caster := spMage(1, 4, 4, 30, 50, 50, 0)
		caster.Owner, caster.AttackCharge, caster.AttackRelax, caster.Facing, caster.DesiredFacing = 1, 12, 2, 64, 64
		e1 := spEnt(2, 6, 4)
		e1.Owner = 2
		e2 := spEnt(3, 6, 5)
		e2.Owner = 2
		e3 := spEnt(4, 6, 3)
		e3.Owner = 2
		rel := engRel(t, [3]uint32{1, 2, relationHostile}, [3]uint32{2, 1, relationHostile})
		w := spellPowerGameWorld(t, second, 23, []SpellRule{spray}, rel, nil, caster, e1, e2, e3)
		scroll := ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: uint32(sprayID) | 40<<16}}}
		w.carried[0] = []ItemStack{StackItem(scroll, 1)}

		stepRead(w, []Command{UseScroll(1, 0, 2)})
		for n := 0; n < 4 && len(w.scrollCasts) == 1 && !w.scrollCasts[0].FanPrepared; n++ {
			Step(w, nil)
		}
		if len(w.scrollCasts) != 1 || !w.scrollCasts[0].FanPrepared || w.scrollCasts[0].Remaining == 0 {
			t.Fatalf("scroll state after wind-up start = %+v, want FanPrepared with Remaining > 0", w.scrollCasts)
		}
		if got := len(w.deliveries); got != 3 {
			t.Fatalf("deliveries queued at admission = %d, want 3 (primary + 2 secondaries)", got)
		}

		bin, err := w.MarshalBinary()
		if err != nil {
			t.Fatalf("MarshalBinary: %v", err)
		}
		var fromBin World
		if err := fromBin.UnmarshalBinary(bin); err != nil {
			t.Fatalf("UnmarshalBinary: %v", err)
		}
		if len(fromBin.scrollCasts) != 1 || !fromBin.scrollCasts[0].FanPrepared {
			t.Fatalf("binary round-trip scroll casts = %+v, want FanPrepared=true", fromBin.scrollCasts)
		}

		rawAct, err := json.Marshal(w.Actions())
		if err != nil {
			t.Fatalf("json.Marshal(Actions): %v", err)
		}
		var acts ActionContinuations
		if err := json.Unmarshal(rawAct, &acts); err != nil {
			t.Fatalf("json.Unmarshal(Actions): %v", err)
		}
		if len(acts.Scrolls) != 1 || !acts.Scrolls[0].FanPrepared {
			t.Fatalf("SAV JSON round-trip scrolls = %+v, want FanPrepared=true", acts.Scrolls)
		}
		var fromSAV World
		if err := fromSAV.UnmarshalBinary(bin); err != nil {
			t.Fatalf("UnmarshalBinary for SAV target: %v", err)
		}
		fromSAV.scrollCasts = nil
		if err := fromSAV.RestoreActions(acts, nil); err != nil {
			t.Fatalf("RestoreActions: %v", err)
		}
		if len(fromSAV.scrollCasts) != 1 || !fromSAV.scrollCasts[0].FanPrepared {
			t.Fatalf("RestoreActions scrolls = %+v, want FanPrepared=true", fromSAV.scrollCasts)
		}

		for range 60 {
			Step(w, nil)
			Step(&fromBin, nil)
			Step(&fromSAV, nil)
		}
		if w.Hash() != fromBin.Hash() || w.Hash() != fromSAV.Hash() {
			t.Fatalf("hashes diverged after completion: live=%x bin=%x sav=%x", w.Hash(), fromBin.Hash(), fromSAV.Hash())
		}
		for _, id := range []EntityID{2, 3, 4} {
			hp := spAt(t, w, id).HP
			if hp != 89 {
				t.Fatalf("victim %d HP = %d, want 89 (exactly one ray applied, none repeated at release)", id, hp)
			}
		}

		w2 := spellPowerGameWorld(t, second, 23, []SpellRule{spray}, rel, nil, caster, e1, e2)
		w2.carried[0] = []ItemStack{StackItem(scroll, 1)}
		stepRead(w2, []Command{UseScroll(1, 0, 2)})
		for n := 0; n < 4 && len(w2.scrollCasts) == 1 && !w2.scrollCasts[0].FanPrepared; n++ {
			Step(w2, nil)
		}
		w2.entities[1].HP = -20
		for range 40 {
			Step(w2, nil)
		}
		if items, _ := w2.CarriedItems(1); len(items) != 0 {
			t.Fatalf("scroll refunded after FanPrepared: carried=%+v", items)
		}
	})
}

func TestLightAndDarknessOverlapRemovesBothLayersInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		lightID, darkID, poisonID := uint16(12), uint16(17), uint16(8)
		if second {
			lightID, darkID, poisonID = 15, 14, 6
		}
		light := SpellRule{ID: lightID, School: 3, ManaCost: 2, MaxRange: 10, Area: true, Distribution: 3, Radius: 1, AreaDuration: 5}
		dark := SpellRule{ID: darkID, School: 3, ManaCost: 2, MaxRange: 10, Area: true, Distribution: 3, Radius: 1, AreaDuration: 5}
		poison := SpellRule{ID: poisonID, School: 2, ManaCost: 2, MaxRange: 10, Area: true, Distribution: 3, Radius: 0, AreaDuration: 5,
			EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 128}

		hasSpellAt := func(w *World, spell uint16, x, y int32) bool {
			for _, ce := range w.CellEffects() {
				if ce.Spell != spell {
					continue
				}
				for _, c := range ce.Cells {
					if c[0] == x && c[1] == y {
						return true
					}
				}
			}
			return false
		}

		w := spellPowerGameWorld(t, second, 29, []SpellRule{light, dark, poison}, Relations{}, nil, spMage(1, 5, 10, 30, 100, 100, 0))
		lRow, _ := w.findSpell(uint32(lightID))
		dRow, _ := w.findSpell(uint32(darkID))
		pRow, _ := w.findSpell(uint32(poisonID))
		w.landArea(pRow, 0, 1, false, 5, 10, 10, 10, nil)
		w.landArea(dRow, 0, 1, false, 5, 10, 10, 10, nil)
		w.landArea(lRow, 0, 1, false, 5, 10, 11, 10, nil)
		if hasSpellAt(w, darkID, 10, 10) || hasSpellAt(w, lightID, 10, 10) {
			t.Fatalf("overlap (10,10) kept dark=%v light=%v, want both removed", hasSpellAt(w, darkID, 10, 10), hasSpellAt(w, lightID, 10, 10))
		}
		if !hasSpellAt(w, darkID, 9, 10) || !hasSpellAt(w, lightID, 12, 10) || !hasSpellAt(w, poisonID, 10, 10) {
			t.Fatalf("non-overlapping or unrelated layer lost: dark(9,10)=%v light(12,10)=%v poison(10,10)=%v",
				hasSpellAt(w, darkID, 9, 10), hasSpellAt(w, lightID, 12, 10), hasSpellAt(w, poisonID, 10, 10))
		}

		w2 := spellPowerGameWorld(t, second, 29, []SpellRule{light, dark}, Relations{}, nil, spMage(1, 5, 10, 30, 100, 100, 0))
		w2.landArea(lRow, 0, 1, false, 5, 10, 10, 10, nil)
		w2.landArea(dRow, 0, 1, false, 5, 10, 11, 10, nil)
		if hasSpellAt(w2, lightID, 10, 10) || hasSpellAt(w2, darkID, 10, 10) {
			t.Fatalf("reverse overlap (10,10) kept light=%v dark=%v, want both removed", hasSpellAt(w2, lightID, 10, 10), hasSpellAt(w2, darkID, 10, 10))
		}
		if !hasSpellAt(w2, lightID, 9, 10) || !hasSpellAt(w2, darkID, 12, 10) {
			t.Fatalf("reverse non-overlapping layer lost: light(9,10)=%v dark(12,10)=%v",
				hasSpellAt(w2, lightID, 9, 10), hasSpellAt(w2, darkID, 12, 10))
		}
	})
}

func TestPoisonCloudSkipsBuildingOccupiedTilesInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		poisonID := uint16(8)
		if second {
			poisonID = 6
		}
		poison := SpellRule{ID: poisonID, School: 2, ManaCost: 4, MaxRange: 10, Area: true, Distribution: 3, Radius: 1, AreaDuration: 5,
			EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 128}
		bldg := Structure{ID: 1, Col: 10, Row: 10, Width: 2, Height: 1, Attach: 0b11, Blocking: 0b01}
		w := spellPowerGameWorld(t, second, 31, []SpellRule{poison}, Relations{}, []Structure{bldg}, spMage(1, 5, 10, 30, 100, 100, 0))
		pRow, _ := w.findSpell(uint32(poisonID))
		w.landArea(pRow, 0, 1, false, 5, 10, 10, 10, nil)

		cells := map[[2]int32]bool{}
		for _, ce := range w.CellEffects() {
			if ce.Spell == poisonID {
				for _, c := range ce.Cells {
					cells[c] = true
				}
			}
		}
		if cells[[2]int32{10, 10}] {
			t.Fatal("Poison Cloud painted building-blocked tile (10,10)")
		}
		if !cells[[2]int32{11, 10}] {
			t.Fatal("Poison Cloud skipped passable building footprint tile (11,10)")
		}
		if !cells[[2]int32{9, 10}] {
			t.Fatal("Poison Cloud skipped open ground tile (9,10)")
		}
	})
}

func TestFireBallSpreadZeroLeavesPoisonCloudIntactInBothGames(t *testing.T) {
	t.Parallel()

	runBothSpellGames(t, func(t *testing.T, second bool) {
		poisonID, fireballID := uint16(8), uint16(2)
		if second {
			poisonID, fireballID = 6, 2
		}
		poison := SpellRule{ID: poisonID, School: 2, ManaCost: 4, MaxRange: 10, Area: true, Distribution: 3, Radius: 1, AreaDuration: 5,
			EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 128}
		fbZero := SpellRule{ID: fireballID, School: 1, ManaCost: 4, MaxRange: 10, Area: true, Distribution: 2, Radius: 1,
			Damaging: true, DamageMin: 10, DamageMax: 10}
		fbSpread := SpellRule{ID: fireballID, School: 1, ManaCost: 4, MaxRange: 10, Area: true, Distribution: 2, Radius: 1,
			Damaging: true, DamageMin: 5, DamageMax: 15}

		victim := spEnt(2, 10, 10)
		victim.Owner, victim.HP, victim.MaxHP = 2, 100, 100
		w := spellPowerGameWorld(t, second, 37, []SpellRule{poison, fbZero}, engRel(t, [3]uint32{1, 2, relationHostile}), nil,
			spMage(1, 5, 10, 30, 100, 100, 0), victim)
		pRow, _ := w.findSpell(uint32(poisonID))
		fRow, _ := w.findSpell(uint32(fireballID))
		w.landArea(pRow, 0, 1, false, 5, 10, 10, 10, nil)
		w.landArea(fRow, 0, 1, false, 5, 10, 10, 10, nil)

		if w.entities[1].HP >= 100 {
			t.Fatalf("spread-0 Fire Ball did not damage occupant (HP=%d)", w.entities[1].HP)
		}
		if len(w.CellEffects()) == 0 || w.CellEffects()[0].Spell != poisonID {
			t.Fatalf("spread-0 Fire Ball removed Poison Cloud: effects=%+v", w.CellEffects())
		}
		if len(w.ScorchedCells()) != 0 {
			t.Fatalf("spread-0 Fire Ball scorched cells: %+v", w.ScorchedCells())
		}
		hpAfterBlast := w.entities[1].HP
		for range 20 {
			Step(w, nil)
		}
		if w.entities[1].HP >= hpAfterBlast {
			t.Fatalf("surviving Poison Cloud did not keep pulsing: HP=%d (after blast %d)", w.entities[1].HP, hpAfterBlast)
		}

		w2 := spellPowerGameWorld(t, second, 37, []SpellRule{poison, fbSpread}, Relations{}, nil,
			spMage(1, 5, 10, 30, 100, 100, 0))
		pRow2, _ := w2.findSpell(uint32(poisonID))
		fRow2, _ := w2.findSpell(uint32(fireballID))
		w2.landArea(pRow2, 0, 1, false, 5, 10, 10, 10, nil)
		w2.landArea(fRow2, 0, 1, false, 5, 10, 10, 10, nil)
		for _, ce := range w2.CellEffects() {
			if ce.Spell == poisonID {
				for _, c := range ce.Cells {
					if c[0] == 10 && c[1] == 10 {
						t.Fatalf("spread>0 Fire Ball failed to clear Poison Cloud at (10,10)")
					}
				}
			}
		}
		if len(w2.ScorchedCells()) == 0 {
			t.Fatal("spread>0 Fire Ball did not scorch cells")
		}
	})
}
