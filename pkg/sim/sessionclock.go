package sim

import "againrom/pkg/intmath"

// SessionClock is the independent pair serialized by original world saves
// (SAV-HEAD-025). Neither field is inferred from the other. Their wire type is
// unsigned; the ordinary wrapper's phase tests interpret SubTick as signed32.
type SessionClock struct {
	SubTick  uint32
	FullTick uint32
}

// phase is the C signed remainder used by SESS-TICK-004/006. In particular,
// masking the low four bits would incorrectly schedule work for negative
// signed subticks. Callers inspect the clock at the actual dispatch boundary;
// they must not capture one phase and reuse it after incrementing SubTick.
func (c SessionClock) phase() int32 { return int32(c.SubTick) % 16 }

func (c SessionClock) scriptDue() bool { return c.phase() == 6 }
func (c SessionClock) poolsDue() bool  { return c.phase() == 12 }
func (c SessionClock) reportDue() bool { return c.phase() == scriptReportPhase }

// These are distinct mutations because the subtick increments before commands
// and actor dispatch, while the fulltick increments after reporting returns.
func (c *SessionClock) advanceSubTick()  { c.SubTick++ }
func (c *SessionClock) advanceFullTick() { c.FullTick++ }

// healthDue supplies only the fulltick filter, not positive-health, deficit,
// period or callback gates (SAV-REGENORDER-531). Dead-list and still-live decay
// have separate filters (HERO-DEATH-026 and HERO-DECAY-069).
func (c SessionClock) healthDue() bool    { return int32(c.FullTick)%4 == 0 }
func (c SessionClock) liveDecayDue() bool { return c.FullTick&3 == 0 }
func (c SessionClock) deadDecayDue() bool { return c.FullTick&1 == 0 }

// DerivedFullTick is the FullTick a World that started at 0/0 holds at
// SubTick sub: (sub + 1) >> 4 (SAV-1210, SESS-086).
func DerivedFullTick(sub uint32) uint32 {
	return uint32((uint64(sub) + 1) >> 4)
}

// tickClockRule selects the World's tick clock: session pair or native uint64.
type tickClockRule uint8

const (
	sessionTickClock tickClockRule = iota
	nativeTickClock
)

type tickClockRow struct {
	// phase is the place in the cycle the step begins at.
	phase func(w *World) int32
	// worldPhase is the step's world pass; it gates itself.
	worldPhase        func(w *World)
	endStep           func(w *World, tr *ScriptTrace)
	scriptPassJustRan func(w *World) bool
	construct         func(w *World)
	restore           func(w *World, high uint32, known bool)
	// scriptPassStep reports, inside a step, that this step is the pass step.
	scriptPassStep func(w *World) bool
	// worldPassJustRan reports that the step just completed ran the world pass.
	worldPassJustRan func(w *World) bool
}

var tickClocks = [...]tickClockRow{
	sessionTickClock: {
		phase:             (*World).sessionPhase,
		worldPhase:        (*World).runSessionWorldPhase,
		endStep:           (*World).endSessionTick,
		scriptPassJustRan: (*World).sessionScriptPassJustRan,
		scriptPassStep:    (*World).sessionScriptPassJustRan,
		worldPassJustRan:  (*World).sessionWorldPassJustRan,
		construct:         (*World).initSessionClock,
		restore:           (*World).restoreSessionClock,
	},
	nativeTickClock: {
		phase:             (*World).nativePhase,
		worldPhase:        (*World).runNativeWorldPhase,
		endStep:           (*World).advanceNativeTick,
		scriptPassJustRan: (*World).nativeScriptPassJustRan,
		scriptPassStep:    (*World).nativeScriptPassStep,
		worldPassJustRan:  (*World).nativeWorldPassJustRan,
		construct:         (*World).clearSessionClock,
		restore:           (*World).restoreNativeClock,
	},
}

// constructSessionClock sets up the World's clock by the profile's tickClock.
func (w *World) constructSessionClock() {
	tickClocks[w.game.tickClock].construct(w)
}

func (w *World) initSessionClock() {
	if w.hasSessionClock {
		return
	}
	w.tick = uint64(uint32(w.tick))
	w.hasSessionClock, w.fullTick = true, DerivedFullTick(uint32(w.tick))
}

// clearSessionClock keeps the whole-tick counter: a new World holds 0
// (R2-ENGINE-3645) and a decoded one the counter its form carried. A form
// written before the counter carries 0 at any tick; it takes the count derived
// from its tick, the value that engine wrote into the SAV head. A counter of 0
// is the derived one below tick 15, so the rule changes no newer form.
func (w *World) clearSessionClock() {
	w.hasSessionClock = false
	if w.fullTick == 0 {
		w.fullTick = DerivedFullTick(uint32(w.tick))
	}
}

func (w *World) sessionPhase() int32 { return int32(uint32(w.tick)) % scriptCycle }
func (w *World) nativePhase() int32  { return int32(w.tick % scriptCycle) }

// OutcomePass reports whether the last step brought the tick to the session's
// outcome pass (R2-ENGINE-3832).
func (w *World) OutcomePass() bool { return w.nativePhase() == scriptReportPhase }

func (w *World) restoreSessionClock(uint32, bool) { w.initSessionClock() }

// Report a pending loss on entry 14 (R2-ENGINE-3832, R2-ENGINE-624).
// Without a loss, keep the native victory notice on entry 15. The whole-tick
// counter, Session +0, takes 1 after the tick becomes 15 mod 16
// (R2-ENGINE-778); it starts at 0 with the tick (R2-ENGINE-3645).
func (w *World) advanceNativeTick(tr *ScriptTrace) {
	w.tick++
	switch phase := w.tick % scriptCycle; phase {
	case scriptReportPhase, 0:
		due := uint64(0)
		if loseCounted(w.lost) {
			due = scriptReportPhase
		}
		if phase == due {
			w.scriptReport(tr)
		}
	}
	if w.tick%scriptCycle == scriptReportPhase {
		w.fullTick++
	}
}

