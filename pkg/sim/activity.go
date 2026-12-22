package sim

import "encoding/binary"

// ActionClock records the simulation run's expected end, or a cast's start,
// never a rendered frame or wall time. Unknown clocks (old/native or original LOAD) begin on the first
// executed tick, after any already represented action interval. DIV-1016.
type ActionClock struct {
	Known bool
	End   uint32
}

func (e *Entity) startAction(now uint64, duration int64) {
	if e.HealthRegenPeriod == 0 && e.ManaRegenPeriod == 0 {
		return
	}
	e.ActionClock = ActionClock{Known: true, End: uint32(now) + uint32(duration)}
}

// SAV-REGENORDER-531: subtract as wrapping dwords, then compare signed.
func (e *Entity) regenerationRate(now uint64) int32 {
	if e.ActionClock.Known && int32(uint32(now)-e.ActionClock.End) > 80 {
		return 3
	}
	return 1
}

func (w *World) initializeActionClocks() {
	for i := range w.entities {
		e := &w.entities[i]
		if !e.Alive() || e.ActionClock.Known {
			continue
		}
		n := max(int64(e.Transit), int64(e.TurnRemaining), int64(e.CastWait))
		switch e.AttackPhase {
		case AttackCharging, AttackCasting:
			n = max(n, int64(e.AttackCountdown)+relaxTicks(*e))
		case AttackRelaxing:
			n = max(n, int64(e.AttackCountdown))
		}
		if k, ok := w.bookCastIndex(e.ID); ok {
			c := w.bookCasts[k]
			if c.Phase == bookCharging {
				n = max(n, int64(e.TurnRemaining)+int64(c.Remaining)+w.castRecoveryTicks(i, originEstimate, SpellRule{}))
			} else if c.Phase == bookRelaxing {
				n = max(n, int64(c.relaxSteps()))
			}
		}
		if k, ok := w.scrollIndex(e.ID); ok && w.scrollCasts[k].Started {
			n = max(n, int64(e.TurnRemaining)+int64(w.scrollCasts[k].Remaining)+w.castRecoveryTicks(i, originEstimate, SpellRule{}))
		}
		if m := w.motionFor(e.ID); m != nil && m.Current && m.Active {
			total := int64(binary.LittleEndian.Uint16(m.Mover[0xaa:]))
			elapsed := int64(binary.LittleEndian.Uint16(m.Mover[0xac:]))
			n = max(n, total-elapsed)
		}
		e.startAction(w.tick, n)
	}
}

// startSpellAction stores a cast's activity stamp, the bare clock: a book cast's
// on the tick it pays, a scroll cast's on its wind-up's first tick (UNIT-535,
// DIV-3336, R2-ENGINE-1565).
func (w *World) startSpellAction(i int) {
	w.entities[i].startAction(w.tick, 0)
}

// weaponCastStampRule is the activity stamp of a cast a weapon releases.
type weaponCastStampRule uint8

const (
	// weaponCastStampsStart: the bare clock, as a book cast's (UNIT-535).
	weaponCastStampsStart weaponCastStampRule = iota
	// weaponCastStampsRunEnd: the end of the run, as a blow's.
	weaponCastStampsRunEnd
)

// weaponCastRuns is what each rule adds to the clock.
var weaponCastRuns = [...]func(w *World, e Entity) int64{
	weaponCastStampsStart:  func(*World, Entity) int64 { return 0 },
	weaponCastStampsRunEnd: func(w *World, e Entity) int64 { return w.chargeTicks(e) + relaxTicks(e) },
}

// swingStampRun is what a starting blow or weapon cast adds to its stamp.
func (w *World) swingStampRun(e Entity, cast bool) int64 {
	if cast {
		return weaponCastRuns[w.game.weaponCastStamp](w, e)
	}
	return w.chargeTicks(e) + relaxTicks(e)
}
