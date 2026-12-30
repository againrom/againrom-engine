package sim

import (
	"fmt"
	"testing"
)

// A shot at a structure is an ordinary unit-shot record whose target key is
// the structure's id. Its segments are measured to the anchor cell's centre;
// the driver aims at the whole footprint's centre (SAV-1197, UNIT-345,
// R2-ENGINE-5707).
func TestReleaseUnitShotAtAStructureHomesOnItsFootprint(t *testing.T) {
	for _, tc := range []struct {
		second bool
		id     StructureID
		key    int32
	}{
		{false, 40, 40}, {true, 40, 40},
		{false, 0, 91}, {true, 0, 91},
	} {
		const aimX, aimY = 6*256 + 384, 4*256 + 256
		w := shotWorld(t, shotPair(4)...)
		if tc.second {
			secondProfileOf(w)
		}
		buildings := []Structure{{ID: tc.id, Col: 6, Row: 4, Width: 3, Height: 2, MaxHealth: 50}}
		w.entities[0].AttackTarget, w.entities[0].AttackTargetKind = EntityID(tc.id), AttackTargetStructure
		w.DeclareStructures(buildings)
		if tc.id == 0 {
			if w.ReleaseUnitShot(UnitShot{Shooter: 1, Picture: 13, Phases: 1}) {
				t.Fatal("a building without a target key got a shot")
			}
			rows := structureSourcesOf(buildings)
			rows[0].RuntimeID = uint32(tc.key)
			if err := w.ImportOriginalStructures(buildings, rows, nil, w.grid); err != nil {
				t.Fatal(err)
			}
		}
		if !w.ReleaseUnitShot(UnitShot{Shooter: 1, Picture: 13, Phases: 1}) {
			t.Fatal("no record built for a structure target")
		}
		p, ok := savedProjectileOf(w, 0)
		if !ok || p.ActionTarget != tc.key || p.ActionX != aimX || p.ActionY != aimY || p.Picture != 13 || p.ActionSegments <= 0 {
			t.Fatalf("second=%v record %+v, want picture 13 keyed %d aimed at %d,%d", tc.second, p, tc.key, aimX, aimY)
		}
		d := w.SavedWorldEffectDrivers().Projectiles[0]
		if !d.TargetStructure || !d.HasTarget || d.Target != EntityID(tc.id) {
			t.Fatalf("driver %+v, want a structure target %d", d, tc.id)
		}
		if !tc.second {
			// The driver row's structure flag survives the World's binary form.
			var cold World
			if err := cold.UnmarshalBinary(mustMarshal(t, w)); err != nil {
				t.Fatal(err)
			}
			if got := cold.SavedWorldEffectDrivers().Projectiles[0]; got != d {
				t.Fatalf("restored driver %+v, want %+v", got, d)
			}
			if got, ok := savedProjectileOf(&cold, 0); !ok || got != p {
				t.Fatalf("restored shot %+v, want %+v", got, p)
			}
			w = &cold
		}
		for p.ActionSegments > 0 {
			Step(w, nil)
			p, _ = savedProjectileOf(w, 0)
		}
		if p.X != aimX || p.Y != aimY {
			t.Fatalf("second=%v the last segment ends at %d,%d, not on the aim", tc.second, p.X, p.Y)
		}
	}
}

// A cast record starts where the caller says, aims at the cell centre for a
// non-homing picture, takes its id from the shared counter and runs its first
// call (ANIM-147). A 0-segment record retires on that call (SAV-1204).
func TestReleaseCastBuildsTheRecordAndRunsItsFirstCall(t *testing.T) {
	w := shotWorld(t, shotPair(4)...)
	id, ok := w.ReleaseCast(CastRecord{Caster: 1, Picture: 10, Phases: 4, X: 384, Y: 1152,
		AimX: 5*256 + 128, AimY: 4*256 + 128, Dir: 4, Segments: 5})
	if !ok || id != 0 {
		t.Fatalf("release answered %d %v", id, ok)
	}
	p, _ := savedProjectileOf(w, 0)
	if p.ActionPhase != 1 || p.ActionSegments != 4 || p.ActionTarget != 0 || p.Dir != 4 || p.ActionDir != 4 ||
		p.X != 384+(5*256+128-384)/5 || p.Y != 1152+(4*256+128-1152)/5 {
		t.Fatalf("record %+v after its first call", p)
	}
	if id, ok := w.ReleaseCast(CastRecord{Caster: 1, Picture: 22, Segments: 0}); !ok || id != 1 {
		t.Fatalf("a 0-segment cast answered %d %v", id, ok)
	}
	if got := w.SavedProjectiles(); got.FreeIndex != 2 || len(got.Items) != 1 {
		t.Fatalf("a 0-segment record outlived its call: %+v", got)
	}
}

// A homing cast aims at its target actor's point and carries its key; a
// homing target the World does not hold builds nothing (MAGIC-288).
func TestReleaseCastHomesOnItsTarget(t *testing.T) {
	w := shotWorld(t, shotPair(4)...)
	if _, ok := w.ReleaseCast(CastRecord{Caster: 1, Picture: 10, Target: 9, HasTarget: true, Segments: 5}); ok {
		t.Fatal("an absent homing target built a record")
	}
	if _, ok := w.ReleaseCast(CastRecord{Caster: 1, Picture: 10, Target: 2, HasTarget: true, X: 384, Y: 1152, Segments: 5}); !ok {
		t.Fatal("no record built")
	}
	p, _ := savedProjectileOf(w, 0)
	if p.ActionTarget != 2 || p.ActionX != 5*256+128 || p.ActionY != 4*256+128 {
		t.Fatalf("record %+v, want it homing on actor 2", p)
	}
	if d := w.SavedWorldEffectDrivers().Projectiles[0]; !d.HasTarget || d.Target != 2 || d.TargetStructure {
		t.Fatalf("driver %+v", d)
	}
}

