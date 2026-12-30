package mapedit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
)

// The parameter type codes of ALM-TRIG-046 a node field is offered for.
const (
	paramInt       = 1
	paramGroup     = 2
	paramPlayer    = 3
	paramUnit      = 4
	paramX         = 5
	paramY         = 6
	paramConst     = 7
	paramStructure = 9
)

// ScriptParam is one parameter slot of a new node: a type code and a value.
type ScriptParam struct{ Type, Value uint32 }

// scriptSection is array's section; a node of it lists texts after its
// identity and parameter fields.
func scriptSection(name string, array int, texts []Field) *section {
	size := scriptArraySizes[array]
	sec := &section{name: name, typeID: alm.TypeScript,
		layout:   scriptLayout(array),
		length:   func(_ *Editor, b []byte) int { return fixedLength(b, size) },
		cellless: func([]byte) bool { return true },
		fields:   func(*Editor, []byte) []Field { return nil },
		linked:   array == 0,
	}
	if array < 2 {
		sec.fields = func(e *Editor, rec []byte) []Field { return append(nodeFields(e.Profile(), array == 1, rec), texts...) }
	} else {
		sec.fields = func(*Editor, []byte) []Field { return triggerFields(alm.ScriptTriggerSlots, typeSevenLabels) }
	}
	return sec
}

// scriptArraySizes is the record size of the three arrays of the type-7
// payload, in file order: actions, conditions, triggers.
var scriptArraySizes = [3]int{alm.ScriptNodeSize, alm.ScriptNodeSize, alm.ScriptTriggerSize}

// scriptLayout locates array a (0 actions, 1 conditions, 2 triggers) in the
// type-7 payload through the format's one walk of it. The three arrays must
// tile the payload exactly; otherwise no node edit is built over the bytes.
func scriptLayout(a int) func(*Editor, span) (arrayLayout, error) {
	return func(e *Editor, sp span) (arrayLayout, error) {
		p := e.data[sp.payloadOff : sp.payloadOff+sp.payloadSize]
		f, err := alm.FrameScript(p)
		var fe *alm.ScriptFrameError
		switch {
		case errors.As(err, &fe) && fe.Array < 0:
			return arrayLayout{}, fmt.Errorf("the type-7 payload is not three counted arrays: %d of %d bytes", fe.End, fe.Len)
		case errors.As(err, &fe) && fe.Short:
			return arrayLayout{}, fmt.Errorf("the type-7 payload ends before array %d", fe.Array)
		case errors.As(err, &fe):
			return arrayLayout{}, fmt.Errorf("type-7 array %d counts %d records past the payload", fe.Array, fe.Count)
		case err != nil:
			return arrayLayout{}, err
		}
		arr := f.Arrays()[a]
		return arrayLayout{countAt: sp.abs(arr.CountAt), first: arr.First, n: arr.N, after: len(p) - arr.End()}, nil
	}
}

// nodeSlotTypes are the type codes of the slots of the node record rec in the
// vocabulary of p: the one reading of what each slot holds.
func nodeSlotTypes(p scriptprofile.Profile, condition bool, rec []byte) [10]uint32 {
	var types [10]uint32
	for i := range types {
		types[i] = binary.LittleEndian.Uint32(rec[alm.ScriptNodeTypes+4*i:])
	}
	return scriptprofile.SlotTypes(p, condition, binary.LittleEndian.Uint32(rec[alm.ScriptNodeOpcode:]), types)
}

