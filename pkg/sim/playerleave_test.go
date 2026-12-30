package sim

import (
	"reflect"
	"slices"
	"testing"
)

func init() {
	worldMethods = append(worldMethods, "SetNetworkSession", "SetLeaveWriter", "PlayerLeft", "PlayerLeaving", "PlayerDisconnected", "RemoveDisconnectedPlayer", "SessionWords", "RestoreSession", "ClearSeat", "EnterMember", "RaisedDialogue", "RaisedDialogues")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "SetNetworkSession", "SetLeaveWriter", "RemoveDisconnectedPlayer", "RestoreSession", "ClearSeat", "EnterMember")
	worldArgReaders["PlayerDisconnected"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
	worldArgReaders["PlayerLeft"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
	worldArgReaders["RaisedDialogue"] = []reflect.Value{reflect.ValueOf(int32(0)), reflect.ValueOf(uint32(0))}
	worldArgReaders["PlayerLeaving"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
}

// A hand cast at a unit whose player leaves goes on to the unit's last cell in
// the first game and strikes no unit there but by an area (AI-1896). The spell
// of a mage who left goes on and pays nobody (AI-1897).
func TestACastAtAUnitWhosePlayerLeavesGoesOnToHisLastCell(t *testing.T) {
	t.Parallel()

	const (
		walking = iota
		windingUp
		inFlight
	)
	missile := hlArrow()
	missile.MaxRange, missile.Delivery, missile.EffectSpeed = 5, 2, 64
	ball := SpellRule{ID: 2, ManaCost: 5, School: 1, MaxRange: 5, Area: true, AreaHits: AreaHitsAll, Radius: 1,
		Damaging: true, DamageMin: 10, DamageMax: 10, Delivery: 2, EffectSpeed: 64}
	port := SpellRule{ID: 26, ManaCost: 7, School: 5, MaxRange: 5, Defensive: true, Delivery: 1}
	spirit := csRule()
	spirit.School, spirit.MaxRange, spirit.Delivery = 5, 5, 1
	spray := prismaticTestRule
	spray.MaxRange = 5

	world := func(t *testing.T, second bool, rule SpellRule, ents ...Entity) *World {
		t.Helper()
		var script *Script
		if second {
			var err error
			if script, err = newScript(ScriptROM2, nil, nil, nil); err != nil {
				t.Fatal(err)
			}
			rule = secondRow(rule)
		}
		w, err := NewSummoningWorld(7, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, ents, script,
			acEnemies(t), nil, nil, []SpellRule{rule}, hlGhostTemplate())
		if err != nil {
			t.Fatal(err)
		}
		w.SetNetworkSession(true)
		w.SeatHuman(SelfSlot)
		w.SeatHuman(2)
		w.unpaidOwners[4] = true
		return w
	}
	mage := func(owner uint32, spell uint16) Entity {
		m := effectMage(1, 1, 8, 1<<spell)
		m.Owner, m.Speed, m.AttackCharge, m.AttackRelax = owner, 30, 8, 4
		m.GainsXP, m.MainSkill, m.NativeClass = true, 1, NativeClass{Present: true}
		return m
	}

	for _, tc := range []struct {
		name   string
		rule   SpellRule
		moment int
		second bool
		scroll bool
		mana   int32 // what the cast takes in all
		xp     bool  // the award of the cast itself
		struck bool  // who stepped on the cell is hurt
	}{
		{"missile, walking", missile, walking, false, false, 3, true, false},
		{"missile, wind-up", missile, windingUp, false, false, 3, true, false},
		{"missile, in flight", missile, inFlight, false, false, 3, true, false},
		{"area, walking", ball, walking, false, false, 5, true, true},
		{"area, wind-up", ball, windingUp, false, false, 5, true, true},
		{"area, in flight", ball, inFlight, false, false, 5, true, true},
		{"Teleport, walking", port, walking, false, false, 7, true, false},
		{"Teleport, wind-up", port, windingUp, false, false, 7, true, false},
		{"Control Spirit, walking", spirit, walking, false, false, 2, true, false},
		{"Control Spirit, wind-up", spirit, windingUp, false, false, 2, true, false},
		{"Prismatic Spray, walking", spray, walking, false, false, 4, false, false},
		{"second game, missile, walking", missile, walking, true, false, 0, false, false},
		{"second game, missile, wind-up", missile, windingUp, true, false, 3, false, false},
		{"second game, area, wind-up", ball, windingUp, true, false, 5, false, false},
		{"scroll of the missile, walking", missile, walking, false, true, 0, false, false},
		{"scroll of the area, walking", ball, walking, false, true, 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := int32(5)
			if tc.moment == walking {
				at = 12
			}
			target, other := spEnt(2, at, 8), spEnt(3, 14, 14)
			target.Owner, other.Owner, other.HP, other.MaxHP = 2, 4, 500, 500
			w := world(t, tc.second, tc.rule, mage(SelfSlot, tc.rule.ID), target, other)
			order := Cast(1, 2, SpellID(tc.rule.ID))
			if tc.scroll {
				w.carried[0] = []ItemStack{StackItem(ItemInstance{Code: 0xe10, Kind: 4, Price: 50,
					Effects: []ItemEffect{{Kind: 41, Operand: uint32(tc.rule.ID) | 1<<16}}}, 1)}
				order = UseScroll(1, 0, 2)
			}
			least := int32(100)
			step := func() {
				Step(w, nil)
				least = min(least, spAt(t, w, 1).Mana)
			}
			charging := func() bool {
				k, ok := w.bookCastIndex(1)
				return ok && w.bookCasts[k].Phase == bookCharging && w.bookCasts[k].Paid
			}
			reached := func() bool {
				switch tc.moment {
				case walking:
					if tc.scroll {
						return len(w.scrollCasts) == 1 && !w.scrollCasts[0].Started && spAt(t, w, 1).X > 1 && spAt(t, w, 1).HasTarget
					}
					k, ok := w.bookCastIndex(1)
					return ok && w.bookCasts[k].Phase == bookApproach && spAt(t, w, 1).X > 1
				case windingUp:
					return charging()
				}
				return !charging() && len(w.deliveries) == 1
			}
			stepRead(w, []Command{order})
			least = min(least, spAt(t, w, 1).Mana)
			for n := 0; n < 100 && !reached(); n++ {
				step()
			}
			if !reached() {
				t.Fatalf("fixture: the moment never came: casts %+v, scrolls %+v, deliveries %+v", w.bookCasts, w.scrollCasts, w.deliveries)
			}
			w.removePlayer(2)
			if _, present := w.Entity(2); present {
				t.Fatal("fixture: the unit is still on the map")
			}

			teleports, raises := tc.rule.ID == port.ID, tc.rule.ID == spirit.ID
			laid, landed := teleports, false
			// pass is one step with the stander on the cell, his post, so that he
			// is there when the spell arrives; one hit may walk after it.
			pass := func() {
				if !laid && (!raises || charging()) {
					i := indexOfEntity(w.entities, 3)
					w.moveActorCell(i, at, 8)
					if raises {
						w.entities[i].HP, w.entities[i].Decay = -10, DecayBones
					} else {
						w.syncFootprint(i)
						w.latchPost(i)
						w.syncSavedPost(i)
					}
					laid = true
				}
				step()
				if teleports || raises {
					return
				}
				if e := spAt(t, w, 3); !landed && (e.X != at || e.Y != 8) {
					t.Fatalf("fixture: the stander left the cell for (%d,%d)", e.X, e.Y)
				}
				if !tc.struck && len(w.effects) != 0 {
					t.Fatalf("an area was laid: %+v", w.effects)
				}
			}
			over := func() bool {
				return len(w.bookCasts) == 0 && len(w.scrollCasts) == 0 && len(w.deliveries) == 0 &&
					spAt(t, w, 1).PendingOrder.Kind == PendingNone
			}
			pass()
			for n := 0; n < 400 && !over(); n++ {
				pass()
			}
			landed = true
			m := spAt(t, w, 1)
			if !over() || m.HasTarget {
				t.Errorf("the order did not end: casts %+v, scrolls %+v, deliveries %+v, mage %+v", w.bookCasts, w.scrollCasts, w.deliveries, m)
			}
			if tc.scroll && len(w.carried[0]) != 0 {
				t.Errorf("the scroll came back to the pack: %+v", w.carried[0])
			}
			for range 10 {
				pass()
			}
			if spent := 100 - least; spent != tc.mana {
				t.Errorf("the cast took %d mana, want %d", spent, tc.mana)
			}
			switch {
			case teleports:
				if m.X != at || m.Y != 8 {
					t.Errorf("the mage stands at (%d,%d), want the unit's last cell", m.X, m.Y)
				}
			case tc.moment == walking && !tc.second:
				if m.X <= 1 || at-m.X > 5 {
					t.Errorf("the mage stopped at %d, want in reach of the last cell", m.X)
				}
			case tc.moment != walking:
				if m.X != 1 {
					t.Errorf("the mage went to %d", m.X)
				}
			}
			want := int32(0)
			if tc.xp {
				want = int32(binaryMindGain(int64(tc.rule.ManaCost+1)/2, 30))
			}
			if got := m.SkillXP[tc.rule.School]; got != want {
				t.Errorf("the mage was paid %d, want %d for the cast alone", got, want)
			}
			if raises {
				if !slices.ContainsFunc(w.entities, func(e Entity) bool { return e.Class == hlGhostTemplate().Class && e.X == at && e.Y == 8 }) {
					t.Errorf("no ghost of the body on the cell: %+v", w.entities)
				}
			} else if hurt := spAt(t, w, 3).HP < 500; hurt != tc.struck {
				t.Errorf("who stepped on the cell was hurt: %v, want %v", hurt, tc.struck)
			}
		})
	}

	t.Run("a computer's caster in his wind-up", func(t *testing.T) {
		w := creatureWorld(t, []SpellRule{missile}, creatureCertain, 1<<1, creatureArrowBook())
		w.SetNetworkSession(true)
		w.SeatHuman(3)
		windsUp := func() bool {
			k, ok := w.bookCastIndex(1)
			return ok && w.bookCasts[k].Phase == bookCharging && w.bookCasts[k].Paid && w.bookCasts[k].Target == 2
		}
		for n := 0; n < 100 && !windsUp(); n++ {
			Step(w, nil)
		}
		if !windsUp() {
			t.Fatalf("fixture: no wind-up: %+v", w.bookCasts)
		}
		at := spAt(t, w, 2)
		w.removePlayer(3)
		var casts []CastEvent
		for range 300 {
			casts = append(casts, StepObserved(w, nil)...)
		}
		if len(casts) != 1 || !casts[0].AtCell || casts[0].ToX != at.X || casts[0].ToY != at.Y {
			t.Errorf("casts %+v, want one at (%d,%d)", casts, at.X, at.Y)
		}
		if e := spAt(t, w, 1); len(w.bookCasts) != 0 || len(w.deliveries) != 0 || e.HasAttackTarget || e.Pursuit.Held {
			t.Errorf("the caster is still bound: casts %+v, %+v", w.bookCasts, e)
		}
	})

	t.Run("area of the mage who left", func(t *testing.T) {
		cloud := SpellRule{ID: 7, School: 1, ManaCost: 2, MaxRange: 5, Area: true, Distribution: distributionDiamond,
			AreaDuration: 5, DamageMin: 5, DamageMax: 5, Damaging: true, TargetsUnit: true}
		monster, witness := spEnt(3, 5, 8), effectMage(4, 14, 14, 0)
		monster.Owner, monster.HP, monster.MaxHP = 5, 500, 500
		witness.GainsXP = true
		w := world(t, false, cloud, mage(2, cloud.ID), monster, witness)
		stepRead(w, []Command{CastAt(1, SpellID(cloud.ID), CellPoint{X: 5, Y: 8})})
		for n := 0; n < 100 && spAt(t, w, 3).HP == 500; n++ {
			Step(w, nil)
		}
		w.removePlayer(2)
		before := spAt(t, w, 3).HP
		for range 60 {
			Step(w, nil)
		}
		if before == 500 || spAt(t, w, 3).HP >= before {
			t.Errorf("the area stopped with its mage: health %d, then %d", before, spAt(t, w, 3).HP)
		}
		if got := spAt(t, w, 4); got.SkillXP != witness.SkillXP || spAt(t, w, 3).HasKillCredit {
			t.Errorf("somebody was paid for a spell with no mage: %v", got.SkillXP)
		}
	})
}
