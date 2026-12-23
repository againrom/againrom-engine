package sim

import (
	"fmt"
	"testing"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// carrierRows is one row for every spell of a game, in the installed tables'
// shape: the columns the power scales, and the effect it puts on a unit.
func carrierRows(second bool) []SpellRule {
	rows := make([]SpellRule, 28)
	if second {
		rows = make([]SpellRule, 29)
	}
	pair := map[uint16][2]int32{1: {4, 8}, 2: {7, 13}, 3: {1, 3}, 6: {8, 16}, 9: {10, 14}, 11: {3, 5}, 13: {5, 15}, 14: {5, 15}, 21: {10, 30}}
	area := map[uint16]int32{3: 15, 7: 15, 8: 15, 12: 20, 17: 20, 19: 15, 21: 10}
	kind := map[uint16]EffectKind{5: EffectProtectionFire, 7: EffectSpeed, 8: EffectHealth, 10: EffectProtectionWater, 12: EffectScanRange,
		16: EffectProtectionAir, 17: EffectScanRange, 18: EffectAbsorption, 20: EffectAbsorption, 22: EffectProtectionEarth, 24: EffectSpeed, 28: EffectSpeed}
	for i := range rows {
		r := SpellRule{ID: uint16(i + 1)}
		if second {
			r = secondRow(r)
		}
		arm := r.arm()
		r.School, r.MaxRange, r.TargetsUnit = 1, 8, true
		r.DamageMin, r.DamageMax = pair[arm][0], pair[arm][1]
		if second && (r.ID == 5 || r.ID == 16) {
			r.DamageMin, r.DamageMax = 5, 10 // Ice Missile and Diamond Dust have no arm of the first game
		}
		r.Restorative = arm == 6
		r.Damaging = r.DamageMax != 0 && !r.Restorative && arm != 11
		r.EffectKind = kind[arm]
		if spellArmOf(arm).lastingDuration {
			r.SpellDuration, r.EffectMode = 20, EffectDuration
		}
		if arm == 8 {
			r.EffectMagnitude, r.EffectMode, r.EffectDuration = -2, EffectContinuous, 320
		}
		if life := area[arm]; life != 0 {
			r.Area, r.Radius, r.AreaDuration = true, 1, life
		}
		if arm == 21 {
			r.Distribution, r.Radius = distributionStaged, 4
		}
		rows[i] = r
	}
	return rows
}

// carried is what one cast did: the health it moved, the effect it left on
// the struck unit and the area it laid.
type carried struct{ health, magnitude, effect, power, life int64 }

func (c carried) below(o carried) bool {
	return c.health < o.health || c.magnitude < o.magnitude || c.effect < o.effect || c.power < o.power || c.life < o.life
}

// castByCarrier lets a trap, a blow or a scroll cast row id at power once on
// a unit of 30000 health at half of it, and reads the outcome of 60 ticks.
func castByCarrier(t *testing.T, second bool, carrier string, id uint16, power int32, capped bool) carried {
	t.Helper()
	hero := spMage(1, 10, 10, 30, 0, 0, 0)
	hero.Owner, hero.TokenSize, hero.HP, hero.MaxHP = SelfSlot, 1, 15000, 30000
	hero.Reach, hero.AlwaysHits, hero.AttackCharge, hero.AttackRelax, hero.DamageBase = 1, true, 2, 200, 1
	foe := spEnt(2, 11, 10)
	foe.Owner, foe.TokenSize, foe.HP, foe.MaxHP, foe.Speed, foe.ScanRange = 2, 1, 15000, 30000, 10, sightRings
	foe.HealthRegenPeriod = 30000 // Heal asks for a period; this one gives nothing in the test's time
	if carrier == "blow" {
		hero.WeaponSpell, hero.WeaponSpellLevel = id, power
	}
	rows := carrierRows(second)
	rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, relationHostile})
	if rows[id-1].Restorative {
		rel = Relations{} // no item heals an enemy
	}
	w := spellPowerGameWorld(t, second, 5, rows, rel, nil, hero, foe)
	order := []Command{cbOrder(1, 2)}
	switch carrier {
	case "scroll":
		w.carried[0] = []ItemStack{StackItem(scrollItemAt(id, int16(power)), 1)}
		order = []Command{UseScroll(1, 0, 2)}
	case "trap":
		if err := w.DeclareCellTails([]CellTail{{X: 12, Y: 10, Bytes: [6]byte{byte(id), byte(power), 12, 10, 12, 10}, Capped: capped}}); err != nil {
			t.Fatal(err)
		}
		order = []Command{MoveTo(2, CellPoint{X: 12, Y: 10})}
	}
	var out carried
	for range 60 {
		Step(w, order)
		order = nil
		e := spAt(t, w, 2)
		moved := intmath.Abs(int64(e.HP) - 15000)
		if carrier == "blow" && w.entities[0].WeaponSpell != 0 && moved == 0 {
			continue
		}
		if carrier == "blow" && moved != 0 {
			unload(w)
		}
		out.health = max(out.health, moved)
		for _, a := range w.attached {
			if a.Target == 2 && a.Spell == id {
				out.magnitude, out.effect = max(out.magnitude, intmath.Abs(int64(a.Magnitude))), max(out.effect, int64(a.Remaining))
			}
		}
		if rows[id-1].Area {
			out.health = 0 // an area draws anew each time it strikes; its power and life are compared
		}
		for _, a := range w.CellEffects() {
			out.power, out.life = max(out.power, int64(a.Power)), max(out.life, int64(a.Remaining))
		}
	}
	return out
}

