package sim

import (
	"bytes"
	"testing"
)

func TestIdleNativeMotionExportsCurrentEntryCell(t *testing.T) {
	actor := Entity{ID: 7, Owner: 4, X: 12, Y: 13, PostX: 4, PostY: 5, HP: 100, MaxHP: 100, RotationSpeed: 19}
	motion, err := (&World{}).ProjectActorMotion(actor, SavedActorMotion{Entity: actor.ID}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := motion.Mover[0x82:0x86], []byte{12, 13, 128, 128}; !bytes.Equal(got, want) {
		t.Fatalf("idle entry cache %x, want current occupied cell %x; guard post %d,%d", got, want, actor.PostX, actor.PostY)
	}
	if motion.Position.Cell != 0x0d0c || motion.Position.FineX != 128 || motion.Position.FineY != 128 {
		t.Fatal("entry cache replaced current Position", motion.Position)
	}
	if actor.PostX != 4 || actor.PostY != 5 {
		t.Fatal("entry cache changed guard post", actor)
	}
}

func TestNativeMotionPreservesCacheOutsideIdleConstruction(t *testing.T) {
	base := Entity{ID: 7, Owner: 4, X: 12, Y: 13, PostX: 4, PostY: 5, HP: 100, MaxHP: 100, RotationSpeed: 19}
	for _, tc := range []struct {
		name  string
		actor Entity
		fresh bool
		cache [4]byte
		want  [4]byte
	}{
		{name: "imported", actor: base, cache: [4]byte{17, 18, 37, 39}, want: [4]byte{17, 18, 37, 39}},
		{name: "existing fresh", actor: base, fresh: true, cache: [4]byte{17, 18, 37, 39}, want: [4]byte{17, 18, 37, 39}},
		{name: "player", actor: func() Entity { e := base; e.Owner = SelfSlot; return e }(), fresh: true},
		{name: "transit", actor: func() Entity {
			e := base
			e.X = 13
			e.Transit = 1
			e.TransitTotal = 2
			e.Stride = NativeStride{Present: true, FromX: 12, FromY: 13, ToX: 13, ToY: 13, Rate: 64, StepX: 64, Direction: 2}
			return e
		}(), fresh: true, want: [4]byte{4, 5, 128, 128}},
		{name: "pending move", actor: func() Entity { e := base; e.HasTarget = true; e.TargetX = 13; e.TargetY = 13; return e }(), fresh: true, want: [4]byte{4, 5, 128, 128}},
		{name: "turning", actor: func() Entity { e := base; e.TurnRemaining = 1; e.TurnTotal = 1; return e }(), fresh: true, want: [4]byte{4, 5, 128, 128}},
		{name: "attacking", actor: func() Entity { e := base; e.HasAttackTarget = true; return e }(), fresh: true, want: [4]byte{4, 5, 128, 128}},
		{name: "off map", actor: func() Entity { e := base; e.OffMap = true; return e }(), fresh: true, want: [4]byte{4, 5, 128, 128}},
		{name: "dead", actor: func() Entity { e := base; e.HP = 0; return e }(), fresh: true, want: [4]byte{4, 5, 128, 128}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := SavedActorMotion{Entity: tc.actor.ID}
			copy(old.Mover[0x82:0x86], tc.cache[:])
			got, err := (&World{}).ProjectActorMotion(tc.actor, old, nil, tc.fresh)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Mover[0x82:0x86], tc.want[:]) {
				t.Fatalf("cache %x, want preserved spelling %x", got.Mover[0x82:0x86], tc.want)
			}
		})
	}
}

func TestProjectMotionWritesLiveWalkRefreshCounters(t *testing.T) {
	walker := Entity{
		ID: 7, Owner: 4, X: 12, Y: 13, PostX: 4, PostY: 5, HP: 100, MaxHP: 100, RotationSpeed: 19,
		HasTarget: true, TargetX: 18, TargetY: 13,
		Walk: WalkRefresh{Age: 11, Searches: 4, Listed: true, NextX: 13, NextY: 13},
	}
	idle := Entity{ID: 8, Owner: 4, X: 12, Y: 14, PostX: 4, PostY: 5, HP: 100, MaxHP: 100, RotationSpeed: 19}
	pursuer := walker
	pursuer.Pursuit.Held, pursuer.Pursuit.Victim = true, 8
	pursuer.HasAttackTarget, pursuer.AttackTarget, pursuer.AttackTargetKind = true, 8, AttackTargetUnit
	for _, tc := range []struct {
		name          string
		game          ScriptDialect
		e             Entity
		searches, age byte
	}{
		{"first game walker", ScriptROM1, walker, 4, 11},
		{"first game idle", ScriptROM1, idle, 0xff, 0},
		{"first game pursuer", ScriptROM1, pursuer, 0xff, 0},
		{"second game walker", ScriptROM2, walker, 4, 11},
	} {
		w := mustWorld(t, 1, Bounds{32, 32}, []Entity{{ID: 1, X: 1, Y: 1, HP: 1, MaxHP: 1}})
		w.game = newGameProfile(tc.game)
		old := SavedActorMotion{Entity: tc.e.ID}
		old.Mover[0x09] = 0xff
		got, err := w.ProjectMotion(tc.e, old, true)
		if err != nil {
			t.Fatal(err)
		}
		if got.Mover[0x09] != tc.searches || got.Mover[0x78] != tc.age {
			t.Errorf("%s: (+09/+78) = (%#x, %d), want (%#x, %d)", tc.name, got.Mover[0x09], got.Mover[0x78], tc.searches, tc.age)
		}
	}
}

// A second-game mover writes its live walk counts into the block it saves
// (R2-ENGINE-2880), as the first game's does.
func TestSecondGameImportedMoverKeepsItsCountBytes(t *testing.T) {
	w, m, cs, bs := savedMotionFixture(t, 128, 128, 0, 0, 0, 0, 0)
	w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	m.StaticRoute, m.DynamicRoute = nil, nil
	for _, at := range []int{6, 0x74, 0x76, 0x80, 0xa6} {
		m.Mover[at], m.Mover[at+1] = 0, 0
	}
	m.Mover[0x09], m.Mover[0x78] = 0xff, 0
	importSavedMotion(t, w, m, cs, bs)
	Step(w, []Command{MoveTo(7, CellPoint{X: 25, Y: 16})})
	for range 12 {
		Step(w, nil)
	}
	if got, walk := w.savedMotion.Motions[0].Mover, w.entities[0].Walk; walk.Searches == 0 || got[0x09] != walk.Searches || got[0x78] != walk.Age {
		t.Fatalf("walk %+v, bytes +09=%#x +78=%d, want the live counts", walk, got[0x09], got[0x78])
	}
}
