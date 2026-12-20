package mapload

// The binder converts decoded type-7 nodes into a sim program once at load time.
// References come from the caller. ROM1 uses its authored identifier bands;
// ROM2 resolves literal units and explicitly supplied party roles, reporting
// missing or dynamic references without inventing a subject.

import (
	"fmt"
	"slices"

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
	typeUnset     uint32 = 0 // the slot carries no parameter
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

func isPlainParam(t uint32) bool {
	return t == typeInt || t == typeX || t == typeY || t == typeConst
}

// runtimeAction reports an action node below the build floor: one that
// takes a source action slot, compiled or omitted.
func runtimeAction(n alm.ScriptNode) bool { return n.Opcode < scriptBuildFloor }

// Compile-time forms do not reach runtime dispatch. ROM1 consumes drop cells;
// ROM2 preserves packed coordinates without assigning an unknown consumer.
const (
	scriptConstOpcode  uint32 = 0x10002 // a CONDITION node: the mission variable's preset
	scriptDropOpcode   uint32 = 0x10002 // an ACTION node: the drop location
	scriptObjectOpcode uint32 = 0x10003
	scriptBuildFloor   uint32 = 0x10002

	// The Target_Unit bands.
	scriptHeroBandLow  = 10001
	scriptHeroBandHigh = 11000
)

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
// identified hero-band subjects; none is a raw party subscript. Presence
// flags and map membership distinguish entity zero from absence.
//
// Roster says the hero band was resolved against the roster the binder sees at
// mission load. Under it a ROM1 node naming a hero-band value the roster
// leaves unresolved is not built (TRIG-HEROFAIL-078); without it every ROM1
// node is built, which is what a compile that only patches endpoints needs.
//
// Structures maps a type-4 record's own +0x12 word (`alm.Object.Field12`,
// `ALM-TRIG-046`) to the structure it became, on Units' own terms (1033 B3):
// a Target_Structure parameter names one of these words and nothing else,
// there being no hero band and no static table for this reference kind.
type ScriptRefs struct {
	Units        map[uint16]sim.EntityID
	Hero         sim.EntityID
	HasHero      bool
	Companion    sim.EntityID
	HasCompanion bool
	Roles        map[uint32]sim.EntityID
	Roster       bool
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
}

// ScriptZeroHealthBodies lists the bound placements authored at health 0.
func ScriptZeroHealthBodies(m *alm.Map, units map[uint16]sim.EntityID) map[sim.EntityID]bool {
	bodies := make(map[sim.EntityID]bool)
	for _, u := range m.Units {
		if id, ok := units[u.UnitID]; ok && u.HasCurrentHP && u.CurrentHP == 0 {
			bodies[id] = true
		}
	}
	return bodies
}

// ScriptUnits is the unit-id table over the entity ids FromALM assigns: the type-6
// record at index i becomes entity i, so this pairs each record's own identifier
// word with that index.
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
// WITHOUT IT THE REFERENCE DOES NOT GO QUIET, IT GOES ZERO. An unresolved check
// is still built and still takes its register, and it returns before writing
// anything; the register keeps its initial zero and a proximity comparison
// against a small constant is then satisfied. Mission 20 resumed from an
// original save declared victory at tick 16 on exactly that arm.
//
// A NIL PARTY IS THE MAP ALONE, which is what a caller holding no party — the
// almtool script dump — has always been given. A member's entry OVERWRITES a
// surviving record's: the two collide only where a claimed record was not
// withdrawn, and the commandable figure is the one a script arm should measure.
func ScriptUnits(m *alm.Map, party []PartyMember) map[uint16]sim.EntityID {
	if m == nil && len(party) == 0 {
		return nil
	}
	var units []alm.Unit
	if m != nil {
		units = m.Units
	}
	out := make(map[uint16]sim.EntityID, len(units)+len(party))
	last := make(map[uint16]int, len(units))
	for i, u := range units {
		if j, seen := last[u.UnitID]; seen && units[j].Owner > u.Owner {
			continue
		}
		last[u.UnitID] = i
		out[u.UnitID] = sim.EntityID(i)
	}
	for i := range party {
		if id := savedMapUnitID(party[i]); id != 0 {
			out[id] = PartyEntity(m, i)
		}
	}
	return out
}

// ScriptStructures is the structure-id table over the entity ids a world's
// structure list assigns: type-4 record i becomes StructureID(i)
// (Structures, fromalm.go), so this pairs each record's own +0x12 word
// with that index, on ScriptUnits' own terms.
//
// A duplicate word keeps the FIRST record carrying it, ScriptUnits' own rule:
// nothing in the shipped corpus needs it, and it is here so a customised map
// cannot make the answer depend on iteration.
func ScriptStructures(m *alm.Map) map[uint16]sim.StructureID {
	if m == nil || len(m.Objects) == 0 {
		return nil
	}
	out := make(map[uint16]sim.StructureID, len(m.Objects))
	for i, o := range m.Objects {
		if _, seen := out[o.Field12]; seen {
			continue
		}
		out[o.Field12] = sim.StructureID(i)
	}
	return out
}

// ScriptCell is a cell a build-time action named.
type ScriptCell struct{ X, Y int32 }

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
	// ScriptRefGroup and ScriptRefPlayer name a late reference's parameter
	// type in ScriptReport.Late; neither id space is ever looked up.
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
	Condition bool // false for an action node
	Kind      ScriptRefKind
	NodeID    uint32
	Opcode    uint32
	Value     uint32
}

