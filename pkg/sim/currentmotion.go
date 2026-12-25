package sim

import "fmt"

// Native StepCell names the accepted destination. SAV Position names the current
// near cell and fractional displacement (SAV-TOKENPOS-074). NativeStride is
// the retained request-time rate; recomputing a rate here would change a step
// after damage, equipment or terrain updates.
// fresh marks a World without a saved motions plane. Existing mover bytes
// remain authoritative when the plane is present or live carriers sync.
func (w *World) ProjectActorMotion(e Entity, old SavedActorMotion, route [][2]int32, fresh bool) (SavedActorMotion, error) {
	return projectActorMotion(e, old, route, fresh, w.HumanOwner(e.Owner))
}

func projectActorMotion(e Entity, old SavedActorMotion, route [][2]int32, fresh bool, human bool) (SavedActorMotion, error) {
	m := old
	pack := func(x, y int32) (uint16, error) {
		if x < 0 || x > 255 || y < 0 || y > 255 {
			return 0, fmt.Errorf("actor %d position exceeds SAV cell", e.ID)
		}
		return uint16(x) | uint16(y)<<8, nil
	}
	// here is the step's claim while one is owed (StepCell).
	here, err := pack(e.StepCell())
	if err != nil {
		return m, err
	}
	m.Position.Cell, m.Position.PackedCell = here, here
	m.Position.FineX, m.Position.FineY = 128, 128
	// SAV-1092: a mover whose RotationSpeed byte is 0 divides by zero on its
	// first turn. An actor with no bound source basis (a generated mission's
	// NPCs never populate ActorLoad.Source on the live World) has nothing for
	// SourceNow to overlay, so its own live turn rate is the value of record.
	// TERR-PASS-051: the original writer sets the mover's block-test mask
	// from the same domain U4A already carries (Domain+1); a zero mask (this
	// array's own zero value) blocks nothing, not even the border. Every
	// actor needs a real mask to move at all, so this one repair applies
	// regardless of owner.
	// SAV-1096 keeps AI defaults separate from player bytes.
	EditMoverHead(m.Mover[:], func(h *MoverHead) {
		h.Facing, h.Desired, h.Rate = e.Facing, e.DesiredFacing, MoverRate(e)
		if fresh && h.Mask == 0 {
			h.Mask = MoverPassabilityMask(uint32(e.Domain) + 1)
		}
		if fresh && !human && h.Radius == 0 && h.SiegeRoute == 0 {
			h.Radius, h.SiegeRoute = constructorHead.Radius, constructorHead.SiegeRoute
		}
	})
	// SAV-CELLFAIL-583 names the entry-position cache. An idle native AI's
	// occupied cell owns it; the guard post remains an independent order field.
	// Keep the existing constructor for moving, turning or terminal actors.
	if fresh && !human {
		entry := uint16(e.PostX) | uint16(e.PostY)<<8
		if e.Alive() && !e.OffMap && e.Transit == 0 && !e.HasTarget && !e.HasAttackTarget && !e.Turning() {
			entry = here
		}
		defaultEntryCache(&m.Mover, entry)
	}
	clearMoverMotion(&m.Mover)
	m.ActorAction = 0
	if terminalRegistryActor(&e) {
		m.ActorAction = 16
	}
	m.StaticRoute, m.DynamicRoute = nil, nil
	if e.HasTarget {
		target, err := pack(e.TargetX, e.TargetY)
		if err != nil {
			return m, err
		}
		putMoverTarget(&m.Mover, target)
	}
	if e.Transit > 0 {
		stride := e.Stride
		if e.Transit > e.TransitTotal || e.TransitTotal == 0 {
			return m, fmt.Errorf("actor %d transit has no retained accepted stride", e.ID)
		}
		elapsed := e.TransitTotal - e.Transit
		if stride.Present {
			x, y := stride.finePoint(int32(elapsed), int32(e.TransitTotal))
			near, err := pack(x>>8, y>>8)
			if err != nil {
				return m, err
			}
			m.Position.Cell, m.Position.PackedCell, m.Position.FineX, m.Position.FineY = near, near, byte(x), byte(y)
			// Up to the border +0xa6 names the next cell as +0x80 does, and
			// past it the cell left (MOVE-641, MOVE-096).
			from := uint16(stride.FromX) | uint16(stride.FromY)<<8
			if near == from {
				from = here
			}
			putMoverStride(&m.Mover, moverStride{Claim: here, From: from, Rate: uint16(stride.Rate),
				Total: e.TransitTotal, Elapsed: elapsed, Direction: uint16(stride.Direction), StepX: byte(stride.StepX), StepY: byte(stride.StepY)})
		} else {
			// Historical unrated transit has no accepted fractional stride.
			// Preserve its current destination and interval, with zero unknown
			// direction/rate operands. The supplement retains that distinction.
			putMoverStride(&m.Mover, moverStride{Claim: here, Total: e.TransitTotal, Elapsed: elapsed})
		}
		m.ActorAction = 1
		// Dynamic list includes the center still owed by this crossing.
		m.DynamicRoute = append(m.DynamicRoute, here)
	}
	if e.Turning() {
		putMoverTurn(&m.Mover, moverTurn{Active: 1, Counter: e.TurnTotal - e.TurnRemaining, Estimate: e.TurnRemaining})
		m.ActorAction = 1
	}
	if e.TurnState.Present {
		t := moverTurnOf(&m.Mover)
		t.Active, t.Counter = 0, e.TurnState.Counter
		if e.TurnState.Active {
			t.Active = 1
		}
		putMoverTurn(&m.Mover, t)
	}
	for _, cell := range route {
		key, err := pack(cell[0], cell[1])
		if err != nil {
			return m, err
		}
		if len(m.DynamicRoute) == 0 || m.DynamicRoute[len(m.DynamicRoute)-1] != key {
			m.DynamicRoute = append(m.DynamicRoute, key)
		}
	}
	// A listed step not yet taken is the claim a turning mover holds
	// (MOVE-219, R2-ENGINE-2317).
	if at, ok := e.listedStep(); ok {
		claim, err := pack(at.x, at.y)
		if err != nil {
			return m, err
		}
		putMoverStride(&m.Mover, moverStride{Claim: claim})
	}
	if at, ok := e.heldCell(); ok && e.Transit == 0 {
		putFelledStep(&m.Mover, e.Stride, at)
	}
	nameClaimedRouteCell(&m.Mover)
	m.Current, m.Active, m.Issue = true, e.Transit > 0, ""
	return m, nil
}

