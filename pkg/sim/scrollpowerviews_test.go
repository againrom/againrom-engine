package sim

import (
	"testing"
)

// The pairs share a low byte.
var scrollPowerPairs = [][2]int16{{44, 300}, {226, -30}}

func scrollItemAt(spell uint16, power int16) ItemInstance {
	return ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: uint32(spell) | uint32(uint16(power))<<16}}}
}

func TestScrollPowerBuildsBothViewsFromOneWord(t *testing.T) {
	for _, pair := range scrollPowerPairs {
		a, b := scrollPowerOf(uint16(pair[0])), scrollPowerOf(uint16(pair[1]))
		if a.Byte != b.Byte || a.Signed == b.Signed {
			t.Errorf("pair %v: byte views %d,%d signed views %d,%d", pair, a.Byte, b.Byte, a.Signed, b.Signed)
		}
		_, got, ok := ScrollSpell(scrollItemAt(1, pair[1]))
		if !ok || got.Signed != int32(pair[1]) || got.Byte != int32(uint8(pair[1])) {
			t.Errorf("ScrollSpell power %d read %+v", pair[1], got)
		}
	}
}

func TestScrollReachReadsTheItemPowerByte(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, pair := range scrollPowerPairs {
			var reach [2]int64
			var started [2]bool
			for k, power := range pair {
				rule := SpellRule{ID: 1, School: 1, ManaCost: 5, MaxRange: 8, DamageMin: 4, DamageMax: 8, TargetsUnit: true, Damaging: true}
				caster := spMage(1, 2, 2, 30, 50, 50, 0)
				caster.Owner, caster.AttackCharge, caster.AttackRelax, caster.Speed, caster.TokenSize = 1, 6, 2, 10, 1
				enemy := spEnt(2, 16, 2)
				enemy.Owner = 2
				rel := engRel(t, [3]uint32{1, 2, relationHostile}, [3]uint32{2, 1, relationHostile})
				w := spellPowerGameWorld(t, second, 5, []SpellRule{rule}, rel, nil, caster, enemy)
				item := scrollItemAt(1, power)
				w.carried[0] = []ItemStack{StackItem(item, 1)}
				_, p, _ := ScrollSpell(item)
				reach[k] = spellRangeOf(w.rules, w.spells[0], p.Byte, rangeCast)
				Step(w, []Command{UseScroll(1, 0, 2)})
				for range 3 {
					Step(w, nil)
				}
				started[k] = len(w.scrollCasts) == 1 && w.scrollCasts[0].Started
			}
			if reach[0] != reach[1] || started[0] != started[1] {
				t.Errorf("second=%v powers %v: reach %v started %v", second, pair, reach, started)
			}
		}
	}
}

func TestScrollSprayCountReadsTheSignedWord(t *testing.T) {
	rule := SpellRule{}
	want := map[int16]int{44: 4, 300: 7, 226: 7, -30: 1}
	for power, n := range want {
		_, p, _ := ScrollSpell(scrollItemAt(14, power))
		if got := rule.RayLimit(p.Signed); got != n {
			t.Errorf("power %d: ray limit %d, want %d", power, got, n)
		}
	}
	_, a, _ := ScrollSpell(scrollItemAt(14, 44))
	_, b, _ := ScrollSpell(scrollItemAt(14, 300))
	if rule.RayLimit(a.Signed) == rule.RayLimit(b.Signed) {
		t.Errorf("44 and 300 give the same ray count")
	}
}

