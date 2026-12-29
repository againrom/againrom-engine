package mapload_test

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func TestMissionStartKeepsTownPotionRecord(t *testing.T) {
	regeneration := sim.ActiveEffect{Target: 1, Kind: sim.EffectHealthRegeneration, Mode: sim.EffectDuration, Magnitude: 100, Remaining: 960}
	absorption := sim.ActiveEffect{Target: 1, Kind: sim.EffectAbsorption, Mode: sim.EffectDuration, Magnitude: 3, Remaining: 2}
	for _, tc := range []struct {
		name   string
		member func(applied bool) mapload.PartyMember
		effect sim.ActiveEffect
	}{
		{"native", func(bool) mapload.PartyMember { return nativeCarryParty()[0] }, regeneration},
		{"native history", func(applied bool) mapload.PartyMember {
			p := nativeCarryParty()[0]
			raw := uint16(0x1234)
			if applied {
				raw += 3
			}
			b := [64]byte{}
			binary.LittleEndian.PutUint16(b[44:], raw)
			p.Carry = &mapload.Carry{NativeHistory: &mapload.NativeCarryHistory{Basis: (sim.NativeActorBasis{}).WithModifier(b), Class: sim.NativeClass{Present: true, Fighter: true}}}
			return p
		}, absorption},
		{"original Human", func(applied bool) mapload.PartyMember {
			h := data.HumanState{Body: 10, Reaction: 10, Mind: 10, Spirit: 10, Health: 10, HealthMax: 24, Speed: 40, Capacity: 200, Fighter: true, TypeID: 33, HasOwner: true, ManaReservePercent: 95}
			source := mapload.HumanSourceActor(h, 2)
			if applied {
				binary.LittleEndian.PutUint16(source.Modifier[10:], binary.LittleEndian.Uint16(source.Modifier[10:])+100)
			}
			return mapload.PartyMember{ID: "original", Class: 33, Hero: data.Hero{Body: 10, Reaction: 10, Mind: 10, Spirit: 10},
				Carry: &mapload.Carry{LiveLoad: &sim.ActorLoadSnapshot{Inventory: sim.ActorLoad{Present: true, ContainerPresent: true, Source: source}, Capacity: 200, Speed: 40}},
				Saved: &mapload.Saved{HP: 10, MaxHP: 24}}
		}, regeneration},
	} {
		for _, scripted := range []bool{false, true} {
			name := tc.name
			if scripted {
				name += " scripted"
			}
			t.Run(name, func(t *testing.T) {
				control := tc.member(false)
				old := tc.member(true)
				effect := tc.effect
				old.PotionEffect = &effect
				m := carryMap(t)
				start := func(p mapload.PartyMember) (*sim.World, mapload.Start) {
					if !scripted {
						return mustStart(t, m, []mapload.PartyMember{p})
					}
					w, st, err := mapload.StartMissionScripted(m, nil, mapload.DifficultyNormal, []mapload.PartyMember{p}, &sim.Script{})
					if err != nil {
						t.Fatal(err)
					}
					return w, st
				}
				if mapload.HasSourceActor(control) {
					drink := func(p mapload.PartyMember, e sim.ItemEffect) mapload.PartyMember {
						t.Helper()
						got, err := mapload.TownPotionMember(p, sim.ItemInstance{Code: 0xe08, Kind: 3, WeightPresent: true, Effects: []sim.ItemEffect{e}}, nil)
						if err != nil {
							t.Fatal(err)
						}
						return got
					}
					healed := drink(control, sim.ItemEffect{Kind: 6, Operand: 30})
					d, hp, _ := mapload.PartyDisplayWithTable(healed, nil)
					if hp != d.HealthMax || hp <= control.Saved.HP {
						t.Fatalf("source healing %d/%d", hp, d.HealthMax)
					}
					boost := drink(healed, sim.ItemEffect{Kind: 8, Mode: 1, Operand: 100 | 960<<16})
					bw, bst := start(boost)
					if actor := entityOf(t, bw, bst.IDs[0]); actor.HealthRegeneration != d.HealthRegeneration+100 || len(bw.ActiveEffects()) != 1 || bw.ActiveEffects()[0].Remaining != 960 {
						t.Fatalf("source boost %+v %+v", actor, bw.ActiveEffects())
					}
				}
				cw, cst := start(control)
				w, st := start(old)
				for tick := 0; tick <= 2; tick++ {
					want, got := entityOf(t, cw, cst.IDs[0]), entityOf(t, w, st.IDs[0])
					effects := w.ActiveEffects()
					if left := int(effect.Remaining) - tick; left > 0 {
						if len(effects) != 1 || effects[0].Target != got.ID || effects[0].Kind != effect.Kind || effects[0].Magnitude != effect.Magnitude || int(effects[0].Remaining) != left {
							t.Fatalf("tick %d: effects %+v", tick, effects)
						}
						if effect.Kind == sim.EffectAbsorption {
							want.Absorption += effect.Magnitude
						} else {
							want.HealthRegeneration += effect.Magnitude
						}
					} else if len(effects) != 0 || got.NativeBasis != want.NativeBasis {
						t.Fatalf("tick %d: expiry left %+v or changed the basis", tick, effects)
					}
					if got.HealthRegeneration != want.HealthRegeneration || got.ManaRegeneration != want.ManaRegeneration || got.Absorption != want.Absorption || got.HP != want.HP || got.Mana != want.Mana {
						t.Fatalf("tick %d: got %+v want %+v", tick, got, want)
					}
					sim.Step(cw, nil)
					sim.Step(w, nil)
				}
			})
		}
	}
}