// ScriptReport is everything the compile did that the compiled program cannot
// say for itself.
//
// DropCells is the drop table the builder consumed: where the player's party is
// placed. It is carried rather than acted on, because putting a party on a map
// is not this package's business — it is reported so the tier that does that
// work has it without re-walking the script.
//
// DroppedTriggers names, by MAP POSITION, the triggers the builder did not build
// at all: a trigger whose first condition pair's left id is zero is dropped
// whole before anything is built. Twenty-three of the shipped corpus's 421 are.
//
// DiscardedActions names the build-time action opcodes that reached no arm: the
// object-construction form, and anything else at or above the build-time floor,
// which the engine drops with no message.
//
// Unresolved names every reference the binder could not resolve. A node the
// compile omits is also in OmittedActions or OmittedChecks; a node it builds
// measures nothing through that reference, and this is where a consumer finds
// out.
//
// IT IS NOT COVERED BY THE INERT-TRIGGER REPORT, and reading one for the other is
// how this goes unnoticed. Inertness is derived from UNIMPLEMENTED ARMS: a
// trigger is inert when it reads a register no arm of this build writes, and its
// whole evaluation is then skipped. An unresolved reference is the opposite
// shape — the arm IS implemented, so the trigger is live and is evaluated every
// pass, and the check simply returns before writing anything. The register keeps
// its initial ZERO, and a comparison against zero may well HOLD. So an
// unresolved reference does not disarm a trigger; it can arm one that should not
// have fired, and the inert count will say nothing about it.
// Raises is every announcement the built triggers can raise, in trigger order
// and then in action-slot order — see ScriptRaise for why it is published here
// rather than read back off the compiled program.
type ScriptReport struct {
	PackedCoordinates []uint16
	OmittedActions    []uint32
	OmittedChecks     []uint32
	OmittedTriggers   []int
	DropCells         []ScriptCell
	DroppedTriggers   []int
	DiscardedActions  []uint32
	Unresolved        []ScriptUnresolved
	// Late lists the second game's late references: 8000..9999 under a group,
	// player or unit parameter. They bind nothing and drop no node
	// (R2-ENGINE-1697, DIV-2355).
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
	return len(r.OmittedTriggers) == 0 && len(r.OmittedActions) == 0 && len(r.OmittedChecks) == 0 && len(r.PackedCoordinates) == 0 && len(r.DropCells) == 0 && len(r.DroppedTriggers) == 0 &&
		len(r.DiscardedActions) == 0 && len(r.Unresolved) == 0 &&
		len(r.Raises) == 0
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
// nodes those are is bound.unbuilt's one rule. A ROM1 node is unbuilt only
// when refs.Roster says the hero band was resolved against the binding
// roster; a ROM1 below-band unit or structure miss is reported in
// ScriptReport.Unresolved and the node is still built (DIV-2792).
func (c ScriptCompiler) Compile(m *alm.Map, refs ScriptRefs) (*sim.Script, ScriptReport, error) {
	if m == nil {
		return nil, ScriptReport{}, nil
	}
	src, err := m.Script()
	if err != nil {
		return nil, ScriptReport{}, err
	}
	if scriptprofile.For(c.ops, src.Extended).AliveHeldBody {
		refs.ZeroHealthBodies = ScriptZeroHealthBodies(m, refs.Units)
	}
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
	buildTime := make(map[uint32]bool)
	unbuilt := make(map[uint32]bool)
	absentActions := make(map[uint32]bool)
	slot := int32(-1)
	for _, n := range src.Actions {
		var args [10]int32
		var refd bound
		if n.Opcode != scriptDropOpcode || dropBodies[p.Drops].bind {
			args, refd = bindScriptParams(n, refs, &rep, false, p)
		}
		if runtimeAction(n) {
			slot++
		} else {
			buildTime[n.ID] = true
			switch n.Opcode {
			case scriptDropOpcode:
				dropBodies[p.Drops].record(&rep, n, args)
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
			absentActions[n.ID] = true
		}
		if refd.unbuilt(p, refs) {
			omittedBodies[p.OmittedActions](buildTime, unbuilt, n.ID)
			rep.OmittedActions = append(rep.OmittedActions, n.ID)
			continue
		}
		instantOf[n.ID] = int32(len(instants))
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
	omittedChecks := make(map[uint32]bool)
	absentChecks := make(map[uint32]bool)
	for _, n := range src.Conditions {
		row := constBodies[scriptprofile.ConstBound]
		if n.Opcode == scriptConstOpcode {
			row = constBodies[p.Consts]
		}
		args, refd := row.bind(n, refs, &rep, p)
		if p.AliveHeldBody && int32(n.Opcode) == sim.ScriptCheckAlive {
			args[sim.ScriptAliveHeldBody] = 0
			if refd.hasUnit && refs.ZeroHealthBodies[refd.unit] {
				args[sim.ScriptAliveHeldBody] = 1
			}
		}
		if err := againromNodeNamesUnit(n, true, refd); err != nil {
			return nil, rep, err
		}
		if row.omittable && refd.unbuilt(p, refs) {
			if refd.absentHero {
				absentChecks[n.ID] = true
			}
			rep.OmittedChecks = append(rep.OmittedChecks, n.ID)
			omittedChecks[n.ID] = true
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
			// the same scriptItemCodeBase transform whichever node kind carries it.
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
		if triggerOmitBodies[p.TriggerOmit](t, omittedChecks) || triggerOmitBodies[scriptprofile.TriggersOmitOnCheck](t, absentChecks) {
			rep.OmittedTriggers = append(rep.OmittedTriggers, i)
			continue
		}
		if src.Extended {
			triggers = append(triggers, extendedTrigger(i, t, registerOf, instantOf, buildTime, instants, &rep))
			continue
		}
		// A trigger whose FIRST pair's left id is zero is dropped whole, before
		// anything of it is built. It is not a trigger with no condition — that
		// is a trigger whose first pair IS set and whose others are not.
		if t.Pairs() > len(sim.ScriptTrigger{}.Pairs) || len(t.Acts) > len(sim.ScriptTrigger{}.Instants) {
			return nil, rep, fmt.Errorf("mapload: trigger %d holds %d pairs and %d actions, past the record's %d and %d",
				i, t.Pairs(), len(t.Acts), len(sim.ScriptTrigger{}.Pairs), len(sim.ScriptTrigger{}.Instants))
		}
		if first, _, _ := t.Pair(0); first == 0 {
			rep.DroppedTriggers = append(rep.DroppedTriggers, i)
			continue
		}
		once := onceBodies[p.Once]
		var out sim.ScriptTrigger
		if once.everyTrigger {
			out.Once = t.Once != 0
		}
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
				continue
			}
			if once.completePair {
				if _, lok := registerOf[left]; lok {
					if _, rok := registerOf[right]; rok {
						out.Once = t.Once != 0
					}
				}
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
			// A consumed or discarded build-time record owns no runtime
			// instant and therefore no runtime trigger slot. Do not pass it
			// through the general missing-id rule: aliasing it to instant 0
			// executes an unrelated action when the trigger fires.
			if buildTime[act] || absentActions[act] {
				continue
			}
			// An id that names no built instant resolves to subscript 0, which
			// is the id-to-subscript table's own miss value — unless nothing was
			// built at all, where subscript 0 names nothing and the slot is left
			// empty.
			if len(instants) == 0 {
				continue
			}
			// THE HIT IS TAKEN SEPARATELY, and only a hit contributes a raise.
			// lookupOr0 below reproduces the engine's miss-to-zero behaviour for
			// what the simulation runs; a MISS must not become an announcement,
			// because subscript 0 is then another action entirely. This is the
			// only place in the program where the two can still be told apart.
			// A slot naming an action the ROM1 binder left unbuilt is the one
			// miss that does run subscript 0 as the original does (DIV-2793), so
			// it takes instant 0's announcement in its own slot position.
			idx, hit := instantOf[act]
			if !hit && unbuilt[act] {
				idx, hit = 0, true
			}
			if hit && instants[idx].Op == scriptMessageOpcode {
				rep.Raises = append(rep.Raises, ScriptRaise{
					Latch: out.Latch,
					Event: instants[idx].Args[0],
				})
			}
			out.Instants[k] = lookupOr0(instantOf, act)
		}
		triggers = append(triggers, out)
	}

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
	return s, rep, nil
}

// extendedTrigger compiles trigger i of the Againrom script record: every
// condition with its group, every action in order, the latch at the map
// position. A condition id naming no built check reads ScriptNone, which
// holds 0; an action id naming no built instant runs nothing.
func extendedTrigger(i int, t alm.ScriptTrigger, registerOf, instantOf map[uint32]int32, buildTime map[uint32]bool,
	instants []sim.ScriptInstant, rep *ScriptReport) sim.ScriptTrigger {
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
		out.Conditions = append(out.Conditions, sim.ScriptPair{
			Left: result(left), Right: result(right), Cmp: int32(cmp), Used: true, Group: int32(t.GroupOf(k)),
		})
	}
	for _, act := range t.Acts {
		idx, hit := instantOf[act]
		if buildTime[act] || !hit {
			continue
		}
		if instants[idx].Op == scriptMessageOpcode {
			rep.Raises = append(rep.Raises, ScriptRaise{Latch: out.Latch, Event: instants[idx].Args[0]})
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

func bindScriptParams(n alm.ScriptNode, refs ScriptRefs, rep *ScriptReport, cond bool, p scriptprofile.Profile) ([10]int32, bound) {
	if p.UntypedAsInt {
		for i, typ := range n.Type {
			if typ == typeUnset {
				n.Type[i] = typeInt
			}
		}
	}
	return bindParams(n, refs, rep, cond, p)
}

// lookupOr0 is the id-to-subscript table's own behaviour: a hit, or subscript 0.
func lookupOr0(tbl map[uint32]int32, id uint32) int32 {
	if v, ok := tbl[id]; ok {
		return v
	}
	return 0
}

// unbuilt is the one omission rule: a node the binder does not build takes no
// subscript and no register, and a ROM1 slot or pair naming it resolves to 0
// (TRIG-BIND-010). ROM2 omits a node any of whose references fails. ROM1
// omits one whose hero-band value the binding roster leaves unresolved;
// a below-band unit or structure miss stays built (DIV-2792).
func (b bound) unbuilt(p scriptprofile.Profile, refs ScriptRefs) bool {
	return b.absentHero || omitBodies[p.Omit](b, refs)
}

// bound is the reference half of one node's parameter block.
type bound struct {
	failed            bool
	roleFailed        bool
	absentHero        bool
	unit, unit2       sim.EntityID
	hasUnit, hasUnit2 bool
	seenUnit          int

	group    uint32
	hasGroup bool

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

// scriptItemCodeBase is what the builder ADDS to a Target_Item value to get
// the packed item code the compiled record carries.
//
// The original's own trigger builder stores `0xe18 + V` into the record's item
// field as a WORD, and the two item arms then hand that field straight to the
// item factory. So a Target_Item value is an offset into the class-14 block and
// not an item code: value 6 becomes 0x0e1e, whose class nibble is 14 and whose
// index — for class 14 alone, the whole low byte — is 30.
//
// THE ADDITION BELONGS HERE AND NOT IN THE ARM. It is a fact about how a map
// file spells a reference, which is this package's business; pkg/sim reads
// item codes and holds nothing about the file the world was built from.
// Every authored value in the shipped corpus is 2..36, so every compiled
// code is class 14 and none of them is zero.
const scriptItemCodeBase uint32 = 0x0e18

func bindParams(n alm.ScriptNode, refs ScriptRefs, rep *ScriptReport, cond bool, p scriptprofile.Profile) ([10]int32, bound) {
	var args [10]int32
	var b bound
	next := 0
	for i := 0; i < 10; i++ {
		t := n.Type[i]
		v := n.Value[i]
		switch {
		case t == typeUnset:
			continue
		case isPlainParam(t):
			if next < len(args) {
				args[next] = int32(v)
				next++
			}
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
				b.failed = true
				b.roleFailed = b.roleFailed || v >= scriptHeroBandLow && v <= scriptHeroBandHigh
				b.absentHero = b.absentHero || refs.AbsentHero && v == scriptHeroBandLow
				rep.Unresolved = append(rep.Unresolved, ScriptUnresolved{
					Condition: cond, Kind: ScriptRefUnit, NodeID: n.ID, Opcode: n.Opcode, Value: v})
			}
			switch b.seenUnit {
			case 0:
				b.unit, b.hasUnit = id, ok
			case 1:
				b.unit2, b.hasUnit2 = id, ok
			}
			b.seenUnit++
		case t == typeGroup:
			// CARRIED, not resolved, and only the first slot. A Target_Group
			// value names exactly one thing — the placed record's own group
			// word — so there is nothing to look it up in and nothing that can
			// fail; the presence flag is what says a group was named at all,
			// because group zero is a real group. No arm of the vocabulary
			// names two, and taking the first is what a node carrying a second
			// would get from a forward-reading builder.
			if !b.groupSeen {
				b.group, b.hasGroup, b.groupSeen = v, v != scriptprofile.PartyHeroesGroup || refs.PartyHeroes, true
			}
		case t == typePlayer:
			// CARRIED like the group above and on the same terms — the roster
			// slot as the file wrote it, no table, nothing that can fail. Check
			// opcode 10 — "what one player thinks of another" — DOES name two,
			// so a third player parameter is what gets dropped rather than a
			// second: the same shape seenUnit already gives the two unit
			// references above, taken here for the two player references.
			//
			// The presence flags are what say a player was named at all. A slot
			// is 1-based so zero already names nobody, but the arms that read
			// these treat "no player parameter" as WRITE NOTHING rather than as
			// write zero, and only a flag keeps those apart — for the first
			// player and, since check 10, for the second as well.
			switch b.seenPlayer {
			case 0:
				b.player, b.hasPlayer = v, true
			case 1:
				b.player2, b.hasPlayer2 = v, true
			}
			b.seenPlayer++
		case t == typeItem:
			// CARRIED like the group and the players above, and on the same terms —
			// there is no table to look a Target_Item value up in and nothing that
			// can fail — except that it is TRANSFORMED on the way: the builder's
			// own store is `0xe18 + V` as a word, so what the compiled record holds
			// is a packed item code and not the file's own value. Only the first slot
			// is taken, which is what a node carrying a second would get from a
			// forward-reading builder; no arm of the vocabulary names two.
			//
			// The presence flag is what says an item was named at all. A code of zero
			// already names nothing — class is bits 8..11 and class zero resolves
			// to nothing — so the flag could have been folded away, and it is a
			// byte like its neighbours for the reason the player flag is.
			if !b.hasItem {
				b.item, b.hasItem = uint16(scriptItemCodeBase+v), true
			}
		case t == typeStructure:
			// RESOLVED since 1033 B3, on the unit reference's own terms: only
			// the first slot is taken, and a miss is reported. The presence
			// flag is what says a structure was named at all — StructureID
			// zero is a real structure, the entity id's own reason.
			if !b.hasStructure {
				id, ok := refs.Structures[uint16(v)]
				if !ok {
					b.failed = true
					rep.Unresolved = append(rep.Unresolved, ScriptUnresolved{
						Condition: cond, Kind: ScriptRefStructure, NodeID: n.ID, Opcode: n.Opcode, Value: v})
				}
				b.structure, b.hasStructure = id, ok
			}
		}
	}
	return args, b
}

func resolveROM2Unit(v uint32, refs ScriptRefs) (sim.EntityID, bool) {
	if v <= 65535 {
		if id, ok := refs.Units[uint16(v)]; ok {
			return id, true
		}
	}
	if v == 10001 && refs.HasHero {
		return refs.Hero, true
	}
	if v == 10002 && refs.HasCompanion {
		return refs.Companion, true
	}
	id, ok := refs.Roles[v]
	return id, ok
}

// resolveUnit resolves one Target_Unit value through its three id bands.
func resolveUnit(v uint32, refs ScriptRefs) (sim.EntityID, bool) {
	switch {
	case v < scriptHeroBandLow:
		id, ok := refs.Units[uint16(v)]
		return id, ok
	case v <= scriptHeroBandHigh:
		if v == scriptHeroBandLow && refs.HasHero {
			return refs.Hero, true
		}
		if v == scriptHeroBandLow+1 && refs.HasCompanion {
			return refs.Companion, true
		}
		id, ok := refs.Roles[v]
		return id, ok
	default:
		// A static name table this tree does not carry. Not one shipped map's
		// reference falls here — 196 of the corpus's are hero-band and 0 are
		// name-band — so it is reported rather than guessed at.
		return 0, false
	}
}
