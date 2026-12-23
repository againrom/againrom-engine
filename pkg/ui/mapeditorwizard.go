package ui

import (
	"cmp"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/scriptprofile"
)

// The trigger wizard: a trigger read as When (its first condition), And if
// (the others) and Do (its actions), each row an item of a ready list in
// plain words with its parameters in the row. Picking an item makes its
// nodes; the host writes the row's check, the constant it is compared with
// and the pair, or its action, on Apply. A pair or action no item reads
// stays as it is and shows as "Other"; Details opens the pair view.

// wizParamKind is what a row parameter names, and so how it is edited.
type wizParamKind uint8

const (
	wpUnit    wizParamKind = iota + 1 // a choice of units, or a click on one
	wpPlayer                          // a choice of players
	wpGroup                           // a choice of groups
	wpNumber                          // a typed number
	wpCell                            // "x,y", or a click on the map
	wpBox                             // "x1,y1,x2,y2", or a box drawn on the map
	wpMessage                         // a choice of message pages
	wpCommand                         // a choice of the group commands whose slots are the item's
	wpRelation
	wpVariable  // a choice of the map's variables and a new one
	wpItem      // a choice of the item kinds
	wpStructure // a choice of structures, or a click on one
	wpSpell     // a choice of the spells the slot takes
	wpProperty  // a choice of the unit properties a selector names
	wpSource    // a choice of where a dialog comes from: a message page or a dialogue file
	wpDialogue  // the name of a dialogue file, kept in the action's label
	wpGlobal    // a choice of the mod's global variables and a new one
	wpDoll      // a choice of the mod's dolls and the reset to the unit's own
	wpHero      // a choice of the starting hero condition's four hero words
	wpHeroClass // a choice of the hero class check's two class words
	wpRegister  // a choice of the mod's document registers, else a number
	wpEntry     // a choice of the chosen register's entries, else a number
)

// wizParam is one parameter of an item: its kind, its label's word, its
// default number, and whether a node slot holds it (else the constant the
// check is compared with does). At is the one-based slot in the left or
// right node of the pair.
type wizParam struct {
	kind      wizParamKind
	labelWord string
	def       int64
	inNode    bool
	right     bool
	at        int
	slot      uint32
	// order marks the group a group command orders: no Player's group.
	order bool
}

// wizPin is one node slot an item holds at a fixed value.
type wizPin struct {
	at        int
	typ, hold uint32
}

// wizItem is one entry of the ready list. A condition is its check compared
// with a constant: by cmp with right, or, with chooseCmp, by the comparison
// the row chooses, cmp its first; rightParam names the parameter that holds
// the constant, -1 for right, and rightType is the constant's slot type, 0
// for a number. also are other comparisons and constants that state the same
// for a check that writes only 0 or 1. An item with right parameters
// compares two nodes of its check. holds marks the item a pair of one node
// with itself by ==, >= or <= reads as. fixed are node slots after the
// parameters', as type and value. onePerTrigger is an item a trigger holds at
// most once: another row shows it shut. subject is its list heading. A
// variant is the nearest earlier item with its opcode under another command:
// the list shows the two as one entry; the row's command chooses.
type wizItem struct {
	order      int
	labelWord  string
	subject    int
	variant    bool
	opcode     uint32
	params     []wizParam
	cmp        int
	chooseCmp  bool
	right      int64
	rightParam int
	rightType  uint32
	also       [][2]int64
	holds      bool
	fixed      [][2]uint32
	// pins are node slots a form of the operation states itself: the slot,
	// its type and the value it holds. follows maps a cell's X slot to the
	// X slot of the cell it copies. Neither is a parameter.
	pins          []wizPin
	follows       map[int]int
	onePerTrigger bool
	hintWord      string
	// interactive marks the dialog item that starts a dialogue file: it and
	// the message item are one list entry, the row's source choosing.
	interactive bool
}

// readsHero marks a dialogue reply's starting hero condition row, which writes
// no script node: its one parameter reads a hero word.
func (it wizItem) readsHero() bool {
	return len(it.params) == 1 && it.params[0].kind == wpHero
}

var (
	pUnit      = wizParam{kind: wpUnit, labelWord: "editor.wizard.p.unit", inNode: true}
	pUnit2     = wizParam{kind: wpUnit, labelWord: "editor.wizard.p.unit2", inNode: true}
	pPlayer    = wizParam{kind: wpPlayer, labelWord: "editor.wizard.p.player", def: 1, inNode: true}
	pToPlayer  = wizParam{kind: wpPlayer, labelWord: "editor.wizard.p.player2", def: 2, inNode: true}
	pGroup     = wizParam{kind: wpGroup, labelWord: "editor.wizard.p.group", inNode: true}
	pPoint     = wizParam{kind: wpCell, labelWord: "editor.wizard.p.point", inNode: true}
	pTo        = wizParam{kind: wpCell, labelWord: "editor.wizard.p.to", inNode: true}
	pArea      = wizParam{kind: wpBox, labelWord: "editor.wizard.p.area", inNode: true}
	pItem      = wizParam{kind: wpItem, labelWord: "editor.wizard.p.item", def: 1, inNode: true}
	pStructure = wizParam{kind: wpStructure, labelWord: "editor.wizard.p.structure", inNode: true}
)

// A preset can give a signature role a more specific control or label.
var presetFields = map[string]wizParam{
	"player": pPlayer, "player2": pToPlayer,
	"from":           {kind: wpCell, labelWord: "editor.wizard.p.from"},
	"teleportsource": {kind: wpCell, labelWord: "editor.cast.teleportsource"},
	"teleporttarget": {kind: wpCell, labelWord: "editor.cast.teleporttarget"},
	"receiver":       {kind: wpUnit, labelWord: "editor.wizard.p.receiver"},
	"message":        {kind: wpMessage, labelWord: "editor.wizard.p.message"},
	"relation":       {kind: wpRelation, labelWord: "editor.wizard.p.relation"},
	"variable":       {kind: wpVariable, labelWord: "editor.wizard.p.variable"},
	"global":         {kind: wpGlobal, labelWord: "editor.wizard.p.global"},
	"doll":           {kind: wpDoll, labelWord: "editor.wizard.p.doll"},
	"heroclass":      {kind: wpHeroClass, labelWord: "editor.wizard.p.heroclass"},
	"register":       {kind: wpRegister, labelWord: "editor.wizard.p.register", def: 1},
	"entry":          {kind: wpEntry, labelWord: "editor.wizard.p.entry", def: 1},
	"property":       {kind: wpProperty, labelWord: "editor.wizard.p.property", def: 6},
	"spell":          {kind: wpSpell, labelWord: "editor.wizard.p.spell", def: 1},
	"gold":           {kind: wpNumber, labelWord: "editor.wizard.p.gold", def: 500},
	"power":          {kind: wpNumber, labelWord: "editor.wizard.p.power", def: 1},
	"time":           {kind: wpNumber, labelWord: "editor.wizard.p.time", def: 100},
	"range":          {kind: wpNumber, labelWord: "editor.wizard.p.range", def: 3},
	"radius":         {kind: wpNumber, labelWord: wizRadiusWord, def: 3},
	"value":          {kind: wpNumber, labelWord: "editor.wizard.p.value"},
	"delta":          {kind: wpNumber, labelWord: "editor.wizard.p.delta"},
	"count":          {kind: wpNumber, labelWord: "editor.wizard.p.count"},
	"health":         {kind: wpNumber, labelWord: "editor.wizard.p.health"},
	"targetunit":     {kind: wpNumber, labelWord: "editor.wizard.p.targetunit"},
}

func (p wizParam) types() []uint32 {
	if p.slot != 0 {
		return []uint32{p.slot}
	}
	return paramTypes(p.kind)
}

// The subjects the item list groups its items under, in list order, and
// their heading words.
const (
	subjectMission = iota
	subjectUnits
	subjectPlayers
	subjectGroups
	subjectCells
	subjectItems
	subjectStructures
	subjectSpells
	subjectVariables
	subjectGlobals
	subjectHeroes
)

var wizSubjectWords = []string{"editor.wizard.s.mission", "editor.wizard.s.units", "editor.wizard.s.players", "editor.wizard.s.groups", "editor.wizard.s.cells", "editor.wizard.s.items", "editor.wizard.s.structures", "editor.wizard.s.spells", "editor.wizard.s.variables", "editor.wizard.s.globals", "editor.towns.when.hero"}

// isDialog reports a parameter that only the dialog window edits: where the
// dialog comes from, the page it shows or the dialogue file's name.
func (p wizParam) isDialog() bool {
	return p.kind == wpMessage || p.kind == wpSource || p.kind == wpDialogue
}

func (it wizItem) hasSource() bool {
	return slices.ContainsFunc(it.params, func(p wizParam) bool { return p.kind == wpSource })
}

// sourceValue is the source choice that offers item it: 1 for a dialogue
// file, 0 for a message page.
func (it wizItem) sourceValue() uint32 {
	if it.interactive {
		return 1
	}
	return 0
}

// scriptConstantOp is the build-time operation: a preset condition, or the
// drop cell action.
const scriptConstantOp = 0x10002

