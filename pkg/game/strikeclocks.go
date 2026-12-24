package game

import (
	"fmt"
	"image"
	"maps"

	"againrom/pkg/sim"
)

// strikeClocks is what a map's driver knows of the strikes and casts under way.
// The World's form leaves it out, yet the second game's shots leave by it
// (sim.World.ReleaseClientShots), so a player who enters a running map goes on
// from the host's: a strike he began anew would shoot late, or a second time.
type strikeClocks struct {
	Swing map[uint32]int
	Phase map[uint32]uint8
	Casts []SnapshotCastRun
	// Cells is the step memory: a step ends the run of a cast.
	Cells map[sim.EntityID]image.Point
	// Runs, Replaced and Late are those of unitShots.
	Runs           map[sim.EntityID]sim.AttackPhase
	Replaced, Late map[sim.EntityID]bool
}

func (mw *mapWorld) strikeClocks() strikeClocks {
	var r SnapshotResidue
	captureAttackClocks(mw, &r)
	return strikeClocks{Swing: r.Swing, Phase: r.Phase, Casts: mw.captureCastRuns(), Cells: maps.Clone(mw.prev),
		Runs: maps.Clone(mw.shots.run), Replaced: maps.Clone(mw.shots.replaced), Late: maps.Clone(mw.shots.late)}
}

// check refuses clocks no driver writes.
func (c strikeClocks) check() error {
	for id, n := range c.Swing {
		if n < -1 {
			return fmt.Errorf("unit %d has the strike clock %d", id, n)
		}
	}
	for id, p := range c.Phase {
		if sim.AttackPhase(p) > sim.AttackBoundaryTwo {
			return fmt.Errorf("unit %d has the strike phase %d", id, p)
		}
	}
	return validateCastRuns(c.Casts)
}

// restore makes mw's clocks c.
func (c strikeClocks) restore(mw *mapWorld) {
	clear(mw.swing)
	clear(mw.phase)
	clear(mw.prev)
	restoreAttackClocks(mw, SnapshotResidue{Swing: c.Swing, Phase: c.Phase})
	mw.restoreCastRuns(c.Casts)
	maps.Copy(mw.prev, c.Cells)
	mw.shots.run, mw.shots.replaced, mw.shots.late = c.Runs, c.Replaced, c.Late
}
