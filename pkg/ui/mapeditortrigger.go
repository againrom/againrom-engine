package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/scriptprofile"
)

// The trigger editor: a trigger's popup reads as the rule it is, its name,
// its condition pairs with the comparison in words, its actions and its once
// switch; a condition or action opens in its own popup with one control per
// parameter by what the parameter names. Both are the object popup: its
// edit state, drop-downs, typing and Apply serve them, over fields this file
// builds from the document's script model.

// scriptPopupWidth is the legacy node popup's width.
const scriptPopupWidth = 560

// scriptView is the script record the object popup shows: a trigger, a
// condition or an action of the script model.
type scriptView struct {
	trigger   *InspectionTrigger
	node      *InspectionScriptNode
	condition bool
	index     int // the record's index among its kind
}

// scriptViewOf is the script model's view of document record id.
func (e *MapEditor) scriptViewOf(id int) (scriptView, bool) {
	if e.doc == nil || e.doc.Script == nil || id < 0 || id >= len(e.doc.Records) {
		return scriptView{}, false
	}
	m := e.doc.Script
	r := e.doc.Records[id]
	switch r.Kind {
	case KindTrigger:
		if r.Index < len(m.Triggers) && m.Triggers[r.Index].Record == id {
			return scriptView{trigger: &m.Triggers[r.Index], index: r.Index}, true
		}
	case KindCondition:
		if r.Index < len(m.Conditions) && m.Conditions[r.Index].Record == id {
			return scriptView{node: &m.Conditions[r.Index], condition: true, index: r.Index}, true
		}
	case KindAction:
		if r.Index < len(m.Actions) && m.Actions[r.Index].Record == id {
			return scriptView{node: &m.Actions[r.Index], index: r.Index}, true
		}
	}
	return scriptView{}, false
}

// scriptPopup reports that the object popup shows the selected record as a
// trigger or a node.
func (e *MapEditor) scriptPopup() (scriptView, bool) {
	if e.messagePage != 0 {
		return scriptView{}, false
	}
	if !e.editable() {
		return scriptView{}, false
	}
	return e.scriptViewOf(e.selected)
}

// The trigger's fields, in this order: name, once, its pairs as left,
// comparison and right, its action slots, then, on an extended map or once
// an OR group is added, each pair's group. An original trigger spells the
// record's three pairs and four actions; an added slot past them widens
// the fields, and Apply then asks to extend the map.
const (
	trigName  = 0
	trigOnce  = 1
	trigPairs = 2
	pairSides = 3 // left, comparison, right
)

func pairField(p, side int) int { return trigPairs + pairSides*p + side }

// triggerSlots are the pairs and action slots the trigger fields spell and
// whether they spell the pairs' groups.
func (o *objectEdit) triggerSlots() (pairs, acts int, grouped bool) {
	for _, f := range o.fields {
		switch {
		case strings.HasPrefix(f.Key, "left"):
			pairs++
		case strings.HasPrefix(f.Key, "action"):
			acts++
		case strings.HasPrefix(f.Key, "group"):
			grouped = true
		}
	}
	return pairs, acts, grouped
}

// actField is action slot a's field; groupField pair p's group field, -1
// when the fields spell no groups.
func (o *objectEdit) actField(a int) int {
	pairs, _, _ := o.triggerSlots()
	return trigPairs + pairSides*pairs + a
}

func (o *objectEdit) groupField(p int) int {
	pairs, acts, grouped := o.triggerSlots()
	if !grouped {
		return -1
	}
	return trigPairs + pairSides*pairs + acts + p
}

// pairGroup is pair p's group as its field reads, 0 without groups.
func (o *objectEdit) pairGroup(p int) int64 {
	f := o.groupField(p)
	if f < 0 {
		return 0
	}
	g, _ := strconv.ParseInt(strings.TrimSpace(o.buf[f]), 10, 64)
	return g
}

// marked is mark i of marks, false past them.
func marked(marks []bool, i int) bool { return i >= 0 && i < len(marks) && marks[i] }

// mark sets mark i of marks to on, growing them to hold it.
func mark(marks *[]bool, i int, on bool) {
	for len(*marks) <= i {
		*marks = append(*marks, false)
	}
	(*marks)[i] = on
}

// opName is the operation's word: its name where a claim names it, else
// "Condition N" or "Action N".
func (e *MapEditor) opName(condition bool, opcode uint32) string {
	ops := e.doc.Script.Profile().Ops
	if row, ok := scriptprofile.OpRow(ops, condition, opcode); ok && row.Word != "" && e.doc.Script.Catalog.named(condition, opcode) {
		return e.word(row.Word)
	}
	return fmt.Sprintf(e.word(scriptprofile.VocabularyOf(ops).Undecoded(condition)), opcode)
}

// nodeOpName is the name of a node of opcode whose first parameter is
// value: its form's where the operation row reads one, else opName.
func (e *MapEditor) nodeOpName(condition bool, opcode, value uint32) string {
	if f, ok := e.nodeForm(condition, opcode, value); ok && e.doc.Script.Catalog.named(condition, opcode) {
		return e.word(f.Word)
	}
	return e.opName(condition, opcode)
}

// nodeForm is the named form of a node of opcode whose first parameter is
// value in the shown map's game, false where the row reads none.
func (e *MapEditor) nodeForm(condition bool, opcode, value uint32) (scriptprofile.Variant, bool) {
	op, ok := scriptprofile.OpRow(e.doc.Script.Profile().Ops, condition, opcode)
	if !ok || op.IsOrder() {
		return scriptprofile.Variant{}, false
	}
	return op.Variant(value)
}

// formed reports an operation whose first parameter chooses a named form.
func (e *MapEditor) formed(condition bool, opcode uint32) bool {
	op, ok := scriptprofile.OpRow(e.doc.Script.Profile().Ops, condition, opcode)
	return ok && !op.IsOrder() && len(op.Variants) > 0
}

// nodeCommand is the parameter that chooses a node's slots: the first
// parameter of an operation with variants, else 0.
func (e *MapEditor) nodeCommand(condition bool, opcode uint32, values [10]uint32) uint32 {
	if op, ok := scriptprofile.OpRow(e.doc.Script.Profile().Ops, condition, opcode); ok && len(op.Variants) > 0 {
		return values[0]
	}
	return 0
}

// formChoice is the operation list's value of the form of opcode whose
// first parameter is value: value above the opcode's 32 bits. No form has
// the value 0.
func formChoice(opcode, value uint32) int64 { return int64(value)<<32 | int64(opcode) }

// formKey is the operation and first parameter the texts of a node popup
// choose for an operation with forms, and it writes both texts: a form
// picked from the operation list sets the first parameter, the plain
// operation picked from a form clears it, and otherwise the first parameter
// chooses.
func (e *MapEditor) formKey(condition bool, opcode, command int64, text map[string]string) (int64, int64) {
	op, form := opcode&math.MaxUint32, opcode>>32
	if !e.formed(condition, uint32(op)) {
		return opcode, command
	}
	value, _ := strconv.ParseInt(strings.TrimSpace(text["value0"]), 10, 64)
	prev := e.obj.signature
	_, wasForm := e.nodeForm(condition, uint32(prev[0]), uint32(prev[1]))
	switch {
	case form != 0 && prev != [2]int64{op, form}:
		value = form
	case form == 0 && wasForm && prev[0] == op && value == prev[1]:
		value = 0
	}
	text["value0"], text["opcode"] = strconv.FormatInt(value, 10), strconv.FormatInt(op, 10)
	if _, ok := e.nodeForm(condition, uint32(op), uint32(value)); ok {
		text["opcode"] = strconv.FormatInt(formChoice(uint32(op), uint32(value)), 10)
	}
	return op, value
}

// followed is the X slot of the cell that cell slot s of a form node copies,
// s itself where it copies none, and whether the two hold the same cell.
func followed(f scriptprofile.Variant, s int, types, values [10]uint32) (int, bool) {
	from, ok := f.Follows[s]
	if !ok || from == s || from+1 >= len(types) || s+1 >= len(types) {
		return s, false
	}
	return from, types[s] == types[from] && types[s+1] == types[from+1] && values[s] == values[from] && values[s+1] == values[from+1]
}

