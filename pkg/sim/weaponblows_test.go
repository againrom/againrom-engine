package sim

import (
	"fmt"
	"slices"
	"testing"

	"againrom/pkg/shopstock"
)

// blowWorld is a wielder of weapon spell id at (14,18) and an enemy in his reach
// with two more behind it. An archer and a mage stand off.
func blowWorld(t *testing.T, id uint16, reach uint8, mana, damage, hp int32) (w *World, victim EntityID) {
	t.Helper()
	a := effectMage(1, 14, 18, 0)
	a.MaxMana, a.Mana = mana, mana
	a.HP, a.MaxHP, a.Reach, a.AlwaysHits = 5000, 5000, reach, true
	a.DamageBase, a.AttackCharge, a.AttackRelax = damage, 2, 2
	a.WeaponSpell, a.WeaponSpellLevel = id, 60
	foe := func(id EntityID, x, y, hp int32) Entity {
		e := spEnt(id, x, y)
		e.Owner, e.TokenSize, e.TypeID, e.XPValue, e.Purse = 2, 1, 70, 400, 25
		e.HP, e.MaxHP = hp, max(hp, 100)
		return e
	}
	x := int32(14 + reach)
	cells := make([]byte, relationLen)
	cells[SelfSlot*firstWidth+2], cells[2*firstWidth+SelfSlot] = relationHostile, relationHostile
	rel, err := NewRelations(cells)
	if err != nil {
		t.Fatal(err)
	}
	table := []SpellRule{
		{ID: 14, Damaging: true, TargetsUnit: true, DamageMin: 5, DamageMax: 5, MaxRange: 10, School: 3, Delivery: 2, EffectSpeed: 40},
		{ID: 21, Area: true, Damaging: true, Distribution: distributionStaged, Radius: 4, School: 4, DamageMin: 3, DamageMax: 3, AreaDuration: 10},
		csRule(),
	}
	w, err = NewSummoningWorld(5, Bounds{Width: 40, Height: 40}, ModeCanonical, Terrain{},
		[]Entity{a, foe(2, x, 18, hp), foe(3, x+1, 17, 900), foe(4, x+1, 19, 900)}, nil, rel, nil, nil, table, hlGhostTemplate())
	if err != nil {
		t.Fatal(err)
	}
	return w, 2
}

// unload takes the spell off the wielder's weapon, so that no later blow casts.
func unload(w *World) {
	w.entities[0].WeaponSpell, w.entities[0].WeaponSpellLevel, w.entities[0].WeaponSpellSource = 0, 0, WeaponSpellNone
}

