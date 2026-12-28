package mapload

// The binder converts decoded type-7 nodes into a sim program once at load time.
// References come from the caller. ROM1 uses its authored identifier bands;
// ROM2 resolves literal units and explicitly supplied party roles, reporting
// missing or dynamic references without inventing a subject.

import (
	"fmt"
	"math"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// The parameter type codes, and which of them are plain integers.
//
// A compiled node holds its plain parameters PACKED IN ENCOUNTER ORDER while the
// file stores every parameter by its own Par<i> slot — so a node whose Par0 is a
// unit reference and whose Par1 and Par2 are a coordinate pair compiles to plain
// parameters 0 and 1, which is what the arm that reads them expects. A binder
// that kept the file's slot numbering would hand every such arm the wrong
// numbers.
const (
	typeInt       uint32 = 1 // int, and Enum, which serialises as one
	typeGroup     uint32 = 2
	typePlayer    uint32 = 3
	typeUnit      uint32 = 4
	typeX         uint32 = 5
	typeY         uint32 = 6
	typeConst     uint32 = 7
	typeItem      uint32 = 8
	typeStructure uint32 = 9
)

// NodeReferences counts the units, groups, players and structures node n names.
func NodeReferences(n alm.ScriptNode) (units, groups, players, structures int) {
	for _, t := range n.Type {
		switch t {
		case typeUnit:
			units++
		case typeGroup:
			groups++
		case typePlayer:
			players++
		case typeStructure:
			structures++
		}
	}
	return units, groups, players, structures
}

// isPlainParam reports a type that names no reference, no type at all with
// them: the binder packs its value among the plain numbers (TRIG-PARAM-030,
// R2-ENGINE-1680).
func isPlainParam(t uint32) bool {
	switch t {
	case typeGroup, typePlayer, typeUnit, typeItem, typeStructure:
		return false
	}
	return true
}

// RuntimeAction reports an action node below the build floor: one that
// takes a source action slot, compiled or omitted.
func RuntimeAction(n alm.ScriptNode) bool { return n.Opcode < scriptBuildFloor }

// Compile-time forms do not reach runtime dispatch: a drop action is consumed
// and a constant condition reads its value straight from the node.
const (
	scriptConstOpcode  uint32 = ScriptConstant // a CONDITION node: the mission variable's preset
	ScriptDropOpcode   uint32 = ScriptConstant // an ACTION node: the drop location
	scriptObjectOpcode uint32 = 0x10003
	scriptBuildFloor   uint32 = ScriptDropOpcode

	// The Target_Unit bands.
	ScriptHeroBandLow  = 10001
	scriptHeroBandHigh = ScriptNameBandLow - 1
)

func BindsScriptParams(n alm.ScriptNode, condition, original bool) bool {
	if condition {
		return n.Opcode != scriptConstOpcode && (!original || n.Opcode < scriptConstOpcode)
	}
	return n.Opcode != ScriptDropOpcode
}

// ScriptNameBandLow is the first Target_Unit value of the name band: 11001+k
// names the first actor whose Humans row name begins "PC_" + ScriptHeroNames[k],
// case sensitive (TRIG-456).
const ScriptNameBandLow = 11001

// ScriptHeroLimit is the highest unit value the party binder can name.
func ScriptHeroLimit(t *Table) uint32 {
	source, _ := heroBand(t)
	if source.identities() {
		return scriptHeroBandHigh
	}
	return ScriptHeroBandLow + maxHeroOrdinal
}

func ScriptHeroValue(t *Table, v uint32) bool {
	return v >= ScriptHeroBandLow && v <= ScriptHeroLimit(t)
}

// ScriptHeroNames are the names of the name band, in value order.
var ScriptHeroNames = [...]string{
	"Danath", "Reniesta", "Fergard", "Naira", "Treyrak", "Brian", "Glaen", "Woman",
}

// scriptMessageOpcode supplies ROM1 latch metadata; ROM2 emits execution reports.
const scriptMessageOpcode int32 = 2

// ScriptRefs is how a caller resolves the identifiers a script names.
//
// Units maps a placed unit's own id — the type-6 record's identifier word, which
// is what a below-band Target_Unit names — to the entity that record became. It
// is a lookup and is never iterated, so it puts no map iteration order on any
// path that reaches a world.
//
// Hero binds 10001 and Companion binds 10002. Roles binds other explicitly
// identified hero-band subjects and the name band's values 11001..11008, which
// the caller fills from the party and the map's actors; none is a raw party
// subscript. Presence flags and map membership distinguish entity zero from
// absence.
//
// Records says the compile is a complete binding: any failed reference omits
// its node (TRIG-251, R2-ENGINE-044). A nil Groups or Players looks no such
// value up. Endpoint-only compiles leave Records clear. Roster says the hero
// band was resolved against the roster the binder sees at mission load: the
// endpoint-only compile of a LOAD has Records clear and keeps the saved
// program's shape, so a node naming a hero-band value the roster leaves
// unresolved is not built (TRIG-HEROFAIL-078).
//
// Structures maps a type-4 record's own +0x12 word (`alm.Object.Field12`,
// `ALM-TRIG-046`) to the structure it became, on Units' own terms (1033 B3):
// a Target_Structure parameter names one of these words, read with its sign
// (StructureKey), and nothing else, there being no hero band and no static
// table for this reference kind.
type ScriptRefs struct {
	Records         bool
	Groups, Players map[uint32]bool
	Units           map[uint16]sim.EntityID
	Hero            sim.EntityID
	HasHero         bool
	Companion       sim.EntityID
	HasCompanion    bool
	Roles           map[uint32]sim.EntityID
	Roster          bool
	// PartyHeroes says the party group value (scriptprofile.PartyHeroesGroup)
	// resolves: the binding saw a party on a map whose player capacity is one.
	// Without it a node naming that value carries no group, as an unresolved
	// hero-band value carries no unit.
	PartyHeroes bool
	// AbsentHero says the main hero role (10001) is deliberately bound to
	// nobody, a guest mission whose party leaves him out. A check naming it
	// is false and never fires its trigger; an action naming it does nothing.
	AbsentHero bool
	Structures map[uint16]sim.StructureID
	// ZeroHealthBodies are the entities the map places at health exactly 0.
	ZeroHealthBodies map[sim.EntityID]bool
	// OwnItems are the codes the compiled script holds for the items of own
	// materials the map's script names (OwnScriptItems).
	OwnItems map[data.ItemCode]uint16
}

// ScriptZeroHealthBodies lists the bound placements authored at health 0.
func ScriptZeroHealthBodies(m *alm.Map, units map[uint16]sim.EntityID) map[sim.EntityID]bool {
	bodies := make(map[sim.EntityID]bool)
	for i, u := range m.Units {
		if id, ok := units[u.UnitID]; ok && u.HasCurrentHP && u.CurrentHP == 0 {
			// A restored registry can number the body independently of the map.
			if uint64(id) < uint64(len(m.Units)) && m.Units[id].UnitID == u.UnitID && id != sim.EntityID(i) {
				continue
			}
			bodies[id] = true
		}
	}
	return bodies
}

// ScriptUnits binds a unit number to its placement index. With a table the
// loader excludes refused placements. A map-only dump keeps the raw records.
//
// A duplicate identifier keeps the LAST record in the original's walk: the
// binder fills its unit map from each player's actor list in turn and a repeated
// key overwrites (UNIT-BIND-131). The walk visits players in roster order, taken
// here as ascending owner, and each player's actors in placement order, so the
// later record of the greater owner answers. Nothing in the shipped campaign
// needs the rule (the words are distinct per map); it is here so a customised
// map binds as the original does and not by iteration.
//
// THE PARTY IS THE SECOND SOURCE OF ENTRIES, and it exists because a resume
// takes records OUT of the map. A character restored from an original save
// can be a person the map placed and the player then took into his own
// group; the resume withdraws that record so one person does not become two
// entities, and the id the script names then belongs to nobody on the map. A
// member whose Saved names a unit contributes that id bound to the entity he
// becomes, so the reference follows the person rather than the record. A
// fresh entry withdraws a party member's own placement alike (PlacedUnit).
//
// A NIL PARTY IS THE MAP ALONE, which is what a caller holding no party — the
// almtool script dump — has always been given. A member's entry OVERWRITES a
// surviving record's: the two collide only where a claimed record was not
// withdrawn, and the commandable figure is the one a script arm should measure.
func ScriptUnits(m *alm.Map, party []PartyMember, tables ...*Table) map[uint16]sim.EntityID {
	if m == nil && len(party) == 0 {
		return nil
	}
	out := placementUnits(m, true, tables...)
	for i := range party {
		if id := savedMapUnitID(party[i]); id != 0 {
			out[id] = PartyEntity(m, i)
		}
	}
	return out
}

// Scripts walk each owner in turn. Goods walk the registry in placement order.
func placementUnits(m *alm.Map, byOwner bool, tables ...*Table) map[uint16]sim.EntityID {
	out := make(map[uint16]sim.EntityID)
	if m == nil || len(m.Units) == 0 {
		return out
	}
	var fates []PlacementFate
	if len(tables) != 0 {
		fates = PlacementFates(m, tables[0])
	}
	for i, u := range m.Units {
		if fates != nil && fates[i].Refusal != Kept {
			continue
		}
		if j, seen := out[u.UnitID]; byOwner && seen && m.Units[j].Owner > u.Owner {
			continue
		}
		out[u.UnitID] = sim.EntityID(i)
	}
	return out
}

// ScriptStructures is the structure-id table over the entity ids a world's
// structure list assigns: type-4 record i becomes StructureID(i)
// (Structures, fromalm.go), so this pairs each record's own +0x12 word
// with that index, on ScriptUnits' own terms.
//
// A repeated word keeps the last record of the file (TRIG-315, TRIG-462).
func ScriptStructures(m *alm.Map) map[uint16]sim.StructureID {
	if m == nil || len(m.Objects) == 0 {
		return nil
	}
	out := make(map[uint16]sim.StructureID, len(m.Objects))
	for i, o := range m.Objects {
		out[o.Field12] = sim.StructureID(i)
	}
	return out
}

// ScriptRaise is one announcement a trigger raises when it fires: the trigger's
// LATCH — its position in the map's own trigger array, the same number the
// compiled trigger carries and the same subscript the world's latch array is
// indexed by — and the event number the action names.
//
// It is reported from the builder because this is where an authored action id
// and its compiled instant are joined. A build-time action has no runtime slot
// at all and therefore contributes neither a raise nor a compiled trigger slot.
type ScriptRaise struct {
	Latch int32
	Event int32
}

// ScriptRefKind names which of the lookup id spaces a ScriptUnresolved value
// came from. It exists because Value alone does not say: a Target_Unit id and
// a Target_Structure id overlap in range, and a renderer that reports the miss
// to a human must know which table it failed to resolve in, not only that it
// failed (1033 follow-up W-1).
type ScriptRefKind uint8

const (
	ScriptRefUnit ScriptRefKind = iota
	ScriptRefStructure
	ScriptRefGroup
	ScriptRefPlayer
)

// String names the reference kind, so a renderer can use a ScriptRefKind
// directly in a format verb instead of holding its own copy of the two names.
func (k ScriptRefKind) String() string {
	switch k {
	case ScriptRefStructure:
		return "structure"
	case ScriptRefGroup:
		return "group"
	case ScriptRefPlayer:
		return "player"
	}
	return "unit"
}

// lateKind names a late reference's parameter type.
func lateKind(t uint32) ScriptRefKind {
	switch t {
	case typeGroup:
		return ScriptRefGroup
	case typePlayer:
		return ScriptRefPlayer
	}
	return ScriptRefUnit
}

// ScriptUnresolved is one reference the binder could not resolve: which node,
// which id space, and the value it named.
type ScriptUnresolved struct {
	Condition       bool // false for an action node
	Kind            ScriptRefKind
	NodeID          uint32
	Opcode          uint32
	Value           uint32
	PlayerParameter int
}

type ScriptSlotIssueKind uint8

const (
	ScriptSlotHalfLeft ScriptSlotIssueKind = iota
	ScriptSlotHalfRight
	ScriptSlotMissingCondition
	ScriptSlotMissingAction
)

type ScriptSlotIssue struct {
	Trigger int
	Slot    int
	Kind    ScriptSlotIssueKind
}

func scriptSlotEmpty(id uint32) bool { return id == 0 || id == math.MaxUint32 }

// ScriptReport is everything the compile did that the compiled program cannot
// say for itself.
//
// PackedCoordinates is the drop table the builder consumed: where the player's
// party is placed, each the word low8(Value[0]) | low8(Value[1])<<8 the drop
// action stores. It is carried rather than acted on, because putting a party on
// a map is not this package's business — it is reported so the tier that does
// that work has it without re-walking the script (TRIG-DROP-013, R2-ENGINE-2650).
//
// DroppedTriggers names, by MAP POSITION, the triggers the builder did not build
// at all: a trigger whose first condition pair's left id is zero is dropped
// whole before anything is built. Twenty-three of the shipped corpus's 421 are.
//
// DiscardedActions names the build-time action opcodes that reached no arm: the
// object-construction form, and anything else at or above the build-time floor,
// which the engine drops with no message.
//
// Unresolved lists failed lookups. OmittedActions and OmittedChecks name
// the nodes left out of the program. A partial compile may report a miss
// while keeping the node for later endpoint binding.
//
// Raises lists announcements in trigger order and then in action-slot order.
type ScriptReport struct {
	PackedCoordinates   []uint16
	OmittedActions      []uint32
	OmittedChecks       []uint32
	OmittedTriggers     []int
	DroppedTriggers     []int
	LostOnce            []int
	BuildActionTriggers []int
	SlotIssues          []ScriptSlotIssue
	DuplicateIDs        int
	DiscardedActions    []uint32
	Unresolved          []ScriptUnresolved
	// Late lists the second game's late references: 8000..9999 under a group,
	// player or unit parameter. They bind nothing and drop no node
	// (R2-ENGINE-1697).
	Late   []ScriptUnresolved
	Raises []ScriptRaise
	// Dialogues are the dialogue names the interactive message actions of an
	// extended script carry, in first-use order; a raise whose Event is
	// InteractiveEvent(i) opens Dialogues[i].
	Dialogues []string
	// ActionOf and CheckOf map an extended script's action and condition node
	// ids to the compiled instant subscript and check subscript they became,
	// so a dialogue reply can name nodes of the map's own script.
	ActionOf, CheckOf map[uint32]int32
	// SecondGroups are the compiled actions that name a second group.
	SecondGroups []sim.OutpostRef
}

// The message action's second parameter: 0 shows the event text page as the
// original does, InteractiveMessage names a dialogue file in the node's label.
const InteractiveMessage int32 = scriptprofile.InteractiveParam

// interactiveEventBase is where the event numbers of interactive dialogues
// begin, far above any event text number an install or a mod names.
const interactiveEventBase int32 = 1 << 20

// InteractiveEvent is the event number a raise carries for dialogue i of
// ScriptReport.Dialogues.
func InteractiveEvent(i int) int32 { return interactiveEventBase + int32(i) }

// InteractiveIndex is the dialogue index an event number names, and whether
// it names one.
func InteractiveIndex(event int32) (int, bool) {
	if event < interactiveEventBase {
		return 0, false
	}
	return int(event - interactiveEventBase), true
}

// Empty reports whether the compile had nothing to say.
func (r ScriptReport) Empty() bool {
	return len(r.OmittedTriggers) == 0 && len(r.OmittedActions) == 0 && len(r.OmittedChecks) == 0 && len(r.PackedCoordinates) == 0 && len(r.DroppedTriggers) == 0 &&
		len(r.DiscardedActions) == 0 && len(r.Unresolved) == 0 && len(r.LostOnce) == 0 && len(r.BuildActionTriggers) == 0 &&
		len(r.SlotIssues) == 0 && r.DuplicateIDs == 0 &&
		len(r.Raises) == 0
}

// MapReferences includes extended scripts and early refusals (DIV-3177).
func (r ScriptReport) MapReferences(m *alm.Map, src alm.Script, p scriptprofile.Profile, compileErr error) []ScriptUnresolved {
	if compileErr == nil && BindsScriptRecords(p) {
		return r.Unresolved
	}
	var out []ScriptUnresolved
	for _, u := range r.Unresolved {
		if u.Kind != ScriptRefGroup && u.Kind != ScriptRefPlayer {
			out = append(out, u)
		}
	}
	records := MapScriptRecords(m)
	var names ScriptReport
	check := func(nodes []alm.ScriptNode, condition bool) {
		for _, n := range nodes {
			if !BindsScriptParams(n, condition, !src.Extended) {
				continue
			}
			names.Unresolved, names.Late = names.Unresolved[:0], names.Late[:0]
			bindScriptParams(n, records, &names, condition, p)
			for _, u := range names.Unresolved {
				if u.Kind == ScriptRefPlayer || u.Kind == ScriptRefGroup && (!src.Extended || u.Value != 0) {
					out = append(out, u)
				}
			}
		}
	}
	check(src.Actions, false)
	check(src.Conditions, true)
	return out
}

// ScriptCompiler is one game's script compiler row: the operation vocabulary
// whose profile rules its nodes, and the constructor of that game's script.
// Compile and CompileFrom are the one compiler every row runs.
type ScriptCompiler struct {
	ops   scriptprofile.Ops
	build func([]sim.ScriptCheck, []sim.ScriptInstant, []sim.ScriptTrigger) (*sim.Script, error)
}

var (
	// FirstGameScript compiles the first game's scripts.
	FirstGameScript = ScriptCompiler{ops: scriptprofile.OpsFirst, build: sim.NewScript}
	// SecondGameScript compiles the second game's scripts.
	SecondGameScript = ScriptCompiler{ops: scriptprofile.OpsSecond, build: sim.NewROM2Script}
)

// scriptCompilers is the compiler of each map grammar.
var scriptCompilers = [...]*ScriptCompiler{alm.FirstFormat: &FirstGameScript, alm.SecondFormat: &SecondGameScript}

// ScriptCompilerOf is the compiler of the scripts of a map in grammar f.
func ScriptCompilerOf(f alm.Format) ScriptCompiler { return *scriptCompilers[f] }

// OperationName is the name of an operation in the compiler's vocabulary.
func (c ScriptCompiler) OperationName(condition bool, opcode uint32) string {
	return ScriptOperationNameIn(c.ops, condition, opcode)
}

// Compile compiles a map's script into the program pkg/sim runs.
//
// A map carrying no script compiles to no script and an empty report, which is
// not an error: ten of the shipped corpus's loose maps author nothing that can
// win, and a map with no type-7 record at all is the loader's own skipped arm.
//
// THREE PASSES, in the builder's own order:
//
//  1. the ACTIONS, each becoming an instant, except the two forms the builder
//     consumes at load time and the ones it discards;
//  2. the CONDITIONS, each taking the NEXT REGISTER in list order — a runtime
//     check and a constant alike, which is why a mission variable and a check
//     result share one array and why a map may author a variable index that a
//     check overwrites every pass;
//  3. the TRIGGERS, each becoming a pattern, resolving its slots to the
//     subscripts the first two passes assigned.
//
// A NODE THE BINDER DOES NOT BUILD takes no subscript and no register, so
// every later node takes the one before it, and a slot or pair naming it
// resolves to subscript or register 0 (TRIG-BIND-010, TRIG-M100-096). Which
// nodes those are is bound.unbuilt's one rule. A first-game condition above
// the constant's opcode names the next condition's register instead
// (TRIG-BINDORDER-101). A complete binding uses the
// supplied record sets, defaulting groups and players to the map's own.
func (c ScriptCompiler) Compile(m *alm.Map, refs ScriptRefs) (*sim.Script, ScriptReport, error) {
	if m == nil {
		return nil, ScriptReport{}, nil
	}
	src, err := m.Script()
	if err != nil {
		return nil, ScriptReport{}, err
	}
	p := scriptprofile.For(c.ops, src.Extended)
	if p.AliveHeldBody {
		refs.ZeroHealthBodies = ScriptZeroHealthBodies(m, refs.Units)
	}
	refs.BindMapRecords(m, p)
	return c.CompileFrom(src, refs)
}

// CompileFrom is Compile over a script already decoded, and it is where the
// three passes are. The two are separate entry points for the reason FromALM
// and FromALMWith are: one is what a caller holding a map reaches for, and the
// other is what a caller holding the script itself — or building one — needs,
// without a map to route it through. A profile whose alive check reads the
// held body takes the map's zero-health placements from Compile only.
func (c ScriptCompiler) CompileFrom(src alm.Script, refs ScriptRefs) (*sim.Script, ScriptReport, error) {
	return compileScriptFrom(src, refs, c.ops, c.build)
}

// compileScriptFrom compiles src under the profile of operations ops, the
// game's rules for its nodes, on the machine src's record chooses, and hands
// the records of an original program to build, the constructor of that
// game's script.
func compileScriptFrom(src alm.Script, refs ScriptRefs, ops scriptprofile.Ops,
	build func([]sim.ScriptCheck, []sim.ScriptInstant, []sim.ScriptTrigger) (*sim.Script, error)) (*sim.Script, ScriptReport, error) {
	p := scriptprofile.For(ops, src.Extended)
	var rep ScriptReport
	if emptyBodies[p.Empty](src) {
		return nil, rep, nil
	}

	// ---- pass 1: the actions.
	instants := make([]sim.ScriptInstant, 0, len(src.Actions))
	instantOf := make(map[uint32]int32, len(src.Actions))
	actionIDs := make(map[uint32]bool, len(src.Actions))
	buildTime := make(map[uint32]bool)
	// emptied: the absent main hero's actions, whose trigger slot stays empty.
	emptied := make(map[uint32]bool)
	var leftOut []sim.ScriptNames
	slot := int32(-1)
	for _, n := range src.Actions {
		if actionIDs[n.ID] {
			rep.DuplicateIDs++
		}
		actionIDs[n.ID] = true
		var args [10]int32
		var refd bound
		if BindsScriptParams(n, false, false) {
			args, refd = bindScriptParams(n, refs, &rep, false, p)
		}
		if RuntimeAction(n) {
			slot++
		} else {
			buildTime[n.ID] = true
			switch n.Opcode {
			case ScriptDropOpcode:
				// The drop location, low byte of each stored value.
				rep.PackedCoordinates = append(rep.PackedCoordinates, ScriptDropCell(n).packed())
			default:
				// The object-construction form and anything else above the
				// floor: consumed or discarded by the builder, never dispatched.
				rep.DiscardedActions = append(rep.DiscardedActions, n.Opcode)
			}
			continue
		}
		if err := againromNodeNamesUnit(n, false, refd); err != nil {
			return nil, rep, err
		}
		if refd.absentHero {
			emptied[n.ID] = true
		}
		if refd.unbuilt(refs) {
			rep.OmittedActions = append(rep.OmittedActions, n.ID)
			leftOut = append(leftOut, refd.names())
			continue
		}
		instantOf[n.ID] = int32(len(instants))
		if refd.hasGroup2 {
			rep.SecondGroups = append(rep.SecondGroups, sim.OutpostRef{Group: refd.group2, Action: int32(len(instants))})
		}
		if src.Extended && scriptprofile.InteractiveDialogue(n.Opcode, args[1]) {
			at := slices.Index(rep.Dialogues, n.Label)
			if at < 0 {
				at = len(rep.Dialogues)
				rep.Dialogues = append(rep.Dialogues, n.Label)
			}
			args[0] = InteractiveEvent(at)
		}
		var source int32
		if p.InstantSlots {
			source = slot
		}
		instants = append(instants, sim.ScriptInstant{
			Slot: source, Op: int32(n.Opcode), Args: args,
			Unit: refd.unit, HasUnit: refd.hasUnit,
			Unit2: refd.unit2, HasUnit2: refd.hasUnit2,
			Group: refd.group, HasGroup: refd.hasGroup,
			Player: refd.player, HasPlayer: refd.hasPlayer,
			Item: refd.item, HasItem: refd.hasItem,
			Structure: refd.structure, HasStructure: refd.hasStructure,
			LateGroup: refd.lateGroup,
		})
	}

	// ---- pass 2: the conditions.
	checks := make([]sim.ScriptCheck, 0, len(src.Conditions))
	registerOf := make(map[uint32]int32, len(src.Conditions))
	condIDs := make(map[uint32]bool, len(src.Conditions))
	absentChecks := make(map[uint32]bool)
	original := refs.Records && !src.Extended
	for _, n := range src.Conditions {
		if condIDs[n.ID] {
			rep.DuplicateIDs++
		}
		condIDs[n.ID] = true
		var args [10]int32
		var refd bound
		switch {
		case BindsScriptParams(n, true, original):
			args, refd = bindScriptParams(n, refs, &rep, true, p)
		case n.Opcode == scriptConstOpcode:
			args[0] = int32(n.Value[0])
		default:
			// TRIG-BINDORDER-101: keep the next register without consuming it.
			registerOf[n.ID] = int32(len(checks))
			continue
		}
		if p.AliveHeldBody && int32(n.Opcode) == sim.ScriptCheckAlive {
			args[sim.ScriptAliveHeldBody] = 0
			if refd.hasUnit && refs.ZeroHealthBodies[refd.unit] {
				args[sim.ScriptAliveHeldBody] = 1
			}
		}
		if err := againromNodeNamesUnit(n, true, refd); err != nil {
			return nil, rep, err
		}
		if refd.unbuilt(refs) {
			if !src.Extended {
				registerOf[n.ID] = 0
			} else if !refd.absentHero {
				registerOf[n.ID] = sim.ScriptNone
			}
			if refd.absentHero {
				absentChecks[n.ID] = true
			}
			rep.OmittedChecks = append(rep.OmittedChecks, n.ID)
			if int32(n.Opcode) != sim.ScriptCheckGroupCount {
				leftOut = append(leftOut, refd.names().OfCheck())
			}
			continue
		}
		reg := int32(len(checks))
		registerOf[n.ID] = reg
		checks = append(checks, sim.ScriptCheck{
			Op: int32(n.Opcode), Register: reg, Args: args,
			Unit: refd.unit, HasUnit: refd.hasUnit,
			Unit2: refd.unit2, HasUnit2: refd.hasUnit2,
			Group: refd.group, HasGroup: refd.hasGroup,
			Player: refd.player, HasPlayer: refd.hasPlayer,
			Player2: refd.player2, HasPlayer2: refd.hasPlayer2,
			// THE ITEM REFERENCE. bindParams has decoded it for a condition node
			// since 0156, on the same pass and through the same arm the action nodes
			// above use; this record dropped it until check opcode 17 needed it.
			// Nothing about the decode changes -- the same Target_Item value reaches
			// the same ScriptItemCode transform whichever node kind carries it.
			Item: refd.item, HasItem: refd.hasItem,
			// THE STRUCTURE REFERENCE (1033 B3), on the item reference's own
			// terms above: resolved by bindParams on the same pass.
			Structure: refd.structure, HasStructure: refd.hasStructure,
			Late: refd.late > 0,
		})
	}

	// ---- pass 3: the triggers.
	triggers := make([]sim.ScriptTrigger, 0, len(src.Triggers))
	for i, t := range src.Triggers {
		if triggerOnAbsentHero(t, absentChecks) {
			rep.OmittedTriggers = append(rep.OmittedTriggers, i)
			continue
		}
		dropped := DropsTrigger(t, src.Extended)
		if !dropped && slices.ContainsFunc(t.Acts, func(id uint32) bool { return id != 0 && buildTime[id] }) {
			rep.BuildActionTriggers = append(rep.BuildActionTriggers, i)
		}
		if src.Extended {
			triggers = append(triggers, extendedTrigger(i, t, registerOf, instantOf, buildTime, condIDs, actionIDs, &rep))
			continue
		}
		if t.Pairs() > len(sim.ScriptTrigger{}.Pairs) || len(t.Acts) > len(sim.ScriptTrigger{}.Instants) {
			return nil, rep, fmt.Errorf("mapload: trigger %d holds %d pairs and %d actions, past the record's %d and %d",
				i, t.Pairs(), len(t.Acts), len(sim.ScriptTrigger{}.Pairs), len(sim.ScriptTrigger{}.Instants))
		}
		if dropped {
			if _, right, _ := t.Pair(0); !scriptSlotEmpty(right) {
				rep.SlotIssues = append(rep.SlotIssues, ScriptSlotIssue{Trigger: i, Slot: 0, Kind: ScriptSlotHalfLeft})
			}
			rep.DroppedTriggers = append(rep.DroppedTriggers, i)
			continue
		}
		var out sim.ScriptTrigger
		// The latch is the trigger's position in the MAP's array, not in this
		// slice — a dropped trigger leaves its latch unused rather than shifting
		// every later one onto its neighbour's.
		out.Latch = int32(i)
		for k := range out.Pairs {
			left, right, cmp := t.Pair(k)
			// Only a pair with BOTH ids set is a pair. The corpus has no
			// half-empty one, and an unset slot is no comparison rather than a
			// comparison against register zero.
			if left == 0 || right == 0 {
				if left == 0 && !scriptSlotEmpty(right) {
					rep.SlotIssues = append(rep.SlotIssues, ScriptSlotIssue{Trigger: i, Slot: k, Kind: ScriptSlotHalfLeft})
				} else if right == 0 && !scriptSlotEmpty(left) {
					rep.SlotIssues = append(rep.SlotIssues, ScriptSlotIssue{Trigger: i, Slot: k, Kind: ScriptSlotHalfRight})
				}
				continue
			}
			if !scriptSlotEmpty(left) && !condIDs[left] || !scriptSlotEmpty(right) && !condIDs[right] {
				rep.SlotIssues = append(rep.SlotIssues, ScriptSlotIssue{Trigger: i, Slot: k, Kind: ScriptSlotMissingCondition})
			}
			_, lok := registerOf[left]
			_, rok := registerOf[right]
			if onceBodies[p.Once](lok, rok) {
				out.Once = t.Once != 0
			}
			out.Pairs[k] = sim.ScriptPair{
				Left:  lookupOr0(registerOf, left),
				Right: lookupOr0(registerOf, right),
				Cmp:   int32(cmp),
				Used:  true,
			}
		}
		for k := range out.Instants {
			act := t.Act(k)
			out.Instants[k] = sim.ScriptNone
			if act == 0 {
				continue
			}
			if !scriptSlotEmpty(act) && !actionIDs[act] {
				rep.SlotIssues = append(rep.SlotIssues, ScriptSlotIssue{Trigger: i, Slot: k, Kind: ScriptSlotMissingAction})
			}
			if emptied[act] {
				continue
			}
			// An id that names no built instant resolves to subscript 0, the
			// id-to-subscript table's miss value. The drop location and the
			// other build-time forms are never built, so a slot naming one runs
			// the first built action (TRIG-BINDORDER-101, R2-ENGINE-5702). With
			// nothing built the slot is left empty.
			if len(instants) == 0 {
				continue
			}
			out.Instants[k] = lookupOr0(instantOf, act)
		}
		if t.Once != 0 && !out.Once {
			rep.LostOnce = append(rep.LostOnce, i)
		}
		triggers = append(triggers, out)
	}

	rep.Raises = ScriptRaises(src, instants, triggers)
	if src.Extended {
		rep.ActionOf, rep.CheckOf = instantOf, registerOf
	}
	compile := build
	if src.Extended {
		compile = func(c []sim.ScriptCheck, in []sim.ScriptInstant, t []sim.ScriptTrigger) (*sim.Script, error) {
			return sim.NewExtendedScript(sim.DialectOf(ops), int32(src.Variables), c, in, t)
		}
	}
	s, err := compile(checks, instants, triggers)
	if err != nil {
		return nil, rep, fmt.Errorf("mapload: compiling the map's script: %w", err)
	}
	s.NameLeftOut(leftOut)
	return s, rep, nil
}

// ScriptRaises reads the slots of the running program, including a program
// restored from SAV. A slot that names an unbuilt or a missing action
// announces instant zero (TRIG-BINDORDER-101).
// Extended slots already omit misses.
func ScriptRaises(src alm.Script, instants []sim.ScriptInstant, triggers []sim.ScriptTrigger) []ScriptRaise {
	var out []ScriptRaise
	for _, tr := range triggers {
		slots := tr.Instants[:]
		if src.Extended {
			slots = tr.Actions
		} else if tr.Latch < 0 || int(tr.Latch) >= len(src.Triggers) {
			continue
		}
		for _, idx := range slots {
			if idx < 0 || int(idx) >= len(instants) || instants[idx].Op != scriptMessageOpcode {
				continue
			}
			out = append(out, ScriptRaise{Latch: tr.Latch, Event: instants[idx].Args[0]})
		}
	}
	return out
}

// extendedTrigger compiles trigger i of the Againrom script record: every
// condition with its group, every action in order, the latch at the map
// position. A condition id naming no built check reads ScriptNone, which
// holds 0; an action id naming no built instant runs nothing.
func extendedTrigger(i int, t alm.ScriptTrigger, registerOf, instantOf map[uint32]int32, buildTime, condIDs, actionIDs map[uint32]bool, rep *ScriptReport) sim.ScriptTrigger {
	out := sim.ScriptTrigger{Once: t.Once != 0, Latch: int32(i)}
	for k := range out.Instants {
		out.Instants[k] = sim.ScriptNone
	}
	result := func(id uint32) int32 {
		if r, ok := registerOf[id]; ok {
			return r
		}
		return sim.ScriptNone
	}
	for k := range t.Pairs() {
		left, right, cmp := t.Pair(k)
		if !scriptSlotEmpty(left) && !condIDs[left] || !scriptSlotEmpty(right) && !condIDs[right] {
			rep.SlotIssues = append(rep.SlotIssues, ScriptSlotIssue{Trigger: i, Slot: k, Kind: ScriptSlotMissingCondition})
		}
		out.Conditions = append(out.Conditions, sim.ScriptPair{
			Left: result(left), Right: result(right), Cmp: int32(cmp), Used: true, Group: int32(t.GroupOf(k)),
		})
	}
	for k, act := range t.Acts {
		if !scriptSlotEmpty(act) && !actionIDs[act] {
			rep.SlotIssues = append(rep.SlotIssues, ScriptSlotIssue{Trigger: i, Slot: k, Kind: ScriptSlotMissingAction})
		}
		idx, hit := instantOf[act]
		if buildTime[act] || !hit {
			continue
		}
		out.Actions = append(out.Actions, idx)
	}
	return out
}

// againromNodeNamesUnit refuses an Againrom node (DIV-4009) that names no
// unit: both read one unit, and a node without a unit slot is a malformed map
// rather than an unresolved reference.
func againromNodeNamesUnit(n alm.ScriptNode, cond bool, b bound) error {
	op := int32(n.Opcode)
	if b.seenUnit > 0 || cond && op != sim.ScriptCheckHealthBelow || !cond && op != sim.ScriptInstantUndying {
		return nil
	}
	return fmt.Errorf("mapload: script node %d (%s) names no unit", n.ID, ScriptOperationName(cond, n.Opcode))
}

// lookupOr0 is the id-to-subscript table's own behaviour: a hit, or subscript 0.
func lookupOr0(tbl map[uint32]int32, id uint32) int32 {
	if v, ok := tbl[id]; ok {
		return v
	}
	return 0
}

// DropsTrigger reports an original record dropped for its empty first left slot.
func DropsTrigger(t alm.ScriptTrigger, extended bool) bool {
	first, _, _ := t.Pair(0)
	return !extended && first == 0
}

// triggerOnAbsentHero reports a trigger with a pair naming a check on the
// absent main hero: it is dropped whole and reported.
func triggerOnAbsentHero(t alm.ScriptTrigger, absentChecks map[uint32]bool) bool {
	for k := range t.Pairs() {
		if left, right, _ := t.Pair(k); absentChecks[left] || absentChecks[right] {
			return true
		}
	}
	return false
}

// unbuilt is the one omission rule: a node the binder does not build takes no
// subscript and no register, and a slot or pair naming it resolves to 0
// (TRIG-BIND-010). Records is a complete binding, so any failed reference
// omits the node; Roster stays for the endpoint-only compile of a LOAD, which
// has Records clear and keeps the saved program's shape.
func (b bound) unbuilt(refs ScriptRefs) bool {
	return b.absentHero || refs.Records && b.failed || refs.Roster && b.roleFailed
}

// bound is the reference half of one node's parameter block.
type bound struct {
	failed            bool
	roleFailed        bool
	absentHero        bool
	unit, unit2       sim.EntityID
	hasUnit, hasUnit2 bool
	seenUnit          int

	group, group2       uint32
	hasGroup, hasGroup2 bool

	player, player2       uint32
	hasPlayer, hasPlayer2 bool
	seenPlayer            int

	item    uint16
	hasItem bool

	structure    sim.StructureID
	hasStructure bool

	// late counts the second game's late references (lateReference); a group
	// slot a late reference took is spent like a carried one.
	late      int
	groupSeen bool
	lateGroup bool
}

// names is what the record names, for a record left out.
func (b bound) names() sim.ScriptNames {
	return sim.ScriptNames{Unit: b.unit, Unit2: b.unit2, HasUnit: b.hasUnit, HasUnit2: b.hasUnit2,
		Group: b.group, HasGroup: b.hasGroup}
}

// lateReference reports a second-game value the compiler leaves for the
// session table: 8000..9999 under a group, player or unit parameter. The node
// is built with the reference unset and its late count raised (R2-ENGINE-1684,
// R2-ENGINE-1697).
func lateReference(p scriptprofile.Profile, t, v uint32) bool {
	return lateBodies[p.Late](p, t, v)
}

// LateReference reports whether value v of the parameter type code t is left
// for the session table under profile p, so that it names no placement the map
// can be checked against.
func LateReference(p scriptprofile.Profile, t, v uint32) bool { return lateReference(p, t, v) }

// ScriptItemCode is the item code a node's Target_Item value v names: the
// low word is the game's own, the high one the number of an own material.
func ScriptItemCode(v uint32) data.ItemCode {
	return data.WideCode(alm.ScriptItem(v))
}

// ScriptItemValue is the Target_Item value of code, ScriptItemCode's inverse.
func ScriptItemValue(code data.ItemCode) uint32 {
	return alm.ScriptItemValue(code.Word(), code.Own())
}

// OwnScriptItems gives each item of an own material of t that m's script names
// a code of class 15, which no item has, so a record's sixteen bits hold it.
// The numbers follow the script's order; nil where the script names none.
func OwnScriptItems(m *alm.Map, t *Table) map[data.ItemCode]uint16 {
	if m == nil || t == nil || t.Materials == nil || t.Materials.Len() <= data.ShopMaterials {
		return nil
	}
	src, err := m.Script()
	if err != nil {
		return nil
	}
	var out map[data.ItemCode]uint16
	for _, nodes := range [][]alm.ScriptNode{src.Actions, src.Conditions} {
		for _, n := range nodes {
			for i, typ := range n.Type {
				code := ScriptItemCode(n.Value[i])
				if typ != typeItem || code.Own() == 0 || t.heldMaterial(code).Own() == 0 || out[code] != 0 || len(out) == 1<<12 {
					continue
				}
				if out == nil {
					out = map[data.ItemCode]uint16{}
				}
				k := len(out)
				out[code] = uint16(k>>8<<12 | 0xf<<8 | k&0xff)
			}
		}
	}
	return out
}

// plainParams are the node's parameters that name nothing, in slot order.
func plainParams(n alm.ScriptNode) (args [10]int32) {
	next := 0
	for i, t := range n.Type {
		if isPlainParam(t) {
			args[next] = int32(n.Value[i])
			next++
		}
	}
	return args
}

func bindScriptParams(n alm.ScriptNode, refs ScriptRefs, rep *ScriptReport, cond bool, p scriptprofile.Profile) ([10]int32, bound) {
	args := plainParams(n)
	var b bound
	miss := func(kind ScriptRefKind, v uint32, playerParameter int) {
		b.failed = true
		rep.Unresolved = append(rep.Unresolved, ScriptUnresolved{
			Condition: cond, Kind: kind, NodeID: n.ID, Opcode: n.Opcode, Value: v, PlayerParameter: playerParameter})
	}
	for i := 0; i < 10; i++ {
		t := n.Type[i]
		v := n.Value[i]
		switch {
		case isPlainParam(t): // plainParams took it
		case lateReference(p, t, v):
			// The session table these slots read is zeroed at session start and
			// has no writer, so the reference stays absent (R2-ENGINE-1697).
			b.late++
			rep.Late = append(rep.Late, ScriptUnresolved{Condition: cond, Kind: lateKind(t), NodeID: n.ID, Opcode: n.Opcode, Value: v})
			switch t {
			case typeUnit:
				b.seenUnit++
			case typePlayer:
				b.seenPlayer++
			default:
				b.groupSeen, b.lateGroup = true, true
			}
		case t == typeUnit:
			id, ok := unitBodies[p.Units](v, refs)
			if !ok {
				miss(ScriptRefUnit, v, 0)
				b.roleFailed = b.roleFailed || v >= ScriptHeroBandLow && v <= scriptHeroBandHigh
				b.absentHero = b.absentHero || refs.AbsentHero && v == ScriptHeroBandLow
			}
			switch b.seenUnit {
			case 0:
				b.unit, b.hasUnit = id, ok
			case 1:
				b.unit2, b.hasUnit2 = id, ok
			}
			b.seenUnit++
		case t == typeGroup:
			if refs.MissingGroup(p, v) {
				miss(ScriptRefGroup, v, 0)
			}
			if !b.groupSeen {
				b.group, b.hasGroup, b.groupSeen = v, v != scriptprofile.PartyHeroesGroup || refs.PartyHeroes, true
			} else if !b.hasGroup2 {
				b.group2, b.hasGroup2 = v, true
			}
		case t == typePlayer:
			if refs.MissingPlayer(v) {
				miss(ScriptRefPlayer, v, i)
			}
			switch b.seenPlayer {
			case 0:
				b.player, b.hasPlayer = v, true
			case 1:
				b.player2, b.hasPlayer2 = v, true
			}
			b.seenPlayer++
		case t == typeItem:
			// Every item slot stores a packed code without a lookup, so the
			// last one holds (TRIG-ITEMBIND-121, R2-ENGINE-1680).
			b.item, b.hasItem = ScriptItemCode(v).Word(), true
			if own, ok := refs.OwnItems[ScriptItemCode(v)]; ok {
				b.item = own
			}
		case t == typeStructure:
			id, ok := refs.Structures[uint16(v)]
			// The number is compared whole with StructureKey (TRIG-383, R2-ENGINE-1725).
			if ok = ok && signedWord(v); !ok {
				miss(ScriptRefStructure, v, 0)
			}
			if p.Structure == scriptprofile.LastStructureSlot || !b.hasStructure {
				b.structure, b.hasStructure = id, ok
			}
		}
	}
	return args, b
}

func resolveROM2Unit(v uint32, refs ScriptRefs) (sim.EntityID, bool) {
	// A map unit numbered into the hero band is not named (R2-ENGINE-5903).
	if v < ScriptHeroBandLow {
		if id, ok := refs.Units[uint16(v)]; ok {
			return id, true
		}
	}
	if v == ScriptHeroBandLow && refs.HasHero {
		return refs.Hero, true
	}
	if v == ScriptHeroBandLow+1 && refs.HasCompanion {
		return refs.Companion, true
	}
	id, ok := refs.Roles[v]
	return id, ok
}

// signedWord reports whether v is a 16-bit number read with its sign, as a
// script compares it in all 32 bits (TRIG-383).
func signedWord(v uint32) bool { return v == uint32(int32(int16(v))) }

// placedUnit is the map unit's number v names: any below the hero band, a
// negative one included (TRIG-383).
func placedUnit(v uint32) (uint16, bool) {
	return uint16(v), int32(v) < ScriptHeroBandLow && signedWord(v)
}

// resolveUnit resolves one Target_Unit value through its three id bands.
func resolveUnit(v uint32, refs ScriptRefs) (sim.EntityID, bool) {
	if word, ok := placedUnit(v); ok {
		id, ok := refs.Units[word]
		return id, ok
	}
	if v <= scriptHeroBandHigh {
		if v == ScriptHeroBandLow && refs.HasHero {
			return refs.Hero, true
		}
		if v == ScriptHeroBandLow+1 && refs.HasCompanion {
			return refs.Companion, true
		}
	}
	// The remaining hero-band values and the name band.
	id, ok := refs.Roles[v]
	return id, ok
}