// formSlotHidden reports a slot of a form node the action line leaves out:
// the value that chose the form, a slot holding its default, and a cell that
// copies the cell it follows. A value off those still shows.
func (e *MapEditor) formSlotHidden(f scriptprofile.Variant, s int, types, values [10]uint32) bool {
	if d, ok := f.Defaults[s]; ok && values[s] == d || s == 0 {
		return true
	}
	_, same := followed(f, s, types, values)
	return same
}

// cmpWord is a comparison code in words (TRIG-CMP-006); a code above 5 never
// holds.
func (e *MapEditor) cmpWord(code int64) string {
	if w, ok := e.cmpWordOf(code); ok {
		return w
	}
	return fmt.Sprintf(e.word("editor.cmp.never"), code)
}

// paramWord is the meaning of a parameter type code.
func (e *MapEditor) paramWord(t uint32) string {
	switch t {
	case scriptInt:
		return e.word("editor.param.number")
	case scriptGroup:
		return e.word("editor.param.group")
	case scriptPlayer:
		return e.word("editor.param.player")
	case scriptUnit:
		return e.word("editor.param.unit")
	case scriptX, scriptY:
		return e.word("editor.param.cell")
	case scriptConst:
		return e.word("editor.param.const")
	case scriptItem:
		return e.word("editor.param.item")
	case scriptStructure:
		return e.word("editor.param.structure")
	}
	return fmt.Sprintf(e.word("editor.param.kind"), t)
}

// slotLabel is the label of slot s of a node: the role a claim gives it, else
// what its type names.
func (e *MapEditor) slotLabel(condition bool, opcode, command uint32, s int, t uint32) string {
	if sig, ok := e.doc.Script.Catalog.signature(condition, opcode, command); ok && sig[s].Type == t && sig[s].Role != "" {
		if w, ok := e.roleWord(sig[s].Role); ok {
			return w
		}
	}
	return e.paramWord(t)
}

// HeroLabels builds the label of a hero band value (10001 and up): Format
// with the number shown, or RoleFormat with the number and the role when
// Roles names the hero.
type HeroLabels struct {
	Format, RoleFormat string
	Roles              map[int64]string
}

// Label is hero's label showing the number shown.
func (h HeroLabels) Label(shown, hero int64) string {
	if role, ok := h.Roles[hero]; ok && h.RoleFormat != "" {
		return fmt.Sprintf(h.RoleFormat, shown, role)
	}
	return fmt.Sprintf(h.Format, shown)
}

// heroLabel is hero n's label in the editor's words.
func (e *MapEditor) heroLabel(n int64) string {
	roles := e.heroRoles
	if e.doc != nil && e.doc.HeroRoles != nil {
		roles = e.doc.HeroRoles
	}
	return HeroLabels{Format: e.word("editor.param.hero"), RoleFormat: e.word("editor.param.herorole"), Roles: roles}.Label(n, n)
}

// targetText names value v of a parameter of type t: a unit, a group with its
// members, a player, a structure, or the number itself.
func (e *MapEditor) targetText(t, v uint32) string {
	if t == ScriptVariableParameter {
		return strconv.FormatUint(uint64(v), 10)
	}
	if t == scriptUnit && v >= 10001 {
		if v <= 11000 {
			return e.heroLabel(int64(v) - 10000)
		}
		return fmt.Sprintf(e.word("editor.param.named"), v)
	}
	if e.doc.Script != nil {
		for _, target := range e.doc.Script.Targets[t] {
			if target.Value != v {
				continue
			}
			switch t {
			case scriptGroup:
				if e.doc.Script.Profile().ReservedGroup(v) {
					return target.Name
				}
				return fmt.Sprintf("%d (%s)", v, fmt.Sprintf(e.word("editor.param.members"), target.Members))
			case scriptPlayer:
				return target.Name
			case scriptUnit:
				// A placed unit's one name holds its number and cell.
				if r := target.Record; r >= 0 && r < len(e.doc.Records) && e.doc.Records[r].Name != "" {
					return e.doc.Records[r].Name
				}
			}
			s := strconv.FormatUint(uint64(v), 10)
			if target.Name != "" {
				s += " " + target.Name
			}
			if target.Record >= 0 && target.Record < len(e.doc.Records) && e.doc.Records[target.Record].Spatial {
				c := e.doc.Records[target.Record].Cell
				s += fmt.Sprintf(" (%d,%d)", c.X, c.Y)
			}
			return s
		}
	}
	return strconv.FormatUint(uint64(v), 10)
}

func (e *MapEditor) orderNode(condition bool, opcode uint32) bool {
	op, ok := scriptprofile.OpRow(e.doc.Script.Profile().Ops, condition, opcode)
	return ok && op.IsOrder()
}

func (e *MapEditor) orderCommands(opcode uint32) []uint32 {
	op, _ := scriptprofile.OpRow(e.doc.Script.Profile().Ops, false, opcode)
	if op.Grouped {
		return e.doc.Script.Catalog.GroupCommands
	}
	return op.Values()
}

func (e *MapEditor) orderSlot(condition bool, opcode uint32, types [10]uint32) int {
	if op, ok := scriptprofile.OpRow(e.doc.Script.Profile().Ops, condition, opcode); ok {
		if slot, ok := op.OrderSlot(types); ok {
			return slot
		}
	}
	return -1
}

// nodeParams are a node's parameters by meaning, one "label value" text each.
func (e *MapEditor) nodeParams(condition bool, opcode uint32, types, values [10]uint32) []string {
	var out []string
	command := uint32(0)
	command = e.nodeCommand(condition, opcode, values)
	form, formOK := e.nodeForm(condition, opcode, command)
	for s := 0; s < len(types); s++ {
		t, v := types[s], values[s]
		if t == scriptNone {
			continue
		}
		if formOK && e.formSlotHidden(form, s, types, values) {
			if t == scriptX && s+1 < len(types) && types[s+1] == scriptY {
				s++
			}
			continue
		}
		label := e.slotLabel(condition, opcode, command, s, t)
		value := e.targetText(t, v)
		switch {
		case t == scriptX && s+1 < len(types) && types[s+1] == scriptY:
			value = fmt.Sprintf("%d,%d", int32(v), int32(values[s+1]))
			s++
		case e.orderNode(condition, opcode) && s == 0 && t == scriptConst:
			value = e.commandName(v)
		case t == scriptInt && e.doc.Script.Catalog.againrom(condition, opcode):
			value = strconv.FormatInt(slotValue(t, v), 10)
		}
		out = append(out, label+" "+value)
	}
	return out
}

func (e *MapEditor) commandName(c uint32) string {
	op, _ := scriptprofile.GroupRow(e.doc.Script.Profile().Ops)
	if v, ok := op.Variant(c); ok && v.Word != "" {
		return e.word(v.Word)
	}
	if w, ok := e.commandWord(c); ok {
		return w
	}
	return strconv.FormatUint(uint64(c), 10)
}

// nodeTitle is a node's number and operation: "#3 Units in group".
func (e *MapEditor) nodeTitle(condition bool, n InspectionScriptNode) string {
	return fmt.Sprintf("#%d %s", n.ID, e.nodeOpName(condition, n.Opcode, n.Values[0]))
}

// nodeByID is the one node of the family with id, or false.
func (e *MapEditor) nodeByID(condition bool, id uint32) (InspectionScriptNode, bool) {
	nodes := e.doc.Script.Actions
	if condition {
		nodes = e.doc.Script.Conditions
	}
	var found InspectionScriptNode
	n := 0
	for _, node := range nodes {
		if node.ID == id {
			found, n = node, n+1
		}
	}
	return found, n == 1
}

// nodeChoices are the nodes a trigger slot can name, then a new one.
func (e *MapEditor) nodeChoices(condition bool) []InspectionChoice {
	nodes := e.doc.Script.Actions
	newWord := e.word("editor.trigger.newaction")
	if condition {
		nodes, newWord = e.doc.Script.Conditions, e.word("editor.trigger.newcondition")
	}
	var out []InspectionChoice
	for _, n := range nodes {
		if _, ok := e.nodeByID(condition, n.ID); !ok || n.ID == 0 || !condition && n.Opcode >= 0x10000 {
			continue
		}
		out = append(out, InspectionChoice{Value: int64(n.ID), Label: e.nodeTitle(condition, n)})
	}
	return append(out, InspectionChoice{Value: -1, Label: newWord})
}