// wizardTables are each game's ready actions and conditions, keyed by its
// operation vocabulary, both made by opItems.
var wizardTables = map[scriptprofile.Ops][2][]wizItem{
	scriptprofile.OpsFirst:  {opItems(scriptprofile.OpRows(scriptprofile.OpsFirst, false)), opItems(scriptprofile.OpRows(scriptprofile.OpsFirst, true))},
	scriptprofile.OpsSecond: {opItems(scriptprofile.OpRows(scriptprofile.OpsSecond, false)), opItems(scriptprofile.OpRows(scriptprofile.OpsSecond, true))},
}

// opItems builds both games' ready rows from operation slots and preset
// values, and with dialogue adds the starting hero condition row of a
// dialogue reply.
func opItems(rows []scriptprofile.Op, dialogue ...bool) []wizItem {
	var out []wizItem
	for _, op := range rows {
		for _, preset := range op.ReadyPresets() {
			var commands []uint32
			if op.IsOrder() {
				commands = op.Values()
			} else {
				commands = []uint32{0}
				if preset.Command != 0 {
					commands = []uint32{preset.Command}
				}
			}
			var layouts [][10]scriptprofile.Slot
			for _, c := range commands {
				if preset.Command != 0 && c != preset.Command {
					continue
				}
				slots, fixed, ok := preset.Slots(op, c)
				if !ok || slices.Contains(layouts, slots) {
					continue
				}
				pins, follows := formPins(op, c, slots)
				params := slotParams(slots, int64(c), preset, pins, follows)
				var types [10]uint32
				for k, slot := range slots {
					types[k] = slot.Type
				}
				at, ordered := op.OrderSlot(types)
				for k := range params {
					params[k].order = ordered && params[k].kind == wpGroup && params[k].inNode && params[k].at == at+1
				}
				it := wizItem{
					pins: pins, follows: follows,
					order: preset.Order, opcode: op.ID, labelWord: op.Word, hintWord: preset.Hint,
					params: params, subject: paramSubject(params), fixed: fixed,
					variant: preset.Variant || len(layouts) > 0, interactive: preset.DialogSource == "file",
					onePerTrigger: preset.DialogSource != "", holds: preset.Holds,
					cmp: preset.Cmp, chooseCmp: preset.ChooseCmp, right: preset.Right,
					rightType: preset.RightType, also: preset.Also, rightParam: -1,
				}
				if preset.Word != "" {
					it.labelWord = preset.Word
				}
				if preset.SubjectWord != "" {
					it.subject = slices.Index(wizSubjectWords, preset.SubjectWord)
				}
				if preset.Compared != "" {
					p := presetFields[preset.Compared]
					p.def = preset.Right
					it.rightParam = len(it.params)
					it.params = append(it.params, p)
				}
				layouts = append(layouts, slots)
				out = append(out, it)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b wizItem) int { return cmp.Compare(a.order, b.order) })
	if len(dialogue) > 0 && dialogue[0] {
		out = append(out, wizItem{
			labelWord: "editor.towns.when.hero", subject: subjectHeroes,
			opcode: math.MaxUint32, rightParam: -1,
			params: []wizParam{{kind: wpHero, labelWord: "editor.towns.when.hero"}},
		})
	}
	return out
}

// formPins are the slots the form of op whose first parameter is c states
// itself: that parameter, each slot at its default, and the cells that copy
// another cell; none for an operation without that form.
func formPins(op scriptprofile.Op, c uint32, slots [10]scriptprofile.Slot) ([]wizPin, map[int]int) {
	f, ok := op.Variant(c)
	if !ok || op.IsOrder() {
		return nil, nil
	}
	pins := []wizPin{{0, slots[0].Type, f.Value}}
	for _, s := range slices.Sorted(maps.Keys(f.Defaults)) {
		pins = append(pins, wizPin{s, slots[s].Type, f.Defaults[s]})
	}
	return pins, f.Follows
}

// pinned reports node slot s held at a value or copied from another cell.
func pinned(s int, pins []wizPin, follows map[int]int) bool {
	_, copied := follows[s]
	_, copiedY := follows[s-1]
	return copied || copiedY || slices.ContainsFunc(pins, func(p wizPin) bool { return p.at == s })
}

// slotParams keeps each field tied to its node slot even when the wizard
// presents the group first or repeats the fields for a second node. A slot
// the item pins or copies is no field.
func slotParams(slots [10]scriptprofile.Slot, c int64, preset scriptprofile.WizardPreset, pins []wizPin, follows map[int]int) []wizParam {
	var out []wizParam
	if preset.DialogSource != "" {
		source := wizParam{kind: wpSource, labelWord: "editor.wizard.p.source"}
		if preset.DialogSource == "file" {
			source.def = 1
		}
		out = append(out, source)
	}
	for s := 0; s < len(slots); s++ {
		slot := slots[s]
		if slot.Type == scriptNone || pinned(s, pins, follows) {
			continue
		}
		p := slotParam(slot, c)
		if field, ok := presetFields[preset.Fields[slot.Role]]; ok && (p.kind == field.kind || slot.Type == scriptInt && len(paramTypes(field.kind)) == 1) {
			p = field
		}
		if slot.Type == scriptX && s+3 < len(slots) && slot.Role == "corner" && slots[s+2].Role == "corner2" {
			p = pArea
		}
		width := len(p.types())
		if width == 1 {
			p.slot = slot.Type
		}
		p.inNode, p.at = true, s+1
		if p.kind == wpGroup && preset.GroupFirst || slot.Role == "recipient" {
			out = slices.Insert(out, 0, p)
		} else {
			out = append(out, p)
		}
		s += width - 1
	}
	if preset.PeerWord != "" {
		for i, p := range out {
			if i == 0 {
				p.labelWord = preset.PeerWord
			}
			p.right = true
			out = append(out, p)
		}
	}
	if preset.DialogSource == "file" {
		out = append(out, wizParam{kind: wpDialogue, labelWord: "editor.wizard.p.dialogue"})
	}
	return out
}

// slotKind is the parameter kind of a slot type.
func slotKind(s scriptprofile.Slot) wizParamKind {
	switch s.Type {
	case scriptUnit:
		return wpUnit
	case scriptPlayer:
		return wpPlayer
	case scriptGroup:
		return wpGroup
	case scriptX:
		return wpCell
	case scriptItem:
		return wpItem
	case scriptStructure:
		return wpStructure
	case scriptConst:
		return wpCommand
	}
	return wpNumber
}

// slotParam is the parameter of one slot, with the defaults of the first
// game's parameter of its role where one is.
func slotParam(s scriptprofile.Slot, c int64) wizParam {
	switch slotKind(s) {
	case wpUnit:
		if s.Role == "unit2" {
			return pUnit2
		}
		return pUnit
	case wpPlayer:
		if s.Role == "player2" {
			return pToPlayer
		}
		return pPlayer
	case wpGroup:
		return pGroup
	case wpCell:
		if s.Role == "cell2" {
			return pTo
		}
		return pPoint
	case wpItem:
		return pItem
	case wpStructure:
		return pStructure
	case wpCommand:
		return wizParam{kind: wpCommand, labelWord: "editor.wizard.p.command", def: c, inNode: true}
	}
	p := wizParam{kind: wpNumber, labelWord: "editor.param.number", inNode: true}
	if w, ok := signatureRoleWords[s.Role]; ok {
		p.labelWord = w
	}
	p.def = roleDefaults[s.Role]
	return p
}

// roleDefaults are the first game's defaults of a number by its role.
var roleDefaults = map[string]int64{
	"spell": presetFields["spell"].def, "power": presetFields["power"].def,
	"time": presetFields["time"].def, "range": presetFields["range"].def, "money": presetFields["gold"].def,
}

// paramSubject is the list heading of an item with params: the spells for
// an item naming a spell, the items for one naming an item, else its first
// parameter's subject, the mission for none.
func paramSubject(params []wizParam) int {
	if slices.ContainsFunc(params, func(p wizParam) bool { return p.kind == wpSpell || p.labelWord == signatureRoleWords["spell"] }) {
		return subjectSpells
	}
	if slices.ContainsFunc(params, func(p wizParam) bool { return p.kind == wpItem }) {
		return subjectItems
	}
	if len(params) == 0 {
		return subjectMission
	}
	switch params[0].kind {
	case wpUnit:
		return subjectUnits
	case wpPlayer:
		return subjectPlayers
	case wpGroup, wpCommand:
		return subjectGroups
	case wpCell, wpBox:
		return subjectCells
	case wpStructure:
		return subjectStructures
	case wpVariable:
		return subjectVariables
	case wpGlobal:
		return subjectGlobals
	}
	if params[0].labelWord == signatureRoleWords["variable"] {
		return subjectVariables
	}
	return subjectMission
}

// wizItems are the ready conditions, or actions, of the map's game.
func (e *MapEditor) wizItems(condition bool) []wizItem {
	var script *InspectionScriptModel
	if e.doc != nil {
		script = e.doc.Script
	}
	t := wizardTables[script.Profile().Ops]
	items := t[0]
	if condition {
		items = t[1]
	}
	if script == nil || len(script.Targets[ScriptGlobalParameter]) == 0 {
		// Outside a mod no global exists to name: the rows would write nodes
		// that never act.
		items = slices.DeleteFunc(slices.Clone(items), func(it wizItem) bool { return it.subject == subjectGlobals })
	}
	if condition && e.dialog != nil && e.messagePage != 0 {
		items = append(slices.Clone(items), opItems(nil, true)...)
	}
	return items
}

// paramTypes are the slot types a parameter kind fills.
func paramTypes(k wizParamKind) []uint32 {
	switch k {
	case wpUnit:
		return []uint32{scriptUnit}
	case wpPlayer:
		return []uint32{scriptPlayer}
	case wpGroup:
		return []uint32{scriptGroup}
	case wpCell:
		return []uint32{scriptX, scriptY}
	case wpBox:
		return []uint32{scriptX, scriptY, scriptX, scriptY}
	case wpCommand:
		return []uint32{scriptConst}
	case wpItem:
		return []uint32{scriptItem}
	case wpStructure:
		return []uint32{scriptStructure}
	}
	return []uint32{scriptInt}
}

// hasRadius reports an item whose point has a radius: a square on the map.
func (it wizItem) hasRadius() bool {
	for _, p := range it.params {
		if p.labelWord == wizRadiusWord {
			return true
		}
	}
	return false
}

// wizRadiusWord is the label word of a square's radius parameter.
const wizRadiusWord = "editor.wizard.p.radius"

// itemSlots are the slot types the item's node on one side of the pair
// carries (right: the right node of an item that compares two nodes), the
// slot each parameter starts at (-1 for one no slot of that node holds) and
// the slot the left node's fixed values start at.
func (it wizItem) itemSlots(right bool) (types [10]uint32, at []int, fixed int) {
	for _, p := range it.params {
		t := p.types()
		switch {
		case !p.inNode || p.right != right:
			at = append(at, -1)
		default:
			start := p.at - 1
			at = append(at, start)
			copy(types[start:], t)
			fixed = max(fixed, start+len(t))
		}
	}
	if !right {
		for k, f := range it.fixed {
			types[fixed+k] = f[0]
		}
		for _, p := range it.pins {
			types[p.at] = p.typ
		}
		for s := range it.follows {
			types[s], types[s+1] = scriptX, scriptY
		}
	}
	return types, at, fixed
}

// twoNodes reports an item whose pair compares two nodes of its check.
func (it wizItem) twoNodes() bool {
	return slices.ContainsFunc(it.params, func(p wizParam) bool { return p.right })
}

// wizRow is one row: its item (-1 a pair or action kept as it stands), the
// nodes it names now and, for a kept pair, its comparison; vals are its
// field texts (the item, each parameter, then a chosen comparison) and orig
// those it was read with, so an unchanged row keeps its nodes. origItem is
// the item it was read with, -2 for a row added in the window: only a row
// read as kept offers "Other" back. swapped marks a pair read with its
// sides exchanged: its check stands on the right in the map. group is a
// condition's OR group.
type wizRow struct {
	condition        bool
	item, origItem   int
	left, right, act uint32
	cmp, group       uint32
	swapped          bool
	// hero is the starting hero word of a row read from a dialogue reply;
	// "" for a condition pair and an action.
	hero       string
	vals, orig []string
}

// wizardState is the wizard's rows, whether a row was added or removed,
// and the fields a drawing on the map fills (-1 none).
type wizardState struct {
	rows       []wizRow
	changed    bool
	draw       int
	drawRadius int
	square     bool
}

// triggerDetailsShown reports that trigger v shows the pair view.
func (e *MapEditor) triggerDetailsShown(v scriptView) bool {
	return v.trigger != nil && e.triggerDetails == v.index+1
}

// wizardOpen is the wizard of the shown trigger popup, nil for none.
func (e *MapEditor) wizardOpen() *wizardState {
	if v, ok := e.scriptPopup(); ok && v.trigger != nil && e.obj.doc == e.doc && e.obj.record == e.selected {
		return e.obj.wiz
	}
	return nil
}

// loadWizard reads trigger v into rows.
func (e *MapEditor) loadWizard(v scriptView) {
	e.obj.wiz = &wizardState{rows: e.wizardRows(v.trigger), draw: -1, drawRadius: -1}
	e.wizardFields(v)
}

// wizardRows are trigger t's pairs and actions as rows, as it stands.
func (e *MapEditor) wizardRows(t *InspectionTrigger) []wizRow {
	var rows []wizRow
	for k := 0; k < len(t.Left) || k < len(t.Heroes); k++ {
		hero := ""
		if k < len(t.Heroes) {
			hero = t.Heroes[k]
		}
		if hero != "" {
			r := wizRow{condition: true, item: e.heroItem(), hero: hero}
			r.vals = []string{strconv.Itoa(r.item), strconv.Itoa(max(0, dialogueHeroIndex(hero)))}
			rows = append(rows, r)
			continue
		}
		if k >= len(t.Left) || t.Left[k] == 0 && t.Right[k] == 0 {
			continue
		}
		r := wizRow{condition: true, item: -1, left: t.Left[k], right: t.Right[k], cmp: t.Cmp[k], group: t.GroupOf(k)}
		r.item, r.vals, r.swapped = e.readCondition(t.Left[k], t.Right[k], t.Cmp[k])
		rows = append(rows, r)
	}
	for _, id := range t.Acts {
		if id == 0 {
			continue
		}
		r := wizRow{item: -1, act: id}
		r.item, r.vals = e.readAction(id)
		rows = append(rows, r)
	}
	for i := range rows {
		rows[i].origItem = rows[i].item
		rows[i].orig = append([]string(nil), rows[i].vals...)
	}
	return rows
}

// heroItem is the row item of a starting hero condition.
func (e *MapEditor) heroItem() int {
	items := e.wizItems(true)
	if i := slices.IndexFunc(items, func(it wizItem) bool { return it.readsHero() }); i >= 0 {
		return i
	}
	// A dialogue's parts are read before its window is shown; the hero
	// condition item stands after the script items then.
	return len(items)
}

// keptPlan is trigger index as it stands, every pair and action kept, with
// the rows added after them.
func (e *MapEditor) keptPlan(index int, added ...wizRow) (WizardTrigger, error) {
	t := &e.doc.Script.Triggers[index]
	return e.rowsPlan(WizardTrigger{Index: index, Name: t.Name, Once: t.Once}, append(e.wizardRows(t), added...))
}

// constantValue is the value of the constant condition id, false when id
// names no single constant.
func (e *MapEditor) constantValue(id uint32) (int64, bool) {
	n, ok := e.nodeByID(true, id)
	if !ok || n.Opcode != scriptConstantOp || n.Types[0] != scriptInt && n.Types[0] != scriptConst {
		return 0, false
	}
	return int64(int32(n.Values[0])), true
}

// readParams fills out with the texts of the parameters item it's node on
// one side of the pair holds, false when the node's slots are not the item's
// or its group command is not one the item offers.
func (e *MapEditor) readParams(it wizItem, n InspectionScriptNode, right bool, out []string) bool {
	want, at, fixed := it.itemSlots(right)
	if n.Opcode != it.opcode || n.Types != want {
		return false
	}
	for k, p := range it.params {
		switch p.kind {
		case wpSource:
			out[k] = strconv.FormatUint(uint64(it.sourceValue()), 10)
		case wpDialogue:
			out[k] = n.Label
		}
		if at[k] < 0 {
			continue
		}
		v := n.Values[at[k]:]
		switch p.kind {
		case wpCell:
			out[k] = fmt.Sprintf("%d,%d", v[0], v[1])
		case wpBox:
			out[k] = fmt.Sprintf("%d,%d,%d,%d", v[0], v[1], v[2], v[3])
		case wpNumber, wpMessage, wpRelation, wpVariable, wpSpell, wpProperty, wpGlobal, wpDoll, wpHeroClass, wpRegister, wpEntry:
			out[k] = strconv.FormatInt(int64(int32(v[0])), 10)
		case wpCommand:
			if !slices.Contains(e.itemCommands(it), v[0]) {
				return false
			}
			out[k] = strconv.FormatUint(uint64(v[0]), 10)
		default:
			out[k] = strconv.FormatUint(uint64(v[0]), 10)
		}
	}
	for k, f := range it.fixed {
		if !right && n.Values[fixed+k] != f[1] {
			return false
		}
	}
	if !right {
		for _, p := range it.pins {
			if n.Values[p.at] != p.hold {
				return false
			}
		}
		for s, from := range it.follows {
			if n.Values[s] != n.Values[from] || n.Values[s+1] != n.Values[from+1] {
				return false
			}
		}
	}
	return true
}

// itemCommands are the group commands whose signature, where a claim states
// one, is item it's slots: for a target cell, 2, 4, 5 and 14
// (TRIG-GROUPBOUNDS-136).
func (e *MapEditor) itemCommands(it wizItem) []uint32 {
	if it.hasSource() {
		return []uint32{it.sourceValue()}
	}
	want, _, _ := it.itemSlots(false)
	var out []uint32
	for _, c := range e.orderCommands(it.opcode) {
		sig, ok := e.doc.Script.Catalog.signature(false, it.opcode, c)
		var got [10]uint32
		for s := range sig {
			got[s] = sig[s].Type
		}
		if ok && got == want {
			out = append(out, c)
		}
	}
	return out
}

// mirroredCmps are, by code, the comparison of b with a that holds when a
// compared with b does (TRIG-CMP-006).
var mirroredCmps = [scriptprofile.MaxCompare + 1]uint32{0, 1, 3, 2, 5, 4}

// readCondition is the item and field texts of the pair left cmp right, -1
// when no item reads it, and whether it read the sides exchanged: a pair
// whose left side is a constant reads as its mirror, the check on the left.
func (e *MapEditor) readCondition(left, right, cmp uint32) (int, []string, bool) {
	if i, out := e.readPair(left, right, cmp); i >= 0 {
		return i, out, false
	}
	if _, constant := e.constantValue(left); constant && cmp < uint32(len(mirroredCmps)) {
		if i, out := e.readPair(right, left, mirroredCmps[cmp]); i >= 0 {
			return i, out, true
		}
	}
	return -1, []string{"-1"}, false
}

// readPair is the item and field texts of the pair left cmp right read as it
// stands, -1 when no item reads it.
func (e *MapEditor) readPair(left, right, cmp uint32) (int, []string) {
	n, ok := e.nodeByID(true, left)
	if !ok {
		return -1, nil
	}
	v, constant := e.constantValue(right)
	rn, rok := e.nodeByID(true, right)
	for i, it := range e.wizItems(true) {
		params := make([]string, len(it.params))
		switch {
		case it.holds && left == right && n.Opcode == it.opcode && (cmp == 0 || cmp == 4 || cmp == 5):
		case !e.readParams(it, n, false, params):
			continue
		case it.twoNodes():
			if !rok || !e.readParams(it, rn, true, params) || !it.reads(cmp, 0) {
				continue
			}
		case !constant || !it.reads(cmp, v):
			continue
		case it.rightParam >= 0:
			params[it.rightParam] = strconv.FormatInt(v, 10)
		}
		out := append([]string{strconv.Itoa(i)}, params...)
		if it.chooseCmp {
			out = append(out, strconv.FormatUint(uint64(cmp), 10))
		}
		return i, out
	}
	return -1, nil
}

// reads reports that the item states comparison cmp with constant v: any
// comparison when the row chooses it, and v when the item fixes it.
func (it wizItem) reads(cmp uint32, v int64) bool {
	fixedRight := it.rightParam < 0 && !it.twoNodes()
	switch {
	case it.chooseCmp:
		return !fixedRight || v == it.right
	case !fixedRight:
		return cmp == uint32(it.cmp)
	case cmp == uint32(it.cmp) && v == it.right:
		return true
	}
	return slices.ContainsFunc(it.also, func(f [2]int64) bool { return uint32(f[0]) == cmp && f[1] == v })
}

// readAction is the item and field texts of action id, -1 when no item
// reads it.
func (e *MapEditor) readAction(id uint32) (int, []string) {
	n, ok := e.nodeByID(false, id)
	if ok {
		for i, it := range e.wizItems(false) {
			params := make([]string, len(it.params))
			if e.readParams(it, n, false, params) {
				return i, append([]string{strconv.Itoa(i)}, params...)
			}
		}
	}
	return -1, []string{"-1"}
}

// wizardDefaults are a fresh row's field texts for item i.
func (e *MapEditor) wizardDefaults(condition bool, i int) []string {
	it := e.wizItems(condition)[i]
	out := []string{strconv.Itoa(i)}
	mid := image.Pt(min(e.doc.Width, 256)/2, min(e.doc.Height, 256)/2)
	for _, p := range it.params {
		switch p.kind {
		case wpUnit:
			out = append(out, strconv.FormatInt(e.defaultUnit(), 10))
		case wpGroup:
			out = append(out, strconv.FormatInt(e.firstTarget(scriptGroup, 0), 10))
		case wpCell:
			out = append(out, fmt.Sprintf("%d,%d", mid.X, mid.Y))
		case wpBox:
			out = append(out, fmt.Sprintf("%d,%d,%d,%d", max(0, mid.X-2), max(0, mid.Y-2), mid.X+2, mid.Y+2))
		case wpVariable:
			out = append(out, strconv.FormatInt(e.variableDefault(), 10))
		case wpItem, wpStructure, wpSpell, wpProperty, wpDoll:
			out = append(out, strconv.FormatInt(e.registryChoices(condition, it, len(out)-1, p.def)[0].Value, 10))
		case wpRegister, wpEntry:
			n := p.def
			register := it.registerText(func(k int) string {
				if k < len(out) {
					return out[k]
				}
				return ""
			})
			if c := e.documentChoices(p.kind, register, p.def); len(c) > 0 {
				n = c[0].Value
			}
			out = append(out, strconv.FormatInt(n, 10))
		case wpGlobal:
			out = append(out, e.firstGlobal(condition, it, len(out)-1))
		case wpDialogue:
			out = append(out, "")
		default:
			out = append(out, strconv.FormatInt(p.def, 10))
		}
	}
	if it.chooseCmp {
		out = append(out, strconv.Itoa(it.cmp))
	}
	return out
}

// registryChoices are the choices of parameter k of item it: the script
// targets the host lists for the slot that holds it, as Details offers
// them, with value kept when it is none of them.
func (e *MapEditor) registryChoices(condition bool, it wizItem, k int, value int64) []InspectionChoice {
	types, at, _ := it.itemSlots(it.params[k].right)
	return e.parameterChoices(e.nodeParameterKind(scriptView{condition: condition}, it.opcode, types, at[k]), value)
}

// registerText is the text of it's register parameter among a row's field
// texts, where field k+1 is parameter k; "" for an item that names none.
func (it wizItem) registerText(text func(int) string) string {
	for k, p := range it.params {
		if p.kind == wpRegister {
			return text(k + 1)
		}
	}
	return ""
}

// documentChoices are the open mod's registers, or the entries of register,
// with value kept as a number when it is none of them; nil when the mod
// declares none, and the parameter is then typed.
func (e *MapEditor) documentChoices(kind wizParamKind, register string, value int64) []InspectionChoice {
	key, of := ScriptRegisterParameter, int64(0)
	if kind == wpEntry {
		key = ScriptEntryParameter
		of, _ = strconv.ParseInt(strings.TrimSpace(register), 10, 64)
	}
	var out []InspectionChoice
	found := false
	for _, t := range e.doc.Script.Targets[key] {
		if int64(t.Of) == of {
			out = append(out, InspectionChoice{t.ChoiceValue(), t.ChoiceText()})
			found = found || t.ChoiceValue() == value
		}
	}
	if len(out) > 0 && !found {
		out = append(out, InspectionChoice{value, strconv.FormatInt(value, 10)})
	}
	return out
}

// documentRole is the document parameter node slot s holds by its
// signature's role, the word the wizard's items name it by; 0 for any other.
func (e *MapEditor) documentRole(condition bool, opcode, command uint32, s int) wizParamKind {
	if sig, ok := e.doc.Script.Catalog.signature(condition, opcode, command); ok {
		// A teleport's entry cell shares the role word with a register's entry.
		k, register := presetFields[sig[s].Role].kind, false
		for _, p := range sig {
			register = register || presetFields[p.Role].kind == wpRegister
		}
		if k == wpRegister || k == wpEntry && register {
			return k
		}
	}
	return 0
}

// nodeRegister is the text of a node's register slot, "" where it has none.
func (e *MapEditor) nodeRegister(condition bool, opcode, command uint32, text func(int) string) string {
	for s := range 10 {
		if e.documentRole(condition, opcode, command, s) == wpRegister {
			return text(s)
		}
	}
	return ""
}

// syncNodeEntry lists the open node's entry choices again from the register
// its fields now hold.
func (e *MapEditor) syncNodeEntry(condition bool, opcode, command uint32, text map[string]string) {
	o := &e.obj
	register := e.nodeRegister(condition, opcode, command, func(s int) string { return text[fmt.Sprintf("value%d", s)] })
	for s := range 10 {
		if e.documentRole(condition, opcode, command, s) != wpEntry {
			continue
		}
		key := fmt.Sprintf("value%d", s)
		n, _ := strconv.ParseInt(strings.TrimSpace(text[key]), 10, 64)
		for i := range o.fields {
			if o.fields[i].Key == key {
				o.fields[i].Choices = e.documentChoices(wpEntry, register, n)
			}
		}
	}
}

// syncEntryFields lists each open entry field's choices again from the
// register its row now has.
func (e *MapEditor) syncEntryFields() {
	o := &e.obj
	w := o.wiz
	for r, row := range w.rows {
		if row.item < 0 {
			continue
		}
		it := e.wizItems(row.condition)[row.item]
		for k, p := range it.params {
			if p.kind != wpEntry {
				continue
			}
			text := row.vals[k+1]
			if row.item == row.origItem && k+1 < len(row.orig) {
				text = row.orig[k+1]
			}
			key := w.wizardKey(r, fmt.Sprintf("p%d", k))
			for i := range o.fields {
				if o.fields[i].Key == key {
					o.fields[i] = e.paramField(row.condition, row.item, k, text, it.registerText(func(k int) string { return row.vals[k] }))
					o.fields[i].Key = key
				}
			}
		}
	}
}

// multiplayer reports a map whose player capacity is above one: a hero
// number names no unit there (TRIG-HEROORD-075).
func (e *MapEditor) multiplayer() bool {
	p, ok := e.mapPanel()
	return ok && p.MapFacts().Mode > 1
}

// Single-player rows default to hero 1, others to the first target on the map.
func (e *MapEditor) defaultUnit() int64 {
	if e.multiplayer() {
		for _, t := range e.doc.Script.Targets[scriptUnit] {
			if t.Record >= 0 {
				return int64(t.Value)
			}
		}
	}
	return 10001
}

// firstTarget is the first value parameter kind can name, else def.
func (e *MapEditor) firstTarget(kind uint32, def int64) int64 {
	for _, t := range e.doc.Script.Targets[kind] {
		if t.NewChoice == 0 && !(kind == scriptGroup && e.doc.Script.Profile().ReservedGroup(t.Value)) {
			return int64(t.Value)
		}
	}
	return def
}

// wizardKey is the key of field part of row r: "c0.item", "a1.p0", "c2.cmp".
func (w *wizardState) wizardKey(r int, part string) string {
	n := 0
	for k := 0; k < r; k++ {
		if w.rows[k].condition == w.rows[r].condition {
			n++
		}
	}
	family := "a"
	if w.rows[r].condition {
		family = "c"
	}
	return fmt.Sprintf("%s%d.%s", family, n, part)
}

// pullWizard copies the field texts into the rows.
func (e *MapEditor) pullWizard() {
	o := &e.obj
	w := o.wiz
	at := map[string]int{}
	for i, f := range o.fields {
		at[f.Key] = i
	}
	for r := range w.rows {
		for k := range w.rows[r].vals {
			if i, ok := at[w.wizardKey(r, e.wizPart(w.rows[r], k))]; ok && i < len(o.buf) {
				w.rows[r].vals[k] = o.buf[i]
			}
		}
	}
}

// wizPart is the key part of field text k of row r.
func (e *MapEditor) wizPart(r wizRow, k int) string {
	switch {
	case k == 0:
		return "item"
	case r.item >= 0 && k > len(e.wizItems(r.condition)[r.item].params):
		return "cmp"
	}
	return fmt.Sprintf("p%d", k-1)
}

// wizardFields builds the fields from the rows: the name, the once switch,
// then each row's item, parameters and comparison. A field's value is the
// text the row was read with, so only an edit makes it dirty.
func (e *MapEditor) wizardFields(v scriptView) {
	o := &e.obj
	t := v.trigger
	o.fields = []InspectionField{{Key: "name", Label: e.word("editor.trigger.name"), Text: true, TextValue: t.Name},
		{Key: "once", Label: e.word("editor.trigger.once"), Value: int64(t.Once), Choices: []InspectionChoice{{1, e.word("editor.trigger.once.yes")}, {0, e.word("editor.trigger.once.no")}}}}
	keep := []string{o.bufAt(0, t.Name), o.bufAt(1, strconv.FormatUint(uint64(t.Once), 10))}
	o.buf = o.buf[:0]
	o.buf = append(o.buf, keep...)
	e.wizardRowFields()
}

// wizardRowFields appends each row's item, parameter and comparison fields
// to the open window's fields.
func (e *MapEditor) wizardRowFields() {
	o := &e.obj
	w := o.wiz
	for r, row := range w.rows {
		items := e.wizItems(row.condition)
		choices, shut := e.itemChoices(w, r)
		orig := row.orig
		if row.item != row.origItem {
			orig = nil
		}
		text := func(k int) string {
			if k < len(orig) {
				return orig[k]
			}
			return row.vals[k]
		}
		label := e.word("editor.wizard.condition")
		if !row.condition {
			label = e.word("editor.wizard.action")
		}
		o.fields = append(o.fields, InspectionField{Key: w.wizardKey(r, "item"), Label: label, Value: int64(row.origItem), Choices: choices, Shut: shut, ListAll: true})
		o.buf = append(o.buf, row.vals[0])
		if row.item < 0 {
			continue
		}
		it := items[row.item]
		for k := range it.params {
			f := e.paramField(row.condition, row.item, k, text(k+1), it.registerText(func(k int) string { return row.vals[k] }))
			f.Key = w.wizardKey(r, fmt.Sprintf("p%d", k))
			o.fields = append(o.fields, f)
			o.buf = append(o.buf, row.vals[k+1])
		}
		if it.chooseCmp {
			f := e.cmpField(text(len(it.params) + 1))
			f.Key = w.wizardKey(r, "cmp")
			o.fields = append(o.fields, f)
			o.buf = append(o.buf, row.vals[len(it.params)+1])
		}
	}
}

// paramField is the field of parameter k of item i whose text is value: a
// choice of what the parameter can name, or typed text. The wizard's rows
// ask a parameter through it; register is the row's register text.
func (e *MapEditor) paramField(condition bool, i, k int, value, register string) InspectionField {
	it := e.wizItems(condition)[i]
	p := it.params[k]
	f := InspectionField{Label: e.word(p.labelWord)}
	n, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	switch p.kind {
	case wpUnit, wpPlayer, wpGroup, wpMessage, wpRelation, wpSource:
		f.Value = n
		f.Choices = e.wizardChoices(p, n)
	case wpVariable, wpItem, wpStructure, wpSpell, wpProperty, wpGlobal, wpDoll:
		f.Value = n
		f.Choices = e.registryChoices(condition, it, k, n)
	case wpRegister, wpEntry:
		if c := e.documentChoices(p.kind, register, n); len(c) > 0 {
			f.Value, f.Choices = n, c
		} else {
			f.Text, f.TextValue = true, value
		}
	case wpHero:
		f.Value = n
		f.Choices = e.dialogueHeroChoices()
	case wpHeroClass:
		f.Value = n
		f.Choices = e.heroClassChoices()
	case wpCommand:
		f.Value = n
		for _, c := range e.orderCommands(it.opcode) {
			if e.commandItem(condition, i, c) >= 0 {
				f.Choices = append(f.Choices, InspectionChoice{int64(c), e.commandName(c)})
			}
		}
	default:
		f.Text, f.TextValue = true, value
	}
	return f
}

// cmpField is the comparison field whose text is value: the six codes, and a
// code outside them the row was read with.
func (e *MapEditor) cmpField(value string) InspectionField {
	var cmps []InspectionChoice
	for c := int64(0); c <= scriptprofile.MaxCompare; c++ {
		cmps = append(cmps, InspectionChoice{c, e.cmpWord(c)})
	}
	n, _ := strconv.ParseInt(value, 10, 64)
	if n < 0 || n > scriptprofile.MaxCompare {
		cmps = append(cmps, InspectionChoice{n, e.cmpWord(n)})
	}
	return InspectionField{Label: e.word("editor.trigger.comparison"), Value: n, Choices: cmps}
}

// wizHeading is the choice value of the first subject heading; the others
// count down from it, below the kept row's -1.
const wizHeading = -10

// itemChoices are row r's item list and the choices it shuts: each
// subject's heading, then its items, a variant shown as its family's one
// entry, and Other for a row read as kept.
func (e *MapEditor) itemChoices(w *wizardState, r int) ([]InspectionChoice, []int64) {
	row := w.rows[r]
	items := e.wizItems(row.condition)
	var choices []InspectionChoice
	var shut []int64
	for s, subject := range wizSubjectWords {
		heading := false
		for i, it := range items {
			if it.subject != s || it.variant {
				continue
			}
			if !heading {
				h := int64(wizHeading - s)
				choices = append(choices, InspectionChoice{h, fmt.Sprintf(e.word("editor.wizard.subject"), e.word(subject))})
				shut, heading = append(shut, h), true
			}
			value := int64(i)
			if row.item >= 0 && familyOf(items, row.item) == i {
				value = int64(row.item)
			}
			label := e.word(it.labelWord)
			if w.shut(items, r, i) {
				label = fmt.Sprintf(e.word("editor.wizard.onlyone"), label)
				shut = append(shut, value)
			}
			choices = append(choices, InspectionChoice{value, label})
		}
	}
	if row.origItem == -1 {
		choices = append(choices, InspectionChoice{-1, e.keptText(row)})
	}
	return choices, shut
}

// familyOf is the item whose list entry item i shows under: i, or for a
// variant the nearest earlier item with its opcode that is none.
func familyOf(items []wizItem, i int) int {
	for k := i; k >= 0; k-- {
		if items[k].opcode == items[i].opcode && !items[k].variant {
			return k
		}
	}
	return i
}

// commandItem is the item of item i's family that offers group command c,
// -1 for none.
func (e *MapEditor) commandItem(condition bool, i int, c uint32) int {
	items := e.wizItems(condition)
	for k := range items {
		if familyOf(items, k) == familyOf(items, i) && slices.Contains(e.itemCommands(items[k]), c) {
			return k
		}
	}
	return -1
}

// shut reports that row r may not take item i: the item is one per trigger
// and another row of the trigger has it.
func (w *wizardState) shut(items []wizItem, r, i int) bool {
	row := w.rows[r]
	if i < 0 || i >= len(items) || !items[i].onePerTrigger || row.item == i {
		return false
	}
	for k, other := range w.rows {
		if k != r && other.condition == row.condition && other.item >= 0 && familyOf(items, other.item) == familyOf(items, i) {
			return true
		}
	}
	return false
}

// bufAt is field i's text, or def when there is none yet.
func (o *objectEdit) bufAt(i int, def string) string {
	if i < len(o.buf) && i < len(o.fields) {
		return o.buf[i]
	}
	return def
}

// wizardChoices lists values for the row, preserving a stored choice where the field permits one.
func (e *MapEditor) wizardChoices(p wizParam, value int64) []InspectionChoice {
	kind := p.kind
	switch kind {
	case wpMessage:
		return e.parameterChoices(ScriptMessageParameter, value)
	case wpSource:
		return []InspectionChoice{{0, e.word("editor.wizard.source.legacy")}, {1, e.word("editor.wizard.source.interactive")}}
	}
	out := e.wizardTargets(p)
	if kind == wpUnit {
		out = slices.DeleteFunc(out, func(c InspectionChoice) bool { return c.Value >= 10001 && c.Value <= 11000 })
		for h := int64(1); h <= 8; h++ {
			out = append(out, InspectionChoice{10000 + h, e.heroLabel(h)})
		}
	}
	for _, c := range out {
		if c.Value == value {
			return out
		}
	}
	label := strconv.FormatInt(value, 10)
	if kind == wpUnit && value > 10000 {
		label = e.heroLabel(value - 10000)
	}
	return append(out, InspectionChoice{value, label})
}

// wizardTargets lists the parameter's script targets.
func (e *MapEditor) wizardTargets(p wizParam) []InspectionChoice {
	var out []InspectionChoice
	add := func(v int64, label string) { out = append(out, InspectionChoice{v, label}) }
	switch p.kind {
	case wpUnit:
		for _, t := range e.doc.Script.Targets[scriptUnit] {
			if t.Record >= 0 || t.Value >= 10001 && t.Value <= 11000 {
				add(int64(t.Value), t.ChoiceText())
			}
		}
	case wpPlayer:
		for _, t := range e.doc.Script.Targets[scriptPlayer] {
			add(int64(t.Value), t.ChoiceText())
		}
	case wpGroup:
		for _, t := range e.doc.Script.Targets[scriptGroup] {
			if !p.order || e.doc.Script.Profile().OrderGroup(t.Value) {
				add(int64(t.Value), t.ChoiceText())
			}
		}
	case wpRelation:
		for v, r := range relationValues {
			add(int64(v), e.word(r.nameWord))
		}
	}
	return out
}

// wizardTargetAllowed checks the same choices as the corresponding field.
func (e *MapEditor) wizardTargetAllowed(p wizParam, value int64) bool {
	for _, c := range e.wizardTargets(p) {
		if c.Value == value {
			return true
		}
	}
	return false
}

// keptText is a kept row in words: "Other: #3 Distance ... is at most #4
// Number", or the action's title.
func (e *MapEditor) keptText(r wizRow) string {
	if !r.condition {
		title, _ := e.slotText(false, strconv.FormatUint(uint64(r.act), 10))
		return fmt.Sprintf(e.word("editor.wizard.other"), title)
	}
	left, _ := e.slotText(true, strconv.FormatUint(uint64(r.left), 10))
	right, _ := e.slotText(true, strconv.FormatUint(uint64(r.right), 10))
	return fmt.Sprintf(e.word("editor.wizard.other"), left+" "+e.cmpWord(int64(r.cmp))+" "+right)
}

// rewizard follows a changed item: the row takes the item's fields, a row
// back on the item it was read with its texts.
func (e *MapEditor) rewizard() {
	o := &e.obj
	w := o.wiz
	v, ok := e.scriptPopup()
	if w == nil || e.messagePage == 0 && (!ok || v.trigger == nil) {
		return
	}
	e.pullWizard()
	rebuilt := false
	for r := range w.rows {
		row := &w.rows[r]
		item, err := strconv.Atoi(strings.TrimSpace(row.vals[0]))
		if err != nil || item < -1 || item >= len(e.wizItems(row.condition)) || item == -1 && row.origItem != -1 {
			item = row.item
		}
		if item == row.item {
			if to, vals, ok := e.commandSwitch(*row); ok {
				row.item, row.vals, rebuilt = to, vals, true
			}
			continue
		}
		rebuilt = true
		if w.shut(e.wizItems(row.condition), r, item) {
			row.vals[0] = strconv.Itoa(row.item)
			continue
		}
		row.item = item
		switch {
		case item == row.origItem:
			row.vals = append([]string(nil), row.orig...)
		default:
			row.vals = e.wizardDefaults(row.condition, item)
		}
	}
	if rebuilt {
		e.wizardRefill()
		o.open = -1
	} else {
		e.syncEntryFields()
	}
}

// wizardRefill builds the open window's fields again from its rows: the
// trigger's, or the open reply's of the dialog window.
func (e *MapEditor) wizardRefill() {
	if e.messagePage != 0 {
		e.dialogSyncRows()
		e.dialogFields()
		return
	}
	if v, ok := e.scriptPopup(); ok {
		e.wizardFields(v)
	}
}

// commandSwitch is the variant of row's item whose command the row chose
// and its texts, each parameter carried over from the row's first unused one
// of its kind, false when the item offers the command itself.
func (e *MapEditor) commandSwitch(row wizRow) (int, []string, bool) {
	if row.item < 0 {
		return 0, nil, false
	}
	items := e.wizItems(row.condition)
	k := slices.IndexFunc(items[row.item].params, func(p wizParam) bool { return p.kind == wpCommand || p.kind == wpSource })
	if k < 0 {
		return 0, nil, false
	}
	c, err := strconv.ParseUint(strings.TrimSpace(row.vals[k+1]), 10, 32)
	if err != nil || slices.Contains(e.itemCommands(items[row.item]), uint32(c)) {
		return 0, nil, false
	}
	to := e.commandItem(row.condition, row.item, uint32(c))
	if to < 0 {
		return 0, nil, false
	}
	vals := e.wizardDefaults(row.condition, to)
	if to == row.origItem {
		vals = append([]string(nil), row.orig...)
	}
	used := map[int]bool{}
	for j, p := range items[to].params {
		for s, q := range items[row.item].params {
			if !used[s] && q.kind == p.kind {
				used[s], vals[j+1] = true, row.vals[s+1]
				break
			}
		}
	}
	return to, vals, true
}

// wizardDirty reports a row added, removed or given another item.
func (w *wizardState) dirty() bool {
	if w.changed {
		return true
	}
	for _, r := range w.rows {
		if r.item != r.origItem {
			return true
		}
	}
	return false
}

// Row actions of the wizard.
const (
	actRemoveRow = "removerow"
	actDraw      = "draw"
	actPickParam = "pickparam" // a unit, structure or group clicked on the map
	actPickArea  = "pickarea"  // a trigger area clicked on the map
	actConfigure = "configure"
	// actNameVariable asks the name of the variable the row names.
	actNameVariable = "namevariable"
)

const actionGapRows = 1

func (e *MapEditor) wizardSpec(v scriptView) (popupSpec, []popupMade) {
	return triggerWizardDesc().build(e.wizardScope(v), e.word)
}

// wizardRowButton is a press on button k of a wizard row: remove the row,
// add one, draw its area, or pick its cell or unit on the map.
func (e *MapEditor) wizardRowButton(act string, f int, hasField bool) {
	o := &e.obj
	w := o.wiz
	e.pullWizard()
	switch act {
	case actRemoveRow:
		key := o.fields[f].Key
		for r := range w.rows {
			if w.wizardKey(r, "item") == key {
				w.rows = append(w.rows[:r], w.rows[r+1:]...)
				w.changed = true
				break
			}
		}
		o.focus = -1
		e.wizardRefill()
	case actAddPair, actAddGroup, actAddAct:
		condition := act != actAddAct
		// A game with no ready rows adds its nodes in the trigger window.
		if len(e.wizItems(condition)) == 0 {
			o.note = e.word("editor.wizard.norows")
			return
		}
		// A list past the extended record's limit is refused in words.
		most, word := scriptprofile.Extended.Pairs, "editor.wizard.full.conditions"
		if !condition {
			most, word = scriptprofile.Extended.Actions, "editor.wizard.full.actions"
		}
		if w.kindRows(condition) >= most {
			o.note = fmt.Sprintf(e.word(word), most)
			return
		}
		r := wizRow{condition: condition, origItem: -2}
		r.item, r.vals = 0, e.wizardDefaults(condition, 0)
		// A condition goes after the last condition, in its group or, for
		// a new OR group, the next; an action goes last.
		at := len(w.rows)
		if condition {
			at = 0
			for k, x := range w.rows {
				if x.condition {
					at, r.group = k+1, x.group
				}
			}
			if act == actAddGroup && at > 0 {
				r.group++
			}
		}
		w.rows = append(w.rows[:at], append([]wizRow{r}, w.rows[at:]...)...)
		w.changed = true
		e.wizardRefill()
		// An added row takes the focus, which brings it into view.
		if f := e.dialogFieldAt(w.wizardKey(at, "item")); f >= 0 {
			e.focusObjectField(f)
		}
	case actDraw:
		if !hasField {
			return
		}
		w.draw, w.drawRadius, w.square = f, -1, e.wizardSquare(f)
		if w.square {
			w.drawRadius = e.wizardRadiusField(f)
		}
		o.focus = f
		e.leave(leaveDrag)
		e.armPick(pickArea)
	case actConfigure:
		key := o.fields[f].Key
		for r := range w.rows {
			if w.wizardKey(r, "item") == key {
				e.configureDialog(r)
				return
			}
		}
	case actNameVariable:
		if hasField {
			e.nameVariable(f)
		}
	case actPickParam, actPickArea:
		if hasField {
			e.armParamPick(f, act == actPickArea)
		}
	case actPick:
		if hasField {
			o.focus, o.pickField = f, f
			e.leave(leaveDrag)
			e.armPick(pickScriptCell)
		}
	}
}

// kindRows is the wizard's condition rows, or its action rows.
func (w *wizardState) kindRows(condition bool) int {
	n := 0
	for _, r := range w.rows {
		if r.condition == condition {
			n++
		}
	}
	return n
}

// moveRow moves row r one place by step among the rows of its kind, each
// place keeping its OR group, and returns where the row went; -1 when it
// stands first or last of its kind already.
func (w *wizardState) moveRow(r, step int) int {
	for k := r + step; k >= 0 && k < len(w.rows); k += step {
		if w.rows[k].condition == w.rows[r].condition {
			w.rows[k].group, w.rows[r].group = w.rows[r].group, w.rows[k].group
			w.rows[k], w.rows[r] = w.rows[r], w.rows[k]
			w.changed = true
			return k
		}
	}
	return -1
}

// moveWizardRow moves the condition or action row that holds the focus, in
// the trigger window or the open reply, one place up, or down, among the
// rows of its kind, the focus going with it, and reports that the focus was
// on such a row.
func (e *MapEditor) moveWizardRow(down bool) bool {
	o := &e.obj
	if o.wiz == nil || o.focus < max(0, o.extra) || o.focus >= len(o.fields) {
		return false
	}
	dialog := e.messagePage != 0
	if dialog && e.openReply() == nil {
		return false
	}
	r, _ := e.wizardRowOf(o.focus)
	if r < 0 {
		return false
	}
	step := -1
	if down {
		step = 1
	}
	if dialog {
		e.dialogPull()
	} else {
		e.pullWizard()
	}
	to := o.wiz.moveRow(r, step)
	if to < 0 {
		return true
	}
	key := o.wiz.wizardKey(to, "item")
	if dialog {
		o.messageChanged = true
	}
	e.wizardRefill()
	if f := e.dialogFieldAt(key); f >= 0 {
		e.focusObjectField(f)
	}
	return true
}

// wizardRowOf is the row and parameter index field f edits, -1 for none.
func (e *MapEditor) wizardRowOf(f int) (int, int) {
	w := e.obj.wiz
	key := e.obj.fields[f].Key
	for r := range w.rows {
		for k := range w.rows[r].vals {
			if w.wizardKey(r, e.wizPart(w.rows[r], k)) == key {
				return r, k - 1
			}
		}
	}
	return -1, -1
}

// wizardSquare reports that field f is the point of a point-and-radius
// condition: a drawing gives it its radius too.
func (e *MapEditor) wizardSquare(f int) bool {
	r, p := e.wizardRowOf(f)
	if r < 0 || p < 0 {
		return false
	}
	row := e.obj.wiz.rows[r]
	it := e.wizItems(row.condition)[row.item]
	return it.params[p].kind == wpCell && e.wizardRadiusField(f) >= 0
}

// wizardRadiusField is the radius field of the row field f is in, -1 for
// none.
func (e *MapEditor) wizardRadiusField(f int) int {
	r, _ := e.wizardRowOf(f)
	if r < 0 {
		return -1
	}
	w := e.obj.wiz
	row := w.rows[r]
	if !row.condition || row.item < 0 {
		return -1
	}
	for k, p := range e.wizItems(true)[row.item].params {
		if p.labelWord == wizRadiusWord {
			key := w.wizardKey(r, fmt.Sprintf("p%d", k))
			for i, fl := range e.obj.fields {
				if fl.Key == key {
					return i
				}
			}
		}
	}
	return -1
}

// wizardDrawing reports that the next drag on the map draws a wizard area.
func (e *MapEditor) wizardDrawing() (*wizardState, bool) {
	w := e.obj.wiz
	if e.pick != pickArea || w == nil || w.draw < 0 || e.obj.doc != e.doc || e.obj.record != e.selected || w.draw >= len(e.obj.buf) {
		return nil, false
	}
	return w, true
}

// wizardAreaDrawn writes the drawn box, or the point and radius, into the
// row's fields and returns to the wizard.
func (e *MapEditor) wizardAreaDrawn(h *areaHandle) {
	w, ok := e.wizardDrawing()
	e.leave(leavePick)
	if !ok {
		return
	}
	o := &e.obj
	if h.kind == handleDrawSquare {
		o.buf[w.draw] = fmt.Sprintf("%d,%d", h.from[0], h.from[1])
		if w.drawRadius >= 0 {
			o.buf[w.drawRadius] = strconv.Itoa(h.radius)
		}
	} else {
		o.buf[w.draw] = fmt.Sprintf("%d,%d,%d,%d", h.box[0], h.box[1], h.box[2], h.box[3])
	}
	w.draw, w.drawRadius = -1, -1
}

// wizardPlan is the trigger the rows say, for the host to write.
func (e *MapEditor) wizardPlan(v scriptView) (WizardTrigger, error) {
	o := &e.obj
	w := o.wiz
	e.pullWizard()
	once, _ := strconv.ParseInt(strings.TrimSpace(o.buf[trigOnce]), 10, 64)
	return e.rowsPlan(WizardTrigger{Index: v.index, Name: o.buf[trigName], Once: uint32(once)}, w.rows)
}

// rowsPlan is trigger t with the pairs and actions rows say.
func (e *MapEditor) rowsPlan(t WizardTrigger, rows []wizRow) (WizardTrigger, error) {
	for _, row := range rows {
		unchanged := row.item == row.origItem && len(row.vals) == len(row.orig)
		for k := range row.vals {
			unchanged = unchanged && strings.TrimSpace(row.vals[k]) == strings.TrimSpace(row.orig[k])
		}
		items := e.wizItems(row.condition)
		if row.condition && row.item >= 0 && row.item < len(items) && items[row.item].readsHero() {
			word := row.hero
			if !unchanged || word == "" {
				it := items[row.item]
				nums, err := e.wizardParam(it, 0, row.vals[1])
				if err != nil {
					return t, err
				}
				word = dialogueHeroWord(int(nums[0]))
			}
			t.Pairs = append(t.Pairs, WizardPair{Hero: word})
			continue
		}
		if row.item < 0 || unchanged {
			if row.condition {
				t.Pairs = append(t.Pairs, WizardPair{Left: WizardNode{ID: row.left, Keep: true}, Right: WizardNode{ID: row.right, Keep: true}, Cmp: row.cmp, Group: row.group})
			} else {
				t.Actions = append(t.Actions, WizardNode{ID: row.act, Keep: true})
			}
			continue
		}
		node, right, cmp, err := e.wizardNode(row)
		if err != nil {
			return t, err
		}
		if row.condition {
			node.ID, right.ID = row.left, row.right
			if row.swapped { // the check is written on the left
				node.ID, right.ID = row.right, row.left
			}
			t.Pairs = append(t.Pairs, WizardPair{Left: node, Cmp: cmp, Right: right, Group: row.group})
		} else {
			node.ID = row.act
			t.Actions = append(t.Actions, node)
		}
	}
	// Past the original record's limits the host asks to extend the map;
	// past the extended record's the plan is refused here.
	if most := scriptprofile.Extended; len(t.Pairs) > most.Pairs || len(t.Actions) > most.Actions {
		return t, fmt.Errorf("%s", e.plainWord("editor.wizard.full"))
	}
	return t, nil
}

// wizardNode is the node row says, the node it is compared with (the
// constant of the item's type, or the item's second check node) and the
// comparison.
func (e *MapEditor) wizardNode(row wizRow) (WizardNode, WizardNode, uint32, error) {
	it := e.wizItems(row.condition)[row.item]
	n, rn := WizardNode{Opcode: it.opcode}, WizardNode{Opcode: scriptConstantOp}
	_, at, fixed := it.itemSlots(false)
	_, rat, _ := it.itemSlots(true)
	right := it.right
	for k, p := range it.params {
		switch p.kind {
		case wpSource:
			continue
		case wpDialogue:
			name := strings.TrimSpace(row.vals[k+1])
			if !validDialogueName(name) {
				return n, rn, 0, fmt.Errorf("%s: %s", e.plainWord(p.labelWord), e.plainWord("editor.dialogue.err.name"))
			}
			n.Label = name
			continue
		}
		nums, err := e.wizardParam(it, k, row.vals[k+1])
		if err != nil {
			return n, rn, 0, err
		}
		switch {
		case p.right:
			rn.Opcode = it.opcode
			for c, t := range p.types() {
				rn.Types[rat[k]+c], rn.Values[rat[k]+c] = t, uint32(int32(nums[c]))
			}
		case p.inNode:
			for c, t := range p.types() {
				n.Types[at[k]+c], n.Values[at[k]+c] = t, uint32(int32(nums[c]))
			}
		case k == it.rightParam:
			right = nums[0]
		}
	}
	for k, f := range it.fixed {
		n.Types[fixed+k], n.Values[fixed+k] = f[0], f[1]
	}
	for _, p := range it.pins {
		n.Types[p.at], n.Values[p.at] = p.typ, p.hold
	}
	for s, from := range it.follows {
		n.Types[s], n.Types[s+1] = scriptX, scriptY
		n.Values[s], n.Values[s+1] = n.Values[from], n.Values[from+1]
	}
	if !row.condition {
		return n, rn, 0, nil
	}
	if !it.twoNodes() {
		rn.Types[0], rn.Values[0] = scriptInt, uint32(int32(right))
		if it.rightType != 0 {
			rn.Types[0] = it.rightType
		}
	}
	cmp := uint32(it.cmp)
	if it.chooseCmp {
		// A code outside the alphabet the row was read with stays choosable.
		c, err := strconv.ParseInt(strings.TrimSpace(row.vals[len(it.params)+1]), 10, 64)
		if err != nil || c < 0 || c > math.MaxUint32 || c > scriptprofile.MaxCompare && uint32(c) != row.cmp {
			return n, rn, 0, fmt.Errorf("%s: %s", e.plainWord("editor.trigger.comparison"), e.plainWord("editor.object.number"))
		}
		cmp = uint32(c)
	}
	return n, rn, cmp, nil
}

// wizardParam is the numbers text gives parameter k of item it, or why the
// parameter refuses it: a number out of range, a cell or box off the map, an
// unset unit or player.
func (e *MapEditor) wizardParam(it wizItem, k int, text string) ([]int64, error) {
	p := it.params[k]
	label := e.plainWord(p.labelWord)
	var nums []int64
	for _, part := range strings.Split(strings.TrimSpace(text), ",") {
		x, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil {
			nums = nil
			break
		}
		// A group is a dword: Main Heroes is the value past the signed range.
		if x < math.MinInt32 || x > math.MaxInt32 && (p.kind != wpGroup || x > math.MaxUint32) {
			return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.wizard.range"))
		}
		nums = append(nums, x)
	}
	if len(nums) != len(p.types()) {
		switch p.kind {
		case wpCell:
			return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.node.cell"))
		case wpBox:
			return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.wizard.badbox"))
		}
		return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.object.number"))
	}
	switch p.kind {
	case wpCell, wpBox:
		for c, x := range nums {
			limit := e.doc.Width
			if c%2 == 1 {
				limit = e.doc.Height
			}
			if x < 0 || x >= int64(min(limit, 256)) {
				return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.wizard.outside"))
			}
		}
		if p.kind == wpBox && (nums[0] > nums[2] || nums[1] > nums[3]) {
			return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.wizard.badbox"))
		}
	case wpUnit, wpPlayer:
		if nums[0] <= 0 {
			return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.node.unset"))
		}
	case wpHero:
		if nums[0] < 0 || nums[0] >= int64(len(dialogueHeroWords)) {
			return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.object.number"))
		}
	case wpHeroClass:
		if nums[0] < 0 || nums[0] >= scriptprofile.HeroClassCount {
			return nil, fmt.Errorf("%s: %s", label, e.plainWord("editor.object.number"))
		}
	}
	return nums, nil
}

// loneRow is the wizard row a condition no pair names reads as: the first
// item that reads node n as its check, alone on its side, and writes it back
// as it stands, with the item's own comparison and the defaults of the
// parameters the node does not hold. The row names n, so the trigger takes n
// itself; false when no item reads n so.
func (e *MapEditor) loneRow(n InspectionScriptNode) (wizRow, bool) {
	for i, it := range e.wizItems(true) {
		if it.twoNodes() || it.holds {
			continue
		}
		vals := e.wizardDefaults(true, i)
		params := make([]string, len(it.params))
		if !e.readParams(it, n, false, params) {
			continue
		}
		_, at, _ := it.itemSlots(false)
		for k := range it.params {
			if at[k] >= 0 {
				vals[k+1] = params[k]
			}
		}
		row := wizRow{condition: true, item: i, origItem: -2, left: n.ID, vals: vals}
		node, _, _, err := e.wizardNode(row)
		if err == nil && node.Opcode == n.Opcode && node.Types == n.Types && node.Values == n.Values {
			return row, true
		}
	}
	return wizRow{}, false
}

// applyWizard writes the rows through the host as one edit.
func (e *MapEditor) applyWizard(v scriptView) {
	o := &e.obj
	if _, ok := Seam[InspectionTriggerWizard](e.doc.Edits); !ok {
		return
	}
	t, err := e.wizardPlan(v)
	if err != nil {
		o.note = err.Error()
		return
	}
	t.Join = e.joinsAdd(v.index)
	names := o.names
	var ch editorChange
	write := func() error {
		return e.withNames(names, func() (err error) {
			ch, err = e.commandWriteTrigger(t)
			return err
		})
	}
	err = write()
	again := func() {
		t.Join = false
		if err := write(); err != nil {
			e.message = err.Error()
		}
	}
	if e.askScriptForm(err, again) {
		return
	}
	if err != nil {
		o.note = err.Error()
		return
	}
	o.open, o.note = -1, ""
	if ch.doc != nil {
		e.fresh = freshTrigger{}
	}
	if ch.doc == nil {
		e.obj.doc = nil // nothing written: read the trigger again
		if t.Join {
			// The session goes on with the rows read again.
			e.loadObject()
			e.fresh.wiz = e.obj.wiz
		}
	}
}

// wizardButton is a press on the wizard's button row.
func (e *MapEditor) wizardButton(v scriptView, n int) {
	switch n {
	case 0:
		e.applyWizard(v)
	case 1:
		e.cancelPopup()
	case 2:
		e.newTrigger()
	case 3:
		e.deleteTrigger(v)
	case 4:
		if e.objectDirty() {
			e.obj.note = e.word("editor.trigger.applyfirst")
			return
		}
		e.triggerDetails = v.index + 1
		e.obj.doc = nil
	case 5:
		e.copyTrigger(v.index)
	}
}

// wizardAreaLines outline the areas the open wizard's rows draw, in gold.
func (e *MapEditor) wizardAreaLines() []editorLine {
	w := e.wizardOpen()
	if w == nil || e.objectHidden {
		return nil
	}
	e.pullWizard()
	var out []editorLine
	bounds := image.Rect(0, 0, e.doc.Width, e.doc.Height)
	for _, row := range w.rows {
		if !row.condition || row.item < 0 {
			continue
		}
		it := e.wizItems(true)[row.item]
		var r image.Rectangle
		var centre image.Point
		radius, hasCell := -1, false
		for k, p := range it.params {
			var nums []int
			for _, part := range strings.Split(row.vals[k+1], ",") {
				x, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil {
					nums = nil
					break
				}
				nums = append(nums, x)
			}
			switch {
			case p.kind == wpBox && len(nums) == 4:
				r = image.Rect(nums[0], nums[1], nums[2]+1, nums[3]+1)
			case p.kind == wpCell && len(nums) == 2:
				centre, hasCell = image.Pt(nums[0], nums[1]), true
				r = image.Rect(centre.X, centre.Y, centre.X+1, centre.Y+1)
			case p.labelWord == wizRadiusWord && len(nums) == 1:
				radius = nums[0]
				if cmp := wizRowCmp(it, row); cmp == 3 || cmp == 4 {
					radius--
				}
			}
		}
		if hasCell && radius >= 0 && radius <= maxAreaRadius { // a radius around two units draws nothing
			r = image.Rect(centre.X-radius, centre.Y-radius, centre.X+radius+1, centre.Y+radius+1)
		}
		if r = r.Intersect(bounds); !r.Empty() {
			out = append(out, e.areaOutline(r, editorGold)...)
		}
	}
	return out
}

// wizRowCmp is the comparison row of item it states: the one it chose, else
// the item's.
func wizRowCmp(it wizItem, row wizRow) int {
	if it.chooseCmp && len(row.vals) > len(it.params)+1 {
		if c, err := strconv.Atoi(strings.TrimSpace(row.vals[len(it.params)+1])); err == nil {
			return c
		}
	}
	return it.cmp
}

// WizardShown reports that the selected trigger's popup is the wizard.
func (e *MapEditor) WizardShown() bool {
	e.loadObject()
	return e.wizardOpen() != nil
}

// WizardField is the field index of wizard field key ("c0.item", "a1.p0",
// "c0.cmp"), -1 when the wizard shows none.
func (e *MapEditor) WizardField(key string) int {
	if !e.WizardShown() {
		return -1
	}
	for i, f := range e.obj.fields {
		if f.Key == key {
			return i
		}
	}
	return -1
}

// WizardRowCounts are the shown wizard's rows and those of them it keeps as
// they stand: a trigger shows fully as rows when kept is 0.
func (e *MapEditor) WizardRowCounts() (rows, kept int) {
	if !e.WizardShown() {
		return 0, 0
	}
	for _, r := range e.obj.wiz.rows {
		rows++
		if r.item < 0 {
			kept++
		}
	}
	return rows, kept
}

// ShowTriggerDetails switches the shown trigger popup between the wizard
// and the pair view, as the Details button and its way back do.
func (e *MapEditor) ShowTriggerDetails(on bool) {
	if v, ok := e.scriptPopup(); ok && v.trigger != nil {
		e.triggerDetails = 0
		if on {
			e.triggerDetails = v.index + 1
		}
		e.obj.doc = nil
	}
}