// nodeFields offers identity, parameter kinds and typed values. Unedited
// bytes, including unknown parameter values and slot names, stay carried.
func nodeFields(p scriptprofile.Profile, condition bool, rec []byte) []Field {
	types := nodeSlotTypes(p, condition, rec)
	out := []Field{{Key: "name", Label: "Name", Offset: 0, Width: alm.ScriptLabelLen, Text: &alm.ScriptLabelText},
		{Key: "opcode", Label: "Operation", Offset: alm.ScriptNodeOpcode, Width: 4, Min: 1, Max: math.MaxUint32},
		{Key: "id", Label: "Node ID", Offset: alm.ScriptNodeID, Width: 4, Min: 1, Max: int64(scriptprofile.MaxID)}}
	for i := 0; i < alm.ScriptParams; i++ {
		t := types[i]
		out = append(out, Field{Key: fmt.Sprintf("type%d", i), Label: fmt.Sprintf("Par%d kind", i), Offset: alm.ScriptNodeTypes + 4*i, Width: 4, Min: 0, Max: 9})
		f := Field{Key: fmt.Sprintf("value%d", i), Offset: alm.ScriptNodeValues + 4*i, Width: 4}
		switch t {
		case paramInt, paramConst:
			f.Label, f.Signed, f.Min, f.Max = "integer", true, math.MinInt32, math.MaxInt32
		case paramGroup:
			f.Label, f.Min, f.Max, f.Check = "group id", 0, math.MaxUint32, CheckScriptGroup
		case paramPlayer:
			f.Label, f.Min, f.Max, f.Check = "player slot", 1, playerLimit, CheckScriptPlayer
		case paramUnit:
			f.Label, f.Min, f.Max, f.Check = "unit id", 1, math.MaxUint16, CheckScriptUnit
		case paramX:
			f.Label, f.Signed, f.Min, f.Max = "cell X", true, 0, 255
		case paramY:
			f.Label, f.Signed, f.Min, f.Max = "cell Y", true, 0, 255
		case paramStructure:
			f.Label, f.Min, f.Max, f.Check = "structure id", 1, math.MaxUint32, CheckScriptStructure
		case 8:
			f.Label, f.Min, f.Max = "item offset (code = offset + 3608)", 0, math.MaxUint32
		default:
			continue
		}
		f.Label = fmt.Sprintf("Par%d %s", i, f.Label)
		out = append(out, f)
	}
	return out
}

// nodeTextFields are a node's ten 64-byte text fields at +0x9c, each its own
// text: a write fills that field alone (R2-ENGINE-1681, R2-ASSET-364).
func nodeTextFields() []Field {
	out := make([]Field, alm.ScriptParams)
	for i := range out {
		out[i] = Field{Key: scriptprofile.TextKey(i), Label: "editor.node.text", Offset: alm.ScriptNodeTexts + alm.ScriptLabelLen*i,
			Width: alm.ScriptLabelLen, Text: &alm.ScriptNodeText}
	}
	return out
}

// triggerLabels words a trigger's slots in one of its two records: each label
// takes the slot's number from 1. minID is the least node id a slot holds, 0
// where a slot may stand empty.
type triggerLabels struct {
	group, left, right, cmp, act string
	minID                        int64
}

var (
	typeSevenLabels = triggerLabels{left: "Pair%d left condition ID (0 empty)", right: "Pair%d right condition ID",
		cmp: "Pair%d comparison", act: "Action%d ID (0 empty)"}
	recordLabels = triggerLabels{group: "Condition%d group", left: "Condition%d left ID", right: "Condition%d right ID",
		cmp: "Condition%d comparison", act: "Action%d ID", minID: 1}
)

// triggerFields is a trigger's field table over its layout: the name, each
// slot of the record and the fire-once flag. SetTriggerSlots writes through it.
func triggerFields(l alm.ScriptTriggerLayout, words triggerLabels) []Field {
	out := []Field{{Key: "name", Label: "Name", Offset: 0, Width: alm.ScriptLabelLen, Text: &alm.ScriptLabelText}}
	add := func(run alm.ScriptSlots, k int, key, label string, least, most int64) {
		if run.Step != 0 {
			out = append(out, Field{Key: key, Label: fmt.Sprintf(label, k+1), Offset: run.Of(k), Width: 4, Min: least, Max: most})
		}
	}
	maxID := int64(scriptprofile.MaxID)
	for k := range l.Pairs {
		add(l.Group, k, scriptprofile.GroupKey(k), words.group, 0, int64(scriptprofile.ExtendedConditions-1))
		add(l.Left, k, scriptprofile.LeftKey(k), words.left, words.minID, maxID)
		add(l.Right, k, scriptprofile.RightKey(k), words.right, words.minID, maxID)
		add(l.Cmp, k, scriptprofile.CmpKey(k), words.cmp, 0, int64(scriptprofile.MaxCompare))
	}
	for k := range l.Acts {
		add(l.Act, k, scriptprofile.ActionKey(k), words.act, words.minID, maxID)
	}
	return append(out, Field{Key: "once", Label: "Fire once", Offset: l.Once, Width: 4, Max: 1})
}