// scriptFields are the fields the popup edits for a script record.
func (e *MapEditor) scriptFields(v scriptView) []InspectionField {
	if t := v.trigger; t != nil {
		extended := e.doc.Script != nil && e.doc.Script.Extended
		return e.triggerFields(t, len(t.Left), len(t.Acts), extended)
	}
	return e.nodeEditFields(v, e.obj.types, v.node.Opcode, e.nodeCommand(v.condition, v.node.Opcode, v.node.Values))
}

// nodeEditFields are a node's fields for its slot types as the popup edits
// them: on a second-game map with the fields it keeps shown only.
func (e *MapEditor) nodeEditFields(v scriptView, types [10]uint32, opcode, command uint32) []InspectionField {
	return e.nodeRule().fields(e, v, e.nodeFields(v, types, opcode, command))
}

// nodeRuleBody is the body of a field rule: the fields a node popup shows,
// whether a condition is listed, and the word of the notice an undecoded node
// carries ("": none).
type nodeRuleBody struct {
	fields func(e *MapEditor, v scriptView, fields []InspectionField) []InspectionField
	listed func(e *MapEditor, v scriptView) bool
	notice func(e *MapEditor, v scriptView) string
}

// undecodedNoticeWords are the notice words of an undecoded node by what the game
// does with an action of its operation.
var undecodedNoticeWords = map[scriptprofile.ActionOutcome]string{
	scriptprofile.ActionUnread:  "editor.second.undecoded.reason",
	scriptprofile.ActionNoBody:  "editor.second.undecoded.nobody",
	scriptprofile.ActionDropped: "editor.second.undecoded.dropped",
}

// nodeRuleBodies is the body of each field rule, by its value.
var nodeRuleBodies = [...]nodeRuleBody{
	scriptprofile.FieldsEditable: {
		fields: func(_ *MapEditor, _ scriptView, fields []InspectionField) []InspectionField { return fields },
		listed: func(e *MapEditor, v scriptView) bool {
			return slices.Contains(e.scriptSections()[2], v.node.Record)
		},
		notice: func(*MapEditor, scriptView) string { return "" },
	},
	scriptprofile.UndecodedReadOnly: {
		fields: (*MapEditor).secondNodeFields,
		listed: func(*MapEditor, scriptView) bool { return false },
		notice: func(e *MapEditor, v scriptView) string {
			if e.doc.Script.Catalog.named(v.condition, v.node.Opcode) {
				return ""
			}
			outcome := scriptprofile.ActionUnread
			if !v.condition {
				outcome = scriptprofile.VocabularyOf(e.doc.Script.Profile().Ops).ActionOutcomeOf(v.node.Opcode)
			}
			return undecodedNoticeWords[outcome]
		},
	},
}

// nodeRule is the body of the shown map's field rule; every field is
// editable where no script is shown.
func (e *MapEditor) nodeRule() nodeRuleBody {
	rule := scriptprofile.FieldsEditable
	if e.doc != nil && e.doc.Script != nil {
		rule = scriptprofile.VocabularyOf(e.doc.Script.Profile().Ops).Fields
	}
	return nodeRuleBodies[rule]
}

// secondNodeFields keeps the label and text fields of every node, and the
// operation and parameter fields of a decoded operation, editable. The
// trigger row is shown only, and so is every other field of an operation no
// claim decodes.
func (e *MapEditor) secondNodeFields(v scriptView, fields []InspectionField) []InspectionField {
	c := e.doc.Script.Catalog
	decoded := c.named(v.condition, v.node.Opcode)
	for i := range fields {
		f := &fields[i]
		f.ReadOnly = f.ReadOnly || !scriptprofile.NodeTextKey(f.Key) && (!decoded || f.Key != "opcode" && !strings.HasPrefix(f.Key, "value") && !strings.HasPrefix(f.Key, "cell"))
		if f.Key == "opcode" {
			// A node changes only to an operation whose slots a claim states.
			f.Choices = slices.DeleteFunc(slices.Clone(f.Choices), func(o InspectionChoice) bool {
				_, _, ok := e.nodeSignature(v.condition, uint32(o.Value), 0)
				return !ok && uint32(o.Value) != v.node.Opcode
			})
		}
	}
	return fields
}

// readOnlyValue is the text a shown-only field of a node popup carries.
func (e *MapEditor) readOnlyValue(v scriptView, f InspectionField, buf string) string {
	switch {
	case f.Key == "opcode":
		return e.nodeOpName(v.condition, v.node.Opcode, v.node.Values[0])
	case len(f.Choices) > 0:
		return choiceText(f, buf)
	}
	return buf
}

// triggerFields are trigger t's fields spelling pairs pairs and acts action
// slots, with the pairs' groups when grouped; a slot past t's is empty.
func (e *MapEditor) triggerFields(t *InspectionTrigger, pairs, acts int, grouped bool) []InspectionField {
	out := []InspectionField{{Key: "name", Label: e.word("editor.trigger.name"), Text: true, TextValue: t.Name},
		{Key: "once", Label: e.word("editor.trigger.once"), Value: int64(t.Once), Choices: []InspectionChoice{{Value: 1, Label: e.word("editor.trigger.once.yes")}, {Value: 0, Label: e.word("editor.trigger.once.no")}}}}
	var cmps []InspectionChoice
	for c := int64(0); c <= scriptprofile.MaxCompare; c++ {
		cmps = append(cmps, InspectionChoice{Value: c, Label: e.cmpWord(c)})
	}
	slot := func(s []uint32, k int) int64 {
		if k < len(s) {
			return int64(s[k])
		}
		return 0
	}
	for p := range pairs {
		out = append(out, InspectionField{Key: scriptprofile.LeftKey(p), Value: slot(t.Left, p), Choices: e.nodeChoices(true)},
			InspectionField{Key: scriptprofile.CmpKey(p), Value: slot(t.Cmp, p), Choices: cmps},
			InspectionField{Key: scriptprofile.RightKey(p), Value: slot(t.Right, p), Choices: e.nodeChoices(true)})
	}
	for a := range acts {
		out = append(out, InspectionField{Key: scriptprofile.ActionKey(a), Value: slot(t.Acts, a), Choices: e.nodeChoices(false)})
	}
	if grouped {
		for p := range pairs {
			out = append(out, InspectionField{Key: scriptprofile.GroupKey(p), Value: slot(t.Group, p)})
		}
	}
	return out
}

// widenTrigger spells pairs pairs and acts action slots in the shown
// trigger's fields, with groups when grouped, each field keeping its text.
func (e *MapEditor) widenTrigger(v scriptView, pairs, acts int, grouped bool) {
	o := &e.obj
	text := map[string]string{}
	for i, f := range o.fields {
		text[f.Key] = o.buf[i]
	}
	o.fields = e.triggerFields(v.trigger, pairs, acts, grouped)
	o.buf = o.buf[:0]
	for _, f := range o.fields {
		b := fieldInput(f)
		if t, ok := text[f.Key]; ok {
			b = t
		}
		o.buf = append(o.buf, b)
	}
	o.focus, o.open = -1, -1
}

// slotValue is a slot's value as its field reads it: a number, a constant
// and a cell, which a cut of the map can leave before the first, are signed.
func slotValue(t, v uint32) int64 {
	switch t {
	case scriptInt, scriptConst, scriptX, scriptY:
		return int64(int32(v))
	}
	return int64(v)
}

