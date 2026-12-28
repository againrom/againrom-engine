package mapload

import (
	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// The bodies of a game's script rules. compileScriptFrom reads each rule only
// through its index here, so a rule's two bodies never sit as branches on a
// profile flag.

// A supplied roster, including an empty one, takes precedence over the map.
var recordBodies = [...]func(*alm.Map, *ScriptRefs){
	scriptprofile.RecordEndpoints: nil,
	scriptprofile.RecordLookups: func(m *alm.Map, refs *ScriptRefs) {
		if refs.Groups == nil {
			refs.Groups = make(map[uint32]bool)
			for _, u := range m.Units {
				refs.Groups[u.GroupID] = true
			}
		}
		if refs.Players == nil {
			refs.Players = make(map[uint32]bool)
			for i := range RosterSlots(m) {
				refs.Players[uint32(i+1)] = true
			}
		}
	},
}

func MapScriptRecords(m *alm.Map) ScriptRefs {
	var refs ScriptRefs
	recordBodies[scriptprofile.RecordLookups](m, &refs)
	return refs
}
func (refs *ScriptRefs) BindMapRecords(m *alm.Map, p scriptprofile.Profile) {
	if bind := recordBodies[p.Records]; refs.Records && bind != nil {
		bind(m, refs)
	}
}

func (refs ScriptRefs) MissingPlayer(v uint32) bool {
	return refs.Players != nil && !refs.Players[v]
}

func (refs ScriptRefs) MissingGroup(p scriptprofile.Profile, v uint32) bool {
	return refs.Groups != nil && !p.ReservedGroup(v) && !refs.Groups[v]
}

// BindsScriptRecords reports whether the mission looks groups and players up
// in the map or the saved records (TRIG-BIND-010, R2-ENGINE-5903).
func BindsScriptRecords(p scriptprofile.Profile) bool { return recordBodies[p.Records] != nil }

// emptyBodies reports whether a script compiles to no script at all.
var emptyBodies = [...]func(src alm.Script) bool{
	scriptprofile.EmptyCompiles: func(alm.Script) bool { return false },
	scriptprofile.EmptyNil:      func(src alm.Script) bool { return src.Empty() },
}

// unitBodies resolves a unit value.
var unitBodies = [...]func(v uint32, refs ScriptRefs) (sim.EntityID, bool){
	scriptprofile.UnitDirect: resolveUnit,
	scriptprofile.UnitByRole: resolveROM2Unit,
}

// lateBodies reports whether a value is a late reference.
var lateBodies = [...]func(p scriptprofile.Profile, t, v uint32) bool{
	scriptprofile.LateKept: func(scriptprofile.Profile, uint32, uint32) bool { return false },
	scriptprofile.LateReferences: func(p scriptprofile.Profile, t, v uint32) bool {
		return (t == typeGroup || t == typePlayer || t == typeUnit) && v >= p.LateLow && v <= p.LateHigh
	},
}

// onceBodies reports whether a pair of two nonzero ids keeps its trigger's
// fire-once flag, by whether each id names a built condition.
var onceBodies = [...]func(left, right bool) bool{
	scriptprofile.OnceOnWrittenPair:  func(bool, bool) bool { return true },
	scriptprofile.OnceOnCompletePair: func(left, right bool) bool { return left && right },
}
