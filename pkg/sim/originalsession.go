package sim

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/scriptprofile"
)

type SessionExtras struct {
	DiplomacyOwner uint32
	FlagA48        uint8
	FlagA49        uint8
	Counter        uint32
	OutcomeMid     uint32
}

// OriginalSession is the supported canonical state imported from an original
// mid-mission save. The Player outcome is independent of the session counters:
// primary-hero loss can report failure without a LOSE increment (SAV-FLAG-027).
//
// Registers is the file's own hundred trigger-result slots (SAV-SESS-031,
// TRIG-STORE-002); ImportOriginalSession restores it at the point the
// original does, before the constant half of the trigger rebuild presets
// over it (TRIG-SAVE-008, MISSION-SLOT-008 — see presetRegisters and
// docs/story/1101_1200/1130/story.md for the per-slot-class outcome). RawHead, a
// performance timer (SAV-1868), and RawMid, of no known meaning, are the two
// session spans of SAV-SESS-031; both are carried and never interpreted.
type OriginalSession struct {
	HasClock       bool
	Clock          SessionClock
	Registers      [scriptRegisters]int32
	WideRegisters  []int32
	TriggerLatches []byte
	RawHead        [sessionRawHeadLen]byte
	RawMid         [sessionRawMidLen]byte
	Diplomacy      []byte
	Won, Lost      uint32
	Outcome        Outcome
	DiplomacyOwner uint32
	FlagA48        uint8
	FlagA49        uint8
	SessionCounter uint32
	OutcomeMid     uint32
}

// ValidateOriginalSession checks the whole foreign handoff without changing a
// world. It is exported so a game-level load can reject a malformed session
// before it commits any front-end state; ImportOriginalSession repeats the same
// validation at the mutation boundary rather than trusting its caller.
//
// Registers, RawHead and RawMid have no check here BY DESIGN: they are fixed
// arrays, so there is no length to police, and every signed int32 or byte
// pattern is a value the original file can legitimately hold.
func ValidateOriginalSession(s OriginalSession) error {
	if !s.HasClock && s.Clock != (SessionClock{}) {
		return fmt.Errorf("sim: absent original session clock carries state")
	}
	if !s.Outcome.defined() {
		return fmt.Errorf("sim: original Player outcome %d is not defined", s.Outcome)
	}
	if len(s.WideRegisters) != 0 && len(s.WideRegisters) != scriptprofile.SecondRegisters-scriptRegisters {
		return fmt.Errorf("sim: original session carries %d wide register(s), want 0 or %d",
			len(s.WideRegisters), scriptprofile.SecondRegisters-scriptRegisters)
	}
	if len(s.TriggerLatches) != scriptLatches {
		return fmt.Errorf("sim: original session carries %d trigger latch byte(s), want %d",
			len(s.TriggerLatches), scriptLatches)
	}
	for i, v := range s.TriggerLatches {
		if v != 0 && v != 1 {
			return fmt.Errorf("sim: original session trigger latch %d is %d, want 0 or 1", i, v)
		}
	}
	if _, err := NewRelations(s.Diplomacy); err != nil || len(s.Diplomacy) == 0 {
		return fmt.Errorf("sim: original session carries %d diplomacy byte(s), which is no game's square",
			len(s.Diplomacy))
	}
	return nil
}