// nodeFields are a node's fields for its slot types: its label, its
// operation, one field per parameter, a cell as one "x,y" field, and the
// text fields its record states.
func (e *MapEditor) nodeFields(v scriptView, types [10]uint32, opcode, command uint32) []InspectionField {
	n := v.node
	out := []InspectionField{{Key: "name", Label: e.word("editor.node.label"), Text: true, TextValue: n.Label}}
	var ops []InspectionChoice
	for _, op := range e.doc.Script.Catalog.operations(v.condition) {
		ops = append(ops, InspectionChoice{Value: int64(op.Opcode), Label: e.opName(v.condition, op.Opcode)})
		if row, ok := scriptprofile.OpRow(e.doc.Script.Profile().Ops, v.condition, op.Opcode); ok && op.Named && !row.IsOrder() {
			for _, f := range row.Variants {
				ops = append(ops, InspectionChoice{Value: formChoice(op.Opcode, f.Value), Label: e.word(f.Word)})
			}
		}
	}
	shown := int64(n.Opcode)
	form, formOK := e.nodeForm(v.condition, opcode, command)
	if formOK && opcode == n.Opcode {
		shown = formChoice(opcode, command)
	}
	out = append(out, InspectionField{Key: "opcode", Label: e.word("editor.node.operation"), Value: shown, Choices: ops})
	entered := e.formEntered(v, opcode, command)
	for s := 0; s < len(types); s++ {
		t := types[s]
		if t == scriptNone {
			continue
		}
		f := InspectionField{Key: fmt.Sprintf("value%d", s), Label: e.slotLabel(v.condition, opcode, command, s, t), Value: slotValue(t, n.Values[s])}
		if d, ok := form.Defaults[s]; (t != n.Types[s] || entered) && ok && formOK {
			f.Value = slotValue(t, d)
		} else if t != n.Types[s] {
			f.Value = 0
		}
		kind := e.nodeParameterKind(v, opcode, types, s)
		document := e.documentRole(v.condition, opcode, command, s)
		switch {
		case document != 0:
			f.Choices = e.documentChoices(document, e.nodeRegister(v.condition, opcode, command, func(j int) string { return strconv.FormatInt(int64(int32(n.Values[j])), 10) }), f.Value)
		case kind == ScriptMessageParameter:
			f.Label = e.word("editor.message.parameter")
			f.Choices = e.parameterChoices(kind, f.Value)
		case kind == ScriptVariableParameter:
			f.Label, _ = e.roleWord("variable")
			f.Choices = e.parameterChoices(kind, f.Value)
		case t == scriptX && s+1 < len(types) && types[s+1] == scriptY:
			f.Key, f.Text = fmt.Sprintf("cell%d", s), true
			f.TextValue = fmt.Sprintf("%d,%d", f.Value, int32(n.Values[s+1]))
			if types[s+1] != n.Types[s+1] {
				f.TextValue = fmt.Sprintf("%d,0", f.Value)
			}
			// A cell that copies another while both hold it is written
			// from that cell on Apply (scriptValues).
			if from, same := followed(form, s, types, n.Values); formOK && from != s && (same || types != n.Types || entered) {
				f.ReadOnly, f.TextValue = true, fmt.Sprintf("%d,%d", int32(n.Values[from]), int32(n.Values[from+1]))
				f.Label = fmt.Sprintf(e.word("editor.node.followslabel"), f.Label, e.slotLabel(v.condition, opcode, command, from, types[from]))
			}
			s++
		case e.orderNode(v.condition, opcode) && s == 0 && t == scriptConst:
			for _, c := range e.orderCommands(opcode) {
				f.Choices = append(f.Choices, InspectionChoice{Value: int64(c), Label: e.commandName(c)})
			}
		case kind == ScriptHeroClassParameter, kind == ScriptHeroSexParameter:
			f.Choices = e.heroCheckChoices(kind == ScriptHeroSexParameter)
		case objectParameter(kind), kind >= ScriptSpellParameter && kind <= ScriptPropertyParameter,
			kind == ScriptObjectiveParameter, kind == ScriptObjectiveStateParameter, kind == ScriptDollParameter:
			f.Choices = e.parameterChoices(kind, f.Value)
		}
		if order := e.orderSlot(v.condition, opcode, types); order == s && t == scriptGroup {
			f.Choices = slices.DeleteFunc(f.Choices, func(c InspectionChoice) bool {
				return c.Value != f.Value && !e.doc.Script.Profile().OrderGroup(uint32(c.Value))
			})
		}
		out = append(out, f)
	}
	out = append(out, n.Texts...)
	if e.listedCondition(v) {
		out = append(out, InspectionField{Key: nodeTriggerKey, Label: e.word("editor.area.trigger"), Value: -1, Choices: e.triggerChoices()})
	}
	return out
}

// formEntered reports that the shown form is not the one the node holds, so
// its defaults and followed cells apply even where the slot types already
// match.
func (e *MapEditor) formEntered(v scriptView, opcode, command uint32) bool {
	if _, ok := e.nodeForm(v.condition, opcode, command); !ok {
		return false
	}
	return opcode != v.node.Opcode || command != e.nodeCommand(v.condition, v.node.Opcode, v.node.Values)
}

// nodeTriggerKey is the Trigger row of a condition no pair names: the
// trigger Apply places it in (listedToTrigger), -1 a new one. The editor
// keeps it; the host never sees it.
const nodeTriggerKey = "trigger"

// loadScriptObject fills the edit state of a script record.
func (e *MapEditor) loadScriptObject(v scriptView) {
	o := &e.obj
	if v.trigger != nil && !e.triggerDetailsShown(v) {
		e.loadWizard(v)
		return
	}
	if v.node != nil {
		o.types = v.node.Types
		o.signature = [2]int64{int64(v.node.Opcode), int64(e.nodeCommand(v.condition, v.node.Opcode, v.node.Values))}
	}
	o.fields = e.scriptFields(v)
	o.buf = o.buf[:0]
	for _, f := range o.fields {
		o.buf = append(o.buf, fieldInput(f))
	}
}

// retypeNode follows a changed operation or group command: the parameter
// slots become the new operation's signature, where a claim states one; a
// slot keeps its typed text while its type stays.
func (e *MapEditor) retypeNode() {
	if e.messagePage != 0 {
		e.dialogueRetype()
		return
	}
	o := &e.obj
	v, ok := e.scriptPopup()
	if ok && v.trigger != nil && o.wiz != nil {
		e.rewizard()
		return
	}
	if !ok || v.node == nil {
		return
	}
	text := map[string]string{}
	for i, f := range o.fields {
		text[f.Key] = o.buf[i]
	}
	opcode, _ := strconv.ParseInt(strings.TrimSpace(text["opcode"]), 10, 64)
	command := int64(0)
	if e.orderNode(v.condition, uint32(opcode)) {
		command, _ = strconv.ParseInt(strings.TrimSpace(text["value0"]), 10, 64)
		if o.types[0] != scriptConst {
			command = 0
		}
	}
	opcode, command = e.formKey(v.condition, opcode, command, text)
	key := [2]int64{opcode, command}
	if key == o.signature {
		e.syncNodeEntry(v.condition, uint32(opcode), uint32(command), text)
		return
	}
	o.signature = key
	sig, stated, ok := e.nodeSignature(v.condition, uint32(opcode), uint32(command))
	if int64(stated) != command {
		command, o.signature[1] = int64(stated), int64(stated)
		text["value0"] = strconv.FormatInt(command, 10)
	}
	old := o.types
	if ok {
		for s := range sig {
			o.types[s] = sig[s].Type
		}
	}
	o.fields = e.nodeEditFields(v, o.types, uint32(opcode), uint32(command))
	o.buf = o.buf[:0]
	form, formOK := e.nodeForm(v.condition, uint32(opcode), uint32(command))
	entered := e.formEntered(v, uint32(opcode), uint32(command))
	for _, f := range o.fields {
		b := fieldInput(f)
		// A form entered from another keeps no typed text in a slot it
		// defaults or copies.
		set := false
		if s, err := strconv.Atoi(strings.TrimLeft(f.Key, "valuecel")); err == nil && formOK && entered {
			_, d := form.Defaults[s]
			_, c := form.Follows[s]
			set = d || c
		}
		if t, kept := text[f.Key]; kept && !set && (scriptprofile.NodeTextKey(f.Key) || f.Key == "opcode" || f.Key == nodeTriggerKey || keySlotTypeKept(f.Key, old, o.types) || f.Key == "value0" && command != 0) {
			b = t
		}
		o.buf = append(o.buf, b)
	}
	o.open = -1
}

// keySlotTypeKept reports that the slot field key names keeps its type.
func keySlotTypeKept(key string, old, now [10]uint32) bool {
	for _, prefix := range []string{"value", "cell"} {
		if s, err := strconv.Atoi(strings.TrimPrefix(key, prefix)); err == nil && strings.HasPrefix(key, prefix) && s >= 0 && s < len(now) {
			return old[s] == now[s] && (prefix == "value" || s+1 < len(now) && old[s+1] == now[s+1])
		}
	}
	return false
}

