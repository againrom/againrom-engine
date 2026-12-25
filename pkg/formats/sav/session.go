package sav

import "fmt"

// SessionState is the supported continuity subset of the original mission
// session block. TRIG-SAVE-008 (corrected) states the world-half session
// block is restored before the map trigger programme is rebuilt, and
// MISSION-SLOT-008 states the rebuild presets only the 0x10002 constant arm;
// a check-owned slot is not overwritten there, and is instead recomputed on
// that check's own next pass — so Registers rides beside the rest here, and
// a consumer that restores it before that rebuild reproduces the original
// for every slot class (docs/story/1101_1200/1130/story.md). RawHead is a
// performance timer (SAV-1868) and RawMid has no known meaning
// (SAV-SESS-031); both are carried and never interpreted.
//
// Every slice and array is detached from File.Body. A caller may validate,
// retain or mutate them without changing the decoded save.
type SessionState struct {
	// The world-head pair precedes the session block. Preserve both words;
	// signed phase interpretation belongs to the simulation, not this reader.
	SubTick, FullTick uint32
	Registers         [triggerResultCount]int32
	// WideRegisters holds the result slots past the first hundred when the
	// profile's session block carries them (R2-SESSION-019), else nil.
	WideRegisters  []int32
	TriggerLatches []byte
	RawHead        [rawHeadLen]byte
	RawMid         [rawMidLen]byte
	Diplomacy      []byte
	DiplomacyOwner uint32
	FlagA48        uint8
	FlagA49        uint8
	ValueA4C       uint32
	Won, Lost      uint32
	ValueB3B0      uint32
	// Unheld counts the nonzero result slots past the hundred Registers
	// hold. Only the second game's block has such slots (DIV-4170).
	Unheld int
}

// SessionState returns the hundred trigger result registers, the thousand
// trigger latches, the two opaque raw regions and the complete diplomacy
// matrix, side by side of the save's profile (50 or 70), from a mid-mission
// save.
//
// The values are read through TriggerResult, TriggerLatch, RawHead, RawMid
// and Diplomacy rather than by taking a second raw view over the session
// block. Those accessors are the package's already witnessed format
// boundary; this method only groups their complete populations into one
// transactional handoff.
func (f *File) SessionState() (SessionState, error) {
	if f == nil || f.World == nil {
		return SessionState{}, fmt.Errorf("sav: this save has no world session")
	}
	if off := f.World.SessionOff; off < 0 || off > len(f.Body) || len(f.Body)-off < f.profile().sessionLen {
		return SessionState{}, fmt.Errorf("sav: truncated world session")
	}
	out := SessionState{
		SubTick:        f.Head.CounterA,
		FullTick:       f.Head.CounterB,
		TriggerLatches: make([]byte, triggerLatchCount),
	}
	var err error
	if out.Won, out.Lost, err = f.Counters(); err != nil {
		return SessionState{}, err
	}
	for i := range out.Registers {
		v, err := f.TriggerResult(i)
		if err != nil {
			return SessionState{}, err
		}
		out.Registers[i] = v
	}
	l := f.layout()
	if n := l.resultCount - len(out.Registers); n > 0 {
		out.WideRegisters = make([]int32, n)
		for i := 0; i < n; i++ {
			v, err := f.TriggerResult(len(out.Registers) + i)
			if err != nil {
				return SessionState{}, err
			}
			out.WideRegisters[i] = v
			if v != 0 {
				out.Unheld++
			}
		}
	}
	if out.RawHead, err = f.RawHead(); err != nil {
		return SessionState{}, err
	}
	if out.RawMid, err = f.RawMid(); err != nil {
		return SessionState{}, err
	}
	for i := range out.TriggerLatches {
		v, err := f.TriggerLatch(i)
		if err != nil {
			return SessionState{}, err
		}
		out.TriggerLatches[i] = v
	}
	// The matrix is the profile's whole side squared, row-major.
	out.Diplomacy = make([]byte, l.diplomacySide*l.diplomacySide)
	for from := 0; from < l.diplomacySide; from++ {
		for to := 0; to < l.diplomacySide; to++ {
			v, err := f.Diplomacy(from, to)
			if err != nil {
				return SessionState{}, err
			}
			out.Diplomacy[from*l.diplomacySide+to] = v
		}
	}
	off := f.World.SessionOff
	out.DiplomacyOwner = u32(f.Body, off+l.diplomacy-4)
	out.FlagA48 = f.Body[off+l.won-6]
	out.FlagA49 = f.Body[off+l.won-5]
	out.ValueA4C = u32(f.Body, off+l.won-4)
	out.ValueB3B0 = u32(f.Body, off+l.won+4)
	return out, nil
}
