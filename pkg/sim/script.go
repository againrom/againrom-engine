package sim

// Mission scripts evaluate checks into registers, then execute passing triggers
// in stored order. The dialect selects opcode support and outcome semantics.
// Unsupported checks make dependent triggers inert so an unwritten register
// cannot satisfy an authored comparison against zero.

import (
	"fmt"
	"slices"
	"sort"

	"againrom/pkg/intmath"
	"againrom/pkg/scriptprofile"
)

// The two fixed arrays and their caps, which are CUSTOMISATION LIMITS and are
// written here rather than smoothed away. The original allocates exactly these
// two and its own serializer states both lengths again; the shipped corpus's
// maxima are 64 checks and 37 triggers, so both caps have room in them.
//
// The original BOUNDS-CHECKS NEITHER, so a map with more than 100 checks
// overwrites the latch array and one with more than 1000 triggers runs off the
// end of it. That overrun is NOT reproduced — see registerAt and the two writers
// below, which refuse an out-of-range subscript instead. It is the one place
// this file knowingly parts company with what it reconstructs, and it parts
// company only where the original's own behaviour is undefined.
const (
	scriptRegisters = scriptprofile.FirstRegisters // signed int result slots, one per compiled check
	scriptLatches   = scriptprofile.Latches        // fire-once latch bytes, one per trigger position
)

// sessionRawHeadLen and sessionRawMidLen are the two session-block spans
// SAV-SESS-031 locates: 48 bytes at block offset 1400, a performance timer
// (SAV-1868), and 400 at 1448 with no known meaning (pkg/formats/sav's own
// rawHeadLen/rawMidLen, restated here since pkg/sim does not import a format
// decoder). A loaded save's are carried byte for byte.
const (
	sessionRawHeadLen = 48
	sessionRawMidLen  = 400
)

// Check opcodes both games run. The second game's own are declared in
// rom2script.go.
// ScriptCheckConstant initializes a register during compilation.
const (
	ScriptCheckGroupCount       int32 = 1       // how many living units the named group still has
	ScriptCheckInBox            int32 = 2       // 1 iff the unit's cell is inside (p0,p1)..(p2,p3)
	ScriptCheckWithin           int32 = 3       // 1 iff distance(unit, (p0,p1)) <= p2
	ScriptCheckHealth           int32 = 4       // the unit's current health, gated on p0 == 6 (1033 B1, TRIG-CHECK-051)
	ScriptCheckAlive            int32 = 5       // 0 iff the unit is dead, else 1
	ScriptCheckUnitDistance     int32 = 6       // distance(unitA, unitB) & 0xff; 0xff if either is dead
	ScriptCheckDistance         int32 = 7       // distance(unit, (p0,p1)) & 0xff
	ScriptCheckPopulation       int32 = 8       // how many living units the named player has
	ScriptCheckTargetID         int32 = 9       // the authored map id of the unit this one is pursuing, else 0
	ScriptCheckRelation         int32 = 10      // relation[first player][second player] & 3; names no unit
	ScriptCheckDead11           int32 = 11      // a DEAD ARM: dispatched, writes no register
	ScriptCheckItemTestAlias    int32 = 12      // byte-identical alias of check 17 (TRIG-ITEMTEST-040)
	ScriptCheckDead13           int32 = 13      // a DEAD ARM: dispatched, writes no register
	ScriptCheckSackAt           int32 = 14      // 1 iff a ground sack occupies (p0&0xff, p1&0xff); names no unit
	ScriptCheckNearest          int32 = 15      // least distance(unit, (p0,p1)) over the player's living units & 0xff; 0xff if none
	ScriptCheckItemDistance     int32 = 16      // distance(unit, (p0,p1)) & 0xff if the unit's container holds the named item, else 0xff (1033 B2, TRIG-CHECK-052)
	ScriptCheckItemTest         int32 = 17      // 1 iff the unit's container holds the named item code, else 0
	ScriptCheckVIP              int32 = 18      // writes NO register; a unit that reached teardown increments the lose counter
	ScriptCheckVariable         int32 = 19      // register = register[p0]
	ScriptCheckPlayerStructures int32 = 20      // how many structures the player owns with a positive Field42
	ScriptCheckStructField      int32 = 21      // the referenced structure's Field42, sign-extended; names no unit (1033 B3, TRIG-CHECK-053)
	ScriptCheckCellObject       int32 = 22      // moves the ground unit of cell p1*256+p0 to (low8 p2, low8 p3); 1 on a hit, else 0
	ScriptCheckConstant         int32 = 0x10002 // build-time preset; never dispatched

	// ScriptCheckHealthBelow is Againrom's own condition (DIV-4009): 1 iff
	// the unit's current health is below p0, else 0. ROM1 has no such arm.
	ScriptCheckHealthBelow int32 = 0x4101
)

// The instant opcodes this build runs, out of a 34-arm table.
//
// The two HAND-OVER arms are one arm twice over: both take a player as their
// second parameter and differ only in what they name first. Neither reads
// anything — they are the only writers of an entity's owner in this package —
// and implementing them ARMS NO TRIGGER, because inertness is derived from
// unimplemented CHECKS and this adds none.
const (
	// ScriptInstantCounter is action 1: it adds 1 to the game's counter
	// register, 90 in the first game and 902 in the second.
	ScriptInstantCounter int32 = 1

	// ScriptInstantMessage names event text in Args[0]. ROM1 presentation reads
	// latch metadata; ROM2 reports each execution without changing world state.
	ScriptInstantMessage int32 = 2

	ScriptInstantSetVariable int32 = 3  // register[p0] = p1
	ScriptInstantWin         int32 = 4  // the win counter
	ScriptInstantLose        int32 = 5  // the lose counter
	ScriptInstantIncVariable int32 = 8  // register[p0]++
	ScriptInstantRelation    int32 = 10 // relation[p0][p1] = (relation[p0][p1] &^ 3) + p2; one direction
	ScriptInstantGiveUnit    int32 = 19 // the named unit's owner = the named player
	ScriptInstantGiveGroup   int32 = 22 // every member of the named group, likewise
	ScriptInstantGiveMoney   int32 = 23 // add the signed argument to the player purse

	// ScriptInstantMoveItem is action 11: one unit of an item leaves Unit's
	// bag and joins Unit2's.
	ScriptInstantMoveItem int32 = 11

	// ScriptInstantRelocateUnit is action 27: Unit moves to (low8 p0, low8 p1)
	// and an accepted move stands it down; a computer unit then takes Guard.
	ScriptInstantRelocateUnit int32 = 27

	// ScriptInstantOutpostCountdown is action 31: every Outpost of the group
	// takes the countdown.
	ScriptInstantOutpostCountdown int32 = 31

	// ScriptInstantGiveAll is opcode 28, Give All: it moves the WHOLE of Unit's
	// container onto Unit2's and leaves Unit's empty. UNLIKE THE TWO HAND-OVER
	// ARMS ABOVE it writes no owner — it is the one arm in the whole
	// vocabulary that needs a SECOND unit reference rather than a player, which
	// is the whole reason ScriptInstant grew one. It touches neither entity's
	// equipment, gold, position, group, state or tick, and implementing it ARMS
	// NO TRIGGER, on the two arms above's own ground: inertness is derived from
	// unimplemented CHECKS and this adds none.
	ScriptInstantGiveAll int32 = 28

	// The two ITEM arms. Each names one unit and one item code and writes that
	// unit's own CONTAINER — never its twelve worn places, which are
	// different state.
	//
	// 12 CREATES: it makes one unit of the code out of nothing and adds it.
	// 13 TAKES ONE UNIT AWAY and destroys it: an element at a count of 1
	// disappears, an element above 1 loses one from its count and keeps its
	// place. Neither is a transfer — opcode 11 is.
	//
	// The pair is the map's own way of handing out a quest item and consuming
	// it at its destination. Implementing them ARMS NO TRIGGER, on the
	// hand-over arms' own ground: inertness is derived from unimplemented
	// CHECKS, and the check that reads an inventory — opcode 17 — is not
	// added here.
	ScriptInstantAddItem  int32 = 12
	ScriptInstantTakeItem int32 = 13

	// THE FIVE MAP-PRESENCE ARMS. They are the script's power to take a unit
	// off the map and put it back, and the state they move is one bit per
	// entity — see Entity.OffMap (world.go) for what the bit is and
	// presence.go for the two arms themselves.
	//
	// 16 REMOVES ONE UNIT and 17 RETURNS IT to the cell it never stopped
	// carrying. 32 and 33 are those two arms applied to every member of a
	// group, which is exactly what the original does: the two group arms are
	// one 24-instruction body twice over, differing only in which helper they
	// call (`TRIG-MAPGROUP-043`). 18 is a removal and a placement of a
	// SECOND unit at the first's cell — the shipped parameter names read
	// "Unit's true form" and "Unit's polymorphed form".
	//
	// IMPLEMENTING THEM ARMS NO TRIGGER, on the hand-over arms' own ground:
	// inertness is derived from unimplemented CHECKS and this adds none.
	ScriptInstantTakeOffMap  int32 = 16
	ScriptInstantReturnToMap int32 = 17
	ScriptInstantSwapOnMap   int32 = 18
	ScriptInstantGroupOffMap int32 = 32
	ScriptInstantGroupOnMap  int32 = 33

	// ScriptInstantGroupOrder is the group command: a SECOND DISPATCH on the
	// node's own first plain parameter (Args[0]), which names one of eleven
	// catalogue literals. Ten act here: the nine shipped values 1, 2, 3, 4, 5,
	// 10, 11, 14 and 15, plus command17 (1148). Catalogue literal18 is inert in
	// both. Every other value changes nothing. Patrol is unlike the five direct
	// group-order siblings: it does not set one of the five group orders at
	// all, it clears the group's own order to 0 and hands each member to the
	// per-actor layer instead (actor.go). The group named is carried on the
	// compiled record's own Group/HasGroup, never Args: a node naming no group
	// changes nothing either.
	ScriptInstantGroupOrder int32 = 6

	// THE THREE SPELL ARMS. 21 and 24 build a TEMPORARY CASTER — one
	// constructor with exactly two callers, and they are the two — and 29
	// re-times an area effect standing on a cell. 21 aims at a cell and 24 at a
	// unit; the two states the decoded machine calls 0xe and 0xd are this
	// build's HasTarget (scriptcast.go).
	//
	// 29's subject is what 21 leaves behind: every shipped instant-29 node
	// names a cell a shipped instant-21 node cast at, on the same map, and
	// matches on that cast's own spell id (`TRIG-CELLEFFECT-045`).
	//
	// IMPLEMENTING THEM ARMS NO TRIGGER, on the hand-over arms' own ground:
	// inertness is derived from unimplemented CHECKS and this adds none.
	ScriptInstantCastAtCell    int32 = 21
	ScriptInstantCastAtUnit    int32 = 24
	ScriptInstantCellEffectAge int32 = 29
)

// THE LAST FIVE INSTANTS. Together with the group sub-commands above, they
// complete the runtime operation vocabulary reachable from shipped triggers.
// Instant 20 and group sub-command 1 are authored but trigger-unreachable;
// group sub-command17 is implemented but absent from the measured shipped
// maps (AI-GROUPCMD-020).
const (
	// ScriptInstantFormation is opcode 7, which the shipped
	// `Description Instants.ini` names `Set formation`
	// (`AI-FORM-037`): the named player's formation mode becomes `(u8)p0`,
	// raw and unremapped. The campaign authors ONE node, on map 110, and
	// under `TRIG-PARAM-030`'s slot rule its `p0` is 0 — never in formation
	// — beside the author's own label, "brigands dont use formations".
	ScriptInstantFormation int32 = 7

	// ScriptInstantDropAll is opcode 20, Drop all (`TRIG-DROPALL-024`): the
	// unit's whole container goes to the ground AT THE UNIT'S OWN CELL,
	// merging into a sack already standing there, and the unit is re-seated
	// with a fresh empty one. The node carries no coordinate.
	ScriptInstantDropAll int32 = 20

	// ScriptInstantCellTail is opcode 25 (`TRIG-CELLTAIL-035`): six bytes
	// onto the addressed cell's own record. See celltail.go.
	ScriptInstantCellTail int32 = 25

	// ScriptInstantUnitEffectAge is opcode 30 (TRIG-EFFECTTIME-034,
	// TRIG-EFFECTDOMAIN-142): attached effects whose zero-extended id byte
	// equals full-dword p0 receive (u16)p1 as their remaining duration.
	ScriptInstantUnitEffectAge int32 = 30

	// ScriptInstantProperty is opcode 34 (`TRIG-PROPERTY-036`): a word-wide
	// property setter selected by `p0`. Three selectors store, every other
	// value stores nothing, and all paths then notify — which writes no
	// simulation state and so is nothing this build has to do.
	ScriptInstantProperty int32 = 34

	// ScriptInstantStructField is opcode 26 (1033 B3, `TRIG-CHECK-053`): the
	// referenced structure's Field42 becomes the low 16 bits of p0,
	// unconditionally — the setter half of check opcode 21's getter, over the
	// same field.
	ScriptInstantStructField int32 = 26

	// ScriptInstantUndying is Againrom's own action (DIV-4009): p0 = 1 sets
	// the unit's undying state, p0 = 0 clears it. ROM1 has no such arm.
	ScriptInstantUndying int32 = 0x4100
)

// The three PROPERTY SELECTORS instant 34 defines. They are the arm's own three
// immediates and not an enumeration this build invented; a selector outside them
// reaches no store at all, which is the arm's own fall-through.
const (
	propertyHealth     int32 = 6
	propertyDefence    int32 = 15
	propertyAbsorption int32 = 16
)

// scriptCheckSupported and scriptInstantSupported are the two tables that decide
// what this build can evaluate. They are the ONLY place either answer is given,
// so the compile-time report and the runtime dispatch cannot come to disagree
// about which arms exist — a switch with a silent default is exactly how an
// unimplemented arm becomes an evaluated-false one. An operation only the
// extended record runs is answered by its row of scriptprofile.ExtendedOps.
func scriptCheckSupported(op int32) bool {
	switch op {
	case ScriptCheckGroupCount,
		ScriptCheckInBox, ScriptCheckWithin, ScriptCheckHealth, ScriptCheckAlive,
		ScriptCheckUnitDistance, ScriptCheckDistance, ScriptCheckPopulation,
		ScriptCheckTargetID,
		ScriptCheckRelation, ScriptCheckDead11, ScriptCheckItemTestAlias, ScriptCheckDead13,
		ScriptCheckSackAt, ScriptCheckNearest, ScriptCheckItemDistance, ScriptCheckItemTest,
		ScriptCheckVIP,
		ScriptCheckVariable, ScriptCheckStructField, ScriptCheckConstant,
		ScriptCheckPlayerStructures, ScriptCheckCellObject,
		ScriptCheckHealthBelow:
		return true
	}
	return scriptprofile.ExtendedRuns(true, uint32(op), false)
}

// scriptInstantSupported takes the WHOLE instant, not the bare opcode:
// opcode 6 is a second dispatch, so whether this build runs a given node is
// a property of (Op, Args[0]) and not of Op alone. Every other opcode's
// answer is unchanged and reads only Op, exactly as before.
func scriptInstantSupported(in ScriptInstant) bool {
	switch in.Op {
	case ScriptInstantCounter,
		ScriptInstantMessage,
		ScriptInstantSetVariable, ScriptInstantWin, ScriptInstantLose,
		ScriptInstantIncVariable, ScriptInstantRelation, ScriptInstantGiveUnit,
		ScriptInstantGiveGroup, ScriptInstantGiveMoney, ScriptInstantGiveAll,
		ScriptInstantAddItem, ScriptInstantTakeItem, ScriptInstantMoveItem,
		ScriptInstantTakeOffMap, ScriptInstantReturnToMap, ScriptInstantSwapOnMap,
		ScriptInstantGroupOffMap, ScriptInstantGroupOnMap,
		ScriptInstantCastAtCell, ScriptInstantCastAtUnit, ScriptInstantCellEffectAge,
		ScriptInstantFormation, ScriptInstantDropAll, ScriptInstantCellTail,
		ScriptInstantUnitEffectAge, ScriptInstantProperty, ScriptInstantStructField,
		ScriptInstantUndying, ScriptInstantObjective,
		ScriptInstantRelocateUnit, ScriptInstantOutpostCountdown:
		return true
	case ScriptInstantGroupOrder:
		return groupOrderSupported(in.Args[0])
	}
	return scriptprofile.ExtendedRuns(false, uint32(in.Op), false)
}