// scriptAdd marks the shown pairs and action slots beyond those the buffer
// names: a pair or action added and not yet chosen.
func (o *objectEdit) shownPair(p int) bool {
	return marked(o.addedPair, p) || o.buf[pairField(p, 0)] != "0" || o.buf[pairField(p, 2)] != "0"
}

func (o *objectEdit) shownAction(a int) bool {
	return marked(o.addedAct, a) || o.buf[o.actField(a)] != "0"
}

// row actions of the script popups.
const (
	actEdit       = "edit"
	actRemovePair = "removepair"
	actAddPair    = "addpair"
	actRemoveAct  = "removeaction"
	actAddAct     = "addaction"
	actAddGroup   = "addgroup"
	actPick       = "pick"
)

// madeSpec is a window built from a description laid out as the object
// popup: placed, as wide as its rows need, its wrapped text rows cut into
// lines, and each row bound to the field and the actions it was made for.
func (e *MapEditor) madeSpec(s popupSpec, made []popupMade) (popupSpec, []int) {
	o := &e.obj
	o.rowField, o.rowActs, o.rowOpen = map[int]int{}, map[int][]string{}, map[int]int{}
	s.At, s.Bounds = e.keptCorner(popObject), e.popupBounds()
	if o.note != "" {
		e.addNote(&s, NoteWarning, e.noteHead(NoteWarning), o.note, 0)
	} else {
		e.showEditWarnings(&s, 0)
	}
	body := e.bodyFont()
	s.Width = e.popupWide(popObject, min(naturalWidth(&s, e.font, body, 0), s.Bounds.Dx()))
	box := lineBox{Measure: advanceOf(body), Width: s.Width - 2*popupPad - 8}
	s.Rows, made = madeRowLines(s.Rows, made, box)
	for i, m := range made {
		if m.Field >= 0 {
			o.rowField[i] = m.Field
			s.Rows[i].Focus = m.Field == o.focus
			if m.Row.Kind == popupEdit && s.Rows[i].Focus && body != nil {
				s.Rows[i].Caret = body.Advance(m.Row.Value)
			}
		}
		if len(m.Acts) > 0 {
			o.rowActs[i] = m.Acts
		}
	}
	s.wrapNotes(advanceOf(body))
	e.pageObjectRows(&s, true)
	return s, make([]int, len(s.Rows))
}

// scriptSpec is the trigger or node popup as data.
func (e *MapEditor) scriptSpec(v scriptView) (popupSpec, []int) {
	e.loadObject()
	o := &e.obj
	s := popupSpec{At: e.keptCorner(popObject), Bounds: e.popupBounds(), NoteInk: editorWarning}
	o.rowField, o.rowActs, o.rowOpen = map[int]int{}, map[int][]string{}, map[int]int{}
	if v.trigger != nil {
		var made []popupMade
		if o.wiz != nil {
			s, made = e.wizardSpec(v)
		} else {
			s, made = triggerDetailsDesc().build(e.detailsScope(v), e.word)
		}
		return e.madeSpec(s, made)
	}
	s.Width, s.LabelWidth = e.popupWide(popObject, scriptPopupWidth), 150
	var links []int
	width := e.popupWide(popObject, scriptPopupWidth) - 2*popupPad - 8
	add := func(row popupRow, field int, acts ...string) {
		if field >= 0 {
			o.rowField[len(s.Rows)] = field
			row.Focus = field == o.focus
			if row.Kind == popupEdit && row.Focus {
				if b := e.bodyFont(); b != nil {
					row.Caret = b.Advance(row.Value)
				}
			}
		}
		if len(acts) > 0 {
			o.rowActs[len(s.Rows)] = acts
		}
		s.Rows, links = append(s.Rows, row), append(links, 0)
	}
	text := func(line string, ink string) {
		// A wrapped line keeps its indent on every part.
		body := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(body)]
		w := width
		if b := e.bodyFont(); b != nil {
			w -= b.Advance(indent)
		}
		for _, part := range editorTextLines(e.bodyFont(), body, w) {
			add(popupRow{Kind: popupText, Label: indent + part, Ink: inspectionRoleColor(ink)}, -1)
		}
	}
	s.Title = fmt.Sprintf(e.word("editor.node.action"), v.node.ID)
	if v.condition {
		s.Title = fmt.Sprintf(e.word("editor.node.condition"), v.node.ID)
	}
	for i, f := range o.fields {
		row := popupRow{Kind: popupEdit, Label: f.Label, Value: o.buf[i]}
		if scriptprofile.NodeTextKey(f.Key) {
			row.Value = o.buf[i]
			if f.Key != "name" {
				row.Label = f.Label
			}
		}
		var acts []string
		switch {
		case strings.HasPrefix(f.Key, "cell"):
			row.Kind, acts = popupPick, []string{actPick}
		case len(f.Choices) > 0:
			row.Kind, row.Value = popupChoice, choiceText(f, o.buf[i])
		}
		if e.nodeFieldTarget(v, i) != targetNone {
			acts = []string{actPickParam}
		}
		if _, named := e.variableLabels(); named && e.variableChoiceField(i) {
			acts = []string{actNameVariable}
		}
		if f.Key == nodeTriggerKey {
			row.Help = e.word("editor.node.trigger.help")
		}
		if f.Key == "opcode" {
			add(popupRow{Kind: popupHeading, Label: e.word("editor.node.operation")}, -1)
			row.Label = ""
		}
		if f.ReadOnly {
			add(popupRow{Kind: popupText, Label: strings.TrimSpace(row.Label + " " + e.readOnlyValue(v, f, o.buf[i]))}, -1)
		} else {
			add(row, i, acts...)
			e.parameterRows(i, &s, add, text)
		}
		if f.Key == "opcode" && e.doc.Script.Catalog.againrom(v.condition, v.node.Opcode) {
			e.addNote(&s, NoteWarning, e.noteHead(NoteWarning), e.word("editor.node.againrom"), width+2*popupPad)
		}
		if f.Key == "opcode" && len(o.fields) > 2 {
			add(popupRow{Kind: popupHeading, Label: e.word("editor.node.parameters")}, -1)
		}
	}
	if word := e.nodeRule().notice(e, v); word != "" {
		e.addNote(&s, NoteWarning, e.noteHead(NoteWarning), e.word(word), width+2*popupPad)
	}
	s.Buttons = []string{e.word("editor.button.apply"), e.word("editor.button.cancel")}
	s.Disabled = []bool{!e.objectDirty() && !e.listedCondition(v), false}
	if o.note != "" {
		e.addNote(&s, NoteWarning, e.noteHead(NoteWarning), o.note, width+2*popupPad)
	} else {
		e.showEditWarnings(&s, width+2*popupPad)
	}
	for r, acts := range o.rowActs {
		for _, a := range acts {
			s.Rows[r].Buttons = append(s.Rows[r].Buttons, e.actWord(a))
		}
	}
	s.MaxRows = e.objectRowsShown(true)
	e.objectTop = max(0, min(e.objectTop, len(s.Rows)-e.sizedRows(s.MaxRows)))
	s.Top = e.objectTop
	return s, links
}

func (e *MapEditor) actWord(a string) string {
	switch a {
	case actPickArea:
		return e.word("editor.wizard.pickarea")
	case actNameVariable:
		return e.word("editor.labels.edit")
	}
	return e.word("editor.object.pick")
}

// slotText is a trigger slot's node as a title and its parameters.
func (e *MapEditor) slotText(condition bool, buf string) (string, string) {
	id, err := strconv.ParseInt(strings.TrimSpace(buf), 10, 64)
	switch {
	case err != nil || id == 0:
		return e.word("editor.trigger.choose"), ""
	case id < 0 && condition:
		return e.word("editor.trigger.newcondition"), ""
	case id < 0:
		return e.word("editor.trigger.newaction"), ""
	}
	n, ok := e.nodeByID(condition, uint32(id))
	if !ok {
		return fmt.Sprintf("#%d ?", id), ""
	}
	return e.nodeTitle(condition, n), strings.Join(e.nodeParams(condition, n.Opcode, n.Types, n.Values), ", ")
}

