package sim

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
	// beginStep returns the building casts its pass made. The step queues them
	// behind its own release of pending casts, so each lands a tick later (AI-1579).
	beginStep         func(w *World, tr *ScriptTrace, obs *castObs, withdrawals *withdrawalObs) []scriptCast
	midStep           func(w *World, tr *ScriptTrace, obs *castObs, withdrawals *withdrawalObs)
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
		beginStep:         (*World).beginSessionTick,
		midStep:           (*World).sessionMidTick,
		endStep:           (*World).endSessionTick,
		scriptPassJustRan: (*World).sessionScriptPassJustRan,
		scriptPassStep:    (*World).sessionScriptPassJustRan,
		worldPassJustRan:  (*World).sessionWorldPassJustRan,
		construct:         (*World).initSessionClock,
		restore:           (*World).restoreSessionClock,
	},
	nativeTickClock: {
		beginStep:         (*World).nativeBeginTick,
		midStep:           (*World).runNativeTickPhase,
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

func (w *World) nativeBeginTick(*ScriptTrace, *castObs, *withdrawalObs) []scriptCast { return nil }
func (w *World) sessionMidTick(*ScriptTrace, *castObs, *withdrawalObs)               {}
func (w *World) restoreSessionClock(uint32, bool)                                    { w.initSessionClock() }

// Report a pending loss on entry 14 (R2-ENGINE-3832, R2-ENGINE-624).
// Without a loss, keep the native victory notice on entry 15. The whole-tick
// counter, Session +0, takes 1 after the tick becomes 15 mod 16
// (R2-ENGINE-778); it starts at 0 with the tick (R2-ENGINE-3645).
func (w *World) advanceNativeTick(tr *ScriptTrace) {
	w.tick++
	switch phase := w.tick % scriptCycle; phase {
	case scriptReportPhase, 0:
		due := uint64(0)
		if outcomeReports[w.game.outcomeReport].loses(w.lost) {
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

// The session clock runs its pass when the step begins; the native clock runs
// it in runNativeTickPhase on this phase and advances the tick at the end.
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

// SESS-TICK-006: the two periodic arms inspect the entry SubTick. Only then
// does the ordinary body increment it, before commands and actor dispatch.
// The internal ordering of this build's script/group/actor AI remains its
// existing bounded policy; this wrapper does not decode missing callbacks.
func (w *World) beginSessionTick(tr *ScriptTrace, obs *castObs, withdrawals *withdrawalObs) (casts []scriptCast) {
	c, _ := w.SessionClock()
	if tr != nil {
		tr.Tick = uint64(c.SubTick)
	}
	if c.scriptDue() {
		if tr != nil {
			tr.Pass = true
		}
		w.scriptPassObserved(tr, obs)
		w.engagementPassTraced(obs, withdrawals)
		w.actorPass()
		w.withdrawalPassObserved(withdrawals)
		casts = w.buildingCasterPicks()
	}
	if w.smoothRegen {
		w.regenerateActorsSmooth(c)
	}
	if c.poolsDue() {
		if !w.smoothRegen {
			w.regenerateActors(c.healthDue())
		}
		w.decaySessionActors(c)
		w.periodicBuildings(obs)
	}
	c.advanceSubTick()
	w.tick = uint64(c.SubTick)
	return casts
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
	hp := e.HP
	if e.CurrentProfileBasis == ProfileOriginalCurrent {
		hp = int32(int16(hp))
	}
	if clk.Live && LifeDead.Holds(int64(hp), int64(e.MaxHP), e.Undying) {
		wasTargetable := e.OrdinaryTargetable()
		decaySessionHealth(e)
		// Keep native lifecycle invariants when a retained unsigned
		// word is first consumed as negative, or decrement wraps it
		// positive. The original notification callback is Unknown.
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
	if e.CurrentProfileBasis == ProfileOriginalCurrent {
		e.setCurrentHealth(int32(int16(uint16(e.HP) - 1)))
	} else if e.InLife(LifeDecayWalk) {
		// Native-domain arithmetic is retained; importing clocks does not
		// authorize converting a native actor's health representation.
		e.setCurrentHealth(e.HP - 1)
	}
}