// A client-arm record starts at actionphase -1 and keeps dir 0 (ANIM-144); a
// staged burst stands at its cell centre from actionphase -1 (ANIM-148).
func TestClientAndBurstRecordsStartAtActionPhaseMinusOne(t *testing.T) {
	w := shotWorld(t)
	w.ReleaseCast(CastRecord{Picture: 34, X: 640, Y: 640, AimX: 1664, AimY: 640, Dir: 5, Client: true, Segments: 5})
	p, _ := savedProjectileOf(w, 0)
	if p.ActionPhase != 0 || p.Dir != 0 || p.ActionDir != 0 || p.Phase != 0 || p.X != 640 {
		t.Fatalf("client record %+v", p)
	}
	w.ReleaseAreaBurst(AreaBurst{CellX: 3, CellY: 2, Picture: 17, Segments: 16, Phases: 8})
	b, _ := savedProjectileOf(w, 1)
	if b.X != 3*256+128 || b.Y != 2*256+128 || b.ActionPhase != 0 || b.ActionSegments != 15 || b.ActionTarget != 0 {
		t.Fatalf("burst record %+v", b)
	}
}

// ANIM-149: the Teleport picture's arm writes no position.
func TestTheTeleportRecordStandsStill(t *testing.T) {
	w := shotWorld(t)
	w.ReleaseCast(CastRecord{Picture: 60, X: 300, Y: 400, AimX: 3000, AimY: 400, Segments: 21})
	for range 20 {
		p, _ := savedProjectileOf(w, 0)
		if p.X != 300 || p.Y != 400 {
			t.Fatalf("the record moved to %d,%d", p.X, p.Y)
		}
		Step(w, nil)
	}
}

// A picture that stands on its target takes the target's point on an update
// that finds it and stays at its place on one that does not: 13 pictures of the
// first game (UNIT-559), 56 and 60 of the second, whose frame stays too
// (R2-ENGINE-992).
func TestAPictureOnItsTargetStaysPutWhenTheTargetIsGone(t *testing.T) {
	first := []int32{18, 20, 24, 28, 30, 40, 44, 48, 52, 54, 56, 62, 64}
	for n, picture := range append(first, 56, 60) {
		w := shotWorld(t, shotPair(4)...)
		second := n >= len(first)
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		if _, ok := w.ReleaseCast(CastRecord{Caster: 1, Picture: picture, Phases: 8, Target: 2, HasTarget: true, X: 300, Y: 400, Segments: 4}); !ok {
			t.Fatalf("picture %d: no record built", picture)
		}
		p, _ := savedProjectileOf(w, 0)
		if second && p.Phase != 1 || p.X == 300 || p.X != p.ActionX || p.Y != p.ActionY {
			t.Fatalf("picture %d: first update frame %d at %d,%d, want frame 1 at the target %d,%d", picture, p.Phase, p.X, p.Y, p.ActionX, p.ActionY)
		}
		w.savedWorldEffects.Projectiles[0].TargetDetached = true
		w.savedProjectile(0).X, w.savedProjectile(0).Y = 700, 900
		w.stepSavedProjectile(&w.savedWorldEffects.Projectiles[0])
		w.stepSavedProjectile(&w.savedWorldEffects.Projectiles[0])
		if p, _ := savedProjectileOf(w, 0); second && p.Phase != 1 || p.X != 700 || p.Y != 900 {
			t.Errorf("picture %d: unfound updates left frame %d at %d,%d, want frame 1 at 700,900", picture, p.Phase, p.X, p.Y)
		}
	}
}

// The driver takes the update arm of the World's game (rules.EffectDriveOf):
// a first-game 28 or 54 record with no target stays at its place, a
// second-game 28 ramps there and a second-game 54 stands still on the counter-less-one
// frame (R2-ENGINE-447).
func TestTheDriverTakesTheArmOfTheWorldsGame(t *testing.T) {
	type at struct{ x, y, phase int32 }
	run := func(second bool, picture int32) []at {
		w := shotWorld(t)
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		w.ReleaseCast(CastRecord{Picture: picture, Phases: 21, X: 300, Y: 400, AimX: 3000, AimY: 400, Segments: 13})
		var out []at
		for range 4 {
			p, _ := savedProjectileOf(w, 0)
			out = append(out, at{p.X, p.Y, p.Phase})
			Step(w, nil)
		}
		return out
	}
	for _, tc := range []struct {
		second  bool
		picture int32
		want    []at
	}{
		{false, 28, []at{{300, 400, 0}, {300, 400, 1}, {300, 400, 1}, {300, 400, 2}}},
		{true, 28, []at{{300, 400, 4}, {300, 400, 3}, {300, 400, 2}, {300, 400, 1}}},
		{false, 54, []at{{300, 400, 0}, {300, 400, 1}, {300, 400, 1}, {300, 400, 2}}},
		{true, 54, []at{{300, 400, 0}, {300, 400, 1}, {300, 400, 2}, {300, 400, 3}}},
	} {
		if got := run(tc.second, tc.picture); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("second %v picture %d: %v, want %v", tc.second, tc.picture, got, tc.want)
		}
	}
}