// scriptRowButton is a press on button k of spec row r of a script popup.
func (e *MapEditor) scriptRowButton(r, k int) {
	o := &e.obj
	acts := o.rowActs[r]
	if k < 0 || k >= len(acts) {
		return
	}
	f, hasField := o.rowField[r]
	o.note, o.open = "", -1
	if o.wiz != nil {
		e.wizardRowButton(acts[k], f, hasField)
		return
	}
	switch acts[k] {
	case actEdit:
		e.editSlotNode(f)
	case actRemovePair:
		p := (f - trigPairs) / pairSides
		pairs, _, _ := o.triggerSlots()
		last := pairs - 1
		for q := p; q < last; q++ {
			for side := range pairSides {
				o.buf[pairField(q, side)] = o.buf[pairField(q+1, side)]
			}
			if g := o.groupField(q); g >= 0 {
				o.buf[g] = o.buf[g+1]
			}
			mark(&o.addedPair, q, marked(o.addedPair, q+1))
		}
		o.buf[pairField(last, 0)], o.buf[pairField(last, 2)] = "0", "0"
		mark(&o.addedPair, last, false)
	case actAddPair, actAddGroup:
		e.addTriggerPair(acts[k] == actAddGroup)
	case actRemoveAct:
		mark(&o.addedAct, f-o.actField(0), false)
		o.buf[f] = "0"
	case actAddAct:
		_, actSlots, _ := o.triggerSlots()
		a := 0
		for a < actSlots && o.shownAction(a) {
			a++
		}
		if a == actSlots {
			if a >= scriptprofile.Extended.Actions {
				return
			}
			v, _ := e.scriptPopup()
			pairs, _, grouped := o.triggerSlots()
			e.widenTrigger(v, pairs, a+1, grouped)
		}
		mark(&o.addedAct, a, true)
	case actPick:
		if hasField {
			o.focus = f
			o.pickField = f
			e.leave(leaveDrag)
			e.armPick(pickScriptCell)
		}
	case actPickParam, actPickArea:
		if hasField {
			e.armParamPick(f, acts[k] == actPickArea)
		}
	case actNameVariable:
		if hasField {
			e.nameVariable(f)
		}
	}
}

// addTriggerPair shows one more condition pair. Without groups it is the
// first empty pair, as the original record fills its pairs; with groups,
// or for a new OR group, it is the pair after the last one shown, in that
// pair's group or, for a new group, the next. A pair past the fields widens
// them.
func (e *MapEditor) addTriggerPair(newGroup bool) {
	o := &e.obj
	v, _ := e.scriptPopup()
	pairs, acts, grouped := o.triggerSlots()
	if newGroup && !grouped {
		e.widenTrigger(v, pairs, acts, true)
		grouped = true
	}
	p, last := -1, -1
	for q := range pairs {
		if o.shownPair(q) {
			last = q
		} else if p < 0 && !grouped {
			p = q
		}
	}
	if p < 0 {
		p = last + 1
	}
	if p >= pairs {
		if p >= scriptprofile.Extended.Pairs {
			return
		}
		e.widenTrigger(v, p+1, acts, grouped)
	}
	mark(&o.addedPair, p, true)
	if c, err := strconv.ParseInt(strings.TrimSpace(o.buf[pairField(p, 1)]), 10, 64); err != nil || c < 0 || c > scriptprofile.MaxCompare {
		o.buf[pairField(p, 1)] = "0"
	}
	if grouped {
		g := int64(0)
		if last >= 0 {
			g = o.pairGroup(last) + int64(refCount(newGroup))
		}
		o.buf[o.groupField(p)] = strconv.FormatInt(g, 10)
	}
}

func (e *MapEditor) editSlotNode(f int) {
	o := &e.obj
	id, _ := strconv.ParseInt(strings.TrimSpace(o.buf[f]), 10, 64)
	n, ok := e.nodeByID(f < o.actField(0), uint32(id))
	if id <= 0 || !ok {
		o.note = e.word("editor.trigger.choosefirst")
		return
	}
	e.openObjectRecord(n.Record, false)
}

// scriptCellPicked writes the clicked cell into the pick's field: as x,y
// into a cell field, as its two numbers into an X field with a CellPair.
func (e *MapEditor) scriptCellPicked(cell image.Point) {
	o := &e.obj
	if o.pickField >= 0 && o.pickField < len(o.buf) {
		f := o.fields[o.pickField]
		if y := slices.IndexFunc(o.fields, func(g InspectionField) bool { return f.CellPair != "" && g.Key == f.CellPair }); y >= 0 && y < len(o.buf) {
			o.buf[o.pickField], o.buf[y] = strconv.Itoa(cell.X), strconv.Itoa(cell.Y)
		} else {
			o.buf[o.pickField] = fmt.Sprintf("%d,%d", cell.X, cell.Y)
		}
	}
	o.pickField = -1
}

// scriptButton is a press on the popup's button row.
func (e *MapEditor) scriptButton(n int) {
	v, _ := e.scriptPopup()
	if v.trigger != nil && e.obj.wiz != nil {
		e.wizardButton(v, n)
		return
	}
	switch {
	case n == 0:
		e.applyObject()
	case n == 1:
		e.cancelPopup()
	case v.trigger != nil && n == 2:
		e.newTrigger()
	case v.trigger != nil && n == 3:
		e.deleteTrigger(v)
	case v.trigger != nil && n == 4:
		if e.draftMayLeave() {
			e.ShowTriggerDetails(false)
		}
	case v.trigger != nil && n == 5:
		e.copyTrigger(v.index)
	case v.node != nil && n == 2:
		e.backObject()
	}
}

// newTrigger adds a new trigger in one click, as the Scenario palette's New
// trigger does.
func (e *MapEditor) newTrigger() { e.addNow(KindTrigger) }

// freshTrigger is the trigger the one click added, the document its add made
// and the wizard session that click opened; wiz nil for none.
type freshTrigger struct {
	doc   *InspectionDocument
	index int
	wiz   *wizardState
}

// addNow is the one-click add of a script record, the Scenario palette's New
// trigger button and the New trigger command row, and of a OneClick kind: it
// adds the record the Add steps of kind add with every proposal accepted, as
// one history entry. The palette stays open. A trigger opens in the wizard, its name field focused
// with its text selected. What is typed in a shown popup is applied first.
func (e *MapEditor) addNow(kind RecordKind) {
	host, ok := e.addHost()
	row, _ := addKindOf(kind)
	if !ok || !e.addNowOpen(kind) {
		return
	}
	if !e.draftMayLeave() {
		return
	}
	if row.Kind == KindTrigger {
		e.dropFreshTrigger()
	}
	if !row.OneClick {
		// A script record opens in the Scenario palette's window.
		if owner := e.barWindow(); owner != "" && owner != "scripts" && !e.closeBarWindow() {
			return
		}
		e.barOwner = "scripts"
	}
	e.leave(leaveDrag | leavePick | leavePrompt | leaveBrush)
	run := &addRun{kind: row.Kind}
	run.setSteps(row.Steps)
	record := e.addAccepted(host, run, image.Point{})
	ch, err := e.commandAddRecord(record)
	if e.askScriptForm(err, func() { e.addNow(kind) }) {
		return
	}
	if err != nil {
		e.message = err.Error()
		return
	}
	if ch.doc == nil {
		return
	}
	e.selectNewest(row.Kind, ch.doc.AddedRecord)
	e.obj.doc = nil
	e.loadObject()
	if e.wizardOpen() == nil {
		return
	}
	e.fresh = freshTrigger{doc: e.doc, index: ch.doc.AddedRecord.Index, wiz: e.obj.wiz}
	e.focusObjectField(trigName)
	if m, _ := e.inputModel(); m != nil {
		m.SelectAll()
	}
}

// addNowOpen reports that the open map takes the one-click add of kind: its
// host adds records, as the Add steps need.
func (e *MapEditor) addNowOpen(kind RecordKind) bool {
	_, ok := e.addHost()
	return ok && e.addKindOpen(kind)
}

// joinsAdd reports that the Apply of trigger index is the first one of the
// wizard session the one-click add opened, so the write joins the add's
// history entry and one undo takes the named trigger out. A wizard read
// again (Cancel, another selection, a later opening) is a new session, and
// a written save ends the join.
func (e *MapEditor) joinsAdd(index int) bool {
	f := e.fresh
	return f.wiz != nil && f.wiz == e.obj.wiz && f.doc == e.doc && f.index == index
}