// ProjectMotion is ProjectActorMotion with the walk counts. A pursuer's route
// is its static list, which the first pass after a LOAD counts, and the step
// it is on its near one (SAV-1590); any other walk keeps one list.
func (w *World) ProjectMotion(e Entity, old SavedActorMotion, fresh bool) (SavedActorMotion, error) {
	walk, route, static := w.pursuitWalkOf(e), w.Route(e.ID), [][2]int32(nil)
	if walk.searched {
		route, static = nil, route
	}
	m, err := w.ProjectActorMotion(e, old, route, fresh)
	if err != nil {
		return m, err
	}
	for _, c := range static {
		key, ok := savCell(c[0], c[1])
		if !ok {
			return m, fmt.Errorf("actor %d route exceeds SAV cells", e.ID)
		}
		m.StaticRoute = append(m.StaticRoute, key)
	}
	if at, ok := e.listedStep(); ok && len(static) > 0 {
		m.DynamicRoute = append(m.DynamicRoute, packedCell(at.x, at.y))
	}
	moverBodies[w.game.movers].storeWalk(e, walk, &m.Mover)
	return m, nil
}

// SavedMover is the mover block a SAV record carries for m. SAV-1119: a
// non-centred actor's drawable is created at +06, so a zero there would put it
// at cell 0,0; any other cell stays as m holds it.
func (m SavedActorMotion) SavedMover() [180]byte {
	fillRouteCell(&m.Mover)
	return m.Mover
}

// MoverPassabilityMask is the original writer's own map from the domain byte
// (U4A, 1/2/3) to the mover's block-test mask (TERR-PASS-051): 1 -> 0x41, 2 ->
// 0x44, 3 -> 0x82. The base constructor leaves 0x41, so ground
// is the default for any other value this package ever produces.
func MoverPassabilityMask(domain uint32) byte {
	switch domain {
	case 2:
		return 0x44
	case 3:
		return 0x82
	default:
		return 0x41
	}
}