func (e *Editor) Reorder(k Kind, from, to int) error {
	w, err := e.walkIndex(k, "reorder", from)
	if err != nil {
		return err
	}
	if to < 0 || to >= w.n() {
		return fmt.Errorf("mapedit: no %s %d", sectionName(k), to)
	}
	if to == from {
		return nil
	}
	lo, hi := min(from, to), max(from, to)
	start, _ := w.at(lo)
	end, l := w.at(hi)
	end += l
	var next []byte
	relocated := map[int]int{}
	for i := lo; i <= hi; i++ {
		j := i
		if from < to {
			if i == to {
				j = from
			} else {
				j = i + 1
			}
		} else {
			if i == to {
				j = from
			} else {
				j = i - 1
			}
		}
		at, n := w.at(j)
		relocated[at] = start + len(next)
		next = append(next, e.data[at:at+n]...)
	}
	p := replace(start, e.data[start:end], next)
	p.relocated = relocated
	e.apply(append(edit{p}, e.relinkParts(w, placeReordered(uint32(from), uint32(to)))...))
	return nil
}

// errLabelLong refuses a node label that leaves its field no closing zero.
var errLabelLong = fmt.Errorf("mapedit: a node label is under %d bytes", alm.ScriptLabelLen)

// NewScriptNode builds one node record: a zero record with the label, opcode,
// id and the parameter slots set. At most ten parameters.
func NewScriptNode(label string, opcode, id uint32, params ...ScriptParam) ([]byte, error) {
	return patchNode(make([]byte, alm.ScriptNodeSize), &label, opcode, id, params)
}

// checkNode refuses more than ten parameters, then a label with no closing zero.
func checkNode(label string, params int) error {
	if params > alm.ScriptParams {
		return fmt.Errorf("mapedit: a node holds %d parameters, not %d", alm.ScriptParams, params)
	}
	if len(label) >= alm.ScriptLabelLen {
		return errLabelLong
	}
	return nil
}

// patchNode is the one writer of a node record: a copy of base with the
// opcode, id and all parameter slots set (slots past params are cleared). A
// non-nil label replaces the label field (an empty one clears it); nil keeps it.
func patchNode(base []byte, label *string, opcode, id uint32, params []ScriptParam) ([]byte, error) {
	text := ""
	if label != nil {
		text = *label
	}
	if err := checkNode(text, len(params)); err != nil {
		return nil, err
	}
	rec := slices.Clone(base)
	if label != nil {
		clear(rec[:alm.ScriptLabelLen])
		copy(rec, text)
	}
	binary.LittleEndian.PutUint32(rec[alm.ScriptNodeOpcode:], opcode)
	binary.LittleEndian.PutUint32(rec[alm.ScriptNodeID:], id)
	for s := 0; s < alm.ScriptParams; s++ {
		var p ScriptParam
		if s < len(params) {
			p = params[s]
		}
		binary.LittleEndian.PutUint32(rec[alm.ScriptNodeValues+4*s:], p.Value)
		binary.LittleEndian.PutUint32(rec[alm.ScriptNodeTypes+4*s:], p.Type)
	}
	return rec, nil
}

// ScriptLimit names a limit of the original trigger record.
type ScriptLimit int

const (
	LimitPairs        ScriptLimit = iota // condition pairs per trigger
	LimitActions                         // action ids per trigger
	LimitCompare                         // the highest comparison code
	LimitID                              // the highest node id a slot names
	LimitGroups                          // OR groups: the original record holds one
	LimitTriggers                        // triggers a map holds; Got is the count held
	LimitChecks                          // check registers; Got is the checks held
	LimitVariables                       // the highest variable a node addresses
	LimitExtendedOnly                    // nodes of an operation only the extended record runs; Op is its row
)

