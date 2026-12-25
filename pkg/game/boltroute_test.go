package game

import (
	"image"
	"slices"
	"testing"

	"againrom/pkg/sim"
)

// One test per construction route: the call count and the phase sequence
// (MAGIC-281), read from what the drawer is handed.
func TestBoltRoutesDrawTheirPublishedPhaseSequences(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		spawn func(mw *mapWorld)
		want  []int
	}{
		{"normal caster", func(mw *mapWorld) {
			mw.observeCasts([]sim.CastEvent{{Caster: 1, Target: 2, Spell: spLightning, FromX: 2, FromY: 2, ToX: 9, ToY: 6}})
		}, []int{4, 3, 2, 1, 0, 1, 2, 1, 0, 1, 2, 3, 4}},
		{"direct 0x8b", func(mw *mapWorld) {
			mw.observeScriptCasts([]sim.ScriptCastEvent{{Spell: spLightning, FromX: 2, FromY: 2, ToX: 9, ToY: 6}})
		}, []int{0, 4, 3, 2, 1}},
		{"source-cell 0x8c", func(mw *mapWorld) {
			mw.observeScriptCasts([]sim.ScriptCastEvent{{Spell: spPrismatic, FromX: 2, FromY: 2, ToX: 9, ToY: 6,
				Victims: []sim.CastVictim{{X: 9, Y: 6}}}})
		}, []int{0, 4, 3, 2, 1, 0, 1, 2, 1, 0, 1, 2, 3}},
	} {
		mw := spWorld(t)
		c.spawn(mw)
		var got []int
		for len(flightRecords(mw)) > 0 {
			draws := mw.boltDraws(nil)
			if len(draws) == 0 {
				t.Fatalf("%s: call %d drew nothing", c.name, len(got)+1)
			}
			got = append(got, draws[0].Frame)
			flightStep(mw)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: frames %v, want %v", c.name, got, c.want)
		}
	}
}

// TestPrismaticFrameAddsFiveTimesTheVictimIndex: picture 36 draws
// phase+5*(victimIndex%7); victim 9 carries tag 2.
func TestPrismaticFrameAddsFiveTimesTheVictimIndex(t *testing.T) {
	t.Parallel()
	mw := spWorld(t)
	victims := make([]sim.CastVictim, 10)
	for k := range victims {
		victims[k] = sim.CastVictim{X: int32(4 + k%5), Y: int32(6 + k/5)}
	}
	mw.observeCasts([]sim.CastEvent{{Caster: 1, Target: 2, Spell: spPrismatic, FromX: 1, FromY: 1, ToX: 4, ToY: 6, Victims: victims}})
	link := func() spellBolt { return mw.recordPaths(flightRecords(mw)[0], 0)[9] }
	if b := link(); b.tag != 2 {
		t.Fatalf("victim 9 carries tag %d, want 9%%7=2", b.tag)
	}
	for range 4 {
		flightStep(mw) // call 5: phase 0
	}
	_, frame, points := mw.pathFigure(link())
	if frame != 0+5*2 || len(points) == 0 {
		t.Fatalf("victim 9 at call 5 draws frame %d, want 10", frame)
	}
	flightStep(mw) // call 6: phase 1
	if _, frame, _ = mw.pathFigure(link()); frame != 1+5*2 {
		t.Fatalf("victim 9 at call 6 draws frame %d, want 11", frame)
	}
}

// A single path ends where its target is, and where it last was once the
// target is gone (MAGIC-275, R2-ENGINE-1516).
func TestALightningEndsWhereItsTargetIsNow(t *testing.T) {
	t.Parallel()
	mw := spWorld(t)
	gone := mw.world
	w, err := sim.NewWorld(1, sim.Bounds{Width: 12, Height: 12}, sim.ModeCanonical, nil,
		[]sim.Entity{{ID: 2, X: 9, Y: 6, HP: 10, MaxHP: 10}})
	if err != nil {
		t.Fatal(err)
	}
	mw.world = w
	mw.observeCasts([]sim.CastEvent{{Caster: 1, Target: 2, Spell: spLightning, FromX: 2, FromY: 2, ToX: 7, ToY: 5}})
	record := flightRecords(mw)[0]
	for _, world := range []*sim.World{w, gone} {
		mw.world = world
		if b := mw.recordPaths(record, 0)[0]; b.to != image.Pt(9, 6) || b.end != (image.Point{}) || b.tag != 0 {
			t.Fatalf("the path ends at %v and %v with tag %d, want the centre of (9,6) and 0", b.to, b.end, b.tag)
		}
	}
}

// TestABoltStampsEachStoredPointOnceInListOrder: the drawer hands one stamp
// per stored point, in order, centred by the immediate 8 (MAGIC-280).
func TestABoltStampsEachStoredPointOnceInListOrder(t *testing.T) {
	t.Parallel()
	mw := spWorld(t)
	mw.observeCasts([]sim.CastEvent{{Caster: 1, Target: 2, Spell: spLightning, FromX: 2, FromY: 2, ToX: 9, ToY: 6}})
	b := mw.recordPaths(flightRecords(mw)[0], 0)[0]
	ax, ay := mw.boltDisplayPoint(castOrigin(b.from, b.launch), b.from)
	bx, by := mw.boltDisplayPoint(b.to.Mul(256), b.to)
	want := boltFigure(ax, ay, bx, by, 34, (&boltRNG{state: boltSeed(b)}).next)
	draws := mw.boltDraws(nil)
	if len(draws) != len(want) {
		t.Fatalf("%d stamps for %d stored points", len(draws), len(want))
	}
	for i, d := range draws {
		if d.Pos != image.Pt(int(want[i].X), int(want[i].Y)) || !d.Display {
			t.Fatalf("stamp %d at %v, want stored point %v", i, d.Pos, want[i])
		}
	}
}

// TestABoltRecordWithoutItsLookKeepsItsCounterAndPhase: a LOAD loses the
// look (SAV-1202), and the frame is the record's own phase, so the record
// draws the uninterrupted phase sequence.
func TestABoltRecordWithoutItsLookKeepsItsCounterAndPhase(t *testing.T) {
	t.Parallel()
	run := func(cut int) []int {
		mw := spWorld(t)
		mw.observeScriptCasts([]sim.ScriptCastEvent{{Spell: spLightning, FromX: 2, FromY: 2, ToX: 9, ToY: 6}})
		var frames []int
		for i := 0; len(flightRecords(mw)) > 0; i++ {
			if i == cut {
				clear(mw.flights)
			}
			paths := mw.recordPaths(flightRecords(mw)[0], 0)
			if len(paths) != 1 {
				t.Fatalf("cut %d call %d: %d figures, want 1", cut, i, len(paths))
			}
			_, frame, _ := mw.pathFigure(paths[0])
			frames = append(frames, frame)
			flightStep(mw)
		}
		return frames
	}
	whole := run(-1)
	for cut := 1; cut < 5; cut++ {
		if got := run(cut); !slices.Equal(got, whole) {
			t.Errorf("look lost at call %d: frames %v, want %v", cut+1, got, whole)
		}
	}
}
