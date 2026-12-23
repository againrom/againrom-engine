// Package scriptprofile is the one table of a map script's limits: how many
// condition pairs and actions a trigger holds, the comparison alphabet, the
// registers, the Players, the fire-once latches, the trigger cap and the node
// id cap, per game. The map format, the simulation, the editor and its window all read
// them here; it imports nothing, so the simulation can size its fixed arrays
// from it without importing a format decoder.
//
// It also names the fields of a trigger record the editor's field table and
// its window share, so a slot's key is spelled once.
package scriptprofile

import (
	"fmt"
	"strconv"
	"strings"

	"againrom/pkg/rowtable"
)

// The original script machine's numbers.
const (
	// RecordPairs and RecordActions are the slots of one 184-byte trigger
	// record: three condition pairs and four action ids (ALM-TRIG-047).
	RecordPairs   = 3
	RecordActions = 4
	// MaxCompare is the highest comparison code (TRIG-CMP-006).
	MaxCompare = 5
	// FirstRegisters is the first game's check-result register file and
	// Latches its fire-once latch bytes, one per trigger position
	// (TRIG-STORE-002); a check owns a register (MISSION-SLOT-008).
	FirstRegisters = 100
	Latches        = 1000
	// Triggers is the trigger cap: a trigger past the last latch has none.
	Triggers = Latches
	// MaxID is the highest node id a trigger slot names (TRIG-BIND-010).
	MaxID = 5000
	// SecondRegisters is the second game's result slots (R2-SESSION-019).
	SecondRegisters = 1000
	// FirstTickRegister and SecondTickRegister are the register each script
	// pass increments (SAV-650, R2-ENGINE-1451).
	FirstTickRegister  = 93
	SecondTickRegister = 999
	// FirstCounterRegister and SecondCounterRegister are the register action 1
	// adds 1 to.
	FirstCounterRegister  = 90
	SecondCounterRegister = 902
	// FirstPlayers and SecondPlayers are each game's relation matrix width:
	// the first game's session constructor zeroes 50 by 50 (AI-DIPLO-004),
	// the second's 70 by 70 (R2-ENGINE-1794, R2-ENGINE-2073). MaxPlayers is
	// the wider, the size of a per-Player array that serves both games.
	FirstPlayers  = 50
	SecondPlayers = 70
	MaxPlayers    = SecondPlayers
)

// The extended machine's numbers, an Againrom map script record's limits
// (owner decision): conditions and actions per trigger, the variable array
// and the trigger cap, one fire-once latch per trigger.
const (
	ExtendedConditions = 64
	ExtendedActions    = 64
	ExtendedVariables  = 4096
	ExtendedTriggers   = 10000
)

// The ids a mod's global variable takes (owner decision): a map names a
// global by its id, and one mod declares at most LastGlobal of them.
const (
	FirstGlobal = 1
	LastGlobal  = 1024
)

// Ops names which game's operation ids a profile's nodes use: the same
// number is a different operation in each game.
type Ops uint8

const (
	OpsFirst Ops = iota
	OpsSecond
)

// RegisterRange is the registers First through Last.
type RegisterRange struct{ First, Last uint32 }

// Holds reports that r names register n.
func (r RegisterRange) Holds(n uint32) bool { return n >= r.First && n <= r.Last }