// Lifted reports a limit the Againrom script record lifts: the value fits
// the extended profile, so the map can hold it once it is extended.
func (e *ScriptLimitError) Lifted() bool {
	x := scriptprofile.Extended
	switch e.Limit {
	case LimitPairs:
		return e.Got <= int64(x.Pairs)
	case LimitActions:
		return e.Got <= int64(x.Actions)
	case LimitGroups, LimitChecks, LimitExtendedOnly:
		return true
	case LimitTriggers:
		return e.Got < int64(x.Triggers)
	case LimitVariables:
		return e.Got < int64(x.Variables)
	}
	return false
}

// ScriptLimitError is a trigger value the original record cannot hold:
// Limit is the limit passed, Max its value and Got what the value asks; Op
// is the operation's row for LimitExtendedOnly.
type ScriptLimitError struct {
	Limit    ScriptLimit
	Max, Got int64
	Op       scriptprofile.ExtendedOp
}

func (e *ScriptLimitError) Error() string {
	switch e.Limit {
	case LimitPairs:
		return fmt.Sprintf("mapedit: a trigger record holds %d condition pairs, not %d", e.Max, e.Got)
	case LimitActions:
		return fmt.Sprintf("mapedit: a trigger record holds %d actions, not %d", e.Max, e.Got)
	case LimitCompare:
		return fmt.Sprintf("mapedit: a comparison code is 0..%d, not %d", e.Max, e.Got)
	case LimitGroups:
		return fmt.Sprintf("mapedit: a trigger record holds one condition group, not %d", e.Got)
	case LimitTriggers:
		return fmt.Sprintf("mapedit: the script already holds %d of %d triggers", e.Got, e.Max)
	case LimitChecks:
		return fmt.Sprintf("mapedit: the script already uses %d of %d check registers", e.Got, e.Max)
	case LimitVariables:
		return fmt.Sprintf("mapedit: a variable is 0..%d, not %d", e.Max-1, e.Got)
	case LimitExtendedOnly:
		return fmt.Sprintf("mapedit: %d %s node(s), which only the extended script runs", e.Got, e.Op.Name)
	}
	return fmt.Sprintf("mapedit: a trigger slot names a node id up to %d, not %d", e.Max, e.Got)
}

// pairSides is the words of one pair in the field table: left, right, code.
const pairSides = 3

// triggerWords is t as the record's slot words beside their fields: each
// pair's left, right and code, then each action, every slot of the record,
// the ones t does not spell empty. A value the record cannot hold is a *ScriptLimitError; kept
// reports the slot words to leave unchecked, the ones the record already
// holds.
func triggerWords(p scriptprofile.Profile, t alm.ScriptTrigger, kept func(f Field, v uint32) bool) ([]Field, []uint32, error) {
	if t.Pairs() > p.Pairs {
		return nil, nil, &ScriptLimitError{Limit: LimitPairs, Max: int64(p.Pairs), Got: int64(t.Pairs())}
	}
	if len(t.Acts) > p.Actions {
		return nil, nil, &ScriptLimitError{Limit: LimitActions, Max: int64(p.Actions), Got: int64(len(t.Acts))}
	}
	if g := slices.Max(append([]uint32{0}, t.Group...)); g > 0 {
		return nil, nil, &ScriptLimitError{Limit: LimitGroups, Max: 1, Got: int64(g) + 1}
	}
	fields := triggerFields(alm.ScriptTriggerSlots, typeSevenLabels)
	slots := fields[1 : len(fields)-1]
	words := make([]uint32, 0, len(slots))
	for pair := 0; pair < alm.ScriptPairs; pair++ {
		left, right, cmp := t.Pair(pair)
		words = append(words, left, right, cmp)
	}
	for a := 0; a < alm.ScriptActionRefs; a++ {
		words = append(words, t.Act(a))
	}
	for i, v := range words {
		if kept != nil && kept(slots[i], v) {
			continue
		}
		limit, most := LimitID, uint32(scriptprofile.MaxID)
		if i < pairSides*alm.ScriptPairs && i%pairSides == pairSides-1 {
			limit, most = LimitCompare, uint32(scriptprofile.MaxCompare)
		}
		if v > most {
			return nil, nil, &ScriptLimitError{Limit: limit, Max: int64(most), Got: int64(v)}
		}
	}
	return slots, words, nil
}