// groupOrderSupported is opcode 6's own sub-table (SC-2, 1148): true for the
// ten runtime handlers. Catalogue18 is inert in the first game; the second
// game's profile adds it (groupRouteProfile.runsGroupOrder). Values outside
// the catalogue are unsupported too.
//
// THIS TABLE AND cmdGroupOrder's OWN SWITCH CHANGE TOGETHER: one table and one
// dispatch, so a compile-time support report cannot claim an arm the runtime
// switch does not carry.
func groupOrderSupported(sub int32) bool {
	switch sub {
	case int32(orderGuard), int32(orderSwarm), int32(orderStandGround),
		int32(orderMove), int32(orderSwarm2), subCommandPatrol,
		subCommandAttack, subCommandDefend, subCommandFollow, int32(orderRoam):
		return true
	}
	return false
}

// subCommandPatrol is opcode 6's sub-command 14, Patrol. It is named
// separately from the five orderXxx constants beside it rather than reusing
// one of them, because it is not one of them: every one of the five writes
// its OWN number onto the group record as the order the group is now under,
// where Patrol writes 0 (orderNone) instead — the one sub-command whose
// own number is not the order it leaves behind.
const subCommandPatrol int32 = 14

// subCommandDwell is opcode 6's sub-command 18, the area defence: inert in the
// first game (AI-830), the Guard setter at programme 18 in the second
// (R2-ENGINE-1893).
const subCommandDwell int32 = 18

// subCommandAttack, subCommandDefend and subCommandFollow are opcode 6's
// last three arms. They are named separately from the five orderXxx
// constants for subCommandPatrol's own reason and a second one: none of the
// three writes its own number onto the group record as the order the group
// is under — all three set the group's order to none — and none of them
// is a group order at all in the sense the other five are. What they write
// is PER MEMBER.
//
// `AI-SCRIPTATTACK-120` reads 10, `AI-FOLLOWSET-116` and `TRIG-GRPARM-047` read
// 11 and 15, and 11 and 15 are one body in the original emitted twice, differing
// in three bytes of which one is the state immediate.
const (
	subCommandAttack int32 = 10
	subCommandDefend int32 = 11
	subCommandFollow int32 = 15
)

// scriptCheckHealthGate is check opcode 4's own gate value (1033 B1,
// `TRIG-CHECK-051`): a call-site literal in the original, not a stored field,
// so raising it changes no shipped file (`TRIG-CHECK-054`).
const scriptCheckHealthGate int32 = 6

// scriptParams is how many plain integer parameters a node carries. It is the
// record's own width and not a convenience: parameters are stored BY SLOT, so
// the tenth may be used while the fourth is not.
const scriptParams = 10

// ScriptCheck is one compiled check: what to measure, which register to write it
// into, and the entities the measurement reads.
//
// Register is the check's OWN subscript, assigned once at compile time, and a
// check writes it once per pass and writes nothing else. Two checks never share
// one — that is refused when the script is built.
//
// Unit and Unit2 are ALREADY RESOLVED and are entity ids, not the ids the map
// wrote. Resolving them is the binder's job one tier up, and it has to be:
// a reference may name a placed record, a hero ordinal resolved against the live
// party, or an entry in a static name table, and only the tier that assembled
// the world knows which entity any of the three became. HasUnit and HasUnit2
// say whether the reference resolved at all, because entity id zero is a real
// entity and no id value is free to mean "none".
//
// A check whose reference did not resolve measures nothing and writes no
// register — the same treatment an unimplemented arm gets, and for the same
// reason.
//
// Group and HasGroup are a THIRD reference and are not one of the two above.
// A group parameter names one id space and not three, so it needs no resolving —
// it is the placed record's own word, carried across as it stands — but it does
// need a presence flag of its own, because group zero is a real group and no id
// value is free to mean "none". It is carried separately from Args for the
// reason the unit references are: the plain parameters are packed in encounter
// order, and admitting a group into that packing would move the parameters of
// every OTHER node that carries one, arms this build does not evaluate included.
//
// Player and Player2 are a FOURTH and FIFTH reference — check opcode 10 is
// the one arm of the vocabulary that names two players at once, so the
// record carries a pair on the same terms Unit and Unit2 already do. Like
// Group, and unlike Unit, a player is CARRIED rather than resolved: a
// Target_Player value names exactly one thing, the same 1-based roster slot
// space a placed record's own owner field is in, so there is nothing to look
// it up in and nothing that can fail. They join neither Args nor Group: the
// plain parameters are packed in encounter order, and admitting a reference
// into that packing would move the parameters of every OTHER node that
// carries one, arms this build does not evaluate included. Item and HasItem
// are the check record's item reference. They are ScriptInstant's own sixth
// reference, carried on that field's own terms and for the reasons its doc
// already gives: a packed uint16 item code, carried and not resolved,
// converted from the map file's Target_Item by the loader rather than by
// this package, with a presence flag of its own so that one reference slot
// on this record does not read differently from every other one.
//
// The check record needed one because check opcode 17 reads one. That arm takes
// the item code out of the compiled record and the container off the named unit
// (`TRIG-ITEMTEST-040`), and until this field existed pkg/mapload decoded the
// reference for a check node and then dropped it while building the record.
// bindParams already produced the value; the check builder did not carry it.
//
// The 23 shipped check-17 nodes all bind exactly [0:Unit t=4][1:Item t=8] AS
// THE MAP FILES AUTHOR THEM, so every one of them names both references when
// the script is compiled from the map.
//
// THAT IS A STATEMENT ABOUT THE MAP FILES AND NOT ABOUT EVERY WORLD (1032
// return 1, D). A world resumed from a save written before byte-form version 57
// carries checks whose reference was zero-filled by the upgrade, because the
// field did not exist in that form. pkg/game restores them from the mission it
// started (`sim.RestoreCheckItemRefs`), and a resume whose started
// mission compiles a different script keeps them unbound.
//
// Structure and HasStructure are the check record's SEVENTH reference (1033
// B3, `TRIG-CHECK-053`), on the item reference's own terms: check opcode 21
// is the one arm of the whole vocabulary that names a structure, and the
// field is what pkg/mapload's structure reference bindParams resolves goes
// into. It joins neither Args nor any of the other six references, for the
// packing reason every one of them already gives.
type ScriptCheck struct {
	Op           int32
	Register     int32
	Args         [scriptParams]int32
	Unit         EntityID
	Unit2        EntityID
	HasUnit      bool
	HasUnit2     bool
	Group        uint32
	HasGroup     bool
	Player       uint32
	Player2      uint32
	HasPlayer    bool
	HasPlayer2   bool
	Item         uint16
	HasItem      bool
	Structure    StructureID
	HasStructure bool
	// Late marks a second-game check that names a late reference
	// (8000..9999 under a group, player or unit parameter): the check pass
	// skips it without dispatching (R2-ENGINE-1697).
	Late bool `json:",omitempty"`
}

// ScriptInstant is one compiled instant: an opcode, its ten plain parameters, and
// the four references it may name.
//
// Unit, Group and Player are the same three shapes ScriptCheck carries and they
// are carried on the same terms. Unit is ALREADY RESOLVED — an entity id, through
// the same three identifier bands and the same caller-supplied table a check's
// unit reference goes through, because only the tier that assembled the world
// knows which entity a placed record, a hero ordinal or a name-table entry became.
// Group and Player are CARRIED, not resolved: each names exactly one id space, so
// there is nothing to look either up in and nothing that can fail.
//
// Unit2 and HasUnit2 are a FOURTH reference, on exactly the terms
// ScriptCheck's own Unit/Unit2 pair already stands on: opcode 28 is the one
// arm of the whole vocabulary that names two units, and until this field
// existed the record had nowhere to put the second one — it compiled with
// the giver bound and the receiver dropped. It is ALREADY RESOLVED the same
// way Unit is, through the same bands and the same table, because it is the
// binder's own second unit parameter and not a second kind of reference.
//
// EACH HAS ITS OWN PRESENCE FLAG, and none of the four can do without one: entity
// id zero is a real entity, group zero is a real group, and while roster slot zero
// names nobody the flag is what separates "the node named no player" from "the node
// named slot zero" — the arms answer those two differently.
//
// THEY DO NOT JOIN Args, and that is the point of carrying them separately
// rather than a matter of taste. The binder packs plain parameters in
// ENCOUNTER ORDER, so admitting a unit, group or player into that packing
// would shift the parameters of every other node carrying one — including
// the arms this build does not run, whose compiled records would change
// under it with nothing watching. Beside the plain parameters, they move
// nothing. Item and HasItem are a SIXTH reference. It is CARRIED, like the
// group and the player and unlike the two units, and it is already a PACKED
// ITEM CODE — the same kind of value a container element holds, not the
// map file's own Target_Item value. The map loader does that conversion,
// because how a map file spells a reference is its business and this package
// holds nothing about the file a world was built from.
//
// It is a uint16 because the original's field is a word and an authored item is
// a packed u16, so an arm compares a code against a container's code with no
// mask at the comparison. It has a presence flag for the reason the other five
// do: a code of zero does name nothing, and folding the flag away would make one
// reference slot on this record read differently from every other one.
//
// Structure and HasStructure are the instant record's SEVENTH reference (1033
// B3, `TRIG-CHECK-053`), the check record's own Structure field on the same
// terms: instant opcode 26 is the one action of the whole vocabulary that
// names a structure.
//
// Slot is the second game's source action slot of the node the instant was
// compiled from: the count of earlier action nodes below the build floor,
// omitted nodes included. A Pointer names its action by this slot
// (R2-ENGINE-520). The first game's instants keep 0.
type ScriptInstant struct {
	Slot         int32 `json:",omitempty"`
	Op           int32
	Args         [scriptParams]int32
	Unit         EntityID
	Unit2        EntityID
	HasUnit      bool
	HasUnit2     bool
	Group        uint32
	HasGroup     bool
	Player       uint32
	HasPlayer    bool
	Item         uint16
	HasItem      bool
	Structure    StructureID
	HasStructure bool
	// LateGroup marks a second-game action whose group parameter is a late
	// reference; it reads as group 0 and takes no argument slot.
	LateGroup bool `json:",omitempty"`
}

// ScriptPair is one of a trigger's three condition pairs: two REGISTER
// subscripts and the code that compares them.
//
// Used is what makes a pair a pair. A trigger carries three slots and the
// shipped corpus has 1263 of 1263 of them both-set or both-clear, never
// half-empty; an unused slot is not a comparison against register zero, it is no
// comparison at all, and the difference decides whether a trigger with one
// authored condition also has to satisfy two accidental ones.
//
// Group is the pair's group in an extended trigger's condition list; a
// trigger's three record pairs are all group 0.
type ScriptPair struct {
	Left  int32
	Right int32
	Cmp   int32
	Used  bool
	Group int32 `json:",omitempty"`
}

// The six comparison codes, in the order the engine's own six-entry table puts
// them. A code outside this alphabet is PERMANENTLY FALSE rather than an error:
// one shipped pair carries 0xffffffff, and what the engine does with it is take
// the out-of-range arm every pass.
const (
	ScriptCmpEQ int32 = 0
	ScriptCmpNE int32 = 1
	ScriptCmpGT int32 = 2
	ScriptCmpLT int32 = 3
	ScriptCmpGE int32 = 4
	ScriptCmpLE int32 = 5
)

// ScriptNone is the value an unused instant slot carries. A trigger has four,
// and each is used only when it names a node.
const ScriptNone int32 = -1

// ScriptTrigger is one compiled trigger: three condition pairs ANDed together,
// up to four instants to run when they all hold, and the latch that decides
// whether it may run again.
//
// Once and Latch are the fire-once mechanism. Latch is the trigger's position in
// the MAP'S OWN trigger array, not its position in this compiled slice: the
// engine indexes the latch array by the former, and a map whose triggers were
// not all built would otherwise re-use another trigger's latch.
//
// Inert is DERIVED, not authored: it is set when the trigger reads a register no
// arm of this build writes. An inert trigger is skipped whole — it is not
// evaluated, its latch is not touched, and it can never fire. That is the
// loudness rule stated as behaviour rather than as a report.
//
// Conditions and Actions are an extended trigger's (DIV-4600, DIV-4601): its
// conditions in OR-ed groups and its instant subscripts in order, the record
// slots left unused. An original trigger leaves both empty; its used pairs
// are the one group 0.
type ScriptTrigger struct {
	Pairs      [scriptprofile.RecordPairs]ScriptPair
	Instants   [scriptprofile.RecordActions]int32
	Once       bool
	Latch      int32
	Inert      bool
	Conditions []ScriptPair `json:",omitempty"`
	Actions    []int32      `json:",omitempty"`
}

// Equal reports whether t and u are the same trigger, lists included.
func (t ScriptTrigger) Equal(u ScriptTrigger) bool {
	return t.Pairs == u.Pairs && t.Instants == u.Instants && t.Once == u.Once && t.Latch == u.Latch &&
		t.Inert == u.Inert && slices.Equal(t.Conditions, u.Conditions) && slices.Equal(t.Actions, u.Actions)
}

// EqualTriggers reports whether a and b hold the same triggers in order.
func EqualTriggers(a, b []ScriptTrigger) bool { return slices.EqualFunc(a, b, ScriptTrigger.Equal) }

// clone is t with lists of its own.
func (t ScriptTrigger) clone() ScriptTrigger {
	t.Conditions, t.Actions = slices.Clone(t.Conditions), slices.Clone(t.Actions)
	return t
}

// ScriptGapKind says which array a reported gap is in.
type ScriptGapKind uint8

const (
	// ScriptGapCheck is a check whose opcode this build does not evaluate.
	ScriptGapCheck ScriptGapKind = 0
	// ScriptGapInstant is an instant whose opcode this build does not run.
	ScriptGapInstant ScriptGapKind = 1
)

// ScriptGap is one arm the compiled script asks for and this build does not
// implement: which array it is in, which opcode, and where.
//
// It is the machine-readable half of the loudness rule. The behavioural half is
// ScriptTrigger.Inert and the skipped instant; this is what lets a consumer say
// so before a single tick has run.
//
// Sub is opcode 6's own second dispatch: the sub-command (Args[0]) an
// unsupported group-order node named. It is MEANINGFUL ONLY when Op ==
// ScriptInstantGroupOrder — zero and unread for every other gap, one
// opcode among 34 having a second dispatch being no reason to widen every
// other arm's report. A script authoring an implemented and an unimplemented
// sub-command reports exactly one gap, naming the unimplemented one (AC-10).
type ScriptGap struct {
	Kind  ScriptGapKind
	Op    int32
	Index int32
	Sub   int32
}

// Script is a compiled mission script: the checks, the instants and the triggers
// that bind them, with the arms this build cannot evaluate already worked out.
//
// Every field is unexported and every accessor hands back a copy, so a script
// cannot be edited after it has been validated — which is what lets the world
// that holds one rely on the invariants NewScript established.
type Script struct {
	dialect   ScriptDialect
	machine   scriptMachine
	registers int
	checks    []ScriptCheck
	instants  []ScriptInstant
	triggers  []ScriptTrigger

	gaps  []ScriptGap
	inert []int32

	// deferSlots marks the stand-in an extended script section seats while
	// it decodes the form it wraps; pendingSlots are the slots the slot
	// section there read for the program that section holds. Both are
	// empty outside a decode.
	deferSlots   bool
	pendingSlots []int32

	// leftOut is the names of the records the binder left out. Only the
	// mission start reads them; no form writes them.
	leftOut []ScriptNames
}

// ScriptNames is the units and the Group one script record names, those that
// resolved.
type ScriptNames struct {
	Unit, Unit2       EntityID
	HasUnit, HasUnit2 bool
	Group             uint32
	HasGroup          bool
}

