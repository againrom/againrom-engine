package sim

import "testing"

// healArmWorld is a first-game world of a mage of owner, alone in a registry
// Group under order, with Heal in its book and the units extra beside it. With
// foe set a hostile flier stands in its sight: the group has a candidate, and
// a ground member of reach 1 scores a flier as refused, so the group assigns
// the mage no target (AI-1113).
func healArmWorld(t *testing.T, order uint8, owner uint32, foe bool, extra ...Entity) *World {
	t.Helper()
	heal := hlHeal()
	mage := spMage(1, 8, 8, 30, 100, 100, 1<<heal.ID)
	mage.Owner, mage.HP, mage.MaxHP, mage.Reach = owner, 40, 40, 1
	ents := []Entity{mage}
	if foe {
		flier := spEnt(9, 12, 8)
		flier.Owner, flier.Domain, flier.Reach, flier.HP, flier.MaxHP = 3, DomainAir, 1, 50, 50
		ents = append(ents, flier)
	}
	ents = append(ents, extra...)
	rel := engRel(t, [3]uint32{owner, 3, relationHostile}, [3]uint32{3, owner, relationHostile})
	w, err := NewStockedSpelledWorld(7, Bounds{Width: 24, Height: 24}, ModeCanonical,
		Terrain{}, ents, nil, rel, nil, nil, []SpellRule{heal})
	if err != nil {
		t.Fatal(err)
	}
	g := SavedGroup{ID: 71, Selector: 19}
	g.Members = []SavedGroupMember{{Entity: 1, Bound: true}}
	g.AI[0x20], g.AI[0x45], g.AI[0x38] = order, 1, 9
	o := SavedActorOrder{Entity: 1}
	o.Raw[8], o.Raw[10], o.Raw[11] = 0xb, 14, 8
	if err := w.ImportSavedGroups([]SavedGroup{g}, []SavedActorOrder{o}); err != nil {
		t.Fatalf("ImportSavedGroups: %v", err)
	}
	return w
}

// hurtUnit is a unit of owner at (x, y) below its maximum health.
func hurtUnit(id EntityID, owner uint32, x, y, hp int32) Entity {
	e := spEnt(id, x, y)
	e.Owner, e.HP, e.MaxHP, e.HealthRegenPeriod = owner, hp, 50, 100
	return e
}

// healOrderedAt is the unit the mage's Heal was ordered at by the pass: a
// cast begun or queued.
func healOrderedAt(w *World) (EntityID, bool) {
	for _, c := range w.bookCasts {
		if c.Caster == 1 {
			return c.Target, true
		}
	}
	if p := w.entities[0].PendingOrder; p.Kind == PendingActorCast {
		return p.Target, true
	}
	return 0, false
}

// TestAParticipantMemberWithNoTargetTakesTheHealArm: under group orders 1, 2,
// 3 and 5 a human participant's member the group assigns no target, on the
// cell its order keeps it at (AI-1294), gets the
// pending order 0, or Heal at itself when hurt, else at the first hurt unit
// in the area list's order: the nearer of two hurt units, though the farther
// is listed first among the entities and is the more hurt (AI-349, AI-789,
// AI-1113). The record's pending word is 0 in every case; a begun cast is
// projected by the cast's own writer.
func TestAParticipantMemberWithNoTargetTakesTheHealArm(t *testing.T) {
	t.Parallel()

	for _, order := range []uint8{orderGuard, orderSwarm, orderStandGround, orderSwarm2} {
		for _, tc := range []struct {
			name   string
			selfHP int32
			extra  []Entity
			want   EntityID
		}{
			{name: "no unit hurt", selfHP: 40, extra: []Entity{hurtUnit(4, SelfSlot, 9, 9, 50)}},
			{name: "itself hurt", selfHP: 30, extra: []Entity{hurtUnit(4, SelfSlot, 9, 9, 20)}, want: 1},
			{name: "two units hurt", selfHP: 40,
				extra: []Entity{hurtUnit(3, SelfSlot, 11, 8, 5), hurtUnit(4, SelfSlot, 9, 9, 45)}, want: 4},
		} {
			w := healArmWorld(t, order, SelfSlot, true, tc.extra...)
			if order == orderSwarm {
				w.savedGroups.Groups[0].AI[10], w.savedGroups.Groups[0].AI[11] = 8, 8
			}
			w.savedOrder(1).Raw[0], w.savedOrder(1).Raw[1] = 8, 8
			w.entities[0].HP = tc.selfHP
			w.savedGroupPass(nil)
			got, cast := healOrderedAt(w)
			if cast != (tc.want != 0) || got != tc.want {
				t.Errorf("order %d, %s: Heal ordered %v at %d, want at %d", order, tc.name, cast, got, tc.want)
			}
			if o := w.savedOrder(1); o == nil || o.Raw[8] != 0 {
				t.Errorf("order %d, %s: the record holds %+v, want the pending word 0", order, tc.name, o)
			}
		}
	}
}