// NewScriptTrigger builds one trigger record from t: a zero record with the
// name, the pairs, their codes, the actions and the fire-once word set. It is
// the one encoder of a trigger record; a value the record cannot hold (more
// pairs or actions than it has slots, a code above the alphabet, an id above
// the cap) is a *ScriptLimitError and builds nothing.
func NewScriptTrigger(t alm.ScriptTrigger) ([]byte, error) {
	return newScriptTrigger(scriptprofile.First, alm.ScriptLabelText, t, nil)
}

// newScriptTrigger is NewScriptTrigger under p, the name in label, unchecked kept.
func newScriptTrigger(p scriptprofile.Profile, label alm.TextField, t alm.ScriptTrigger, kept func(f Field, v uint32) bool) ([]byte, error) {
	name, err := label.Encode(t.Name)
	if err != nil {
		return nil, err
	}
	if len(name) >= alm.ScriptLabelLen {
		return nil, fmt.Errorf("mapedit: a trigger name is under %d bytes", alm.ScriptLabelLen)
	}
	if _, _, err := triggerWords(p, t, kept); err != nil {
		return nil, err
	}
	if t.Pairs() == 0 && slices.ContainsFunc(t.Acts, func(id uint32) bool { return id != 0 }) {
		// A nonzero first left ID binds the trigger; an empty right side adds
		// no comparison (TRIG-BIND-010), so its actions run unconditionally.
		t.Left = []uint32{1}
	}
	rec := make([]byte, alm.ScriptTriggerSize)
	alm.ScriptTriggerSlots.Write(rec, name, t)
	return rec, nil
}

// SetTriggerSlots writes t's pairs, codes, actions and fire-once word over
// trigger i as one edit, through the trigger's field table, writing only
// the words that change; its name and the bytes no field names stay. A word
// the record already holds is kept unchecked, so a shipped code outside the
// alphabet survives a write of the other slots; a changed word the record
// cannot hold is a *ScriptLimitError and nothing is written. On an extended
// map trigger i becomes t, its name kept, through the record's encoder.
func (e *Editor) SetTriggerSlots(i int, t alm.ScriptTrigger) error {
	rec, err := e.Record(KindTrigger, i)
	if err != nil {
		return err
	}
	if e.Extended() {
		return e.setRecordTrigger(i, rec, t)
	}
	held := heldIn(rec)
	slots, words, err := triggerWords(e.Profile(), t, held)
	if err != nil {
		return err
	}
	var sets []FieldSet
	for k, f := range slots {
		if !held(f, words[k]) {
			sets = append(sets, FieldSet{Key: f.Key, Value: int64(words[k])})
		}
	}
	if binary.LittleEndian.Uint32(rec[alm.ScriptTriggerSlots.Once:]) != t.Once {
		sets = append(sets, FieldSet{Key: "once", Value: int64(t.Once)})
	}
	if len(sets) == 0 {
		return nil
	}
	return e.SetFields(KindTrigger, i, sets...)
}

// heldIn reports whether trigger record rec holds v in slot f: the words a
// trigger written after rec leaves unchecked.
func heldIn(rec []byte) func(f Field, v uint32) bool {
	return func(f Field, v uint32) bool { return binary.LittleEndian.Uint32(rec[f.Offset:]) == v }
}

// NextScriptID is one above the highest id among the records of node array k,
// the id a new node takes (ids are unique within an array, ALM-TRIG-045).
func (e *Editor) NextScriptID(k Kind) (uint32, error) {
	w, err := e.walkSection(k, "number a "+sectionName(k))
	if err != nil {
		return 0, err
	}
	next := uint32(1)
	for i := 0; i < w.n(); i++ {
		at, _ := w.at(i)
		if id := e.u32(at + alm.ScriptNodeID); id >= next {
			if id == math.MaxUint32 {
				return 0, fmt.Errorf("mapedit: node ID space is exhausted")
			}
			next = id + 1
		}
	}
	return next, nil
}