// OfCheck is the part of a check's names that marks a Group: the first unit
// that resolved, the second only where the first did not (TRIG-277). The
// original's save of the entry into mission 10 of the second game leaves both
// units a distance check names after the hero unmarked (R2-SESSION-916). An
// action's record is visited in two blocks, each marking through one unit at
// most: +0x3c before +0x30, then +0x34 before +0x3c (AI-1410).
func (n ScriptNames) OfCheck() ScriptNames {
	n.HasUnit2 = n.HasUnit2 && !n.HasUnit
	return n
}

// markingNames gives visit the names through which each record of s marks a
// Group active at the mission start, a left-out record's too (TRIG-277). A
// group-count check marks nothing (AI-452, R2-ENGINE-044).
func (s *Script) markingNames(visit func(ScriptNames)) {
	if s == nil {
		return
	}
	for _, c := range s.checks {
		if c.Op != ScriptCheckGroupCount {
			visit(ScriptNames{Unit: c.Unit, Unit2: c.Unit2, HasUnit: c.HasUnit, HasUnit2: c.HasUnit2,
				Group: c.Group, HasGroup: c.HasGroup}.OfCheck())
		}
	}
	for _, in := range s.instants {
		visit(ScriptNames{Unit: in.Unit, Unit2: in.Unit2, HasUnit: in.HasUnit, HasUnit2: in.HasUnit2,
			Group: in.Group, HasGroup: in.HasGroup})
	}
	for _, n := range s.leftOut {
		visit(n)
	}
}

// NameLeftOut gives s the names of the records its compiler left out, for the
// activity marks they leave at the mission start (TRIG-277). A group-count
// check marks nothing (AI-452), so its caller passes none.
func (s *Script) NameLeftOut(names []ScriptNames) {
	if s != nil && len(names) != 0 {
		s.leftOut = names
	}
}

// withoutLeftOut is s as a byte form gives it back.
func (s *Script) withoutLeftOut() *Script {
	if s == nil || s.leftOut == nil {
		return s
	}
	bare := *s
	bare.leftOut = nil
	return &bare
}

func (s *Script) registerCount() int {
	if s == nil || s.registers == 0 {
		return scriptRegisters
	}
	return s.registers
}

// scriptMachine is the extended machine's shape; the zero value is the
// original's. An extended program gives each check a result slot of its own
// and keeps its variables apart from them (DIV-4602); latches is one
// past the highest latch position its triggers use.
type scriptMachine struct {
	extended    bool
	variables   int32
	latches     int32
	registerCap int
}

// NewExtendedScript compiles an extended program: the opcodes of dialect d
// on the extended machine, with variables variables. It refuses what NewScript
// refuses, measured against the extended profile, and a record slot used on
// an extended trigger.
func NewExtendedScript(d ScriptDialect, variables int32, checks []ScriptCheck, instants []ScriptInstant, triggers []ScriptTrigger) (*Script, error) {
	if variables < 0 || variables > scriptprofile.ExtendedVariables {
		return nil, fmt.Errorf("sim: an extended script holds %d variables, at most %d", variables, scriptprofile.ExtendedVariables)
	}
	if !d.Known() {
		return nil, fmt.Errorf("sim: invalid script dialect %d", d)
	}
	return newScriptOn(d, scriptMachine{extended: true, variables: variables}, checks, instants, triggers)
}

// Recompile compiles the given arrays on s's dialect and machine, as
// NewScript, NewROM2Script or NewExtendedScript compiled s.
func (s *Script) Recompile(checks []ScriptCheck, instants []ScriptInstant, triggers []ScriptTrigger) (*Script, error) {
	var m scriptMachine
	if s != nil {
		m = s.machine
	}
	return newScriptOn(s.Dialect(), m, checks, instants, triggers)
}

func (m scriptMachine) supportsCheck(op int32) bool {
	return scriptCheckSupported(op) || scriptprofile.ExtendedRuns(true, uint32(op), m.extended)
}

func (m scriptMachine) supportsInstant(in ScriptInstant) bool {
	return scriptInstantSupported(in) || scriptprofile.ExtendedRuns(false, uint32(in.Op), m.extended)
}

// Extended reports whether s runs on the extended machine.
func (s *Script) Extended() bool { return s != nil && s.machine.extended }

// Variables is the extended program's variable count, 0 for any other.
func (s *Script) Variables() int32 {
	if s == nil {
		return 0
	}
	return s.machine.variables
}

// NewScript compiles the three arrays into a script, computing which triggers
// are inert and which arms are unimplemented.
//
// It REFUSES rather than repairs, on every count that would make the arrays
// inconsistent with one another: a register subscript outside the file, two
// checks owning one register, a pair naming a register outside the file, a latch
// outside the latch array, and an instant slot naming no instant. Each is a
// state a binder can only reach by being wrong, and each would otherwise turn
// into a silent misread at evaluation time.
//
// An unimplemented opcode is NOT among the refusals. A map is entitled to author
// the whole vocabulary, and refusing the script would take the arms this build
// does implement down with the ones it does not; what the unimplemented arms get
// instead is the inert marking and the gap report.
func NewScript(checks []ScriptCheck, instants []ScriptInstant, triggers []ScriptTrigger) (*Script, error) {
	return newScript(ScriptROM1, checks, instants, triggers)
}

func newScript(dialect ScriptDialect, checks []ScriptCheck, instants []ScriptInstant, triggers []ScriptTrigger) (*Script, error) {
	return newScriptOn(dialect, scriptMachine{}, checks, instants, triggers)
}

// newScriptOn is newScript on machine m: the original's register file and
// latch array, or the extended machine's result slots, one per check, and
// its latch positions. m.latches is derived here and any value given is
// overwritten.
func newScriptOn(dialect ScriptDialect, m scriptMachine, checks []ScriptCheck, instants []ScriptInstant, triggers []ScriptTrigger) (*Script, error) {
	profile := newGameProfile(dialect)
	limits := profile.scriptLimits()
	registers, latches := limits.Registers, limits.Latches
	if m.registerCap > 0 {
		registers = m.registerCap
		m.registerCap = 0
	}
	if m.extended {
		registers, latches = len(checks), scriptprofile.Extended.Latches
		if len(triggers) > scriptprofile.Extended.Triggers {
			return nil, fmt.Errorf("sim: an extended script holds %d triggers, at most %d", len(triggers), scriptprofile.Extended.Triggers)
		}
	}
	// owner[r] is the check that writes register r, or -1. It is what decides
	// inertness, and building it is also how the "two checks, one register"
	// refusal is made.
	owner := make([]int32, registers)
	for i := range owner {
		owner[i] = ScriptNone
	}

	cp := append([]ScriptCheck(nil), checks...)
	for i := range cp {
		r := cp[i].Register
		if r < 0 || int(r) >= registers {
			return nil, fmt.Errorf("sim: script check %d owns register %d, the file has %d",
				i, r, registers)
		}
		if owner[r] != ScriptNone {
			return nil, fmt.Errorf("sim: script checks %d and %d both own register %d",
				owner[r], i, r)
		}
		owner[r] = int32(i)
	}

	ip := append([]ScriptInstant(nil), instants...)
	if err := validateAgainromNodes(cp, ip); err != nil {
		return nil, err
	}

	// poisoned[r] is a register that no arm of this build ever writes BECAUSE
	// the check that owns it is unimplemented. A register owned by NO check is
	// not poisoned: that is an authored mission variable, legitimately zero
	// until an instant writes it, and a trigger reading one is doing exactly
	// what the map asked for.
	poisoned := make([]bool, registers)
	var gaps []ScriptGap
	ops := profile.scriptOps
	for i := range cp {
		if cp[i].Late || m.supportsCheck(cp[i].Op) || ops.check[cp[i].Op].own {
			continue
		}
		gaps = append(gaps, ScriptGap{Kind: ScriptGapCheck, Op: cp[i].Op, Index: int32(i)})
		poisoned[cp[i].Register] = true
	}
	for i := range ip {
		if m.supportsInstant(ip[i]) || ops.instant[ip[i].Op].own || profile.runsGroupArm(ip[i]) {
			continue
		}
		g := ScriptGap{Kind: ScriptGapInstant, Op: ip[i].Op, Index: int32(i)}
		if ip[i].Op == ScriptInstantGroupOrder {
			g.Sub = ip[i].Args[0]
		}
		gaps = append(gaps, g)
	}

	var tp []ScriptTrigger
	if len(triggers) != 0 {
		tp = make([]ScriptTrigger, len(triggers))
	}
	var inert []int32
	m.latches = 0
	for i := range tp {
		tp[i] = triggers[i].clone()
		t := &tp[i]
		t.Inert = false
		if t.Latch < 0 || int(t.Latch) >= latches {
			return nil, fmt.Errorf("sim: script trigger %d latches at %d, the array holds %d",
				i, t.Latch, latches)
		}
		m.latches = max(m.latches, t.Latch+1)
		if err := checkTriggerLists(m, i, *t); err != nil {
			return nil, err
		}
		for k, p := range t.Pairs {
			if p.Used && p.Group != 0 {
				return nil, fmt.Errorf("sim: script trigger %d pair %d is in group %d, a record pair is in group 0", i, k, p.Group)
			}
		}
		for k, p := range t.conditions() {
			if !p.Used {
				continue
			}
			// An extended condition naming no check reads ScriptNone, which
			// holds 0 and is no register.
			low := int32(0)
			if m.extended {
				low = ScriptNone
			}
			if p.Left < low || int(p.Left) >= registers || p.Right < low || int(p.Right) >= registers {
				return nil, fmt.Errorf("sim: script trigger %d pair %d reads registers %d and %d, the file has %d",
					i, k, p.Left, p.Right, registers)
			}
			if p.Left >= 0 && poisoned[p.Left] || p.Right >= 0 && poisoned[p.Right] {
				t.Inert = true
			}
		}
		for k, s := range t.actions() {
			if s == ScriptNone && len(t.Actions) == 0 {
				continue
			}
			if s < 0 || int(s) >= len(ip) {
				return nil, fmt.Errorf("sim: script trigger %d instant slot %d names instant %d of %d",
					i, k, s, len(ip))
			}
		}
		// Inert is DERIVED here and any value the caller set is overwritten, so
		// "a trigger is inert exactly when it reads a register nothing writes"
		// is a property of this constructor rather than of whoever called it.
		if t.Inert {
			inert = append(inert, int32(i))
		}
	}

	if !m.extended {
		m.latches = 0
	}
	return &Script{dialect: dialect, machine: m, registers: registers, checks: cp, instants: ip, triggers: tp, gaps: gaps, inert: inert}, nil
}

// checkTriggerLists holds trigger i's lists to machine m: an original trigger
// has none, and an extended one uses no record slot and holds the extended
// profile's conditions and actions, its groups numbered from 0 and rising by
// at most one from each condition to the next.
func checkTriggerLists(m scriptMachine, i int, t ScriptTrigger) error {
	if !m.extended {
		if len(t.Conditions) != 0 || len(t.Actions) != 0 {
			return fmt.Errorf("sim: script trigger %d holds a condition or action list outside an extended script", i)
		}
		return nil
	}
	unused := [scriptprofile.RecordActions]int32{ScriptNone, ScriptNone, ScriptNone, ScriptNone}
	if t.Pairs != ([scriptprofile.RecordPairs]ScriptPair{}) || t.Instants != unused {
		return fmt.Errorf("sim: extended script trigger %d uses a record slot", i)
	}
	limits := scriptprofile.Extended
	if len(t.Conditions) > limits.Pairs || len(t.Actions) > limits.Actions {
		return fmt.Errorf("sim: extended script trigger %d holds %d conditions and %d actions, at most %d and %d",
			i, len(t.Conditions), len(t.Actions), limits.Pairs, limits.Actions)
	}
	group := int32(0)
	for k, p := range t.Conditions {
		if !p.Used || k == 0 && p.Group != 0 || k > 0 && p.Group != group && p.Group != group+1 {
			return fmt.Errorf("sim: extended script trigger %d condition %d is in group %d after group %d", i, k, p.Group, group)
		}
		group = p.Group
	}
	return nil
}

// conditions is the trigger's condition list: an extended trigger's own, or
// the record's three pairs, of which the used ones are group 0.
func (t *ScriptTrigger) conditions() []ScriptPair {
	if len(t.Conditions) != 0 {
		return t.Conditions
	}
	return t.Pairs[:]
}

// ConditionPairs are the comparisons the pass walks, an unused slot of the
// record included.
func (t ScriptTrigger) ConditionPairs() []ScriptPair { return t.conditions() }

// actions is the trigger's instant subscripts: an extended trigger's list, or
// the record's four slots, an unused one ScriptNone.
func (t *ScriptTrigger) actions() []int32 {
	if len(t.Actions) != 0 {
		return t.Actions
	}
	return t.Instants[:]
}

// Empty reports whether the script holds nothing at all. A world given an empty
// script and a world given none are the same world, which is why this predicate
// exists in one place rather than as three length tests.
func (s *Script) Empty() bool {
	return s == nil || (len(s.checks) == 0 && len(s.instants) == 0 && len(s.triggers) == 0)
}

// Checks, Instants and Triggers hand back copies of the compiled arrays.
func (s *Script) Checks() []ScriptCheck {
	if s == nil {
		return nil
	}
	return append([]ScriptCheck(nil), s.checks...)
}

func (s *Script) Instants() []ScriptInstant {
	if s == nil {
		return nil
	}
	return append([]ScriptInstant(nil), s.instants...)
}

func (s *Script) Triggers() []ScriptTrigger {
	if s == nil || len(s.triggers) == 0 {
		return nil
	}
	out := make([]ScriptTrigger, len(s.triggers))
	for i, t := range s.triggers {
		out[i] = t.clone()
	}
	return out
}

// Unsupported returns every arm this script asks for that this build does not
// implement, in array order: the checks first, then the instants.
//
// IT IS THE ANSWER TO "not implemented or evaluated false". An empty result says
// every arm the map authored is one this build evaluates; a non-empty one names
// each arm exactly, before anything has been advanced a single tick.
func (s *Script) Unsupported() []ScriptGap {
	if s == nil {
		return nil
	}
	return append([]ScriptGap(nil), s.gaps...)
}

// InertTriggers returns the indices of the triggers that can never fire because
// they read a register no arm of this build writes.
//
// It is the second half of the same answer and it is the half a consumer cares
// about: an unimplemented CHECK is only interesting because of the triggers it
// takes down with it, and this says which.
func (s *Script) InertTriggers() []int32 {
	if s == nil {
		return nil
	}
	return append([]int32(nil), s.inert...)
}

// Outcome is what the mission has come to, and its three values are the
// original's own: in progress, complete, failed.
type Outcome uint8

const (
	// OutcomeUndecided is the mission still running, and it is the zero value.
	OutcomeUndecided Outcome = 0
	// OutcomeWon is the mission complete.
	OutcomeWon Outcome = 1
	// OutcomeLost is the mission failed.
	OutcomeLost Outcome = 2
)

func (o Outcome) defined() bool {
	return o == OutcomeUndecided || o == OutcomeWon || o == OutcomeLost
}

// The script reads phase 6 at entry. The loss report reads phase 15 after
// the increment, eight steps later (R2-ENGINE-3832).
const (
	scriptCycle       = 16
	scriptPassPhase   = 6
	worldPassPhase    = 12 // the second game's world pass (R2-ENGINE-778)
	scriptReportPhase = 15
)

// scriptPass advances the session script counter, then evaluates every check
// and every trigger.
//
// THE ORDER IS THE CONTRACT and it is not merely convenient. Every check writes
// its register BEFORE any trigger reads one, so a trigger never compares a
// register this tick's pass has written against one it has not; and the whole
// pass runs before any entity is advanced, so a condition measures the world as
// the tick found it and not as some of the tick left it.
//
// EVERY CHECK IS EVALUATED, including one no trigger names. That is not waste:
// a check may have a side effect and no value at all — the "protect this unit"
// objective is authored as a check nothing reads, whose entire purpose is that
// it counts a loss when its unit dies.
//
// tr is the OBSERVER and is nil on an ordinary step. It is threaded rather than
// stored so that an untraced pass is the traced pass with every recorder
// returning on its first line — see scripttrace.go.
func (w *World) scriptPass(tr *ScriptTrace) { w.scriptPassObserved(tr, nil) }