// ImportOriginalSession replaces registers, latches, diplomacy, counters, the
// two raw spans and the supplied clock pair transactionally. All inputs are
// validated before any assignment, so an error leaves canonical state
// unchanged. An absent clock is a partial handoff from an older caller, not
// an instruction to reset a world's clock.
//
// The trigger programme is not rebuilt: a mission is first compiled from its
// map — which runs presetRegisters once, over the map's own constants — and
// then this method overlays the saved session on top of that, including a
// second presetRegisters call. TRIG-SAVE-008 (corrected) orders the original
// the other way — restore, then rebuild — but the two are equivalent for
// every slot presetRegisters ever touches, since it only ever assigns a
// constant node's own compiled value, never a value read off any other
// slot; running it again after the copy lands each constant slot on the
// value a real rebuild would have given it, which is exactly the value it
// already holds from THIS world's own compile. See presetRegisters and
// docs/story/1101_1200/1130/story.md for the outcome by slot class.
func (w *World) ImportOriginalSession(s OriginalSession) error {
	if w == nil {
		return fmt.Errorf("sim: import original session into a nil world")
	}
	if err := ValidateOriginalSession(s); err != nil {
		return err
	}
	if len(s.WideRegisters) != 0 && (w.script.Extended() || len(s.WideRegisters) != len(w.scriptVars)) {
		return fmt.Errorf("sim: original session carries %d wide register(s), world holds %d",
			len(s.WideRegisters), len(w.scriptVars))
	}
	var latches [scriptLatches]byte
	copy(latches[:], s.TriggerLatches)
	relations, err := NewRelations(s.Diplomacy)
	if err != nil {
		return err
	}
	// The session is the World's game's square. A first-game square given to
	// a wider World, the engine document's, replaces that square and keeps the
	// World's other cells, which the current policy carries.
	switch {
	case relations.Width() == w.players():
		relations = relations.materialised()
	case relations.Width() == firstWidth:
		relations = w.relations.sized(w.players()).withSquare(relations)
	default:
		return fmt.Errorf("sim: original session diplomacy is %d Players wide, world holds %d",
			relations.Width(), w.players())
	}

	// The only mutation point: no validation or allocation follows it.
	w.registers = s.Registers
	if len(s.WideRegisters) != 0 {
		copy(w.scriptVars, s.WideRegisters)
	}
	w.presetRegisters()
	w.latches = latches
	w.relations = relations
	w.won, w.lost, w.outcome = s.Won, s.Lost, s.Outcome
	w.rawSessionHead, w.rawSessionMid = s.RawHead, s.RawMid
	w.ConstructSessionHead()
	if w.game.sessionFields {
		w.sessionExtras = SessionExtras{
			DiplomacyOwner: s.DiplomacyOwner,
			FlagA48:        s.FlagA48,
			FlagA49:        s.FlagA49,
			Counter:        s.SessionCounter,
			OutcomeMid:     s.OutcomeMid,
		}
	}
	if s.HasClock {
		w.hasSessionClock = true
		w.tick, w.fullTick = uint64(s.Clock.SubTick), s.Clock.FullTick
	}
	return nil
}

func (w *World) SessionExtras() (SessionExtras, bool) {
	return w.sessionExtras, w.game.sessionFields
}

// The performance timer the session constructor makes: its counter frequency
// and the divisor that turns a count into milliseconds (SAV-1079, SAV-1868).
const (
	sessionTimerFrequency = 10000000
	sessionTimerDivisor   = sessionTimerFrequency / 1000
)

// ConstructSessionHead gives a World without a session head the one the
// session constructor makes. A mission start and a LOAD of a file whose head
// is all zero, as an older engine SAV can hold it, both take it here.
func (w *World) ConstructSessionHead() {
	if w.rawSessionHead != ([sessionRawHeadLen]byte{}) {
		return
	}
	binary.LittleEndian.PutUint64(w.rawSessionHead[16:24], sessionTimerFrequency)
	binary.LittleEndian.PutUint32(w.rawSessionHead[32:36], sessionTimerDivisor)
}

func (w *World) advanceSessionTimer() {
	w.ConstructSessionHead()
	h := &w.rawSessionHead
	div := max(1, binary.LittleEndian.Uint32(h[32:36]))
	step := uint64(div)
	start := binary.LittleEndian.Uint64(h[8:16]) + step
	stop := start + step
	ticks := uint32(stop - start)
	ms := ticks / div
	binary.LittleEndian.PutUint64(h[0:8], start)
	binary.LittleEndian.PutUint64(h[8:16], stop)
	binary.LittleEndian.PutUint32(h[24:28], ticks)
	binary.LittleEndian.PutUint32(h[28:32], ms)
}