// deleteTrigger deletes the shown trigger; its nodes stay.
func (e *MapEditor) deleteTrigger(v scriptView) {
	ch, err := e.commandDelete(RecordRef{Kind: KindTrigger, Index: v.index})
	if err != nil {
		e.message = err.Error()
	} else if ch.doc != nil {
		e.selected = -1
	}
}

// copyHost reports that the map is editable and its host copies triggers.
func (e *MapEditor) copyHost() bool {
	if !e.editable() {
		return false
	}
	_, ok := Seam[InspectionTriggerCopy](e.doc.Edits)
	return ok
}

// copyOpen is the selected trigger's index when its host copies triggers.
func (e *MapEditor) copyOpen() (int, bool) {
	if !e.copyHost() {
		return 0, false
	}
	v, ok := e.scriptViewOf(e.selected)
	return v.index, ok && v.trigger != nil
}

// copySelectedTrigger is the Copy trigger row of the Tools menu and of the
// key table: it copies the selected trigger, and with none selected says to
// select one.
func (e *MapEditor) copySelectedTrigger() {
	index, ok := e.copyOpen()
	if !ok {
		e.message = e.plainWord("editor.trigger.copyfirst")
		return
	}
	e.copyTrigger(index)
}

// copyTrigger copies trigger index right after it as one edit and selects
// the copy, its popup read afresh. What is typed in a shown popup is applied
// first.
func (e *MapEditor) copyTrigger(index int) {
	if !e.draftMayLeave() {
		return
	}
	ch, err := e.commandCopyTrigger(index)
	if e.askScriptForm(err, func() { e.copyTrigger(index) }) {
		return
	}
	if err != nil {
		e.message = err.Error()
		return
	}
	if ch.record == nil {
		return
	}
	e.selectNewest(KindTrigger, *ch.record)
	e.obj.doc = nil
	e.loadObject()
}

// scriptValues are the changed fields of a script popup as the host's field
// values: a new node slot asks for its node; a node's operation goes first,
// then the slot types it brings, then the values, a cell as its two words.
func (e *MapEditor) scriptValues(v scriptView) ([]InspectionFieldValue, error) {
	o := &e.obj
	var out []InspectionFieldValue
	number := func(i int) (int64, error) {
		n, err := strconv.ParseInt(strings.TrimSpace(o.buf[i]), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%s: %s", e.hostUTF8(o.fields[i].Label), e.plainWord("editor.object.number"))
		}
		return n, nil
	}
	if v.trigger != nil {
		pairs, acts, grouped := o.triggerSlots()
		for p := range pairs {
			if o.shownPair(p) && (o.buf[pairField(p, 0)] == "0" || o.buf[pairField(p, 2)] == "0") {
				return nil, fmt.Errorf(e.plainWord("editor.trigger.sides"), p+1)
			}
		}
		for a := range acts {
			if marked(o.addedAct, a) && o.buf[o.actField(a)] == "0" {
				return nil, fmt.Errorf(e.plainWord("editor.trigger.noaction"), a+1)
			}
		}
		// Fields wider than the original record, or an extended map's, are
		// written whole: the host writes them as one trigger.
		whole := grouped || pairs > scriptprofile.RecordPairs || acts > scriptprofile.RecordActions || e.doc.Script.Extended
		for i, f := range o.fields {
			slot := i >= trigPairs
			if o.buf[i] == fieldInput(f) && !(whole && slot) {
				continue
			}
			if f.Text {
				out = append(out, InspectionFieldValue{Key: f.Key, Text: true, TextValue: o.buf[i]})
				continue
			}
			n, err := number(i)
			if err != nil {
				return nil, err
			}
			out = append(out, InspectionFieldValue{Key: f.Key, Value: n, New: n < 0})
		}
		return out, nil
	}
	// A reference slot the user has not chosen is refused here, in the
	// editor's words, before the host sees it.
	for i, f := range o.fields {
		s, err := strconv.Atoi(strings.TrimPrefix(f.Key, "value"))
		if !strings.HasPrefix(f.Key, "value") || err != nil || s < 0 || s >= len(o.types) {
			continue
		}
		switch o.types[s] {
		case scriptPlayer, scriptUnit, scriptStructure: // the host accepts 0 only for a group and an item
			n, err := strconv.ParseInt(strings.TrimSpace(o.buf[i]), 10, 64)
			if err == nil && n == 0 && (o.types[s] != v.node.Types[s] || v.node.Values[s] != 0) {
				return nil, fmt.Errorf("%s: %s", e.hostUTF8(f.Label), e.plainWord("editor.node.unset"))
			}
		}
	}
	var values []InspectionFieldValue
	for i, f := range o.fields {
		if f.ReadOnly || f.Key == nodeTriggerKey || o.buf[i] == fieldInput(f) && !(strings.HasPrefix(f.Key, "value") || strings.HasPrefix(f.Key, "cell")) {
			continue
		}
		switch {
		case f.Text && scriptprofile.NodeTextKey(f.Key):
			out = append(out, InspectionFieldValue{Key: f.Key, Text: true, TextValue: o.buf[i]})
		case strings.HasPrefix(f.Key, "cell"):
			s, _ := strconv.Atoi(strings.TrimPrefix(f.Key, "cell"))
			xs, ys, ok := strings.Cut(o.buf[i], ",")
			x, errX := strconv.ParseInt(strings.TrimSpace(xs), 10, 64)
			y, errY := strconv.ParseInt(strings.TrimSpace(ys), 10, 64)
			if !ok || errX != nil || errY != nil {
				return nil, fmt.Errorf("%s: %s", e.hostUTF8(f.Label), e.plainWord("editor.node.cell"))
			}
			for k, w := range []int64{x, y} {
				if o.types[s+k] != v.node.Types[s+k] || slotValue(o.types[s+k], v.node.Values[s+k]) != w {
					values = append(values, InspectionFieldValue{Key: fmt.Sprintf("value%d", s+k), Value: w})
				}
			}
		default:
			n, err := number(i)
			if err != nil {
				return nil, err
			}
			s, _ := strconv.Atoi(strings.TrimPrefix(f.Key, "value"))
			if f.Key == "opcode" {
				out = append(out, InspectionFieldValue{Key: f.Key, Value: n & math.MaxUint32})
			} else if o.types[s] != v.node.Types[s] || slotValue(o.types[s], v.node.Values[s]) != n {
				values = append(values, InspectionFieldValue{Key: f.Key, Value: n})
			}
		}
	}
	follows, err := e.followValues(v)
	if err != nil {
		return nil, err
	}
	values = append(values, follows...)
	// The slot types go first, so each value is checked as its new type; the
	// operation goes last.
	var types []InspectionFieldValue
	for s := range o.types {
		if o.types[s] != v.node.Types[s] {
			types = append(types, InspectionFieldValue{Key: fmt.Sprintf("type%d", s), Value: int64(o.types[s])})
		}
	}
	var last []InspectionFieldValue
	for _, x := range out {
		if x.Key == "opcode" {
			last = append(last, x)
		} else {
			types = append([]InspectionFieldValue{x}, types...)
		}
	}
	return append(append(types, values...), last...), nil
}

// followValues are the slot values of each cell the shown node's form
// copies from another cell field (Form.Follows): that field's cell, where it
// differs from what the node holds.
func (e *MapEditor) followValues(v scriptView) ([]InspectionFieldValue, error) {
	o := &e.obj
	form, ok := e.nodeForm(v.condition, uint32(o.signature[0]), uint32(o.signature[1]))
	if !ok {
		return nil, nil
	}
	at := func(key string) int {
		return slices.IndexFunc(o.fields, func(f InspectionField) bool { return f.Key == key })
	}
	var out []InspectionFieldValue
	for s := range o.types {
		from, follows := form.Follows[s]
		i, j := at(fmt.Sprintf("cell%d", s)), at(fmt.Sprintf("cell%d", from))
		if !follows || i < 0 || j < 0 || !o.fields[i].ReadOnly {
			continue
		}
		xs, ys, ok := strings.Cut(o.buf[j], ",")
		x, errX := strconv.ParseInt(strings.TrimSpace(xs), 10, 64)
		y, errY := strconv.ParseInt(strings.TrimSpace(ys), 10, 64)
		if !ok || errX != nil || errY != nil {
			return nil, fmt.Errorf("%s: %s", e.hostUTF8(o.fields[j].Label), e.plainWord("editor.node.cell"))
		}
		for k, w := range []int64{x, y} {
			if o.types[s+k] != v.node.Types[s+k] || slotValue(o.types[s+k], v.node.Values[s+k]) != w {
				out = append(out, InspectionFieldValue{Key: fmt.Sprintf("value%d", s+k), Value: w})
			}
		}
	}
	return out, nil
}