func (w *World) scriptPassObserved(tr *ScriptTrace, obs *castObs) {
	s := w.script
	// SAV-650 / R2-ENGINE-1451: the profile's tick register increments before
	// both evaluators, including its wrapping int32 value.
	tickReg := int32(w.game.scriptLimits().TickRegister)
	if tickReg < scriptRegisters {
		w.registers[tickReg]++
	} else {
		w.setRegisterAt(tickReg, w.registerAt(tickReg)+1)
	}
	if w.game.sessionFields {
		w.sessionExtras.Counter++
		w.advanceSessionTimer()
	}
	if s == nil {
		return
	}
	var owners []uint32
	if w.networkSession && s.Extended() {
		owners = make([]uint32, len(s.checks))
	}
	for i := range s.checks {
		w.runCheck(s.checks[i], int32(i), tr)
		if owners != nil {
			owners[i] = w.checkPlayer(int32(i))
		}
	}
	for i := range s.triggers {
		t := s.triggers[i]
		latchBefore := w.latch(t.Latch)
		run := tr.triggerStart(w, int32(i), t)
		// An inert trigger is skipped BEFORE the latch is touched. Its recorded
		// decision names that skip; canonical latch state stays exactly as it was.
		if t.Inert {
			tr.triggerDone(w, run, ScriptTriggerInert)
			continue
		}
		if w.savedTriggerBlocked(t) {
			tr.triggerDone(w, run, ScriptTriggerInert)
			continue
		}
		// The fire-once gate: a latched one-shot is skipped whole. A trigger
		// that is not one-shot never takes this arm, which is what makes it
		// re-fire on every pass its conditions hold.
		if t.Once && w.latch(t.Latch) != 0 {
			tr.triggerDone(w, run, ScriptTriggerSpent)
			continue
		}
		w.setLatch(t.Latch, 0)
		group, holds := w.triggerHolds(t, tr, run)
		if !holds {
			tr.triggerDone(w, run, ScriptTriggerFailed)
			continue
		}
		w.setLatch(t.Latch, 1)
		w.noteTriggerTrace(obs, int32(i), t)
		w.raiseDialogues(t, group, owners)
		decision := ScriptTriggerFired
		if latchBefore != 0 {
			decision = ScriptTriggerHeld
		}
		tr.triggerDone(w, run, decision)
		// The observation stands HERE, between the hold and the first instant,
		// because an instant may write a register a later trigger reads: the
		// values a pair was compared on exist only at this point in the pass.
		firing := tr.firing(w, int32(i), t)
		for slot, k := range t.actions() {
			if k == ScriptNone {
				continue
			}
			in := s.instants[k]
			before := tr.instantStart(w)
			w.runInstantObserved(in, obs)
			tr.instantDone(w, firing, int32(slot), k, in, before)
		}
	}
}

// noteTriggerTrace reports a trigger's index, the counts of its used condition
// pairs and its actions, and its actions (R2-ENGINE-4293, R2-ENGINE-4493).
func (w *World) noteTriggerTrace(obs *castObs, index int32, t ScriptTrigger) {
	if obs == nil {
		return
	}
	n := TriggerTrace{Index: index, Unannounced: !t.Once && w.game.tracesOnceOnly}
	for _, p := range t.conditions() {
		if p.Used {
			n.Conditions++
		}
	}
	for _, k := range t.actions() {
		if k != ScriptNone {
			n.Actions++
			in := w.script.instants[k]
			n.Instants = append(n.Instants, InstantTrace{Index: k, Op: in.Op, Bad: !w.runsInstant(in)})
		}
	}
	obs.recordTriggerTrace(n)
}

// triggerHolds is the trigger's condition: its used pairs compared and ANDed,
// with SHORT-CIRCUIT — the first failing pair ends the test.
//
// THE AND OF NO PAIR IS TRUE. A trigger carrying no used pair fires on the first
// pass, which is the editor's own "always" idiom; the accumulator starting at
// true is the whole of that rule and there is no separate arm for it.
//
// THE ORIGINAL HAS NO OR. Its three pairs are one group, the whole of a
// trigger's logic. An extended trigger's conditions are OR-ed groups
// (DIV-4600): the first group that holds ends the test, and a failing
// condition ends its own group's.
func (w *World) triggerHolds(t ScriptTrigger, tr *ScriptTrace, run int) (int32, bool) {
	holds, group := true, int32(0)
	for i, p := range t.conditions() {
		if !p.Used {
			continue
		}
		if p.Group != group {
			if holds {
				return group, true
			}
			holds, group = true, p.Group
		}
		if !holds {
			continue
		}
		var left, right int32
		left, right, holds = w.pairHolds(p)
		tr.triggerPair(run, i, p, left, right, holds)
	}
	return group, holds
}

// pairHolds is the one evaluation of a condition pair: the two check results
// it names and whether its comparison holds on them. A trigger's pass and a
// dialogue reply's availability both ask it.
func (w *World) pairHolds(p ScriptPair) (left, right int32, holds bool) {
	left, right = w.checkResult(p.Left), w.checkResult(p.Right)
	return left, right, ScriptCompare(p.Cmp, left, right)
}

// ConditionHolds reports whether pair p holds on the check results as the
// last pass left them, as a trigger's pair does. A pair naming a check the
// program does not have, and any pair of a world with no program, does not
// hold.
func (w *World) ConditionHolds(p ScriptPair) bool {
	if w.script == nil {
		return false
	}
	for _, r := range [2]int32{p.Left, p.Right} {
		if r == ScriptNone && w.script.Extended() {
			continue
		}
		if r < 0 || int(r) >= len(w.script.checks) {
			return false
		}
	}
	_, _, holds := w.pairHolds(p)
	return holds
}

// runScriptInstant runs action k from a reply or a building if the program
// holds it. The acting player answers any dialogue it opens.
func (w *World) runScriptInstant(k int32, by uint32, obs *castObs) {
	if w.script == nil || k < 0 || int(k) >= len(w.script.instants) {
		return
	}
	in := w.script.instants[k]
	if w.raisesDialogue(in) {
		if !w.presentPlayer(by) {
			by = 0
		}
		w.raiseDialogue(in.Args[0], by)
	}
	w.runInstantObserved(in, obs)
}

// ScriptCompare applies one comparison code to two register values; a mod
// offer row's global condition is tested here too.
//
// A code outside the alphabet is FALSE, and that is the engine's own bound test
// rather than a defensive default: the dispatch is bounded at 5 and everything
// above it takes the failing arm. The corpus contains such a pair, so this is a
// path a shipped map reaches and not a hypothetical.
func ScriptCompare(code, a, b int32) bool {
	switch code {
	case ScriptCmpEQ:
		return a == b
	case ScriptCmpNE:
		return a != b
	case ScriptCmpGT:
		return a > b
	case ScriptCmpLT:
		return a < b
	case ScriptCmpGE:
		return a >= b
	case ScriptCmpLE:
		return a <= b
	}
	return false
}

// runCheck evaluates one check and writes its register — or writes nothing,
// which is a real outcome and not a failure.
//
// SEVERAL ARMS WRITE NO REGISTER, for distinct reasons the complete trace names. The
// constant form was preset when the world was built and must not be written
// again. The VIP arm has no value at all: its whole effect is the loss it
// counts. The group count, the population count and the nearest-unit distance
// write none when their own reference — a group or a player — is absent,
// because there is nothing to measure; that is not the same as the zero or the
// 0xff each answers when the reference resolves to an owner with nothing
// living. A DEAD ARM writes none because the arm it reproduces writes none —
// and unlike the four around it, a dead arm leaves its readers LIVE, which is
// the whole difference between reproducing one and failing to implement it. And
// an arm this build does not implement writes nothing so that the trigger
// reading it — already marked inert — cannot be told a measurement was taken.
//
// i and tr are the OBSERVER's two arguments and neither is read by an arm: i is
// the check's own subscript, carried so that a recorded silence names the check
// rather than describing it, and tr is nil on an ordinary step.
func (w *World) runCheck(c ScriptCheck, i int32, tr *ScriptTrace) {
	var before int32
	var lostBefore uint32
	if tr != nil {
		before, lostBefore = w.checkResult(c.Register), w.lost
	}
	out := checkOutcome{w: w, register: c.Register, dispatched: true, silence: ScriptSilenceNone}
	defer func() {
		tr.check(i, c, before, lostBefore, out.dispatched, out.wrote, out.silence, w)
	}()
	if c.Late {
		out.dispatched, out.silence = false, ScriptSilenceLateReference
		return
	}
	op := w.game.scriptOps.check[c.Op]
	if !op.own && !w.scriptMachine().supportsCheck(c.Op) {
		out.dispatched, out.silence = false, ScriptSilenceUnsupported
		tr.silence(i, c, ScriptSilenceUnsupported)
		return
	}
	// An arm this build does not implement has no row and writes nothing.
	// It is already in Script.Unsupported and its readers are already inert;
	// there is deliberately no default that writes a value.
	if op.arm != nil {
		op.arm(w, c, i, tr, &out)
	}
}

// sharedCheckOps are the check op bodies both games share, one row per
// opcode. A game's own rows replace them in its op table (newScriptOpTable).
var sharedCheckOps = map[int32]checkArm{
	ScriptCheckConstant: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// Preset at build time, never dispatched. Writing it here would
		// overwrite every instant that has since set the variable it is.
		out.dispatched, out.silence = false, ScriptSilenceBuildTimeConstant
	},

	ScriptCheckVIP: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// Writes NO register. A trigger comparing two of these compares two
		// registers nothing ever writes and is permanently false — which is what
		// makes a "protect this unit" objective a trigger with no action.
		e, ok := w.scriptEntity(c.Unit, c.HasUnit)
		if !ok {
			out.silence = ScriptSilenceNoUnit
			tr.silence(i, c, ScriptSilenceNoUnit)
			return
		}
		if e.ReachedTeardown() {
			w.lost++
			tr.vipLoss(i, c.Unit)
		}
		out.silence = ScriptSilenceVIPNoValue
	},

	ScriptCheckGroupCount: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// Count the resolved registry's current members until teardown.
		if !c.HasGroup {
			out.silence = ScriptSilenceNoGroup
			tr.silence(i, c, ScriptSilenceNoGroup)
			return
		}
		n := int32(0)
		groups, err := w.resolveSavedGroups(c.Group)
		if err != nil {
			out.silence = ScriptSilenceUnsupported
			tr.silence(i, c, out.silence)
			return
		}
		for _, g := range groups {
			for _, m := range g.Members {
				if k := indexOfEntity(w.entities, m.Entity); !m.Bound || k < 0 || w.scriptCountsMember(w.entities[k]) {
					n++
				}
			}
		}
		out.write(n)
	},

	ScriptCheckVariable: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// The variable read, and the reason a mission variable and a check
		// result share one array: the subscript is the AUTHORED number, not a
		// compiled one, so a map may name a register a check overwrites every
		// pass. That collision is the map's to make and is reproduced.
		out.write(w.registerAt(c.Args[0]))
	},

	ScriptCheckPlayerStructures: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// Check 20 counts the structures the named player owns whose signed
		// field +0x42 is positive (TRIG-CHECKCOUNT-132, R2-ENGINE-1452). A
		// node naming no player measures nothing and writes no register.
		if !c.HasPlayer {
			out.silence = ScriptSilenceNoUnit
			return
		}
		var n int32
		for _, st := range w.structures {
			if st.Owner == c.Player && int16(st.Field42) > 0 {
				n++
			}
		}
		out.write(n)
	},

	ScriptCheckCellObject: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// Check 22 finds the ground unit of cell p1*256+p0 and moves it to
		// (low8 p2, low8 p3), answering 1 on a hit and 0 for an empty cell
		// (TRIG-CELLRESULT-133, R2-ENGINE-1450).
		key := cellKey(c.Args[0], c.Args[1])
		x, y := int32(key&0xff), int32(key>>8)
		ground, _ := w.cellLayerOccupants(x, y)
		if len(ground) == 0 {
			out.write(0)
			return
		}
		w.moveScriptedUnit(ground[0], c.Args[2]&0xff, c.Args[3]&0xff, nil)
		out.write(1)
	},

	scriptprofile.ReadGlobalOp: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) { // DIV-5108: 0 for a global the World does not hold
		out.write(w.globalAt(c.Args[0]))
	},

	scriptprofile.RegisterOpenedOp: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		out.write(w.documentOpened(c.Args[0]))
	},

	scriptprofile.EntryReadOp: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		out.write(w.documentRead(c.Args[0], c.Args[1]))
	},

	scriptprofile.HeroClassOp: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		out.write(w.heroOfClass(c.Args[0]))
	},

	ScriptCheckSackAt: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// THE SACK QUERY. It belongs HERE, beside ScriptCheckVariable, and not in
		// the second switch below: a check-14 node carries two plain X/Y
		// parameters and NAMES NO UNIT, so the second switch — reached only
		// after w.scriptEntity resolves one — is unreachable for it. An arm
		// placed there would be correct code that never runs, leaving every node
		// at the unresolved-reference silence instead of a measurement.
		//
		// The named cell is the LOW BYTE of each of the first two plain parameters
		// — the check's own arithmetic, not a storage width (D-7) — so no
		// shipped node needs the truncation for it to be correct. A cell outside
		// the world's bounds answers 0 rather than stopping the pass: sackAt
		// itself can never find a sack there, since the constructor refuses one
		// outside the bounds, so no separate bounds test is needed here.
		//
		// NOTHING OF THE SACK REACHES THE REGISTER — not its gold, not its
		// contents, not how many records were merged into it: the only question
		// this arm can answer is whether one is there.
		v := int32(0)
		if w.sackAt(c.Args[0]&0xff, c.Args[1]&0xff) {
			v = 1
		}
		out.write(v)
	},

	ScriptCheckPopulation: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		if !c.HasPlayer {
			out.silence = ScriptSilenceNoPlayer
			tr.silence(i, c, ScriptSilenceNoPlayer)
			return
		}
		n := int32(0)
		for i := range w.entities {
			if w.entities[i].Owner == c.Player && w.scriptAlive(w.entities[i]) {
				n++
			}
		}
		out.write(n)
	},

	ScriptCheckNearest: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		if !c.HasPlayer {
			out.silence = ScriptSilenceNoPlayer
			tr.silence(i, c, ScriptSilenceNoPlayer)
			return
		}
		best := int32(0xff)
		for i := range w.entities {
			e := w.entities[i]
			if e.Owner != c.Player || !scriptListed(e) {
				continue
			}
			if d := scriptByte(scriptDistance(e.X, e.Y, c.Args[0], c.Args[1])); d < best {
				best = d
			}
		}
		out.write(best)
	},

	ScriptCheckRelation: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// WHAT ONE PLAYER THINKS OF ANOTHER. It belongs HERE, beside
		// ScriptCheckPopulation and ScriptCheckNearest, and not in the second
		// switch: a check-10 node NAMES NO UNIT, so the second switch — reached
		// only after w.scriptEntity resolves one — is unreachable for it.
		//
		// It needs BOTH player references, unlike its two siblings above, which
		// need one: a check naming FEWER THAN TWO measures nothing and writes no
		// register, the same silence and the same reason — there is nothing to
		// measure. relations.Byte already answers zero for a slot the matrix does
		// not hold, so no separate out-of-range test is needed here.
		//
		// THE MASK TO TWO BITS IS THE POINT.
		if !c.HasPlayer || !c.HasPlayer2 {
			out.silence = ScriptSilenceNoPlayer
			tr.silence(i, c, ScriptSilenceNoPlayer)
			return
		}
		out.write(int32(w.relations.Byte(c.Player, c.Player2) & 3))
	},

	ScriptCheckStructField: func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
		// THE STRUCTURE FIELD GETTER (1033 B3, `TRIG-CHECK-053`). It belongs
		// HERE, beside ScriptCheckSackAt and the group/population/nearest/
		// relation arms above, and not in the second switch below: a check-21
		// node names NO UNIT — its one reference is a structure — so the
		// second switch, reached only after w.scriptEntity resolves a unit,
		// is unreachable for it.
		//
		// UNCONDITIONAL AND SIGN-EXTENDED, on the arm's own instruction: no
		// p0/p1 test, and a MOVSX word load. Structure.Field42 is stored as a
		// raw uint16 and sign-extended here into the register, the same
		// treatment check 4's health field gets for free from Entity.HP
		// already being signed.
		//
		// A STRUCTURE REFERENCE THAT DID NOT RESOLVE MEASURES NOTHING, the
		// unresolved-unit treatment applied to this record's own reference kind.
		// `TRIG-BIND-010` states no shipped node reaches this branch — every
		// authored Target_Structure reference resolves against the map's own
		// structure table (`ALM-TRIG-046`) — so it is a safety net rather than a
		// reachable path, on the check-9 index guard's own ground: the alternative
		// is indexing without a bounds check, and a panic in this package on
		// shipped content is the one outcome that must not ship.
		st, ok := w.scriptStructure(c.Structure, c.HasStructure)
		if !ok {
			out.silence = ScriptSilenceNoStructure
			tr.silence(i, c, ScriptSilenceNoStructure)
			return
		}
		out.write(int32(int16(st.Field42)))
	},

	ScriptCheckDead11: deadCheckArm,
	ScriptCheckDead13: deadCheckArm,

	scriptprofile.UnitLeftCellOp: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		v := int32(0)
		if int(i) < len(w.scriptCells) {
			m := &w.scriptCells[i]
			if m.Seen && (m.X != e.X || m.Y != e.Y) {
				v = 1
			}
			*m = ScriptCell{X: e.X, Y: e.Y, Seen: true}
		}
		out.write(v)
	}),

	ScriptCheckHealthBelow: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		out.write(healthBelow(e, c.Args[0]))
	}),

	ScriptCheckInBox: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		v := int32(0)
		if e.X >= c.Args[0] && e.X <= c.Args[2] && e.Y >= c.Args[1] && e.Y <= c.Args[3] {
			v = 1
		}
		out.write(v)
	}),

	ScriptCheckWithin: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		v := int32(0)
		if scriptDistance(e.X, e.Y, c.Args[0], c.Args[1]) <= int64(c.Args[2]) {
			v = 1
		}
		out.write(v)
	}),

	ScriptCheckAlive: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		v := int32(1)
		if !w.scriptAlive(e) && !(c.Args[ScriptAliveHeldBody] != 0 && e.InLife(LifeDowned)) {
			v = 0
		}
		out.write(v)
	}),

	ScriptCheckDistance: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		out.write(scriptByte(scriptDistance(e.X, e.Y, c.Args[0], c.Args[1])))
	}),

	ScriptCheckUnitDistance: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		other, ok2 := w.scriptEntity(c.Unit2, c.HasUnit2)
		// A torn-down unit at either end answers the saturated byte rather than
		// a distance (TRIG-CHECKGEOM-130).
		if !ok2 || !scriptListed(e) || !scriptListed(other) {
			out.write(0xff)
			return
		}
		out.write(scriptByte(scriptDistance(e.X, e.Y, other.X, other.Y)))
	}),

	ScriptCheckHealth: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		// THE HEALTH GATE (1033 B1, `TRIG-CHECK-051`). The register takes the
		// unit's own current health, sign-extended, but ONLY when the node's
		// own first plain parameter equals scriptCheckHealthGate; off the
		// gate the arm writes NOTHING — not zero, a state a reader downstream
		// cannot tell apart from "not yet measured" any other way. Entity.HP
		// is already a signed int32 carrying the same value the original's
		// unit+0x94 word does (`HERO-HEALTH-032`), so no further sign
		// extension is needed here the way check 21's raw uint16 field needs
		// one.
		//
		// Every shipped check-4 node's own plain parameter is the gate value
		// (`TRIG-CHECK-054`), so the off-gate arm is not reachable from
		// shipped content; it is kept because the arm's own gate is a
		// property of the vocabulary and not of the corpus.
		if c.Args[0] == scriptCheckHealthGate {
			out.write(e.HP)
		} else {
			out.silence = ScriptSilenceHealthGate
		}
	}),

	ScriptCheckItemDistance: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		// THE ITEM-GATED DISTANCE (1033 B2, `TRIG-CHECK-052`). The node's own X/Y
		// are read 8 bits wide, and the helper masks every coordinate it
		// subtracts, so the mask that stood on these two parameters is gone.
		// `TRIG-CHECK-054` gives the widest authored X/Y as 116/130, inside 8
		// bits; no shipped node reaches the truncation, which is the read width
		// reproduced (R2-ENGINE-4150).
		v := int32(0xff)
		if c.HasItem {
			if w.scriptUnitHolds(c.Unit, c.Item) {
				v = scriptByte(scriptDistance(e.X, e.Y, c.Args[0], c.Args[1]))
			}
		}
		out.write(v)
	}),

	ScriptCheckItemTestAlias: itemTestCheckArm,
	ScriptCheckItemTest:      itemTestCheckArm,

	ScriptCheckTargetID: unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
		// THE PURSUIT TARGET'S AUTHORED MAP ID (`TRIG-TARGETID-032`). The register
		// takes the map id of the unit the named subject is currently pursuing,
		// and 0 when it is pursuing nothing.
		//
		// The arm reads the order, not the running strike: it requires order 5,
		// pursue-and-attack, and reads the order's own victim, the queued one
		// while a strike runs (UNIT-625). Any other order answers 0, among them
		// the acquisition turn, which is order 6 (AI-PURSUE-040), and the idle
		// order a refused route leaves with the victim field untouched (AI-328).
		//
		// THE VALUE IS THE TARGET'S OWN, NOT THE SUBJECT'S. The original reads
		// `target+0x08`; this reads the target entity's MapUnitID, which is the
		// same field one tier up (`ALM-UNIT-018`).
		//
		// A STALE OR ABSENT TARGET ANSWERS 0 (DIV-240). The original has no null
		// branch there and faults. This build resolves the target through the
		// world by id, on the hand-over instants' own ground, and a target the
		// world no longer holds is not a state this package may crash on.
		//
		// THAT INDEX GUARD IS UNREACHABLE AND DELIBERATE. This package already
		// maintains the invariant it protects: the constructor normalises a
		// pursuit naming an entity the world does not hold (world.go's second
		// pass over the copied slice), and the removal sweep does the same
		// after a unit leaves (step.go's keep pass). No fixture can install a
		// dangling pursuit and no mutation of this line changes a test result,
		// which is recorded in 1029's closure rather than hidden: the
		// alternative to the guard is indexing with -1, and a panic in pkg/sim
		// on shipped content is the one outcome that must not ship.
		//
		// A TARGET WITH NO AUTHORED MAP ID ALSO ANSWERS 0 (DIV-241), which is
		// MapUnitID's own zero and not a second rule here.
		v := int32(0)
		if victim, kind, ok := w.orderVictim(e); ok && kind == AttackTargetUnit && w.orderRow(e) == QueuedWalks {
			if ti := indexOfEntity(w.entities, victim); ti >= 0 {
				v = int32(w.entities[ti].MapUnitID)
				if w.game.signedMapIDs {
					v = int32(int16(v))
				}
			}
		}
		out.write(v)
	}),
}