// dropOpcode is the action node whose first two values are a drop cell
// (MISSION-DROP-002).
const dropOpcode = 0x10002

// SetDropCell sets the cell of the map's first drop action (value 0 is X,
// value 1 is Y) as one edit, or appends a drop action when the map has none.
func (e *Editor) SetDropCell(x, y uint32) error {
	w, err := e.walkSection(KindAction, "set the drop cell")
	if err != nil {
		return err
	}
	for i := 0; i < w.n(); i++ {
		at, _ := w.at(i)
		if e.u32(at+alm.ScriptNodeOpcode) == dropOpcode {
			return e.SetFields(KindAction, i, FieldSet{"value0", int64(x)}, FieldSet{"value1", int64(y)})
		}
	}
	if x > 255 || y > 255 {
		return fmt.Errorf("mapedit: a drop cell %d,%d is outside 0..255", x, y)
	}
	id, err := e.NextScriptID(KindAction)
	if err != nil {
		return err
	}
	rec, err := NewScriptNode("Drop location", dropOpcode, id, ScriptParam{paramX, x}, ScriptParam{paramY, y})
	if err != nil {
		return err
	}
	_, err = e.Place(KindAction, rec)
	return err
}

// SetScriptNode rewrites node i of array k (actions or conditions) as one
// edit: its opcode and parameter slots become opcode and params, the slots
// past params are cleared, and its label becomes label when label is not
// empty. Its id and the slot names stay.
func (e *Editor) SetScriptNode(k Kind, i int, label string, opcode uint32, params ...ScriptParam) error {
	if k != KindAction && k != KindCondition {
		return fmt.Errorf("mapedit: %s holds no script node", sectionName(k))
	}
	if err := checkNode(label, len(params)); err != nil {
		return err
	}
	w, err := e.walkIndex(k, "rewrite", i)
	if err != nil {
		return err
	}
	at, l := w.at(i)
	rec := e.data[at : at+l]
	var set *string // an empty label keeps the stored one
	if label != "" {
		set = &label
	}
	next, err := patchNode(rec, set, opcode, binary.LittleEndian.Uint32(rec[alm.ScriptNodeID:]), params)
	if err != nil {
		return err
	}
	if string(next) == string(rec) {
		return nil
	}
	e.apply(edit{replace(at, rec, next)})
	return nil
}

// The drop zone as the shipped maps write it: an action named "Drop
// Location" holding the cell as an X and a Y slot, and a trigger with no
// condition pair whose first action names it, firing once (scenario 10's
// "Deploy Location"). The builder collects the action whatever trigger names
// it (TRIG-DROP-013); the trigger never runs for want of a pair.
const (
	dropLabel   = "Drop Location"
	dropTrigger = "Deploy Location"
)

// dropZoneTrigger is the trigger of drop action id alone.
func dropZoneTrigger(id uint32) alm.ScriptTrigger {
	return alm.ScriptTrigger{Name: dropTrigger, Acts: []uint32{id}, Once: 1}
}

// AddDropZone appends a drop action at x, y and its trigger as one edit, and
// returns the new zone's index among the drop actions.
func (e *Editor) AddDropZone(x, y uint32) (int, error) {
	if x > 255 || y > 255 {
		return 0, fmt.Errorf("mapedit: a drop cell %d,%d is outside 0..255", x, y)
	}
	if err := e.scriptRoom(0, 1); err != nil {
		return 0, err
	}
	zones, err := e.DropZones()
	if err != nil {
		return 0, err
	}
	id, err := e.NextScriptID(KindAction)
	if err != nil {
		return 0, err
	}
	action, err := NewScriptNode(dropLabel, dropOpcode, id, ScriptParam{paramX, x}, ScriptParam{paramY, y})
	if err != nil {
		return 0, err
	}
	t := dropZoneTrigger(id)
	if !e.Extended() {
		t = scriptForms{dropOnly: map[uint32]bool{id: true}}.original(t)
	}
	trigger, err := e.NewTrigger(t)
	if err != nil {
		return 0, err
	}
	if _, err := e.PlaceAll([]Placement{{KindAction, action}, {KindTrigger, trigger}}); err != nil {
		return 0, err
	}
	return len(zones), nil
}