// Every spell of both games grows with its power to 255 in the table the
// cards and the casts read, and a trap, a blow and a scroll each deal what
// that table says (DIV-7071, DIV-7072).
func TestEverySpellGrowsToPower255ByTrapBlowAndScroll(t *testing.T) {
	runBothSpellGames(t, func(t *testing.T, second bool) {
		game := rules.SpellGameFirst
		if second {
			game = rules.SpellGameSecond
		}
		value := func(rule SpellRule, power int32) [6]int64 {
			c := SpellCharacteristicsAtPower(game, Rules{}, rule, power)
			return [6]int64{c.DamageMin, c.DamageMax, c.Range, int64(c.Duration), intmath.Abs(int64(c.Magnitude)), int64(rule.RayLimit(power))}
		}
		whole := SpellRule{ID: 1, Damaging: true, DamageMin: 60, DamageMax: 200, MaxRange: 254, SpellDuration: 60}
		for _, rule := range append(carrierRows(second), whole) {
			for power := int32(1); power <= 255; power++ {
				below, at := value(rule, power-1), value(rule, power)
				for i := range at {
					if at[i] < below[i] {
						t.Fatalf("spell %d value %d falls from %d to %d at power %d", rule.ID, i, below[i], at[i], power)
					}
				}
			}
		}
		if got := value(whole, 255); got[0] != 570 || got[1] != 1900 {
			t.Fatalf("columns 60 and 200 deal %d-%d at power 255, want 570-1900", got[0], got[1])
		}
		for _, rule := range carrierRows(second) {
			arm := spellArmOf(rule.arm())
			if arm.teleport || arm.controlSpirit || arm.summon || arm.selfAimed {
				continue // no value of theirs lands on the struck unit
			}
			for _, carrier := range []string{"trap", "blow", "scroll"} {
				if carrier == "trap" && rule.ID == 26 {
					continue // a cell event 26 casts nothing
				}
				t.Run(fmt.Sprintf("spell %d by %s", rule.ID, carrier), func(t *testing.T) {
					var last carried
					for _, power := range []int32{100, 101, 200, 255} {
						got := castByCarrier(t, second, carrier, rule.ID, power, false)
						if got.below(last) {
							t.Fatalf("power %d does %+v, less than %+v", power, got, last)
						}
						dealt := got.health
						if carrier == "blow" && rule.Restorative {
							dealt++
						} else if carrier == "blow" {
							dealt-- // the blow's own point
						}
						table := SpellCharacteristicsAtPower(game, Rules{}, rule, power)
						if (rule.Damaging || rule.Restorative || arm.drain) && !rule.Area && !arm.prismatic && !arm.burst &&
							(dealt < table.DamageMin || dealt > table.DamageMax+1) {
							t.Fatalf("power %d moves %d health, the table says %d-%d", power, dealt, table.DamageMin, table.DamageMax)
						}
						if rule.Area && got.power != int64(power) {
							t.Fatalf("the area holds power %d, want %d", got.power, power)
						}
						if got == (carried{}) || carrier == "blow" && got == (carried{health: 1}) {
							t.Fatalf("power %d lands nothing", power)
						}
						if carrier == "trap" && !second && power > 100 {
							if low := castByCarrier(t, second, carrier, rule.ID, power, true); low != castByCarrier(t, second, carrier, rule.ID, 100, false) {
								t.Fatalf("a capped trap of power %d does %+v, not what 100 does", power, low)
							}
						}
						last = got
					}
				})
			}
		}
	})
}