// deadCheckArm is check opcodes 11 and 13: dead arms, which write no register.
func deadCheckArm(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome) {
	out.silence = ScriptSilenceDeadCheck
}

// itemTestCheckArm is check opcodes 12 and 17, one arm under two numbers.
var itemTestCheckArm = unitCheckArm(func(w *World, c ScriptCheck, i int32, tr *ScriptTrace, out *checkOutcome, e Entity) {
	// THE ITEM TEST (`TRIG-ITEMTEST-040`). Opcodes 12 and 17 run through one
	// shared arm: the claim establishes that their two original bodies are
	// byte-identical apart from a call displacement resolving to the same
	// finder.
	//
	// The arm reads
	// the item code out of the compiled record and the container off the
	// named unit, and writes 1 when the container holds that code and 0
	// when it does not.
	//
	// IT WRITES NO SIMULATION STATE BEYOND ITS OWN REGISTER, which is the
	// row's own word. The routine the check calls is the finder instants 11
	// and 13 call first; those two act on what it returns and this one only
	// answers whether it returned anything.
	//
	// THE CONTAINER ONLY, NOT THE TWELVE WORN PLACES. The finder is called
	// with `ECX = unit+0x7c`, which is the carried container, and equipment is
	// different state at a different offset. A hero WEARING the named item and
	// carrying none of it answers 0.
	//
	// THE COMPARISON IS CODE AGAINST CODE WITH NO MASK. Both sides are packed
	// uint16 codes: pkg/mapload converts the map file's Target_Item to one at
	// bind time, and a container element already holds one.
	//
	// A NODE NAMING NO ITEM ANSWERS 0 RATHER THAN WRITING NOTHING, and the
	// PRESENCE FLAG is what decides it, not the code being zero. HasItem is
	// false when the condition authored no Target_Item parameter, and the arm
	// answers 0 without reading any container. The alternative -- searching
	// for code 0 and relying on no container ever holding one -- makes the
	// answer depend on a property of the carry store rather than on the
	// record, and it leaves the flag parsed and unread. scriptItemHolder,
	// which the item instants share, tests its own flag the same way. Every
	// check-17 node the shipped maps author binds an item -- 23 of them -- so
	// this case is not reachable from a script compiled off a map file. It IS
	// reachable from a save: a form below version 57 carries no item reference
	// at all, and one this build could not rebind from the mission it opened
	// resumes with the flag false.
	//
	// A DEAD OR DYING UNIT IS NOT A SPECIAL CASE. The arm has no health
	// test; a fallen actor still holds its container until the death pass
	// pours it out, and that pass is what changes the answer.
	v := int32(0)
	if c.HasItem {
		if w.scriptUnitHolds(c.Unit, c.Item) {
			v = 1
		}
	}
	out.write(v)
})

// handOver moves an actor to a new owner's singleton Group and applies
// Stand Ground, including the current post and pending-order reset (AI-351).
func (w *World) handOver(i int, player uint32) {
	w.handOverReference(i, player)
	w.handOverSaved(i, player)
	if w.game.marksHandOver {
		w.entities[i].HandedOver = true
	}
}

// orderDestinationRule says what standScriptedUnit does with the saved order's
// destination bytes.
type orderDestinationRule uint8

const (
	keepOrderDestination orderDestinationRule = iota
	clearOrderDestination
)

// moveScriptedUnit moves actor i to (x, y) and stands it down when the move
// is accepted: the stand-down check 22 and action 27 share.
func (w *World) moveScriptedUnit(i int, x, y int32, obs *castObs) {
	if w.relocateActor(i, x, y, obs) {
		w.standScriptedUnit(i, actorStateAcquire, keepOrderDestination)
	}
}

// teleportUnit is a Teleport's move: the move of moveScriptedUnit, so the new
// cell is the post. A player's unit that holds an order given during the cast
// keeps it and takes the post alone.
func (w *World) teleportUnit(i int, x, y int32, obs *castObs) {
	e := w.entities[i]
	later := e.HasAttackTarget || e.HasPendingAttackTarget ||
		e.PendingOrder.Kind != PendingNone && e.PendingOrder.Kind != PendingScroll
	if !later || !w.HumanOwner(e.Owner) {
		w.moveScriptedUnit(i, x, y, obs)
		return
	}
	if w.relocateActor(i, x, y, obs) {
		w.latchPost(i)
		w.syncSavedPost(i)
	}
}

// standScriptedUnit is the one-unit order setter a script or cell move reaches:
// the command reset, the given state, the post at the unit's own cell and the
// destination rule. A hand-over stands the unit with state 0xc keeping its
// destination; a cell move stands it with 0xc clearing its destination
// (MOVE-129, AI-535, R2-ENGINE-2953); action 27 guards with 0xb keeping its
// destination in either game (R2-ENGINE-1700).
func (w *World) standScriptedUnit(i int, state uint8, destination orderDestinationRule) {
	if !w.entities[i].Alive() {
		return
	}
	w.clearTurnUnlessCasting(i)
	w.standScriptedMembers([]int{i}, scriptStand)
	e := &w.entities[i]
	e.ActorState = state
	// A Guard's post is the cell a running step enters (AI-SCRIPTGUARD-625).
	if state == actorStateGuard {
		w.latchGuardPost(i)
	} else {
		w.latchPost(i)
	}
	o := w.syncSavedActorCommand(i)
	if destination == clearOrderDestination {
		o.clearDestination()
	}
	w.syncSavedPost(i)
}

// handOverReference writes the actor's owner Reference (actor+0x14) as the
// destination Player, the third write of the hand-over (PARTY-JOIN-025,
// UNIT-OWNER-009). The World holds a Player's key only where an actor or a
// saved Group of that slot names it; with none, the stale key stops being a
// current value.
func (w *World) handOverReference(i int, player uint32) {
	b := &w.entities[i].NativeBasis
	if !b.ScalarIsKnown(ScalarReference) || w.entities[i].Owner == player {
		return
	}
	if key := w.playerReferenceKey(player, w.entities[i].ID); key != 0 {
		b.Scalars[ScalarReference] = key
		return
	}
	b.ScalarKnown &^= 1 << ScalarReference
}

// playerReferenceKey is the key the World holds for the Player of one slot:
// a saved Group's reference to that Player, else the Reference most of the
// slot's other actors carry, the lower key on a tie. Zero when none does.
func (w *World) playerReferenceKey(slot uint32, except EntityID) uint32 {
	for _, g := range w.savedGroups.Groups {
		for _, ref := range []SavedGroupReference{g.Owner, g.Reference} {
			if ref.Class == 1 && ref.Owner == slot && ref.Key != 0 {
				return ref.Key
			}
		}
	}
	votes := map[uint32]int{}
	for _, e := range w.entities {
		if e.ID != except && e.Owner == slot && e.NativeBasis.ScalarIsKnown(ScalarReference) && e.NativeBasis.Scalars[ScalarReference] != 0 {
			votes[e.NativeBasis.Scalars[ScalarReference]]++
		}
	}
	var key uint32
	for k, n := range votes {
		if n > votes[key] || n == votes[key] && k < key {
			key = k
		}
	}
	return key
}

func (w *World) runInstant(in ScriptInstant) {
	w.runInstantObserved(in, nil)
}

func (w *World) runInstantObserved(in ScriptInstant, obs *castObs) {
	if op := w.game.scriptOps.instant[in.Op]; op.arm != nil && w.runsInstant(in) {
		op.arm(w, in, obs)
	}
}

// runsInstant reports whether the game has an arm for the instant's type.
func (w *World) runsInstant(in ScriptInstant) bool {
	return w.ownInstant(in) || w.scriptMachine().supportsInstant(in) || w.game.runsGroupArm(in)
}

// ownInstant reports whether the instant's arm is the game's own, not the
// body both games share.
func (w *World) ownInstant(in ScriptInstant) bool { return w.game.scriptOps.instant[in.Op].own }