// CopyTrigger places a copy of trigger i named name right after it as one
// edit and returns the copy's index; later triggers move by one, through
// Reorder. Each distinct condition and action id trigger i names that one
// node carries gets a copy of that node's record under the next free id, so
// the copy shares no node with trigger i. An id no node carries stays as it
// is, and a slot word trigger i holds stands unchecked as in SetTriggerSlots.
// A node no new node can carry, and one whose operation row refuses a copy,
// is a *CopyRefusalError. action, when not nil, may change each action node's
// copy before it is built; its error copies nothing.
func (e *Editor) CopyTrigger(i int, name string, action func(*alm.ScriptNode) error) (int, error) {
	return e.CopyTriggerOf(i, TriggerCopy{Name: name, Action: action})
}

// TriggerCopy is how CopyTriggerOf copies: the map whose trigger it copies,
// this map when From is nil, the copy's name, and the changes Condition and
// Action may make to each condition and action node's copy.
type TriggerCopy struct {
	From              *Editor
	Name              string
	Condition, Action func(*alm.ScriptNode) error
}

// CopyTriggerOf is CopyTrigger of trigger i of c.From. A copy from another
// map stands after this map's last trigger, and an operation whose copy
// names its node itself is refused there, for this map has no such node.
func (e *Editor) CopyTriggerOf(i int, c TriggerCopy) (int, error) {
	src := c.From
	if src == nil {
		src = e
	}
	view, err := src.Map()
	if err != nil {
		return -1, err
	}
	sc, err := view.Script()
	if err != nil {
		return -1, err
	}
	if i < 0 || i >= len(sc.Triggers) {
		return -1, fmt.Errorf("mapedit: no trigger %d", i)
	}
	t := sc.Triggers[i]
	like, err := src.Record(KindTrigger, i)
	if err != nil {
		return -1, err
	}
	var batch []Placement
	conds, err := e.copyNodes(src, KindCondition, sc.Conditions, slices.Concat(t.Left, t.Right), &batch, c.Condition)
	if err != nil {
		return -1, err
	}
	if err := e.scriptRoom(len(batch), 1); err != nil {
		return -1, err
	}
	acts, err := e.copyNodes(src, KindAction, sc.Actions, t.Acts, &batch, c.Action)
	if err != nil {
		return -1, err
	}
	renamed := func(ids []uint32, to map[uint32]uint32) []uint32 {
		out := slices.Clone(ids)
		for k, id := range out {
			if n, ok := to[id]; ok {
				out[k] = n
			}
		}
		return out
	}
	rec, err := e.newTrigger(alm.ScriptTrigger{Name: c.Name, Left: renamed(t.Left, conds), Right: renamed(t.Right, conds),
		Cmp: slices.Clone(t.Cmp), Acts: renamed(t.Acts, acts), Once: t.Once, Group: slices.Clone(t.Group)}, like)
	if err != nil {
		return -1, err
	}
	mark := e.Mark()
	placed, err := e.PlaceAll(append(batch, Placement{KindTrigger, rec}))
	if err != nil {
		return -1, err
	}
	if src != e {
		return placed[len(placed)-1], nil
	}
	if err := e.Reorder(KindTrigger, placed[len(placed)-1], i+1); err != nil {
		return -1, err
	}
	e.Squash(mark)
	return i + 1, nil
}

// CopyRefused names a node of a trigger CopyTrigger gives no copy.
type CopyRefused int

const (
	CopySharedID  CopyRefused = iota // several nodes of the array carry ID
	CopyIDsFull                      // a new node would take an id above ID, the cap
	CopyLongLabel                    // node ID's label fills its field
	CopyOperation                    // node ID's operation row refuses a copy in its word
)

// CopyRefusalError is why CopyTrigger copies nothing: Kind is the node array;
// Word is the operation row's refusal word of a CopyOperation.
type CopyRefusalError struct {
	Why  CopyRefused
	Kind Kind
	ID   uint32
	Word string
}