// restoreNativeClock keeps the whole-tick counter the SAV head gave the World
// (R2-ENGINE-3645); an engine SAV written before the counter held the count
// derived from its tick there.
func (w *World) restoreNativeClock(high uint32, known bool) {
	w.tick, w.hasSessionClock = uint64(high)<<32|uint64(uint32(w.tick)), known
}

// SavedClock is the pair the SAV head writes: the session pair, else the
// native tick's low word and the whole-tick counter (R2-SESSION-284).
func (w *World) SavedClock() SessionClock {
	if c, ok := w.SessionClock(); ok {
		return c
	}
	full := w.fullTick
	if w.game.tickClock == sessionTickClock {
		full = DerivedFullTick(uint32(w.tick))
	}
	return SessionClock{SubTick: uint32(w.tick), FullTick: full}
}

func (w *World) sessionScriptPassJustRan() bool {
	return int32(uint32(w.tick)-1)%scriptCycle == scriptPassPhase
}

func (w *World) sessionWorldPassJustRan() bool {
	return int32(uint32(w.tick)-1)%scriptCycle == worldPassPhase
}

func (w *World) nativeWorldPassJustRan() bool {
	return w.tick > 0 && (w.tick-1)%scriptCycle == worldPassPhase
}

// WorldPassJustRan reports whether the step just completed ran the second
// game's world pass, with the whole-tick counter (Session +0) that pass read:
// the counter advances only after the pass, on the tick that becomes 15 mod 16
// (R2-ENGINE-778). The Shop tick is one of the pass's members (R2-ENGINE-4238).
func (w *World) WorldPassJustRan() (uint32, bool) {
	return w.fullTick, tickClocks[w.game.tickClock].worldPassJustRan(w)
}

func (w *World) nativeScriptPassJustRan() bool {
	return w.tick > 0 && (w.tick-1)%scriptCycle == scriptPassPhase
}

// The native clock advances the tick at the end of the step, so its phase
// stands through the whole of it.
func (w *World) nativeScriptPassStep() bool {
	return w.tick%scriptCycle == scriptPassPhase
}

// SessionClock returns the session pair. False names a World without one,
// which keeps the native tick. The returned value owns no state.
func (w *World) SessionClock() (SessionClock, bool) {
	if !w.hasSessionClock {
		return SessionClock{}, false
	}
	return SessionClock{SubTick: uint32(w.tick), FullTick: w.fullTick}, true
}

// runSessionWorldPhase is the first game's world phase and the count that
// follows it. SESS-TICK-006: the periodic arms inspect the entry SubTick; only
// then does the ordinary body increment it, before commands and actor dispatch.
func (w *World) runSessionWorldPhase() {
	c, _ := w.SessionClock()
	if w.smoothRegen {
		w.regenerateActorsSmooth(c)
	}
	if c.poolsDue() {
		if !w.smoothRegen {
			w.regenerateActors(c.healthDue())
		}
		w.decaySessionActors(c)
		w.periodicBuildings()
	}
	c.advanceSubTick()
	w.tick = uint64(c.SubTick)
}

// runNativeWorldPhase is the second game's world phase: the refill, the corpse
// ageing, the summon cap, then the buildings (R2-ENGINE-776, R2-ENGINE-5136).
// Its tick is counted at the end of the step.
func (w *World) runNativeWorldPhase() {
	w.regenPass()
	if w.nativePhase() == worldPassPhase {
		w.runDecayPass(nativeActorsWalk, decayClock{Dead: w.SavedClock().deadDecayDue()})
		w.summonCapPass()
		w.periodicBuildings()
	}
}

// The report tests SubTick again after the body. Thus entry14 reports and
// entry15 does not. FullTick changes only after that report, wrapping alone.
func (w *World) endSessionTick(tr *ScriptTrace) {
	c, _ := w.SessionClock()
	if c.reportDue() {
		w.scriptReport(tr)
		c.advanceFullTick()
		w.fullTick = c.FullTick
	}
	if tr != nil {
		tr.Won, tr.Lost, tr.Outcome = w.won, w.lost, w.outcome
	}
}

// HERO-DECAY-069 gives the still-live negative-health filter; the dead list
// uses HERO-DEATH-026's separate low-bit filter. Dwell ages only in the body.
func (w *World) decaySessionActors(c SessionClock) {
	w.runDecayPass(sessionActorsWalk, decayClock{Dead: c.deadDecayDue(), Live: c.liveDecayDue()})
}

// decayLiveBody takes one health from a body still on its feet or felled and
// not yet on the dead list, when the live clock is due.
func decayLiveBody(w *World, i int, clk decayClock) {
	e := &w.entities[i]
	if clk.Live && LifeDead.Holds(int64(e.HP), int64(e.MaxHP), e.Undying) {
		wasTargetable := e.OrdinaryTargetable()
		decaySessionHealth(e)
		// The original notification callback is Unknown.
		if e.Decay == DecayNone || e.InLife(LifeStanding) {
			w.clearFelled(i)
		}
		e = &w.entities[i]
		if wasTargetable && !e.OrdinaryTargetable() {
			w.clearInvalidTargetReferences(e.ID)
		}
	}
}

func decaySessionHealth(e *Entity) {
	if e.CurrentProfileBasis == ProfileOriginalCurrent || e.InLife(LifeDecayWalk) {
		e.setCurrentHealth(intmath.Add32(e.HP, -1))
	}
}