// TestAComputerMemberWithNoTargetKeepsTheIdleTurn: a computer participant's
// member takes the idle turn 0xb, and its mage heals in the same arm, itself
// first (AI-383, AI-785, AI-1558).
func TestAComputerMemberWithNoTargetKeepsTheIdleTurn(t *testing.T) {
	t.Parallel()

	for _, order := range []uint8{orderStandGround, orderSwarm2} {
		w := healArmWorld(t, order, 2, true, hurtUnit(4, 2, 9, 9, 20))
		w.entities[0].HP = 30
		w.savedGroupPass(nil)
		if at, cast := healOrderedAt(w); !cast || at != 1 {
			t.Errorf("order %d: the computer member's Heal %v at %d, want its own", order, cast, at)
		}
		if o := w.savedOrder(1); o == nil || o.Raw[8] != 0xb {
			t.Errorf("order %d: the record holds %+v, want the idle turn 0xb", order, o)
		}
	}
}

// TestOrderFiveWithNoCandidateTakesTheMoveArm: under group order 5 a group
// that sees nothing walks its hurt participant's member to the order's cell
// and orders no Heal (AI-332, AI-1113).
func TestOrderFiveWithNoCandidateTakesTheMoveArm(t *testing.T) {
	t.Parallel()

	w := healArmWorld(t, orderSwarm2, SelfSlot, false)
	w.entities[0].HP = 30
	w.savedGroupPass(nil)
	if at, cast := healOrderedAt(w); cast {
		t.Errorf("Heal ordered at %d, want the Move arm", at)
	}
	if e := entityAt(t, w, 1); !e.HasTarget || e.TargetX != 14 || e.TargetY != 8 {
		t.Errorf("the member holds destination %v (%d,%d), want (14,8)", e.HasTarget, e.TargetX, e.TargetY)
	}
}

// TestTheGroupPassAndIdleHealingChooseTheSamePatient: with an own unit hurt at
// ring 3 and a neutral one at ring 1, every route heals the first hurt unit of
// the block, the neutral one at ring 1; a hurt mage heals itself first (MENU-221).
func TestTheGroupPassAndIdleHealingChooseTheSamePatient(t *testing.T) {
	t.Parallel()

	for _, order := range []uint8{orderStandGround, orderSwarm2} {
		for _, route := range []string{"group pass", "idle healing", "step"} {
			w := healArmWorld(t, order, SelfSlot, true, hurtUnit(3, SelfSlot, 11, 8, 20), hurtUnit(4, 5, 9, 8, 20))
			switch route {
			case "group pass":
				w.savedGroupPass(nil)
			case "idle healing":
				w.autoCast(0)
			default:
				Step(w, nil)
			}
			if got, cast := healOrderedAt(w); !cast || got != 4 {
				t.Errorf("order %d, %s: Heal ordered %v at %d, want the ring 1 unit 4", order, route, cast, got)
			}
		}
	}

	w := healArmWorld(t, orderStandGround, SelfSlot, true, hurtUnit(4, 5, 9, 8, 20))
	w.entities[0].HP = 30
	w.autoCast(0)
	if got, cast := healOrderedAt(w); !cast || got != 1 {
		t.Errorf("hurt mage: Heal ordered %v at %d, want itself", cast, got)
	}
}

// TestAShortHealerHealsOnceHisManaIsBack: the Heal of the group pass asks on
// past its third refusal, its healer keeps his Group's order, and he heals when
// the mana is there (AI-1259).
func TestAShortHealerHealsOnceHisManaIsBack(t *testing.T) {
	t.Parallel()

	w := healArmWorld(t, orderStandGround, SelfSlot, true, hurtUnit(4, SelfSlot, 9, 9, 20))
	rule := hlHeal()
	rule.ManaCost = 30
	w.spells = []SpellRule{rule}
	w.SetAutoHealing(SelfSlot, 20)
	w.entities[0].Mana = 26
	for range 100 {
		Step(w, nil)
	}
	g := w.savedGroupFor(1)
	if got, cast := healOrderedAt(w); !cast || got != 4 || g == nil || g.AI[0x20] != orderStandGround {
		t.Fatalf("after 100 steps Heal is ordered %v at %d in Group %+v, want at 4 under Stand Ground", cast, got, g)
	}
	w.entities[0].Mana = 100
	for range 100 {
		Step(w, nil)
	}
	if m := w.entities[0].Mana; m > 80 {
		t.Errorf("the healer still holds %d mana, want a Heal paid", m)
	}
}

// AI-1259, AI-967.
func TestAWalkingOrShortHealerKeepsTheHealOrder(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		mana  int32
		walks bool
	}{{name: "walking", mana: 100, walks: true}, {name: "short of mana", mana: 26}} {
		w := healArmWorld(t, orderStandGround, SelfSlot, true, hurtUnit(4, SelfSlot, 9, 9, 20))
		w.entities[0].Mana = tc.mana
		if tc.walks {
			w.entities[0].TargetX, w.entities[0].TargetY, w.entities[0].HasTarget = 14, 8, true
		} else {
			rule := hlHeal()
			rule.ManaCost = 30
			w.spells = []SpellRule{rule}
			w.SetAutoHealing(SelfSlot, 20)
		}
		w.savedGroupPass(nil)
		got, cast := healOrderedAt(w)
		if !cast || got != 4 || len(w.bookCasts) != 1 || !w.bookCasts[0].Retained {
			t.Errorf("%s: casts %+v, want a retained Heal at unit 4", tc.name, w.bookCasts)
		}
	}
}