// Profile is one game's script limits.
type Profile struct {
	Ops             Ops    // the operation vocabulary of the game's nodes
	Pairs, Actions  int    // condition pairs and action ids per trigger
	MaxCompare      uint32 // the highest comparison code
	Registers       int    // check-result registers, 0 for one result per check
	TickRegister    int    // register incremented on each script pass
	CounterRegister int    // register action 1 adds 1 to
	// Own are the registers the game itself writes (SAV-650, SAV-658,
	// TRIG-ACTIONWRITE-135; R2-SESSION-265), ExtendedOwn those of the
	// extended machine's variables.
	Own, ExtendedOwn RegisterRange
	// Players is the relation matrix width: Player numbers 0 through
	// Players-1 index it, and every per-Player value is bounded by it.
	Players uint32
	// GiveAllEntries is the pack entry count from which a Give All receiver
	// takes nothing (R2-ENGINE-2344), 0 for no bound (TRIG-GIVEALL-025).
	GiveAllEntries int
	Latches        int    // fire-once latch bytes
	Triggers       int    // triggers a map holds
	MaxID          uint32 // the highest node id a slot names
	// Variables is the variable array kept apart from the check results;
	// 0 where the variables are the check-result registers.
	Variables int
	// Groups is whether a trigger's conditions form OR-ed AND groups.
	Groups bool
	// Extended is whether the profile is the extended machine's record.
	Extended bool

	// The compiler's rules for a map script's nodes. Each rule selects one
	// body in the compiler's tables in pkg/mapload, so a rule is read only
	// through its index there.
	Empty          EmptyRule
	OmittedActions OmittedRule
	Units          UnitRule
	AbsentRole     AbsentRoleRule
	Late           LateRule
	Records        RecordRule
	// LateLow and LateHigh bound the values a LateReferences rule leaves for
	// the session table.
	LateLow, LateHigh uint32
	// InstantSlots: each instant carries the runtime slot it was numbered in.
	InstantSlots bool
	// AliveHeldBody: a health-below check's held-body argument is set from
	// the unit's zero-health state.
	AliveHeldBody bool
	// UntypedAsInt: a parameter whose type is unset reads as an integer.
	UntypedAsInt bool
	// Once: where the trigger compiler stores a trigger's fire-once flag
	// (R2-ENGINE-4292).
	Once OnceRule
}

// Checks is how many conditions a map holds with each result in a register
// of its own, 0 for no bound. The register the script pass counts in ends
// them: a constant there would grow by one a pass, and a check's result would
// overwrite the count (SAV-650, R2-ENGINE-1451, MISSION-SLOT-008).
func (p Profile) Checks() int {
	return min(p.Registers, p.TickRegister)
}

// RecordRule selects the population used to resolve mission references.
type RecordRule uint8

const (
	RecordEndpoints RecordRule = iota
	RecordLookups
)

// EmptyRule is what an empty map script compiles to.
type EmptyRule uint8

const (
	// EmptyCompiles compiles an empty script like any other.
	EmptyCompiles EmptyRule = iota
	// EmptyNil compiles an empty script to no script at all.
	EmptyNil
)

// OmittedRule is where an omitted action is recorded.
type OmittedRule uint8

const (
	// OmittedUnbuilt leaves an ordinary missing action mapped to instant zero.
	OmittedUnbuilt OmittedRule = iota
	// OmittedBuildTime records an omitted action as a build-time node.
	OmittedBuildTime
)

// UnitRule is how a unit value resolves.
type UnitRule uint8

const (
	// UnitDirect resolves a unit value through its three id bands.
	UnitDirect UnitRule = iota
	// UnitByRole resolves a unit value through the role table first.
	UnitByRole
)

// AbsentRoleRule is what a trigger does when one of its checks names a party
// member who is not there.
type AbsentRoleRule uint8

const (
	// AbsentRoleRegisterZero keeps the trigger; its pair reads register 0
	// (TRIG-HEROFAIL-078).
	AbsentRoleRegisterZero AbsentRoleRule = iota
	// AbsentRoleDropsTrigger leaves the trigger out (DIV-2355).
	AbsentRoleDropsTrigger
)

// LateRule is whether a value in the late range is left for the session.
type LateRule uint8

const (
	// LateKept resolves every value now.
	LateKept LateRule = iota
	// LateReferences leaves a value in [LateLow, LateHigh] under a group,
	// player or unit type for the session table.
	LateReferences
)

// OnceRule is where the trigger compiler stores a trigger's fire-once flag.
type OnceRule uint8

const (
	// OnceEveryTrigger stores the trigger's fire-once flag on every trigger.
	OnceEveryTrigger OnceRule = iota
	// OnceOnCompletePair stores the fire-once flag only inside a condition
	// pair whose two ids are both nonzero and mapped (R2-ENGINE-4292).
	OnceOnCompletePair
)

