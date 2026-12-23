package game

import "againrom/pkg/formats/sav"

// traceFlags are the two trace switches of a campaign, turn (Alt+D) and
// script (Alt+T). The original holds them outside the mission: a mission end
// keeps them, SAVE writes them and LOAD puts them back (SESS-235, TRIG-216,
// R2-ENGINE-3244).
type traceFlags [2]bool

func savedTraceFlags(t sav.TrailerBody) traceFlags {
	return traceFlags{t.TurnTracing != 0, t.ScriptTracing != 0}
}

// write puts the flags in the document's trailer. A dword that already says
// the same stays as it is.
func (f traceFlags) write(doc *sav.DocumentData) {
	for i, on := range f {
		if on == (doc.Trailer[i] != 0) {
			continue
		}
		doc.Trailer[i] = 0
		if on {
			doc.Trailer[i] = 1
		}
	}
}

func (mw *mapWorld) traceFlags() traceFlags {
	return traceFlags{mw.cheats.turnTrace, mw.cheats.scriptTrace}
}

func (mw *mapWorld) setTraceFlags(f traceFlags) {
	mw.cheats.turnTrace, mw.cheats.scriptTrace = f[0], f[1]
}

// traceFlags are the flags the next mission of the campaign opens with.
func (t *Town) traceFlags() traceFlags {
	if t == nil {
		return traceFlags{}
	}
	return t.trace
}
