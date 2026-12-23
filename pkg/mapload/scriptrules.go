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

// BindsScriptRecords reports whether the mission looks groups and players up
// in the map or the saved records (DIV-6884).
func BindsScriptRecords(p scriptprofile.Profile) bool { return recordBodies[p.Records] != nil }

// emptyBodies reports whether a script compiles to no script at all.
var emptyBodies = [...]func(src alm.Script) bool{
	scriptprofile.EmptyCompiles: func(alm.Script) bool { return false },
	scriptprofile.EmptyNil:      func(src alm.Script) bool { return src.Empty() },
}

// omittedAsBuildTime reports whether an omitted action counts as a build-time
// record.
var omittedAsBuildTime = [...]bool{
	scriptprofile.OmittedUnbuilt:   false,
	scriptprofile.OmittedBuildTime: true,
}

// unitBodies resolves a unit value.
var unitBodies = [...]func(v uint32, refs ScriptRefs) (sim.EntityID, bool){
	scriptprofile.UnitDirect: resolveUnit,
	scriptprofile.UnitByRole: resolveROM2Unit,
}

// absentRoleDrops reports whether a check naming an absent party member drops
// the triggers that ask it.
var absentRoleDrops = [...]bool{
	scriptprofile.AbsentRoleRegisterZero: false,
	scriptprofile.AbsentRoleDropsTrigger: true,
}

// lateBodies reports whether a value is a late reference.
var lateBodies = [...]func(p scriptprofile.Profile, t, v uint32) bool{
	scriptprofile.LateKept: func(scriptprofile.Profile, uint32, uint32) bool { return false },
	scriptprofile.LateReferences: func(p scriptprofile.Profile, t, v uint32) bool {
		return (t == typeGroup || t == typePlayer || t == typeUnit) && v >= p.LateLow && v <= p.LateHigh
	},
}

// onceBody stores a trigger's fire-once flag: whether every trigger keeps it
// before its pairs are read, and whether a complete mapped pair keeps it.
type onceBody struct {
	everyTrigger bool
	completePair bool
}

var onceBodies = [...]onceBody{
	scriptprofile.OnceEveryTrigger:   {everyTrigger: true},
	scriptprofile.OnceOnCompletePair: {completePair: true},
}