func (e *CopyRefusalError) Error() string {
	switch e.Why {
	case CopySharedID:
		return fmt.Sprintf("mapedit: several %s nodes carry ID %d", sectionName(e.Kind), e.ID)
	case CopyIDsFull:
		return fmt.Sprintf("mapedit: the next node ID exceeds %d", e.ID)
	case CopyOperation:
		return fmt.Sprintf("mapedit: the operation of %s node %d refuses a copy", sectionName(e.Kind), e.ID)
	}
	return fmt.Sprintf("mapedit: %s node %d has a label of %d bytes", sectionName(e.Kind), e.ID, alm.ScriptLabelLen)
}

// copyNodes appends to batch a new node of array k for each distinct id of
// ids that one of nodes carries, numbered from the array's next free id, and
// returns each copied id's new id; a node whose operation row names it in a
// copy keeps its id and gets no new node. change, when not nil, may change a
// node's copy before it is built. nodes are the nodes of src.
func (e *Editor) copyNodes(src *Editor, k Kind, nodes []alm.ScriptNode, ids []uint32, batch *[]Placement, change func(*alm.ScriptNode) error) (map[uint32]uint32, error) {
	next, err := e.NextScriptID(k)
	if err != nil {
		return nil, err
	}
	profile := e.Profile()
	maxID := uint32(scriptprofile.MaxID)
	out := map[uint32]uint32{}
	for _, id := range ids {
		if _, done := out[id]; done || id == 0 {
			continue
		}
		at, named := -1, false
		for n := range nodes {
			if nodes[n].ID != id {
				continue
			}
			op, ok := scriptprofile.OpRow(profile.Ops, k == KindCondition, nodes[n].Opcode)
			if ok && op.CopyRefused != "" {
				return nil, &CopyRefusalError{Why: CopyOperation, Kind: k, ID: id, Word: op.CopyRefused}
			}
			if at >= 0 {
				return nil, &CopyRefusalError{Why: CopySharedID, Kind: k, ID: id}
			}
			at, named = n, ok && op.CopyNamed
		}
		if at < 0 {
			continue
		}
		if named && src != e {
			return nil, fmt.Errorf("mapedit: a copy names %s node %d itself, which another map does not hold", sectionName(k), id)
		}
		if named {
			out[id] = id // the copy names the node itself
			continue
		}
		if next > maxID {
			return nil, &CopyRefusalError{Why: CopyIDsFull, Kind: k, ID: maxID}
		}
		base, err := src.Record(k, at)
		if err != nil {
			return nil, err
		}
		n := nodes[at]
		n.Label = src.TextField(alm.ScriptLabelText).Decode(base[:alm.ScriptLabelLen])
		was := n.Label
		if change != nil {
			if err := change(&n); err != nil {
				return nil, err
			}
		}
		enc, err := e.TextField(alm.ScriptLabelText).Encode(n.Label)
		if err != nil {
			return nil, err
		}
		if errors.Is(checkNode(string(enc), 0), errLabelLong) {
			return nil, &CopyRefusalError{Why: CopyLongLabel, Kind: k, ID: id}
		}
		var label *string // an unchanged label keeps the node's label field
		if n.Label != was {
			text := string(enc)
			label = &text
		}
		params := make([]ScriptParam, alm.ScriptParams)
		for s := range params {
			params[s] = ScriptParam{Type: n.Type[s], Value: n.Value[s]}
		}
		// The copy is the node's record with its new id: every byte no
		// field names (the second game's ten text fields among them) stays.
		rec, err := patchNode(base, label, n.Opcode, next, params)
		if err != nil {
			return nil, err
		}
		*batch = append(*batch, Placement{k, rec})
		out[id] = next
		next++
	}
	return out, nil
}

// DropZones are the indices, among the actions, of the drop actions in file
// order: zone z is action DropZones()[z].
func (e *Editor) DropZones() ([]int, error) {
	w, err := e.walkSection(KindAction, "list the drop zones")
	if err != nil {
		return nil, err
	}
	var out []int
	for i := 0; i < w.n(); i++ {
		at, _ := w.at(i)
		if e.u32(at+alm.ScriptNodeOpcode) == dropOpcode {
			out = append(out, i)
		}
	}
	return out, nil
}