// sharedInstantOps are the instant op bodies both games share, one row
// per opcode. A game's own rows replace them in its op table
// (newScriptOpTable).
var sharedInstantOps = map[int32]instantArm{
	ScriptInstantCounter: func(w *World, _ ScriptInstant, _ *castObs) {
		// Action 1 adds 1 to the game's counter register: 90 in the first
		// game, 902 in the second (TRIG-ACTIONWRITE-135, R2-ENGINE-1450).
		r := int32(w.game.scriptLimits().CounterRegister)
		w.setRegisterAt(r, w.registerAt(r)+1)
	},

	ScriptInstantMessage: runMessageInstant,

	ScriptInstantSetVariable: func(w *World, in ScriptInstant, obs *castObs) {
		w.setRegisterAt(in.Args[0], in.Args[1])
	},
	ScriptInstantIncVariable: func(w *World, in ScriptInstant, obs *castObs) {
		w.setRegisterAt(in.Args[0], w.registerAt(in.Args[0])+1)
	},
	scriptprofile.SetGlobalOp: func(w *World, in ScriptInstant, obs *castObs) { // DIV-5108: wraps as a register does
		w.setGlobal(in.Args[0], in.Args[1])
	},
	scriptprofile.AddGlobalOp: func(w *World, in ScriptInstant, obs *castObs) {
		w.setGlobal(in.Args[0], w.globalAt(in.Args[0])+in.Args[1])
	},
	scriptprofile.GiveFolderOp: func(w *World, in ScriptInstant, obs *castObs) {
		w.giveDocumentFolder(in, obs)
	},
	scriptprofile.AddEntryOp: func(w *World, in ScriptInstant, obs *castObs) {
		w.addDocumentEntry(in.Args[0], in.Args[1])
	},
	scriptprofile.UndressOp: func(w *World, in ScriptInstant, obs *castObs) {
		if i := indexOfEntity(w.entities, in.Unit); in.HasUnit && i >= 0 {
			w.undress(i)
		}
	},
	scriptprofile.MissionDollOp: func(w *World, in ScriptInstant, obs *castObs) {
		if in.HasUnit && indexOfEntity(w.entities, in.Unit) >= 0 {
			w.setMissionDoll(in.Unit, in.Args[0])
		}
	},
	ScriptInstantWin: func(w *World, in ScriptInstant, obs *castObs) {
		w.won++
	},
	ScriptInstantLose: func(w *World, in ScriptInstant, obs *castObs) {
		w.lost++
	},

	ScriptInstantRelation: func(w *World, in ScriptInstant, obs *castObs) {
		// THE DIPLOMACY WRITE. Converted to the roster-slot type the relation
		// uses; the third value, in.Args[2], is the addend and stays at its own
		// width, exactly as changeRelation wants it.
		w.relations.changeRelation(uint32(in.Args[0]), uint32(in.Args[1]), in.Args[2])
	},

	ScriptInstantGiveGroup: func(w *World, in ScriptInstant, obs *castObs) {
		// The group hand-over. A LINEAR SCAN over the world's own ordered
		// entities, and no membership index is built: an index would be a second
		// representation of a fact this arm is the only thing in the tree that
		// changes, and it would have to be maintained by the arm that
		// invalidates it. Scanning the world's own slice is also what makes
		// "which entities this writes does not depend on storage order" a
		// property of the data structure rather than of this arm.
		//
		// A group identifier NO ENTITY CARRIES is not a failure — the loop
		// writes nothing, exactly as the count of such a group is zero rather
		// than an error.
		//
		// THE DEAD ARE INCLUDED, and this is where the group count's opposite
		// choice is worth pointing at: that arm excludes them because it answers
		// "is the camp cleared", and this one includes them because membership
		// and identity outlive death everywhere in this runtime. An arm that
		// skipped the fallen would make a hand-over depend on when it fired.
		//
		// THE MEMBERSHIP IS READ ONCE, BEFORE THE FIRST WRITE (0159 D-5).
		// handOver writes the very field this loop selects on, so a loop that
		// selected and wrote in one pass would hand over the first member,
		// move it out of the group, and then fail to find the rest — a group
		// of three would become a group of one. Collecting the indices first
		// is what makes the arm's answer the membership as the node found it.
		if !in.HasPlayer || !in.HasGroup {
			// A node that named no player, or no group, changes nothing. This is
			// NOT assigning zero: an entity's owner is left exactly as it stood,
			// which is the same separation between "named nothing" and "named a
			// zero" every other reference site in this file makes.
			return
		}
		members := w.groupMembers(in.Group)
		// EACH MEMBER ARRIVES IN A GROUP OF ITS OWN, not all of them together
		// in one: the original arms its per-member routine once per member and
		// that routine allocates a fresh group each time, so a group of three
		// handed over becomes three groups of one.
		for _, i := range members {
			w.handOver(i, in.Player)
		}
	},

	ScriptInstantGiveUnit: func(w *World, in ScriptInstant, obs *castObs) {
		// The unit hand-over, resolved THROUGH THE WORLD rather than through the
		// compiled reference alone. That reference is an entity id fixed at
		// compile time and the world it runs against may no longer hold that
		// entity, so the id is looked up and a miss does nothing — the same
		// treatment every check's unit reference already gets, and the same
		// answer an absent reference gets.
		if !in.HasPlayer || !in.HasUnit {
			return
		}
		if i := indexOfEntity(w.entities, in.Unit); i >= 0 {
			w.handOver(i, in.Player)
		}
	},

	ScriptInstantGiveMoney: func(w *World, in ScriptInstant, obs *castObs) {
		if in.HasPlayer && in.Player < w.players() {
			before := w.purses[in.Player]
			w.creditMoney(in.Player, int64(in.Args[0]))
			obs.recordPurseCredit(in.Player, before, w.purses[in.Player])
		}
	},
	ScriptInstantGiveAll: func(w *World, in ScriptInstant, obs *castObs) {
		// The whole of Unit's container goes to Unit2's in Unit's own order. An
		// element moves with its count and joins the element the receiver
		// already holds that item in, at that element's place, else the tail.
		// The worn places of both units, gold and orders are untouched.
		//
		// A missing reference, an entity this world does not hold and a
		// transfer to itself change nothing; the original's loop never ends on
		// the last. Both references are resolved by id when the trigger fires.
		if !in.HasUnit || !in.HasUnit2 {
			return
		}
		if w.moveBodyGoods(in, true) {
			return
		}
		gi := indexOfEntity(w.entities, in.Unit)
		ri := indexOfEntity(w.entities, in.Unit2)
		if gi < 0 || ri < 0 || gi == ri || !w.hasActorContainer(ri) {
			return
		}
		giverLoad, receiverLoad := w.beginLoadMutation(gi), w.beginLoadMutation(ri)
		if !w.sourceMutationReady(gi) || !w.sourceMutationReady(ri) {
			return
		}
		live := w
		if w.savedObjects != nil || w.entities[gi].ActorLoad.Source.Class != 0 || w.entities[ri].ActorLoad.Source.Class != 0 {
			n := w.sourceMutationCopy(gi)
			n.carried[ri] = cloneStacks(w.carried[ri])
			w = &n
		}
		// A receiver at its game's entry bound, read once before the first
		// item, keeps its pack and the giver's goods are lost (R2-ENGINE-2344).
		bound := w.game.scriptLimits().GiveAllEntries
		if bound > 0 && len(w.carried[ri]) >= bound && !w.disposeSavedPack(gi) {
			return
		}
		for len(w.carried[gi]) > 0 {
			whole := w.carried[gi][0].ObjectID == 0
			item, ok := w.takeCarriedObject(gi, 0, whole)
			if !ok || !w.addCarried(ri, item) {
				return
			}
		}
		if !w.finishLoadMutation(ri, receiverLoad) || !w.finishLoadMutation(gi, giverLoad) || !w.savedMutationValid() {
			return
		}
		if w != live {
			*live = *w
		}
	},

	ScriptInstantAddItem: func(w *World, in ScriptInstant, obs *castObs) {
		// THE CREATION: one unit of the node's own code appears in the named
		// unit's container. Nothing is taken from anywhere — this arm reads no
		// source at all, which is the whole difference between it and the
		// transfer.
		//
		// IT MERGES RATHER THAN APPENDS, through the same appendUnits +
		// foldContainer pair every other act that puts an item in a container
		// already takes: an authored loadout, a decode, a sack pickup and the
		// give-all pour. So a hero already holding the code holds ONE element at a
		// count one higher (AC-2), and a hero holding it for the first time gains
		// one element at the tail. A private merging add on this arm would be the
		// one path that could leave two elements naming one code behind.
		if b, body := w.scriptBag(in.Unit); body && in.HasUnit && in.HasItem && in.Item != 0 {
			w.addScriptItemToBody(b, in.Item)
			return
		}
		i, ok := w.scriptItemHolder(in)
		if !ok || !w.sourceMutationReady(i) {
			return
		}
		live := w
		if w.savedObjects != nil || w.entities[i].ActorLoad.Source.Class != 0 {
			n := w.sourceMutationCopy(i)
			w = &n
		}
		var held []ItemStack
		if obs != nil && i < len(w.carried) {
			held = cloneStacks(w.carried[i])
		}
		before := w.beginLoadMutation(i)
		if !w.addCarried(i, StackItem(w.scriptItem(in.Item), 1)) {
			return
		}
		if !w.finishLoadMutation(i, before) || !w.savedMutationValid() {
			return
		}
		if w != live {
			*live = *w
		}
		if obs != nil && i < len(live.carried) {
			obs.recordItemGrant(ItemGrant{Holder: live.entities[i].ID, Before: held, After: cloneStacks(live.carried[i])})
		}
	},

	ScriptInstantTakeItem: func(w *World, in ScriptInstant, obs *castObs) {
		// One unit of the node's item leaves the container and is destroyed: an
		// element of one goes whole, a larger one loses one from its count and
		// keeps its place. The first element holding the code gives the unit, so
		// the pack's order decides among enchanted instances of one code. A code
		// the container does not hold changes nothing. Worn places, gold and
		// orders are untouched.
		if b, body := w.scriptBag(in.Unit); body && in.HasUnit && in.HasItem && in.Item != 0 {
			w.takeScriptItemFromBody(b, in.Item)
			return
		}
		i, ok := w.scriptItemHolder(in)
		if !ok {
			return
		}
		c := w.carried[i]
		if !w.sourceMutationReady(i) {
			return
		}
		for k := range c {
			if !w.isScriptItem(c[k].ItemInstance, in.Item) {
				continue
			}
			w.consumeCarriedUnit(i, k)
			return
		}
	},

	ScriptInstantTakeOffMap: func(w *World, in ScriptInstant, obs *castObs) {
		// THE REMOVAL. Resolved THROUGH THE WORLD by id on the unit hand-over's
		// own ground: the reference is fixed at compile time and the world it runs
		// against may no longer hold that entity, so a miss does nothing. The
		// arm's own idempotence is takeOffMap's (presence.go), not this call
		// site's.
		if !in.HasUnit {
			return
		}
		if i := indexOfEntity(w.entities, in.Unit); i >= 0 {
			w.takeOffMap(i)
		}
	},

	ScriptInstantReturnToMap: func(w *World, in ScriptInstant, obs *castObs) {
		// THE RETURN. Same resolution, same refusals. The bounded search, the
		// failure that changes nothing and the absence of a retry are all
		// returnToMap's.
		if !in.HasUnit {
			return
		}
		if i := indexOfEntity(w.entities, in.Unit); i >= 0 {
			w.returnToMap(i)
		}
	},

	ScriptInstantMoveItem: func(w *World, in ScriptInstant, _ *castObs) {
		// Action 11 moves one unit of an item from Unit's bag to Unit2's
		// (TRIG-XFERITEM-039, R2-ENGINE-1699).
		w.moveScriptItem(in)
	},

	ScriptInstantRelocateUnit: func(w *World, in ScriptInstant, obs *castObs) {
		// Action 27 moves Unit to (low8 p0, low8 p1); an accepted move
		// stands it down, and a computer unit then takes Guard
		// (AI-SCRIPTGUARD-625, R2-ENGINE-1700, R2-ENGINE-4297).
		if !in.HasUnit {
			return
		}
		i := indexOfEntity(w.entities, in.Unit)
		if i < 0 {
			return
		}
		w.moveScriptedUnit(i, in.Args[0]&0xff, in.Args[1]&0xff, obs)
		if w.computerControlledUnit(w.entities[i]) {
			w.standScriptedUnit(i, actorStateGuard, keepOrderDestination)
		}
	},

	ScriptInstantOutpostCountdown: func(w *World, in ScriptInstant, _ *castObs) {
		// Action 31 sets the countdown of every Outpost of the group; a
		// group slot carries the group, else p0 does (TRIG-ACTIONWRITE-135,
		// MISSION-112, R2-ENGINE-1701).
		group, at := uint32(in.Args[0]), 1
		if in.HasGroup || in.LateGroup {
			group, at = in.Group, 0
		}
		w.setOutpostCountdown(group, in.Args[at])
	},

	ScriptInstantSwapOnMap: func(w *World, in ScriptInstant, obs *castObs) {
		if !in.HasUnit || !in.HasUnit2 {
			return
		}
		gi := indexOfEntity(w.entities, in.Unit)
		ri := indexOfEntity(w.entities, in.Unit2)
		if gi < 0 || ri < 0 || gi == ri || w.visitingBuilding(in.Unit2) {
			return
		}
		x, y := w.entities[gi].X, w.entities[gi].Y
		w.takeOffMap(gi)
		w.placeNear(ri, x, y)
	},

	ScriptInstantGroupOffMap: func(w *World, in ScriptInstant, obs *castObs) {
		// THE GROUP REMOVAL: instant 16's arm once per member, in ascending entity
		// id. Neither this arm nor the one below tests the member first, neither
		// touches group membership, and a group id no entity carries changes
		// nothing — which is not a failure, on the group hand-over's own ground.
		if !in.HasGroup {
			return
		}
		for _, i := range w.groupMembers(in.Group) {
			w.takeOffMap(i)
		}
	},

	ScriptInstantGroupOnMap: func(w *World, in ScriptInstant, obs *castObs) {
		// THE GROUP RETURN: instant 17's arm once per member. EACH MEMBER SEARCHES
		// FROM ITS OWN RETAINED CELL, because the arm it calls reads that cell off
		// the member — the original walks the group's list and hands each member
		// to the same helper the single return arm calls, with nothing carried
		// between members. A member whose search fails stays off the map and the
		// walk continues.
		if !in.HasGroup {
			return
		}
		for _, i := range w.groupMembers(in.Group) {
			w.returnToMap(i)
		}
	},

	ScriptInstantGroupOrder:   groupOrderInstantArm,
	scriptprofile.UnitOrderOp: groupOrderInstantArm,

	// THE THREE SPELL ARMS (0165). The two cast arms only APPEND a pending
	// record: nothing is cast here, because the decoded machine appends a
	// temporary caster to a list and a later tick's walker resolves it
	// (scriptcast.go, landScriptCasts). Instant 29 writes now, because its
	// own arm is a walk of six slots and a word store with nothing deferred
	// (celleffect.go, `TRIG-CELLEFFECT-045`).
	ScriptInstantCastAtCell: func(w *World, in ScriptInstant, obs *castObs) {
		w.castAtCell(in)
	},
	ScriptInstantCastAtUnit: func(w *World, in ScriptInstant, obs *castObs) {
		w.castAtUnit(in)
	},
	ScriptInstantCellEffectAge: func(w *World, in ScriptInstant, obs *castObs) {
		w.setCellEffectTime(in.Args[0], in.Args[1], in.Args[2], in.Args[3])
	},

	// THE LAST FIVE (0166).
	ScriptInstantFormation: func(w *World, in ScriptInstant, obs *castObs) {
		// THE FORMATION MODE. The player is a REFERENCE and the mode is a plain
		// parameter, which is the whole content of the amendment this arm is built
		// on: a reference-typed slot takes no `p` index (`TRIG-PARAM-030`), so the
		// campaign's one node authors mode 0 and not the player index it was once
		// read as. A node naming no player writes nothing, on every other
		// reference site's own rule.
		if !in.HasPlayer {
			return
		}
		w.setFormationMode(in.Player, in.Args[0])
	},

	ScriptInstantDropAll: func(w *World, in ScriptInstant, obs *castObs) {
		// DROP ALL, resolved through the world by id on the unit hand-over's own
		// ground.
		if !in.HasUnit {
			return
		}
		if b, body := w.scriptBag(in.Unit); body {
			w.dropBodyBag(b)
			return
		}
		if i := indexOfEntity(w.entities, in.Unit); i >= 0 {
			w.dropAll(i)
		}
	},

	ScriptInstantCellTail: func(w *World, in ScriptInstant, obs *castObs) {
		// THE CELL TAIL. It names no reference at all: its plain parameters
		// are the spell, the power and the cell, then the game's own bytes.
		w.setCellTail(in)
	},

	ScriptInstantUnitEffectAge: func(w *World, in ScriptInstant, obs *castObs) {
		// THE ATTACHED EFFECT'S DURATION (TRIG-EFFECTTIME-034).
		if !in.HasUnit {
			return
		}
		if i := indexOfEntity(w.entities, in.Unit); i >= 0 {
			w.setUnitEffectTime(i, in.Args[0], in.Args[1])
		}
	},

	ScriptInstantProperty: func(w *World, in ScriptInstant, obs *castObs) {
		// THE PROPERTY SETTER.
		if !in.HasUnit {
			return
		}
		if i := indexOfEntity(w.entities, in.Unit); i >= 0 {
			w.setUnitProperty(i, in.Args[0], in.Args[1])
		}
	},

	ScriptInstantUndying: func(w *World, in ScriptInstant, obs *castObs) {
		if !in.HasUnit {
			return
		}
		if i := indexOfEntity(w.entities, in.Unit); i >= 0 {
			w.setUndying(i, in.Args[0] != 0)
		}
	},

	scriptprofile.TeleportCellOp: func(w *World, in ScriptInstant, obs *castObs) { // DIV-5200: to the nearest free cell when the target is taken
		w.teleportCellOccupants(in.Args[0], in.Args[1], in.Args[2], in.Args[3], obs)
	},

	ScriptInstantStructField: func(w *World, in ScriptInstant, obs *castObs) {
		// THE STRUCTURE FIELD SETTER (1033 B3, `TRIG-CHECK-053`): the
		// referenced structure's Field42 becomes the low 16 bits of the
		// node's own first plain parameter, unconditionally — no selector,
		// no notification call, unlike instant 34's three-way store above.
		//
		// A STRUCTURE REFERENCE THAT DID NOT RESOLVE DOES NOTHING, the
		// unresolved-unit treatment every other instant arm applies. Not
		// reachable from shipped content (`TRIG-BIND-010`); kept for the
		// check-21 arm's own reason.
		if in.HasStructure {
			if i := indexOfStructure(w.structures, in.Structure); i >= 0 {
				w.structures[i].Field42 = uint16(in.Args[0])
			}
		}
	},
}