func TestScrollPoisonReadsTheSignedWordInBothGames(t *testing.T) {
	for _, second := range []bool{false, true} {
		poisonID, divisor := uint16(8), int32(30)
		if second {
			poisonID, divisor = 6, 45
		}
		for _, pair := range scrollPowerPairs {
			var mags [2]int32
			for k, power := range pair {
				poison := SpellRule{ID: poisonID, School: 2, ManaCost: 4, MaxRange: 10, Area: true, Distribution: 3, Radius: 1, AreaDuration: 5,
					EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 128}
				caster := spMage(1, 4, 4, 30, 100, 100, 0)
				caster.Owner, caster.AttackCharge, caster.AttackRelax = 1, 6, 2
				enemy := spEnt(2, 7, 4)
				enemy.Owner, enemy.HP, enemy.MaxHP = 2, 30000, 30000
				rel := engRel(t, [3]uint32{1, 2, relationHostile}, [3]uint32{2, 1, relationHostile})
				w := spellPowerGameWorld(t, second, 7, []SpellRule{poison}, rel, nil, caster, enemy)
				w.carried[0] = []ItemStack{StackItem(scrollItemAt(poisonID, power), 1)}
				Step(w, []Command{UseScrollAt(1, 0, CellPoint{X: 7, Y: 4})})
				for range 120 {
					Step(w, nil)
				}
				for _, a := range w.attached {
					mags[k] = a.Magnitude
				}
				if hp := spAt(t, w, 2).HP; hp < 30000-120*100 {
					t.Errorf("second=%v power %d: enemy HP %d, a huge magnitude %v", second, power, hp, mags[k])
				}
				if want := poisonMagnitude(-2, int32(power), divisor); mags[k] != 0 && mags[k] != want {
					t.Errorf("second=%v power %d: magnitude %d, want %d", second, power, mags[k], want)
				}
			}
			if mags[0] == mags[1] && pair[1] == 300 {
				t.Errorf("second=%v 44 and 300 poison the same: %v", second, mags)
			}
		}
	}
}

func TestScrollDescriptionDurationReadsTheLowByte(t *testing.T) {
	rule := SpellRule{ID: 20, School: 4, TargetsUnit: true, SpellDuration: 10}
	for _, word := range []uint16{0, 256, 300, 0xffe2} {
		power := scrollPowerOf(word)
		got := ScrollCharacteristics(testFirstGame, Rules{}, rule, power)
		want := SpellCharacteristicsAtPower(testFirstGame, Rules{}, rule, power.Byte)
		if got != want {
			t.Errorf("word %d: description %+v, want the byte view %+v", word, got, want)
		}
	}
	zero := ScrollCharacteristics(testFirstGame, Rules{}, rule, scrollPowerOf(256))
	if zero.Duration != 160 {
		t.Errorf("power byte 0 describes duration %d, want 160", zero.Duration)
	}
}

func TestScrollAreaPowerKeepsItsSign(t *testing.T) {
	for _, pair := range scrollPowerPairs {
		for _, power := range pair {
			if got := areaPowerWord(uint16(power)); got != int32(power) {
				t.Errorf("area power word %d read as %d", power, got)
			}
		}
	}
	rule := SpellRule{ID: 12, Area: true, Distribution: 3, Radius: 1, AreaDuration: 5}
	short, long := areaLife(rule, uint16(0xffe2)), areaLife(rule, 226)
	if short != uint16(5<<4-48+1) || short == long {
		t.Errorf("area life at -30 is %d, at 226 is %d", short, long)
	}
	if got := spellDurationOf(&spellRow{}, Rules{}, rule, areaPowerWord(uint16(0xffe2)), durationArea); got != short {
		t.Errorf("area duration projection %d, want %d", got, short)
	}
}

func TestPrismaticSprayScrollReturnsToACasterKilledAfterItsFan(t *testing.T) {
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
		rel := engRel(t, [3]uint32{1, 2, relationHostile}, [3]uint32{2, 1, relationHostile})
		w := spellPowerGameWorld(t, second, 23, []SpellRule{spray}, rel, nil, caster, e1)
		w.carried[0] = []ItemStack{StackItem(scrollItemAt(sprayID, 40), 1)}
		stepRead(w, []Command{UseScroll(1, 0, 2)})
		for n := 0; n < 4 && len(w.scrollCasts) == 1 && !w.scrollCasts[0].FanPrepared; n++ {
			Step(w, nil)
		}
		if len(w.scrollCasts) != 1 || !w.scrollCasts[0].FanPrepared {
			t.Fatalf("scroll state = %+v, want FanPrepared", w.scrollCasts)
		}
		w.entities[0].HP = -5
		Step(w, nil)
		if len(w.scrollCasts) != 0 || len(w.carried[0]) != 1 {
			t.Fatalf("after the death scrolls %d, carried %d, want the scroll back in the pack", len(w.scrollCasts), len(w.carried[0]))
		}
	})
}