// Each of the three spells lands on the blows its arm names (DIV-7024), for a
// blow in melee, a bow's shot and a mage, and a World saved in the middle goes
// on as the played one.
func TestAWeaponSpellLandsOnTheBlowsItsArmNames(t *testing.T) {
	for _, wielder := range []struct {
		name  string
		reach uint8
		mana  int32
	}{{"melee", 1, 0}, {"bow", 6, 0}, {"mage", 5, 100}} {
		for _, tc := range []struct {
			spell      uint16
			damage, hp int32
		}{{14, 1, 900}, {14, 60, 20}, {21, 1, 900}, {21, 60, 20}, {21, 900, 20}, {25, 1, 900}, {25, 20, 20}, {25, 25, 20}, {25, 900, 20}} {
			t.Run(fmt.Sprintf("%s spell %d damage %d of %d", wielder.name, tc.spell, tc.damage, tc.hp), func(t *testing.T) {
				w, victim := blowWorld(t, tc.spell, wielder.reach, wielder.mana, tc.damage, tc.hp)
				plain, _ := blowWorld(t, 0, wielder.reach, wielder.mana, tc.damage, tc.hp)
				strikes := wielder.mana == 0 || tc.spell == 25
				kills := strikes && tc.damage >= tc.hp
				order := []Command{cbOrder(1, victim)}
				var casts []CastEvent
				stages, storms, fallen := 0, 0, 0
				cold := w
				for n := 0; n < 160; n++ {
					r := StepReported(w, order)
					Step(plain, order)
					if cold != w {
						Step(cold, order)
						if cold.Hash() != w.Hash() {
							t.Fatalf("tick %d: the loaded World parted from the played one", n)
						}
					}
					order = nil
					if len(casts) == 0 && len(r.Casts) != 0 {
						unload(w)
						cold = cloneWorld(t, w)
						cold.ghost, cold.burst.phases = w.ghost, w.burst.phases
						if kills && spAt(t, w, 1).SkillXP != spAt(t, plain, 1).SkillXP {
							t.Fatalf("the kill paid %v, a plain weapon's pays %v", spAt(t, w, 1).SkillXP, spAt(t, plain, 1).SkillXP)
						}
					}
					casts, fallen = append(casts, r.Casts...), fallen+len(r.Fallen)
					stages, storms = stages+len(r.AreaPaints), max(storms, len(w.CellEffects()))
				}
				switch {
				case tc.spell == 14:
					if len(casts) != 1 || len(casts[0].Victims) != 3 || spAt(t, w, 3).HP >= 900 || spAt(t, w, 4).HP >= 900 {
						t.Fatalf("casts %+v, neighbours at %d and %d, want one spray of three rays", casts, spAt(t, w, 3).HP, spAt(t, w, 4).HP)
					}
				case tc.spell == 21:
					if len(casts) != 1 || storms != 1 || stages != ringStageCount(21) {
						t.Fatalf("%d casts, %d storms, %d stages, want one whole storm", len(casts), storms, stages)
					}
				case !kills:
					if len(casts) != 0 || spAt(t, w, victim).HP >= tc.hp {
						t.Fatalf("casts %+v, victim at %d, want ordinary blows", casts, spAt(t, w, victim).HP)
					}
				default:
					ghosts := 0
					for _, e := range w.Entities() {
						if e.Class == hlGhostTemplate().Class && e.Owner == SelfSlot {
							ghosts++
						}
					}
					if _, body := w.Entity(victim); body || ghosts != 1 || len(casts) != 1 || !casts[0].Rider || fallen != 1 {
						t.Fatalf("%d ghosts, body %v, casts %+v, %d falls, want the killed one raised once", ghosts, body, casts, fallen)
					}
					if s := w.Sacks(); len(s) != 1 || s[0].Gold != 25 {
						t.Fatalf("sacks %+v, want the killed one's purse once", s)
					}
				}
			})
		}
	}

	// In the second game the script sees the killed one dead at its next pass,
	// the raised one is a new unit, and a player's own hero does not rise.
	for _, tc := range []struct {
		hero, session bool
		damage        int32
	}{{false, false, 25}, {false, false, 900}, {true, false, 25}, {true, true, 25}} {
		t.Run(fmt.Sprintf("second game hero %v session %v damage %d", tc.hero, tc.session, tc.damage), func(t *testing.T) {
			foe := spEnt(2, 15, 14)
			foe.HP, foe.Owner, foe.TokenSize, foe.TypeID, foe.DyingTime = 20, 3, 1, 35, 8
			w := animateWorld(t, foe)
			a := &w.entities[0]
			a.MaxMana, a.Mana, a.Reach, a.AlwaysHits, a.DamageBase = 0, 0, 1, true, tc.damage
			a.AttackCharge, a.AttackRelax, a.WeaponSpell, a.WeaponSpellLevel = 2, 2, 22, 60
			s, err := newScript(ScriptROM2, []ScriptCheck{{Op: ScriptCheckAlive, Unit: 2, HasUnit: true}}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			w.script, w.visits = s, tc.session
			if tc.hero {
				w.SetMainHeroes([]EntityID{2})
			}
			var casts, fallen, answered int
			for order := []Command{cbOrder(1, 2)}; answered == 0; order = nil {
				if w.tick > 200 {
					t.Fatal("no script pass after the kill")
				}
				dead := false
				if e, held := w.scriptEntity(2, true); held {
					dead = !e.Alive() && (!tc.hero || e.ReachedTeardown())
				}
				pass := w.tick%scriptCycle == scriptPassPhase
				r := StepReported(w, order)
				casts, fallen = casts+len(r.Casts), fallen+len(r.Fallen)
				if pass {
					if alive := w.ScriptRegister(0) != 0; alive == dead {
						t.Fatalf("tick %d: the script reads alive %v, dead %v", w.tick, alive, dead)
					}
					if dead {
						answered++
					}
				}
			}
			raised := slices.DeleteFunc(w.Entities(), func(e Entity) bool { return e.ID <= 2 || e.Owner != 7 || !e.Alive() })
			body, held := w.Entity(2)
			if tc.hero {
				if len(raised) != 0 || casts != 0 || fallen != 0 || !held || body.Alive() || body.Owner != 3 {
					t.Fatalf("raised %d, casts %d, falls %d, body %v of %d, want the hero left as he fell", len(raised), casts, fallen, held, body.Owner)
				}
				return
			}
			if len(raised) != 1 || casts != 1 || fallen != 1 || held {
				t.Fatalf("raised %d, casts %d, falls %d, body %v, want one new unit and one death", len(raised), casts, fallen, held)
			}
		})
	}

	// Two blows in a row give two storms and each runs whole.
	w, victim := blowWorld(t, 21, 6, 0, 1, 900)
	order, blows, stages := []Command{cbOrder(1, victim)}, 0, 0
	for n := 0; n < 200; n++ {
		r := StepReported(w, order)
		order = nil
		if blows += len(r.Casts); blows == 2 && len(r.Casts) != 0 {
			if len(w.CellEffects()) != 2 {
				t.Fatalf("%d storms stand after the second shot, want 2", len(w.CellEffects()))
			}
			unload(w)
		}
		stages += len(r.AreaPaints)
	}
	if blows != 2 || stages != 2*ringStageCount(21) {
		t.Fatalf("%d shots painted %d stages, want two whole storms", blows, stages)
	}
}

// struckWorld is a wielder whose weapon in hand puts Poison Cloud's effect on
// the one it strikes, an enemy in his reach and two neutrals beside that one.
func struckWorld(t *testing.T, second bool, reach uint8, mana, damage, hp int32) *World {
	t.Helper()
	a := effectMage(1, 14, 18, 0)
	a.MaxMana, a.Mana = mana, mana
	a.HP, a.MaxHP, a.Reach, a.AlwaysHits = 5000, 5000, reach, true
	a.DamageBase, a.AttackCharge, a.AttackRelax, a.GainsXP = damage, 2, 60, true
	a.XPSlot, a.MainSkill = 4, 4
	foe := func(id EntityID, owner uint32, x, y, hp int32) Entity {
		e := spEnt(id, x, y)
		e.Owner, e.TokenSize, e.TypeID, e.XPValue = owner, 1, 70, 400
		e.HP, e.MaxHP, e.Protection[1] = hp, max(hp, 100), 50
		return e
	}
	cells := make([]byte, relationLen)
	cells[SelfSlot*firstWidth+2], cells[2*firstWidth+SelfSlot] = relationHostile, relationHostile
	rel, err := NewRelations(cells)
	if err != nil {
		t.Fatal(err)
	}
	rule := SpellRule{ID: 8, School: 2, Area: true, Distribution: 3, Radius: 2, AreaDuration: 10,
		EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -4, EffectDuration: 128}
	var s *Script
	if second {
		rule.ID = 6
		rule = secondRow(rule)
		if s, err = newScript(ScriptROM2, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	x := int32(14 + reach)
	// The first swing of this seed rolls below the auto-hit band.
	w, err := NewSummoningWorld(3, Bounds{Width: 40, Height: 40}, ModeCanonical, Terrain{},
		[]Entity{a, foe(2, 2, x, 18, hp), foe(3, 3, x, 17, 900), foe(4, 3, x, 19, 900)}, s, rel, nil, nil, []SpellRule{rule}, hlGhostTemplate())
	if err != nil {
		t.Fatal(err)
	}
	holdStruckWeapon(w, 60)
	return w
}

// holdStruckWeapon puts that weapon of power in the wielder's hand; power 0
// leaves him a plain one.
func holdStruckWeapon(w *World, power uint16) {
	item := sourceEquipmentWeapon(0x0102, 2, 0, 0, 0, 1)
	if spell := w.spells[0].ID; power != 0 {
		item.Effects = []ItemEffect{{Kind: 41, Operand: shopstock.PackOperand(shopstock.CastOnStruck(spell), power)}}
		item.SourceEquipment.Spell = SourceItemSpell{Present: true, ID: uint8(spell), Range: 7}
	}
	w.equipment[0][slotWeapon] = item
	syncWeaponItem(&w.entities[0], item)
}

// spellCosts is a Spells table of so many rows, each at enchant base 50.
type spellCosts int

func (n spellCosts) Len() int { return int(n) }
func (n spellCosts) EntryParams(int) []int32 {
	return slices.Repeat([]int32{50}, 32)
}

// A blow, a shot and a mage's strike that wound put the cloud's own poison on
// the struck unit and on nobody else, and no cloud on the ground (DIV-7054).
func TestAStruckWeaponPoisonsTheOneItWoundsAlone(t *testing.T) {
	for _, second := range []bool{false, true} {
		magnitude, repeated, pulses := int32(-12), int32(-12), int32(17)
		if second {
			// The second game attaches with no pulse and a repeat keeps the
			// larger signed magnitude (R2-ENGINE-986).
			magnitude, repeated, pulses = -9, -5, 16
		}
		// The weapon costs what it costs with the plain spell at that power.
		spell, row := uint16(8), shopstock.FirstItemPrice
		if second {
			spell, row = 6, shopstock.SecondItemPrice
		}
		price := func(low uint16) int64 {
			effects := []ItemEffect{{Kind: 41, Operand: shopstock.PackOperand(low, 60)}}
			return shopstock.EffectsPrice(100, effects, shopstock.ItemWeapon, nil, spellCosts(9), row)
		}
		if got, want := price(shopstock.CastOnStruck(spell)), price(spell); got != want || got <= 100 {
			t.Fatalf("second %v: the weapon costs %d, with the plain spell %d", second, got, want)
		}
		for _, wielder := range []struct {
			name  string
			reach uint8
			mana  int32
		}{{"melee", 1, 0}, {"bow", 6, 0}, {"mage", 5, 100}} {
			for _, blow := range []struct {
				name       string
				damage, hp int32
				poisons    bool
			}{{"wound", 1, 900, true}, {"poison kills", 1, 8, true}, {"kill", 20, 20, false}, {"stopped", 0, 900, false}, {"miss", 40, 900, false}} {
				t.Run(fmt.Sprintf("second %v %s %s", second, wielder.name, blow.name), func(t *testing.T) {
					w := struckWorld(t, second, wielder.reach, wielder.mana, blow.damage, blow.hp)
					plain := struckWorld(t, second, wielder.reach, wielder.mana, blow.damage, blow.hp)
					holdStruckWeapon(plain, 0)
					if blow.name == "miss" {
						for _, m := range []*World{w, plain} {
							m.entities[0].AlwaysHits, m.entities[0].ToHit = false, -1000
						}
					}
					cold, order := w, []Command{cbOrder(1, 2)}
					poisoned, struck := 0, false
					for n := 0; n < 200 && !(struck && blow.name == "miss"); n++ {
						r := StepReported(w, order)
						Step(plain, order)
						if cold != w {
							Step(cold, order)
							if cold.Hash() != w.Hash() {
								t.Fatalf("tick %d: the loaded World parted from the played one", n)
							}
						}
						order = nil
						struck = struck || spAt(t, plain, 1).AttackPhase == AttackRelaxing
						if len(r.Casts) != 0 || len(r.CastStarts) != 0 || len(w.CellEffects()) != 0 {
							t.Fatalf("tick %d: casts %+v, %d clouds, want none", n, r.Casts, len(w.CellEffects()))
						}
						for _, e := range w.ActiveEffects() {
							if e.Target != 2 || e.Caster != 1 || e.Spell != w.spells[0].ID || e.Magnitude != magnitude {
								t.Fatalf("tick %d: effect %+v, want the struck unit's at %d", n, e, magnitude)
							}
							if poisoned++; poisoned == 1 {
								if fx := spAt(t, w, 2); fx.SpellFXSpell != uint8(e.Spell) || fx.SpellFX == 0 {
									t.Fatalf("the poisoned unit shows spell %d for %d ticks", fx.SpellFXSpell, fx.SpellFX)
								}
								holdStruckWeapon(w, 0)
								cold = cloneWorld(t, w)
							}
						}
					}
					if !struck || (poisoned != 0) != blow.poisons {
						t.Fatalf("struck %v, poisoned for %d ticks, want poison %v", struck, poisoned, blow.poisons)
					}
					for id := EntityID(1); id <= 4; id++ {
						if id != 2 && spAt(t, w, id).HP != spAt(t, plain, id).HP {
							t.Fatalf("unit %d stands at %d, want %d as beside a plain weapon", id, spAt(t, w, id).HP, spAt(t, plain, id).HP)
						}
					}
					switch blow.name {
					case "miss":
						if hp := spAt(t, w, 2).HP; hp != blow.hp {
							t.Fatalf("the missed one stands at %d", hp)
						}
					case "wound":
						// Water protection 50 halves each pulse.
						each := int32(poisonDamage(magnitude, 50))
						if lost := spAt(t, plain, 2).HP - spAt(t, w, 2).HP; lost != pulses*each {
							t.Fatalf("the poison took %d, want %d pulses of %d", lost, pulses, each)
						}
						// A fighter of the second game learns by no spell.
						got, blows := spAt(t, w, 1).SkillXP, spAt(t, plain, 1).SkillXP
						if paid := got[2] > blows[2] || got[4] > blows[4]; paid != (!second || wielder.mana != 0) {
							t.Fatalf("the poison's ticks pay the wielder %v, a plain weapon's blows %v", got, blows)
						}
					case "poison kills":
						if v, held := w.Entity(2); held && (v.Alive() || v.HP > -10 || v.KillCreditSource != 1) {
							t.Fatalf("the poisoned one stands at %d, credited to %d", v.HP, v.KillCreditSource)
						}
					}
				})
			}
		}
		w := struckWorld(t, second, 6, 0, 1, 900)
		order, strikes := []Command{cbOrder(1, 2)}, 0
		for n := 0; strikes < 2; n++ {
			if n == 400 {
				t.Fatal("no second shot")
			}
			left := uint16(0)
			if e := w.ActiveEffects(); len(e) == 1 {
				left = e[0].Remaining
			}
			Step(w, order)
			order = nil
			if e := w.ActiveEffects(); len(e) == 1 && e[0].Remaining > left {
				if strikes++; strikes == 2 && (left == 0 || e[0].Magnitude != repeated || e[0].Remaining < 126) {
					t.Fatalf("second %v: the repeat over %d ticks left %+v, want magnitude %d", second, left, e[0], repeated)
				}
				holdStruckWeapon(w, 20)
			}
		}
	}
}