// scriptDirty reports a script popup with changes not applied.
func (e *MapEditor) scriptDirty(v scriptView) bool {
	o := &e.obj
	if v.trigger != nil && o.wiz != nil {
		return o.wiz.dirty()
	}
	if v.trigger != nil {
		return slices.Contains(o.addedPair, true) || slices.Contains(o.addedAct, true)
	}
	return o.types != v.node.Types
}

// PopupLines are the shown object popup's rows as text, label then value,
// the boxes of its canvas, the labels of the canvas's lines and its notes:
// what a headless driver reads.
func (e *MapEditor) PopupLines() []string {
	s, _, ok := e.objectSpec()
	if !ok {
		return nil
	}
	var out []string
	for _, r := range s.Rows {
		mark := ""
		if r.Fold != FoldNone {
			mark = rowFoldMarks[r.Fold] + " " // as TreeLines marks a branch
		}
		out = append(out, strings.TrimSpace(mark+r.Label+" "+r.Value))
	}
	return append(append(append(append(out, s.Canvas.legendWords()...), s.Canvas.texts()...), s.Canvas.labels()...), s.Notes...)
}

// PopupCanvasBoxes are the boxes of the shown object popup's canvas: each
// one's text and its window rectangle, which a headless driver clicks.
func (e *MapEditor) PopupCanvasBoxes() (texts []string, rects []image.Rectangle) {
	s, _, ok := e.objectSpec()
	if !ok || s.Canvas == nil {
		return nil, nil
	}
	boxes := layoutPopup(s, e.font, e.bodyFont()).CanvasBoxes
	rects = make([]image.Rectangle, len(boxes))
	for i, row := range boxes {
		rects[i] = row.rect
	}
	return s.Canvas.texts(), rects
}

// PopupCanvasView is the window rectangle the shown object popup's canvas
// shows its sheet in, empty for none.
func (e *MapEditor) PopupCanvasView() image.Rectangle {
	s, _, ok := e.objectSpec()
	if !ok || s.Canvas == nil {
		return image.Rectangle{}
	}
	return layoutPopup(s, e.font, e.bodyFont()).Canvas
}

// controlPopupGridCellRect is the window rectangle of cell n of the object
// popup's grid, counted over all its cells; false while it is not shown.
func (e *MapEditor) controlPopupGridCellRect(n int) (image.Rectangle, bool) {
	s, _, ok := e.objectSpec()
	if !ok || s.Grid == nil {
		return image.Rectangle{}, false
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	for i, r := range l.GridCells {
		if l.gridIndex(i) == n {
			return r, true
		}
	}
	return image.Rectangle{}, false
}

// PopupGridCells are the shown object popup's grid cells as text: each
// cell's tip, or its caption where it has no tip, in cell order.
func (e *MapEditor) PopupGridCells() []string {
	s, _, ok := e.objectSpec()
	if !ok || s.Grid == nil {
		return nil
	}
	out := make([]string, len(s.Grid.Cells))
	for i, c := range s.Grid.Cells {
		out[i] = c.Tip
		if out[i] == "" {
			out[i] = c.Caption
		}
	}
	return out
}

// PopupRowButtons are the captions of popup row n's own buttons.
func (e *MapEditor) PopupRowButtons(n int) []string {
	s, _, ok := e.objectSpec()
	if !ok || n < 0 || n >= len(s.Rows) {
		return nil
	}
	return s.Rows[n].Buttons
}

// PopupRecordLinks returns each popup row's record destination, or -1.
func (e *MapEditor) PopupRecordLinks() []int {
	s, links, _ := e.objectSpec()
	out := make([]int, len(s.Rows))
	for i := range out {
		out[i] = -1
		if i < len(links) && links[i] < 0 {
			out[i] = -links[i] - 1
		}
	}
	return out
}

func (e *MapEditor) controlPopupRowRect(n int) (image.Rectangle, bool) {
	s, _, ok := e.objectSpec()
	if !ok {
		return image.Rectangle{}, false
	}
	for _, row := range layoutPopup(s, e.font, e.bodyFont()).Rows {
		if row.Index == n {
			return row.Rect, true
		}
	}
	return image.Rectangle{}, false
}

// PopupTipRects are the boxes of the tips ChromeImage draws now: at most one.
func (e *MapEditor) PopupTipRects() []image.Rectangle {
	if tip, ok := e.shownTip(); ok {
		return []image.Rectangle{tip.Rect}
	}
	return nil
}

// controlPopupButtonRect is the window rectangle of button n of the object popup's
// button row.
func (e *MapEditor) controlPopupButtonRect(n int) (image.Rectangle, bool) {
	s, _, ok := e.objectSpec()
	if !ok {
		return image.Rectangle{}, false
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	if n < 0 || n >= len(l.Buttons) {
		return image.Rectangle{}, false
	}
	return l.Buttons[n], true
}

// PopupButtons are the captions of the object popup's button row.
func (e *MapEditor) PopupButtons() []string {
	s, _, ok := e.objectSpec()
	if !ok {
		return nil
	}
	return s.Buttons
}

// PopupSwitch is the caption of the object popup's switch button, empty for
// none.
func (e *MapEditor) PopupSwitch() string {
	s, _, _ := e.objectSpec()
	return s.SwitchButton
}

// controlRowButtonRect is the window rectangle of button k of the shown row that
// edits field n; n -1 with actions false is the add-pair row's button (k 1
// adds an OR group), with actions true the add-action row's. In the dialog editor n 2c+1 is card
// c's cross or Restore and n -1 the "+"; head asks for the head row of the
// line only, not the speaker row that edits the same field.
func (e *MapEditor) controlRowButtonRect(n, k int, actions, head bool) (image.Rectangle, bool) {
	s, _, ok := e.objectSpec()
	if !ok {
		return image.Rectangle{}, false
	}
	want := actAddPair
	if actions {
		want = actAddAct
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	// The row that edits the field first, then the head of the line it is in.
	for pass := range 2 {
		if head && pass == 0 {
			continue
		}
		for _, rr := range l.Rows {
			f, has := e.obj.rowField[rr.Index]
			if part, ok := e.obj.rowOpen[rr.Index]; e.messagePage != 0 && ok && pass == 1 {
				f, has = 2*part+1, true
			}
			acts := e.obj.rowActs[rr.Index]
			match := has && f == n || n < 0 && !has && len(acts) > 0 && acts[0] == want
			if match && k >= 0 && k < len(rr.Buttons) {
				return rr.Buttons[k], true
			}
		}
	}
	return image.Rectangle{}, false
}

// controlDropdownRowRect is the window rectangle of row n of the open
// drop-down when that row is shown.
func (e *MapEditor) controlDropdownRowRect(n int) (image.Rectangle, bool) {
	d, ok := e.frontOpenList()
	if !ok {
		return image.Rectangle{}, false
	}
	top, count := d.List.Visible()
	if n < top || n >= top+count {
		return image.Rectangle{}, false
	}
	return d.listBox(e.bodyFont()).Row(n - top), true
}

// DropdownChoices are the texts of the open drop-down's rows.
func (e *MapEditor) DropdownChoices() []string {
	d, ok := e.frontOpenList()
	if !ok {
		return nil
	}
	var out []string
	for _, r := range d.List.Rows() {
		out = append(out, r.Text)
	}
	return out
}

// ScrollDropdown scrolls the open drop-down by n rows, as its wheel does.
func (e *MapEditor) ScrollDropdown(n int) {
	if d, ok := e.frontOpenList(); ok {
		d.List.Scroll(n)
	}
}
