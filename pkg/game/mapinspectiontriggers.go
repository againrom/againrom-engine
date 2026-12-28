package game

import (
	"fmt"
	"image"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// conditionIDs is t's condition ids, each pair's left then right.
func conditionIDs(t alm.ScriptTrigger) []uint32 {
	var out []uint32
	for p := range t.Pairs() {
		left, right, _ := t.Pair(p)
		out = append(out, left, right)
	}
	return out
}

// operationNameIn is the name of an operation in the vocabulary of ops, by
// that vocabulary's naming rule.
func operationNameIn(ops scriptprofile.Ops, condition bool, opcode uint32) string {
	return operationNameBodies[scriptprofile.VocabularyOf(ops).Naming](ops, condition, opcode)
}

type inspectionScript struct {
	doc     *ui.InspectionDocument
	profile scriptprofile.Profile
	table   *mapload.Table
	records mapload.ScriptRefs
	m       *alm.Map
	text    func(string) string // UTF-8 to the font's bytes
	player  alm.TextField       // a player name field, in the map's table
	// Slice-valued maps preserve duplicate identities rather than choosing one.
	conditions, actions       map[uint32][]alm.ScriptNode
	units, groups, structures map[uint32][]ui.InspectionTarget
}

// inspectScript adds the script's records and model to d. Records and lines
// carry the font's bytes through text; the model's names stay UTF-8, the text
// the name fields edit.
func inspectScript(d *ui.InspectionDocument, m *alm.Map, script alm.Script, limits scriptprofile.Profile, text func(string) string, player alm.TextField, tables ...*mapload.Table) {
	s := inspectionScript{doc: d, m: m, profile: limits, text: text, player: player, conditions: make(map[uint32][]alm.ScriptNode), actions: make(map[uint32][]alm.ScriptNode), units: make(map[uint32][]ui.InspectionTarget), groups: make(map[uint32][]ui.InspectionTarget), structures: make(map[uint32][]ui.InspectionTarget)}
	s.records = mapload.MapScriptRecords(m)
	for _, n := range script.Conditions {
		s.conditions[n.ID] = append(s.conditions[n.ID], n)
	}
	for _, n := range script.Actions {
		s.actions[n.ID] = append(s.actions[n.ID], n)
	}
	var fates []mapload.PlacementFate
	if len(tables) > 0 {
		s.table = tables[0]
		fates = mapload.PlacementFates(m, s.table)
	}
	for _, r := range d.Records {
		t := ui.InspectionTarget{Cell: r.Cell, Size: r.Size}
		switch r.Kind {
		case ui.KindUnit:
			if fates != nil && fates[r.Index].Refusal != mapload.Kept {
				continue
			}
			u := m.Units[r.Index]
			s.units[uint32(u.UnitID)] = append(s.units[uint32(u.UnitID)], t)
			s.groups[u.GroupID] = append(s.groups[u.GroupID], t)
		case ui.KindStructure:
			id := mapload.StructureKey(m.Objects[r.Index])
			s.structures[id] = append(s.structures[id], t)
		}
	}
	model := &ui.InspectionScriptModel{}
	for _, family := range []struct {
		kind  ui.RecordKind
		nodes []alm.ScriptNode
		out   *[]ui.InspectionScriptNode
	}{{ui.KindAction, script.Actions, &model.Actions}, {ui.KindCondition, script.Conditions, &model.Conditions}} {
		for i, n := range family.nodes {
			r := ui.InspectionRecord{Kind: family.kind, Section: 7, Index: i, Label: text(n.Label)}
			s.node(&r, family.kind, n)
			*family.out = append(*family.out, ui.InspectionScriptNode{Record: len(d.Records), ID: n.ID, Opcode: n.Opcode, Label: n.Label, VariableLabel: presetVariableLabel(n), Types: n.Type, Values: n.Value,
				AddressesVariable: scriptAddressesVariable(family.kind == ui.KindCondition, n.Opcode), VariableRegister: scriptVariable(n)})
			d.Records = append(d.Records, r)
		}
	}
	for i, t := range script.Triggers {
		it := ui.InspectionTrigger{Record: len(d.Records), Name: t.Name, Once: t.Once}
		pairs, acts := scriptprofile.RecordPairs, scriptprofile.RecordActions
		if script.Extended {
			pairs, acts = t.Pairs(), len(t.Acts)
			it.Group = make([]uint32, pairs)
		}
		it.Left, it.Right, it.Cmp, it.Acts = make([]uint32, pairs), make([]uint32, pairs), make([]uint32, pairs), make([]uint32, acts)
		for p := range pairs {
			it.Left[p], it.Right[p], it.Cmp[p] = t.Pair(p)
			if script.Extended {
				it.Group[p] = t.GroupOf(p)
			}
		}
		for a := range it.Acts {
			it.Acts[a] = t.Act(a)
		}
		model.Triggers = append(model.Triggers, it)
		r := ui.InspectionRecord{Kind: ui.KindTrigger, Section: 7, Index: i, Label: text(t.Name)}
		once := "repeat while conditions hold"
		if t.Once != 0 {
			once = "at most once per session"
		}
		s.line(&r, fmt.Sprintf("Once %d: %s", t.Once, once), "")
		s.line(&r, "Conditions / AND", "condition")
		for p := range t.Left {
			if p > 0 && t.GroupOf(p) != t.GroupOf(p-1) {
				s.line(&r, "OR", "condition")
			}
			comparison := "unknown"
			if t.Cmp[p] <= scriptprofile.MaxCompare {
				comparison = mapload.ScriptComparisons[t.Cmp[p]]
			}
			status := ""
			if t.Left[p] == 0 && t.Right[p] == 0 {
				status = " / empty"
			} else if t.Left[p] == 0 || t.Right[p] == 0 {
				status = " / incomplete pair"
			}
			s.line(&r, fmt.Sprintf("%d: C%d %s C%d [cmp %d]%s", p+1, t.Left[p], comparison, t.Right[p], t.Cmp[p], status), "condition")
			if status == " / incomplete pair" {
				s.issue(&r, fmt.Sprintf("Pair %d incomplete; raw sides retained", p+1))
			}
			if t.Cmp[p] > scriptprofile.MaxCompare {
				s.issue(&r, fmt.Sprintf("Pair %d unknown comparator %#x", p+1, t.Cmp[p]))
			}
		}
		s.line(&r, "Actions / authored order", "action")
		for p, id := range t.Acts {
			label := "empty"
			if id != 0 {
				label = s.nodeCaption(ui.KindAction, id)
			}
			s.line(&r, fmt.Sprintf("%d: A%d / %s", p+1, id, label), "action")
		}
		s.line(&r, "Live state unknown; not executed", "")
		if mapload.DropsTrigger(t, script.Extended) {
			s.line(&r, "First Left 0: omitted by runtime builder", "")
		}
		// Preserve every reference in the summary; expand each node identity only
		// once, so C1==C1 does not bury the next clause in duplicate arguments.
		seen := make(map[string]bool)
		for _, family := range []struct {
			kind ui.RecordKind
			ids  []uint32
		}{{ui.KindCondition, conditionIDs(t)}, {ui.KindAction, t.Acts}} {
			for _, id := range family.ids {
				key := fmt.Sprintf("%s:%d", family.kind, id)
				if id == 0 || seen[key] {
					continue
				}
				seen[key] = true
				nodes := s.nodeMap(family.kind)[id]
				if len(nodes) != 1 {
					s.issue(&r, s.nodeCaption(family.kind, id))
					continue
				}
				s.node(&r, family.kind, nodes[0])
			}
		}
		d.Records = append(d.Records, r)
	}
	areas, _ := mapload.ScriptAreas(m, script, limits.Ops, tables...)
	for _, a := range areas {
		node := model.Actions
		if a.Condition {
			node = model.Conditions
		}
		radius := -1
		if a.RadiusNode >= 0 {
			radius = model.Conditions[a.RadiusNode].Record
		}
		model.Areas = append(model.Areas, ui.InspectionArea{Trigger: a.Trigger, Node: node[a.Node].Record, Shape: int(a.Shape), Rect: a.Rect, Centre: a.Centre, Radius: a.Radius,
			Slots: a.Slots, RadiusNode: radius, RadiusSlot: a.RadiusSlot, RadiusBias: a.RadiusBias})
	}
	model.Catalog, model.Limits = scriptCatalog(limits), limits
	model.Extended, model.Variables = script.Extended, script.Variables
	d.Script = model
}

// scriptCatalog is the decoder's knowledge of the operations, for the trigger
// editor: each opcode with whether a claim names it, the group commands, and
// the signatures the claims state.
func scriptCatalog(limits scriptprofile.Profile) ui.InspectionScriptCatalog {
	family := func(condition bool) []ui.InspectionScriptOperation {
		var out []ui.InspectionScriptOperation
		for _, op := range scriptprofile.OpRows(limits.Ops, condition) {
			if op.Offered {
				out = append(out, ui.InspectionScriptOperation{Opcode: op.ID, Named: op.Decoded, Againrom: op.Again})
			}
		}
		return out
	}
	commands, _ := scriptprofile.OpRow(limits.Ops, false, mapload.ScriptGroupCommand)
	return ui.InspectionScriptCatalog{Checks: family(true), Actions: family(false), GroupCommands: commands.Values(),
		Decoded: func(condition bool, opcode uint32) bool {
			return mapload.ScriptOperationDecoded(limits.Ops, condition, opcode)
		},
		ParameterKind: func(condition bool, opcode uint32, types [10]uint32, slot int) uint32 {
			return scriptKindIn(limits, condition, opcode, types, slot)
		},
		Signature: func(condition bool, opcode, command uint32) ([10]ui.InspectionScriptSlot, bool) {
			sig, ok := mapload.ScriptSignatureIn(limits.Ops, condition, opcode, command)
			var out [10]ui.InspectionScriptSlot
			for i, slot := range sig {
				out[i] = ui.InspectionScriptSlot{Type: slot.Type, Role: slot.Role}
			}
			return out, ok
		}}
}

// operation is the node's operation in the map's game: its name where a
// claim reads it, else the raw id where the second game's is not decoded.
func (s *inspectionScript) operation(kind ui.RecordKind, opcode uint32) string {
	return operationNameIn(s.profile.Ops, kind == ui.KindCondition, opcode)
}

// operationNameBodies is the body of each naming rule, by its value.
var operationNameBodies = [...]func(ops scriptprofile.Ops, condition bool, opcode uint32) string{
	scriptprofile.NameWord: mapload.ScriptOperationNameIn,
	scriptprofile.NumberedUndecoded: func(ops scriptprofile.Ops, condition bool, opcode uint32) string {
		if !mapload.ScriptOperationDecoded(ops, condition, opcode) {
			return fmt.Sprintf(words.For("").Text(scriptprofile.VocabularyOf(ops).Undecoded(condition)), opcode)
		}
		return mapload.ScriptOperationNameIn(ops, condition, opcode)
	},
}

func (s *inspectionScript) nodeMap(kind ui.RecordKind) map[uint32][]alm.ScriptNode {
	if kind == ui.KindCondition {
		return s.conditions
	}
	return s.actions
}

func (s *inspectionScript) nodeCaption(kind ui.RecordKind, id uint32) string {
	nodes := s.nodeMap(kind)[id]
	if len(nodes) == 0 {
		return fmt.Sprintf("Unresolved %s ID %d", kind, id)
	}
	if len(nodes) > 1 {
		return fmt.Sprintf("Ambiguous %s ID %d (%d records)", kind, id, len(nodes))
	}
	return s.operation(kind, nodes[0].Opcode)
}

func (s *inspectionScript) line(r *ui.InspectionRecord, text, role string) {
	r.Lines = append(r.Lines, ui.InspectionLine{Text: text, Role: role})
}

func (s *inspectionScript) issue(r *ui.InspectionRecord, text string) {
	r.Warning = joinInspectionWarning(r.Warning, text)
	s.line(r, "! "+text, "warning")
}

func (s *inspectionScript) link(r *ui.InspectionRecord, label, role string, targets []ui.InspectionTarget) {
	ref := 0
	if len(targets) > 0 {
		r.References = append(r.References, ui.InspectionReference{Label: label, Role: role, Targets: targets})
		ref = len(r.References)
	}
	r.Lines = append(r.Lines, ui.InspectionLine{Text: label, Role: role, Reference: ref})
}

func (s *inspectionScript) node(r *ui.InspectionRecord, kind ui.RecordKind, n alm.ScriptNode) {
	role := strings.ToLower(kind.String())
	op := s.operation(kind, n.Opcode)
	s.line(r, fmt.Sprintf("%s ID %d: %s", kind, n.ID, op), role)
	s.line(r, fmt.Sprintf("Label: %s / opcode %d", s.text(n.Label), n.Opcode), "")
	if len(s.nodeMap(kind)[n.ID]) > 1 {
		s.issue(r, fmt.Sprintf("Ambiguous %s ID %d", kind, n.ID))
	}
	vocabulary := scriptprofile.VocabularyOf(s.profile.Ops)
	if op == "Unknown operation" && vocabulary.Unknown == scriptprofile.Noted {
		s.issue(r, fmt.Sprintf("Unknown %s opcode %d (%#x)", kind, n.Opcode, n.Opcode))
	}
	binds := mapload.BindsScriptParams(n, kind == ui.KindCondition, !s.profile.Extended)
	for i, tag := range n.Type {
		if tag == 0 && n.Value[i] == 0 {
			continue
		}
		name := "Unknown"
		if tag <= 9 {
			name = mapload.ScriptParameterNames[tag]
		}
		value := int64(n.Value[i])
		if tag == mapload.ScriptX || tag == mapload.ScriptY {
			value = int64(int32(n.Value[i]))
		}
		label := fmt.Sprintf("Par%d %s [tag %d] = %d", i, name, tag, value)
		s.line(r, label, "")
		if tag > 9 {
			s.issue(r, fmt.Sprintf("Par%d unknown type tag %d", i, tag))
		}
		if binds {
			s.parameter(r, role, tag, n.Value[i])
		}
	}
	// All ten positions remain visible, even tag-0 values and trailing zeros.
	s.line(r, fmt.Sprintf("Raw values: %v", n.Value), "")
	s.line(r, fmt.Sprintf("Raw tags: %v", n.Type), "")
	if !binds {
		if kind == ui.KindAction {
			cell := mapload.ScriptDropCell(n)
			if cell.UsesFallback() {
				s.line(r, "Random start in the fallback square", role)
			} else {
				s.point(r, fmt.Sprintf("Cell %d,%d (Par0/1)", cell.X, cell.Y), role, uint32(cell.X), uint32(cell.Y))
			}
		}
		return
	}
	// Coordinates come from actual typed slots, never from a node's label or
	// opcode's expected schema (the mismatched PalNearChief is a real example).
	for i := 0; i < len(n.Type)-1; i++ {
		if n.Type[i] != 5 || n.Type[i+1] != 6 {
			continue
		}
		label := fmt.Sprintf("Cell %d,%d (Par%d/%d)", int32(n.Value[i]), int32(n.Value[i+1]), i, i+1)
		s.point(r, label, role, n.Value[i], n.Value[i+1])
	}
	// TRIG-DIST-014, R2-ENGINE-4150: this signature bounds a Chebyshev square.
	// The helper masks coordinates to bytes. Wide maps can therefore alias
	// distinct authored cells even when this node's center is byte-sized. Keep
	// their raw point, but withhold a semantic map region instead of inventing
	// an unmasked square or emulating the runtime's coordinate aliases.
	row, _ := scriptprofile.OpRow(s.profile.Ops, kind == ui.KindCondition, n.Opcode)
	if row.Shape == scriptprofile.ShapeSquare && n.Type[0] == 4 && n.Type[1] == 5 && n.Type[2] == 6 && n.Type[3] == 1 {
		switch {
		case n.Value[1] > 255 || n.Value[2] > 255 || s.m.Width > 256 || s.m.Height > 256:
			s.issue(r, "Distance region withheld: byte-masked coordinates; authored point only")
		case n.Value[3] > 255:
			s.issue(r, "Distance region withheld: radius outside 0..255")
		case n.Value[1] < uint32(s.m.Width) && n.Value[2] < uint32(s.m.Height):
			x, y, radius := int(n.Value[1]), int(n.Value[2]), int(n.Value[3])
			s.link(r, fmt.Sprintf("Distance square: %d,%d radius %d", x, y, radius), role, []ui.InspectionTarget{{Cell: image.Pt(x-radius, y-radius), Size: image.Pt(2*radius+1, 2*radius+1)}})
		}
	}
	if vocabulary.Edges == scriptprofile.Noted && row.Shape == scriptprofile.ShapeBox {
		s.line(r, "Box endpoints authored; edge rules unknown", "")
	}
}

func (s *inspectionScript) point(r *ui.InspectionRecord, label, role string, x, y uint32) {
	if uint64(x) >= uint64(s.m.Width) || uint64(y) >= uint64(s.m.Height) {
		s.issue(r, label+": outside map; no target")
		return
	}
	s.link(r, label, role, []ui.InspectionTarget{{Cell: image.Pt(int(x), int(y)), Size: image.Pt(1, 1)}})
}

func (s *inspectionScript) parameter(r *ui.InspectionRecord, role string, tag, id uint32) {
	var targets []ui.InspectionTarget
	label, unique := "", true
	if mapload.LateReference(s.profile, tag, id) {
		s.line(r, fmt.Sprintf("Late reference %d (no map anchor)", id), role)
		return
	}
	switch tag {
	case mapload.ScriptGroup:
		if s.profile.ReservedGroup(id) {
			s.line(r, fmt.Sprintf("Reserved group %d (no map anchor)", id), role)
			return
		}
		label, targets, unique = fmt.Sprintf("Group %d", id), s.groups[id], false
	case mapload.ScriptPlayer:
		if s.records.MissingPlayer(id) {
			s.issue(r, fmt.Sprintf("Unresolved player slot %d", id))
			return
		}
		label = fmt.Sprintf("Player slot %d", id)
		if id != 0 && uint64(id) <= uint64(len(s.m.Groups)) {
			label += ": " + s.text(s.player.Decode([]byte(s.m.Groups[id-1].Name)))
		}
		s.line(r, label+" (no map anchor)", role)
		return
	case mapload.ScriptUnit:
		if id >= mapload.ScriptHeroBandLow {
			switch {
			case mapload.ScriptHeroValue(s.table, id):
				s.line(r, fmt.Sprintf("External hero ordinal %d; no placed target", id-mapload.ScriptHeroBandLow+1), role)
			case id < mapload.ScriptNameBandLow:
				s.issue(r, fmt.Sprintf("Unresolved hero ordinal %d", id-mapload.ScriptHeroBandLow+1))
			default:
				s.line(r, fmt.Sprintf("External static unit %d; no placed target", id), role)
			}
			return
		}
		label, targets = fmt.Sprintf("Unit ID %d", id), s.units[id]
	case 8:
		s.line(r, fmt.Sprintf("Item offset %d / code %#04x; no map anchor", id, uint32(mapload.ScriptItemCode(uint32(id)))), role)
		return
	case 9:
		label, targets = fmt.Sprintf("Structure ID %d", id), s.structures[id]
	default:
		return
	}
	if len(targets) == 0 {
		if tag == mapload.ScriptGroup && !s.records.MissingGroup(s.profile, id) {
			s.line(r, label+" (no map anchor)", role)
			return
		}
		s.issue(r, "Unresolved "+label)
		return
	}
	if unique && len(targets) != 1 {
		s.issue(r, fmt.Sprintf("Ambiguous %s (%d placements)", label, len(targets)))
		return
	}
	var visible []ui.InspectionTarget
	for _, t := range targets {
		if !t.Cell.In(image.Rect(0, 0, s.m.Width, s.m.Height)) {
			s.issue(r, fmt.Sprintf("%s anchor %d,%d outside map", label, t.Cell.X, t.Cell.Y))
			continue
		}
		visible = append(visible, t)
	}
	s.link(r, fmt.Sprintf("%s / %d placed target(s)", label, len(targets)), role, visible)
}