// First is the first game's profile. Second is the second game's: its
// session holds 1000 registers and 70 Players, and its other limits are the
// first game's.
// Extended is the extended machine's: a pair is one condition of a group,
// each check owns a result slot of its own, and the variables are an array
// of their own.
var (
	First = Profile{Pairs: RecordPairs, Actions: RecordActions, MaxCompare: MaxCompare,
		Registers: FirstRegisters, TickRegister: FirstTickRegister, CounterRegister: FirstCounterRegister, Players: FirstPlayers, Latches: Latches,
		Triggers: Triggers, MaxID: MaxID, Empty: EmptyNil, Records: RecordLookups,
		Own: RegisterRange{FirstCounterRegister, FirstTickRegister}, ExtendedOwn: RegisterRange{FirstTickRegister, FirstTickRegister}}
	Second = Profile{Ops: OpsSecond, Pairs: RecordPairs, Actions: RecordActions, MaxCompare: MaxCompare,
		Registers: SecondRegisters, TickRegister: SecondTickRegister, CounterRegister: SecondCounterRegister, Players: SecondPlayers, GiveAllEntries: 1024, Latches: Latches,
		Triggers: Triggers, MaxID: MaxID,
		OmittedActions: OmittedBuildTime, Units: UnitByRole, AbsentRole: AbsentRoleDropsTrigger, Late: LateReferences,
		InstantSlots: true, AliveHeldBody: true, UntypedAsInt: true, LateLow: 8000, LateHigh: 9999,
		Once: OnceOnCompletePair,
		Own:  RegisterRange{900, SecondTickRegister}, ExtendedOwn: RegisterRange{900, SecondTickRegister}}
	Extended = First.onExtendedMachine()
)

// onExtendedMachine is p's game on the extended machine: the record's pair,
// action, latch and trigger counts, its own variables and groups; the
// game's operations and node rules stay.
func (p Profile) onExtendedMachine() Profile {
	p.Pairs, p.Actions, p.Registers = ExtendedConditions, ExtendedActions, 0
	p.Latches, p.Triggers, p.Variables = ExtendedTriggers, ExtendedTriggers, ExtendedVariables
	p.Groups, p.Extended = true, true
	p.Records, p.Own = RecordEndpoints, p.ExtendedOwn
	return p
}

// opsProfiles are the profiles by the name an edition's Script field gives:
// one row per game's vocabulary, in Ops order.
var opsProfiles = rowtable.New("script profile", "Script",
	rowtable.Row[*Profile]{Name: "rom1", Value: &First}, rowtable.Row[*Profile]{Name: "rom2", Value: &Second})

// For is the one script profile selector: the profile of operation
// vocabulary ops, on the extended machine when the map carries the Againrom
// script record. A vocabulary without a row panics.
func For(ops Ops, extended bool) Profile {
	rows := opsProfiles.Rows()
	if int(ops) >= len(rows) {
		panic(fmt.Sprintf("scriptprofile: operation vocabulary %d has no row", ops))
	}
	p := *rows[ops].Value
	if extended {
		return p.onExtendedMachine()
	}
	return p
}

// LeftKey, RightKey and CmpKey name pair p's fields of a trigger record,
// GroupKey its group in the Againrom record, and ActionKey action slot a's,
// counting from 0.
func LeftKey(p int) string   { return "left" + strconv.Itoa(p) }
func RightKey(p int) string  { return "right" + strconv.Itoa(p) }
func CmpKey(p int) string    { return "cmp" + strconv.Itoa(p) }
func GroupKey(p int) string  { return "group" + strconv.Itoa(p) }
func ActionKey(a int) string { return "action" + strconv.Itoa(a) }

// TextKey names text field i of a node record, counting from 0. NodeTextKey
// reports a node's own text: its name or one of its text fields.
func TextKey(i int) string { return "text" + strconv.Itoa(i) }

func NodeTextKey(key string) bool {
	n, ok := strings.CutPrefix(key, "text")
	_, err := strconv.Atoi(n)
	return key == "name" || ok && err == nil
}