// groupOrderInstantArm is instant 6 and the extended unit order, one arm.
func groupOrderInstantArm(w *World, in ScriptInstant, obs *castObs) {
	w.cmdGroupOrder(in)

}

// setUnitEffectTime is instant 30's dispatch leaf (TRIG-EFFECTTIME-034). The
// entity index proves that the compiled reference still resolves. The canonical
// attached list owns existence and remaining duration; SpellFX is presentation
// state and does not participate in matching.
func (w *World) setUnitEffectTime(i int, spell, duration int32) {
	w.setAttachedEffectDuration(w.entities[i].ID, spell, uint16(duration))
}

// setUnitProperty is instant 34's whole arm.
//
// THREE SELECTORS STORE AND EVERY OTHER VALUE STORES NOTHING, which is the arm's
// own fall-through and not a guard: the routine has three distinct immediates
// and no default store. The campaign authors selector 6 once and selector 16
// four times; 15 is implemented in the original and absent from the corpus, and
// it is implemented here for the same reason — it is one of the arm's three
// cases, and leaving it out would be a divergence with nothing behind it.
//
// THE VALUE IS STORED WHOLE (DIV-7018) with NO CLAMP, no maximum-health
// update and no derived-stat recomputation. A health above the unit's own
// maximum is written and kept. A creature keeps its defence and absorption; a
// person's end at his next derive (UNIT-786, R2-ENGINE-7100).
//
// A HEALTH WRITE STORES THE HEALTH ONLY, in both games: the fall and the halved
// defence come at the unit's own next actor pass (HERO-DEATH-026,
// R2-ENGINE-2916), and the pending-fall marker lets a save hold the unit until
// then. A signed
// store crossing from non-positive to positive runs the dedicated revival
// transition at once: corpse presentation clears and the death-time defence
// shift is restored once (HERO-REVIVE-068).
func (w *World) setUnitProperty(i int, selector, value int32) {
	if selector == propertyDefence || selector == propertyAbsorption {
		w.entities[i].holdDerived()
	}
	switch selector {
	case propertyHealth:
		before := w.storeUnitHealthWord(i, value)
		if e := &w.entities[i]; !e.InLife(LifeDecaying) {
			w.restoreAfterHealthGain(i, before)
		} else if e.Decay == DecayNone {
			e.deferFall()
		}
	case propertyDefence:
		w.entities[i].Defence = value
		w.setSourceNumber(i, NumberDefence, value)
	case propertyAbsorption:
		w.entities[i].Absorption = value
		w.setSourceNumber(i, NumberAbsorption, value)
	}
}

// setSourceNumber writes a current number into the source block of an actor
// that has one, where a SAVE and a later derive read it.
func (w *World) setSourceNumber(i int, n SourceNumber, value int32) {
	if s := &w.entities[i].ActorLoad.Source; s.Class != 0 {
		s.SetNumber(n, value)
	}
}

// storeUnitHealthWord is the one health-word writer both setUnitProperty's
// health arm and the cheat kill reach. It stores the health and reports
// the loss; the fall or revival transition belongs to the caller.
func (w *World) storeUnitHealthWord(i int, value int32) int32 {
	e := &w.entities[i]
	before := e.HP
	previous := *e
	e.setCurrentHealth(value)
	w.reportHealthLoss(previous, i)
	if previous.OrdinaryTargetable() && !e.OrdinaryTargetable() {
		w.clearInvalidTargetReferences(previous.ID)
	}
	return before
}

// containerHolds reports whether a container holds at least one unit of code.
//
// It is the check side of the finder instants 11 and 13 already reach: the same
// walk over the same elements, answering whether one matches instead of acting
// on it. A folded container holds at most one element per code, so the walk
// stops at the first match and there is no count to accumulate.
//
// A code of 0 is not special-cased. No element can hold it, because 0 names no
// item, so the walk simply finds nothing.
func (w *World) containerHolds(c []ItemStack, code uint16) bool {
	return slices.ContainsFunc(c, func(st ItemStack) bool { return w.isScriptItem(st.ItemInstance, code) })
}

// DeclareScriptItems installs the items the item codes of a map's script
// stand for; a code it does not hold is a plain item of that code.
func (w *World) DeclareScriptItems(items map[uint16]ItemInstance) { w.scriptItems = items }

// scriptItem is the item a script gives by code.
func (w *World) scriptItem(code uint16) ItemInstance {
	if item, ok := w.scriptItems[code]; ok {
		return item.Clone()
	}
	return PlainItem(code)
}

// isScriptItem reports that a script means item by code. A potion of a
// row is meant by its code whatever its effects.
func (w *World) isScriptItem(item ItemInstance, code uint16) bool {
	if want, ok := w.scriptItems[code]; ok && (want.Kind != 3 || want.Code != code) {
		return item.Code == want.Code && item.Own == want.Own && slices.Equal(item.Effects, want.Effects)
	}
	return item.Code == code && item.Own == 0
}

// scriptItemHolder is the FOUR REFUSALS both item arms share, and the index
// of the container they write when none of them applies.
//
// It is one function and not two copies because the two arms refuse exactly the
// same four things and a copy is what would drift: a node binding no unit, a
// node binding no item, a node naming an entity this world does not hold, and a
// code of ZERO. Each leaves the world exactly as it was found.
//
// THE ZERO IS NOT A GUARD AGAINST A MALFORMED RECORD, it is the arm's own
// behaviour. Class is bits 8..11 of the code and a class of zero resolves to
// nothing, so the original's factory hands the add arm a null and its finder
// hands the take arm a miss; both then run only the notification, which writes
// no simulation state. carryFault already refuses a zero for the same reason on
// every other path into a container, so admitting one here would be the one way
// this package could build a container it cannot marshal and read again.
//
// THE ENTITY IS RESOLVED THROUGH THE WORLD BY ID rather than trusted from
// the compiled record, on the give-all's own ground: an id fixed at compile
// time may no longer be in the world the trigger fires against, and a miss
// does nothing. Finding it by id is also what makes which entity these arms
// write independent of the order the world happens to hold its entities in.
func (w *World) scriptItemHolder(in ScriptInstant) (int, bool) {
	if !in.HasUnit || !in.HasItem || in.Item == 0 {
		return 0, false
	}
	i := indexOfEntity(w.entities, in.Unit)
	return i, i >= 0
}

// cmdGroupOrder dispatches orders against the Group registry.
func (w *World) cmdGroupOrder(in ScriptInstant) {
	order := in.Args[0]
	single := in.Op == scriptprofile.UnitOrderOp
	var members []int
	if single {
		i := indexOfEntity(w.entities, in.Unit)
		if !in.HasUnit || i < 0 || !w.entities[i].Alive() || w.entities[i].OffMap ||
			order != 0 && !w.game.groupRoute.runsGroupOrder(order) {
			return
		}
		members = []int{i}
		in.Unit, in.HasUnit = in.Unit2, in.HasUnit2
	} else if in.HasGroup && w.game.scriptLimits().ReservedGroup(in.Group) {
		if in.Group != scriptprofile.PartyHeroesGroup {
			return
		}
		for _, id := range w.liveMainHeroes() {
			members = append(members, indexOfEntity(w.entities, id))
		}
		if len(members) == 0 {
			return
		}
	}
	if order == subCommandAttack || order == subCommandDefend || order == subCommandFollow {
		if !in.HasUnit || indexOfEntity(w.entities, in.Unit) < 0 {
			return
		}
	}
	if len(members) != 0 {
		selector, ok := w.commandScriptMembers(members)
		if !ok {
			return
		}
		if single && order == int32(orderNone) {
			i := members[0]
			w.clearActorCast(i)
			w.entities[i].clearAttack()
			w.entities[i].Retreat = RetreatContinuation{}
			w.entities[i].HeldOrder = HeldOrder{}
			w.clearOrder(i)
			w.standScriptedUnit(i, actorStateAcquire, clearOrderDestination)
			return
		}
		in.HasGroup, in.Group = true, selector
	}
	if in.HasGroup && order == int32(orderRoam) {
		w.cmdGroupRoam(in.Group)
		return
	}
	w.cmdSavedGroupOrder(in)
}

// stopGroupMembers clears the resolved registry Group's orders before a setter.
func (w *World) stopGroupMembers(group uint32) []int {
	return w.stopSavedGroupMembers(group)
}

// acquireInPlace is `AI-STATE-011`'s acquire-with-no-leash, which the NAMED
// unit of all three sub-commands takes.
//
// The decoded arm writes the state, the member's OWN cell as the order's anchor,
// and a zero leash. This build's anchor is the post pair, which is what
// cmdGroupGuard and cmdGroupStandGround already write for the same "hold where
// you stand" meaning, so the anchor is not a fourth representation of a cell.
//
// It is also what a VETOED member takes under sub-command 10, and that is the
// arm's own shape rather than a convenience here: the vetoed member's three
// writes are byte for byte the named unit's three.
func (w *World) acquireInPlace(i int) {
	e := &w.entities[i]
	w.clearEscort(i)
	e.ActorState = actorStateAcquire
	w.latchPost(i)
}

// targetVetoed is sub-command 10's gate: whether the preference matrix
// refuses the pair (member, candidate) outright.
//
// The decoded arm calls the ORDINARY target-cost routine and compares the result
// with the sentinel `0xffffff`, which that routine returns from exactly one arm
// — the one taken when the preference matrix cell is 0. This build's scorer is
// candidateCost and its sentinel is scoreSeed, so the gate is that comparison and
// nothing else: none of the scorer's modifiers, distance rewrite or ordering
// affects it.
//
// orderNone IS PASSED because candidateCost's two variants are selected by
// `order == orderStandGround` alone and the decoded arm calls the ordinary one
// (spec SC-4). Any other non-stand-ground value would select the same variant;
// orderNone is the one that names no order at all.
func (w *World) targetVetoed(mi, ci int) bool {
	return w.candidateCost(mi, ci, orderNone) == scoreSeed
}

// cmdGroupAttack is sub-command 10, the script attack.
//
// THE GROUP IS WALKED TWICE, which is the dispatcher's own shape: the stop runs
// over every member before any member is given its new disposition, so no member
// is scored against a world half of which is already re-ordered.
//
// THE PER-MEMBER GATE IS THE POINT OF THIS ARM. `AI-SCRIPTATTACK-120` was
// published without it and the row's headline was retracted for exactly that:
// between the group-order store and the per-member call the dispatcher scores
// each member against the named unit, and on the veto sentinel it calls a
// DIFFERENT helper — the member acquires in place and never engages. The same
// gate sits on the player's own attack order.
//
// IT IS AUTHORED-UNREACHABLE IN THE SHIPPED CAMPAIGN, established positively
// (`TRIG-GRPARM-047`): the matrix's only zero cells need a candidate of movement
// domain 3, and all five shipped references are Humans, which ship no movement
// type on either root and are therefore domain 1. It is built anyway because the
// scoring inputs are already in this tree, and because it is exactly the seam an
// authored map would reach.
//
// A node naming no group, no unit or a unit this world does not hold changes
// nothing. A held dead unit ends the order when the group next acts,
// before the member acquires in place (R2-ENGINE-7518).
func (w *World) cmdGroupAttack(in ScriptInstant) {
	if !in.HasUnit {
		return
	}
	ti := indexOfEntity(w.entities, in.Unit)
	if ti < 0 {
		return
	}
	for _, mi := range w.stopGroupMembers(in.Group) {
		stop := mi == ti || w.targetVetoed(mi, ti)
		if !w.entities[mi].Alive() {
			w.fallenScriptOrder(mi, in.Unit, stop, 0)
			continue
		}
		if stop {
			w.acquireInPlace(mi)
			continue
		}
		// TRIG-GRPARM-047 names the same explicit setter as the player command.
		w.clearEscort(mi)
		accepted := !w.castHolds(mi, waitCastAction) && w.attachAttack(mi, in.Unit, AttackTargetUnit, true)
		// AND THE STATE THE ORDER BELONGS TO (1141). It was left at guard while no
		// arm read the byte; the per-actor guard arm reads it now, and a member
		// left at guard here would have its order broken off by that arm's own
		// leash on the next tick.
		if accepted {
			w.publishEngagementOrder(mi)
		}
	}
}

// cmdGroupEscort is sub-commands 11 and 15: ONE body and a state constant.
//
// That is the shape of the thing being reconstructed and not an economy here.
// `AI-FOLLOWSET-116` compares the two bodies byte for byte — 192 bytes at a
// fixed delta, differing in exactly three, of which one is the state immediate
// and the other two are the two changing halves of one call's displacement — so
// two functions in this file would be two copies of one piece of source.
//
// THE SPLIT IS ON `member == the named unit`: the named unit acquires in
// place, and every other member takes the escort state with the named unit
// as its target. The escort range is the node's own second plain value, or 3
// where that value's low byte is 0. Shipped ranges are 1 to 6 on both roots,
// so the coercion is authored-unreachable — but the arm loads a 32-bit
// authored field through a byte move, so an authored 256 does reach it
// (`TRIG-GRPLIMIT-048`), and the narrowing is written out rather than folded
// away for that reason.
func (w *World) cmdGroupEscort(in ScriptInstant, state uint8) {
	if !in.HasUnit {
		return
	}
	ti := indexOfEntity(w.entities, in.Unit)
	if ti < 0 {
		return
	}
	span := uint8(in.Args[1])
	if span == 0 {
		span = escortRangeDefault
	}
	for _, mi := range w.stopGroupMembers(in.Group) {
		if !w.entities[mi].Alive() {
			w.fallenScriptOrder(mi, in.Unit, mi == ti, span)
			continue
		}
		if mi == ti {
			w.acquireInPlace(mi)
			continue
		}
		e := &w.entities[mi]
		e.ActorState = state
		e.EscortTarget, e.HasEscortTarget = in.Unit, true
		e.EscortRange = span
	}
}

// escortRangeDefault is what an escort range of 0 becomes: 3, the immediate both
// helpers store when the authored byte is zero (`AI-FOLLOWRANGE-115`). It is
// unreachable from shipped data — every shipped range is 1 to 6 on both roots —
// and it is reachable from an authored 256, which the byte path folds to 0.
const escortRangeDefault uint8 = 3

// A loss takes precedence and is terminal (TRIG-END-009, MISSION-DEFEAT-045).
func (w *World) scriptReport(tr *ScriptTrace) {
	if loseCounted(w.lost) {
		w.outcome = OutcomeLost
	} else if w.outcome != OutcomeLost && w.won != 0 {
		w.outcome = OutcomeWon
	}
	if tr != nil {
		tr.Report, tr.Outcome = true, w.outcome
	}
}

// loseCounted reports a lose counter the outcome takes: positive as a signed
// word. The win counter counts when it is not zero (DIV-7044).
func loseCounted(n uint32) bool { return int32(n) > 0 }

// scriptEntity resolves a compiled reference to a held entity or a departed one.
// A reference that never resolved measures nothing.
func (w *World) scriptEntity(id EntityID, has bool) (Entity, bool) {
	if !has {
		return Entity{}, false
	}
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return w.departedEntity(id)
	}
	return w.entities[i], true
}

// departedEntity views a removed actor's retained terminal row. The reap moves a
// torn-down actor to the dead list without freeing it (TRIG-REAP-017), and the
// check arms keep reading it: arm 5 answers 0, arm 6 0xff and arm 18 counts the
// loss (TRIG-COND-003, TRIG-COUNT-015, TRIG-DIST-014). The view is dead, holds
// the row's cell and health, and carries nothing.
func (w *World) departedEntity(id EntityID) (Entity, bool) {
	view := func(cell uint16, hp int32, stage uint8) (Entity, bool) {
		return Entity{ID: id, X: int32(cell & 255), Y: int32(cell >> 8), HP: hp, Decay: DecayStage(stage), CorpseDecayed: true}, true
	}
	for _, r := range w.currentTerminalActors {
		if r.ID == id {
			return view(r.Cell, r.HP, r.Stage)
		}
	}
	for _, r := range w.originalDead {
		if r.ID == id && r.terminal.Stage != 0 {
			return view(r.terminal.Cell, int32(r.terminal.HP), r.terminal.Stage)
		}
	}
	return Entity{}, false
}

// ScriptAliveHeldBody is the alive check's flag slot: 1 says its unit was
// placed at health 0 and reads as not dead while that health holds.
const ScriptAliveHeldBody = 1

// scriptDead reports a fallen unit whose dying time has run out, the first
// half of the first game's check 18. Mission-loss deferral is a separate rule
// (DIV-219).
func scriptDead(e Entity) bool { return !e.Alive() && !e.Dying() }

// scriptListed reports whether a unit is still on its group's list. Teardown
// alone removes it, whatever its health (TRIG-REAP-017, R2-ENGINE-1696); the
// distance checks 6 and 15 ask it too (TRIG-NEAREST-029).
func scriptListed(e Entity) bool { return !terminalRegistryActor(&e) }

// scriptAlive and scriptCountsMember are checks 1, 5, 8 and 18's presence
// predicate, in both games (R2-ENGINE-1696, R2-ENGINE-3833).
func (w *World) scriptAlive(e Entity) bool {
	return scriptListed(e)
}

func (w *World) scriptCountsMember(e Entity) bool {
	return scriptListed(e)
}

// scriptDistance is the distance a check measures: Chebyshev, max(|dx|, |dy|),
// of two byte cells. Each coordinate is masked to its low byte before
// subtracting (R2-ENGINE-4150, TRIG-DIST-014). One function, and every arm
// that measures a distance goes through it.
func scriptDistance(ax, ay, bx, by int32) int64 {
	dx := intmath.Abs(int64(ax&0xff) - int64(bx&0xff))
	dy := intmath.Abs(int64(ay&0xff) - int64(by&0xff))
	if dx > dy {
		return dx
	}
	return dy
}

// scriptByte truncates a distance to its low byte. The helper now masks every
// coordinate, so its answer already fits a byte and this is a no-op there; it
// stays on the callers as the shape of the arm's own store.
func scriptByte(v int64) int32 { return int32(v & 0xff) }

// setRegister writes a COMPILED subscript, which NewScript has already bounded.
// It exists so that every register write in this file goes through a named
// function and the bound is stated once.
func (w *World) setRegister(r, v int32) {
	if w.script.Extended() {
		w.scriptResults[r] = v
		return
	}
	w.setRegisterAt(r, v)
}

// checkResult reads a COMPILED subscript: check r's result. An extended
// program's results are their own slots, and its ScriptNone, a condition
// naming no check, holds 0.
func (w *World) checkResult(r int32) int32 {
	if w.script.Extended() {
		if r < 0 {
			return 0
		}
		return w.scriptResults[r]
	}
	return w.registerAt(r)
}

// latch and setLatch read and write the fire-once latch at map position i,
// which NewScript has already bounded: the thousand latch bytes, then an
// extended program's own past them.
func (w *World) latch(i int32) byte {
	if i >= scriptLatches {
		return w.latchTail[i-scriptLatches]
	}
	return w.latches[i]
}

func (w *World) setLatch(i int32, v byte) {
	if i >= scriptLatches {
		w.latchTail[i-scriptLatches] = v
		return
	}
	w.latches[i] = v
}

// registerAt and setRegisterAt read and write an AUTHORED subscript — a number a
// map wrote, bounded by nothing.
//
// THIS IS WHERE THE OVERRUN IS REFUSED. The original bounds-checks neither array,
// so an authored subscript past the register file walks into the latch array and
// an authored one past that walks off the end. That is undefined behaviour and
// not a mechanism, so a read outside the file answers zero and a write outside
// it does nothing — a disclosed divergence, and the customisation limit is the
// hundred registers themselves. An extended program's variables are an array of
// their own past the hundred registers, bounded by its variable count (DIV-4602).
func (w *World) registerAt(r int32) int32 {
	if r < 0 || r >= w.variableCount() {
		return 0
	}
	if r >= scriptRegisters {
		i := int(r - scriptRegisters)
		if i >= len(w.scriptVars) {
			return 0
		}
		return w.scriptVars[i]
	}
	return w.registers[r]
}

func (w *World) setRegisterAt(r, v int32) {
	if r < 0 || r >= w.variableCount() {
		return
	}
	if r >= scriptRegisters {
		i := int(r - scriptRegisters)
		if i >= len(w.scriptVars) {
			w.fitScriptState()
		}
		if i < len(w.scriptVars) {
			w.scriptVars[i] = v
		}
		return
	}
	w.registers[r] = v
}

// variableCount is how many variables an authored subscript may name.
func (w *World) variableCount() int32 {
	if w.script.Extended() {
		return w.script.machine.variables
	}
	return int32(w.game.scriptLimits().Registers)
}

// fitScriptState sizes the extra script state to w's profile and program,
// keeping what fits of the state it had: registers past the first hundred,
// one result per check and latches past the thousand.
func (w *World) fitScriptState() {
	vars, results, tail := max(0, w.game.scriptLimits().Registers-scriptRegisters), 0, 0
	if s := w.script; s.Extended() {
		vars, results = max(0, int(s.machine.variables)-scriptRegisters), len(s.checks)
		tail = max(0, int(s.machine.latches)-scriptLatches)
	}
	w.scriptVars = fitSlice(w.scriptVars, vars)
	w.scriptResults = fitSlice(w.scriptResults, results)
	w.latchTail = fitSlice(w.latchTail, tail)
	w.scriptCells = fitSlice(w.scriptCells, results)
}

// ScriptCell is the cell a check last saw its unit on.
type ScriptCell struct {
	X, Y int32
	Seen bool
}

// seedScriptRegisters stores 1 in the profile's session-start register
// (R2-SESSION-265, SAV-650). The first game's network and campaign maps are
// started by one loader, which builds the session and its registers
// (SESS-090, ALM-MODE-070). An extended program keeps only the registers
// in its profile's ExtendedOwn range.
func (w *World) seedScriptRegisters() {
	seed := w.game.scriptSeed
	if seed == 0 || w.script.Extended() && !w.game.scriptLimits().ExtendedOwn.Holds(uint32(seed)) {
		return
	}
	w.setRegisterAt(seed, 1)
}

func (w *World) defaultWideRegister(r int32) int32 {
	if seed := w.game.scriptSeed; seed != 0 && r == seed {
		return 1
	}
	return 0
}

// fitSlice is s at length n, s itself when it already is, else a new slice
// holding what of s fits; nil at length 0.
func fitSlice[T any](s []T, n int) []T {
	if len(s) == n {
		return s
	}
	if n == 0 {
		return nil
	}
	out := make([]T, n)
	copy(out, s)
	return out
}

// presetRegisters applies the build-time constants: every constant check's
// register takes that node's first value.
//
// It runs once when a world is CONSTRUCTED from a map, which is what makes a
// constant a mission variable rather than a value restored every pass. A
// world decoded from an Againrom save does not run it again: registers is
// itself wire-form state, so the byte form already carries them as they last
// stood, and replaying a build-time preset over played state would discard
// it.
//
// ImportOriginalSession is the one caller that runs it a SECOND time, right
// after copying in an original save's own hundred registers. TRIG-SAVE-008
// (corrected) states the original restores the session block before it
// rebuilds the trigger programme, and MISSION-SLOT-008 states that rebuild's
// second pass assigns every check-node a slot, constant and ordinary check
// alike — but only the constant kind actually WRITES a value there, from its
// own node; an ordinary check's slot is not preset, it is recomputed the next
// time that check runs. So calling this again after the copy reproduces the
// preset half of the original's unconditional pass without an actual
// rebuild, for all three slot classes docs/story/1101_1200/1130/story.md names: a constant
// slot takes the compiled value, discarding whatever the file held; an
// ordinary check-owned slot keeps the file's value only until that check's
// own next full tick recomputes it, exactly as the original would; an
// authored variable index above the map's check-node count is neither, so
// nothing here or after ever touches it and the file's value survives.
func (w *World) presetRegisters() {
	if w.script == nil {
		return
	}
	for _, c := range w.script.checks {
		if c.Op == ScriptCheckConstant {
			w.setRegister(c.Register, c.Args[0])
		}
	}
}

// Script returns the compiled script this world is running, or nil.
func (w *World) Script() *Script { return w.script }

// Outcome returns what the mission has come to.
func (w *World) Outcome() Outcome { return w.outcome }

// ScriptCounters returns the win and lose counters as they stand.
//
// They are handed out as a PAIR because the reporter reads them as a pair, and a
// consumer that saw one without the other could not tell a mission that has been
// decided from one whose counters have both moved.
func (w *World) ScriptCounters() (won, lost uint32) { return w.won, w.lost }

// ScriptRegister returns register r, or zero for a subscript outside the file —
// the same answer an authored subscript outside the file gets.
func (w *World) ScriptRegister(r int32) int32 { return w.registerAt(r) }

// ScriptRegisters returns the complete hundred-slot register file, in
// subscript order. It is a copy: the caller cannot reach live state through
// it. A native mission SAVE (docs/story/1101_1200/1130/story.md) is its intended reader.
func (w *World) ScriptRegisters() [scriptRegisters]int32 { return w.registers }

// ScriptRegistersBeyond returns a copy of the registers past the first
// hundred for a non-extended program, or nil when the profile holds none.
func (w *World) ScriptRegistersBeyond() []int32 {
	if w.script.Extended() {
		return nil
	}
	return slices.Clone(w.scriptVars)
}

// RawSessionHead and RawSessionMid return the two opaque session-block spans
// ImportOriginalSession carried in, byte for byte, from an original save
// (SAV-SESS-031), or ConstructSessionHead made. A native mission SAVE is their intended reader; nothing in this
// package interprets either.
func (w *World) RawSessionHead() [sessionRawHeadLen]byte { return w.rawSessionHead }
func (w *World) RawSessionMid() [sessionRawMidLen]byte   { return w.rawSessionMid }

// SetRawSessionHead and SetRawSessionMid overwrite the two carried spans
// directly, with none of ImportOriginalSession's register/latch/diplomacy
// handling.
func (w *World) SetRawSessionHead(v [sessionRawHeadLen]byte) { w.rawSessionHead = v }
func (w *World) SetRawSessionMid(v [sessionRawMidLen]byte)   { w.rawSessionMid = v }

// ScriptPassJustRan reports whether the step just completed ran the script pass.
func (w *World) ScriptPassJustRan() bool {
	return tickClocks[w.game.tickClock].scriptPassJustRan(w)
}

// ScriptTriggerBlocked reports whether a saved group's unresolved count makes
// the pass skip the trigger at map position latch.
func (w *World) ScriptTriggerBlocked(latch int32) bool {
	if w.script == nil {
		return false
	}
	for _, t := range w.script.triggers {
		if t.Latch == latch {
			return w.savedTriggerBlocked(t)
		}
	}
	return false
}

// ScriptLatched reports whether the trigger at map position i has fired. A
// position outside the latch array has not.
func (w *World) ScriptLatched(i int32) bool {
	if i < 0 || i >= scriptLatches+int32(len(w.latchTail)) {
		return false
	}
	return w.latch(i) != 0
}

// ScriptExtendedState is an extended program's state past the original's
// session fields: the variables from subscript 100 on, one result per check,
// and the fire-once latches from position 1000 on, each latch 0 or 1.
// Globals are the mod globals w holds, by id, under any program; their
// carrier keeps them apart from the program's state, so the tag drops them.
type ScriptExtendedState struct {
	Variables []int32        `json:",omitempty"`
	Results   []int32        `json:",omitempty"`
	Latches   []byte         `json:",omitempty"`
	Cells     []ScriptCell   `json:",omitempty"`
	Globals   []ScriptGlobal `json:"-"`
}

// ScriptExtendedState returns a copy of w's extended state and globals; the
// program's part is empty for an original program.
func (w *World) ScriptExtendedState() ScriptExtendedState {
	s := ScriptExtendedState{Globals: w.ScriptGlobals()}
	if w.script.Extended() {
		s.Variables, s.Results, s.Latches = slices.Clone(w.scriptVars), slices.Clone(w.scriptResults), slices.Clone(w.latchTail)
		if slices.ContainsFunc(w.scriptCells, func(c ScriptCell) bool { return c.Seen }) {
			s.Cells = slices.Clone(w.scriptCells)
		}
	}
	return s
}

// RestoreScriptExtendedState replaces w's extended state and globals with s,
// which must have the lengths w's program gives it, latches of 0 or 1 and
// globals in range and ascending by id. An error leaves w unchanged.
func (w *World) RestoreScriptExtendedState(s ScriptExtendedState) error {
	var vars, results, latches int
	if w.script.Extended() {
		vars, results, latches = len(w.scriptVars), len(w.scriptResults), len(w.latchTail)
	}
	if len(s.Variables) != vars || len(s.Results) != results || len(s.Latches) != latches {
		return fmt.Errorf("sim: extended script state holds %d variables, %d results and %d latches, the program %d, %d and %d",
			len(s.Variables), len(s.Results), len(s.Latches), vars, results, latches)
	}
	if len(s.Cells) != 0 && len(s.Cells) != results {
		return fmt.Errorf("sim: extended script state holds %d remembered cells, the program %d", len(s.Cells), results)
	}
	if slices.ContainsFunc(s.Latches, func(b byte) bool { return b > 1 }) {
		return fmt.Errorf("sim: an extended script latch is neither 0 nor 1")
	}
	if err := validScriptGlobals(s.Globals); err != nil {
		return err
	}
	w.globals = nil
	if len(s.Globals) != 0 {
		w.globals = slices.Clone(s.Globals)
	}
	if !w.script.Extended() {
		return nil
	}
	w.scriptVars = fitSlice(slices.Clone(s.Variables), vars)
	w.scriptResults = fitSlice(slices.Clone(s.Results), results)
	w.latchTail = fitSlice(slices.Clone(s.Latches), latches)
	w.scriptCells = nil
	if len(s.Cells) != 0 {
		w.scriptCells = slices.Clone(s.Cells)
	}
	w.scriptCells = fitSlice(w.scriptCells, results)
	return nil
}

// sortedGaps is not used by the runtime and exists so the two consumers of a gap
// list — a report and a test — order it the same way. It sorts by kind, then
// opcode, then index.
func sortedGaps(gs []ScriptGap) []ScriptGap {
	out := append([]ScriptGap(nil), gs...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].Op != out[j].Op {
			return out[i].Op < out[j].Op
		}
		return out[i].Index < out[j].Index
	})
	return out
}

func (w *World) scriptMachine() scriptMachine {
	if w.script != nil {
		return w.script.machine
	}
	return scriptMachine{}
}

// scriptInstantRuns reports whether w's machine and game run the instant.
func (w *World) scriptInstantRuns(in ScriptInstant) bool {
	return w.scriptMachine().supportsInstant(in) || w.game.scriptOps.instant[in.Op].own || w.game.runsGroupArm(in)
}
