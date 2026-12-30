package game

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// scriptKind reports a model section that holds script nodes.
func scriptKind(k mapedit.Kind) bool {
	return k == mapedit.KindAction || k == mapedit.KindCondition || k == mapedit.KindTrigger
}

func (s *mapInspectionEdits) AddScript(kind ui.RecordKind) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	k, err := editKind(kind)
	if err != nil || !kind.Scripted() {
		return nil, fmt.Errorf("no script kind %q", kind)
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		var err error
		if k == mapedit.KindTrigger {
			err = addNamedTrigger(m, s.inspector.word("editor.trigger.newname"))
		} else {
			_, err = addScriptRecord(m, k)
		}
		return err == nil, err
	})
}

// newTriggerName is the name a trigger placed without one takes.
const newTriggerName = "Trigger"

// addNamedTrigger places a new trigger called name that fires once.
func addNamedTrigger(m *mapedit.Editor, name string) error {
	limits := m.Profile()
	if n := m.Count(mapedit.KindTrigger); n >= limits.Triggers {
		return lifted(&mapedit.ScriptLimitError{Limit: mapedit.LimitTriggers, Max: int64(limits.Triggers), Got: int64(n)},
			"editor.script.triggersfull", limits.Triggers)
	}
	rec, err := m.NewTrigger(alm.ScriptTrigger{Name: name, Once: 1})
	if err != nil {
		return err
	}
	_, err = m.Place(mapedit.KindTrigger, rec)
	return err
}

// addScriptRecord places a new script record of kind k: a trigger named
// "Trigger" that fires once, a constant 0 condition or a "Send message 1"
// action under the next free node id. It returns the new node's id.
func addScriptRecord(m *mapedit.Editor, k mapedit.Kind) (uint32, error) {
	var rec []byte
	var id uint32
	limits := m.Profile()
	if k == mapedit.KindTrigger {
		return 0, addNamedTrigger(m, newTriggerName)
	}
	if k == mapedit.KindCondition && limits.Registers > 0 && m.Count(k) >= limits.Checks() {
		return 0, errChecksFull(limits)
	}
	var err error
	if id, err = m.NextScriptID(k); err != nil {
		return 0, err
	}
	if id > scriptprofile.MaxID {
		return 0, wordErr("editor.err.nodeid", scriptprofile.MaxID)
	}
	op, value := uint32(2), uint32(1)
	if k == mapedit.KindCondition {
		op, value = 0x10002, 0
	}
	if rec, err = mapedit.NewScriptNode(mapload.ScriptOperationNameIn(limits.Ops, k == mapedit.KindCondition, op), op, id, mapedit.ScriptParam{Type: 1, Value: value}); err != nil {
		return 0, err
	}
	_, err = m.Place(k, rec)
	return id, err
}

// CopyTrigger places a copy of trigger index right after it as one edit: its
// fields, its own new condition and action nodes, and its name with the word
// book's copy mark. Each message action of the copy shows a new page holding
// the text of the original's page. The document's added record is the copy.
// Each custom dialogue an action of the copy starts is a new dialogue under a
// new name, written by the dialogue writer, once however many actions start
// it; a built-in dialogue stays shared. A new check is refused where the wizard refuses one, and a trigger with a
// drop action is not copied.
func (s *mapInspectionEdits) CopyTrigger(index int) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	d, _, err := s.copyTrigger(index, nil)
	return d, err
}

// triggerSource is the other open map a trigger copy reads: its host, whose
// pages and dialogues the copy's own are copies of, its model as the copy
// reads it, and rename, which points a copied node's references at what
// they name in this map.
type triggerSource struct {
	host   *mapInspectionEdits
	model  *mapedit.Editor // its nodes name variables by number
	vars   *variableNumbers
	rename func(condition bool, n *alm.ScriptNode) error
}

// copyTrigger is CopyTrigger of trigger index of this map, or of from's map
// when from is set: that copy keeps the trigger's name and stands after this
// map's last trigger. It answers the copy's index.
func (s *mapInspectionEdits) copyTrigger(index int, from *triggerSource) (_ *ui.InspectionDocument, at int, said error) {
	defer s.worded(&said)
	at = -1
	d, err := s.change(func(m *mapedit.Editor) (bool, error) {
		_, own, err := wizardScript(m)
		if err != nil {
			return false, err
		}
		sc, texts, tc := own, s, mapedit.TriggerCopy{}
		if from != nil {
			if from.model.Profile().Extended != m.Profile().Extended || from.model.Format() != m.Format() {
				return false, wordErr("editor.err.copyform")
			}
			if _, sc, err = wizardScript(from.model); err != nil {
				return false, err
			}
			texts, tc.From = from.host, from.model
			s.numbers().bring(from.vars)
		}
		if index < 0 || index >= len(sc.Triggers) {
			return false, wordErr("editor.err.notrigger", index+1)
		}
		limits := m.Profile()
		if n := len(own.Triggers); n >= limits.Triggers {
			return false, lifted(&mapedit.ScriptLimitError{Limit: mapedit.LimitTriggers, Max: int64(limits.Triggers), Got: int64(n)},
				"editor.script.triggersfull", limits.Triggers)
		}
		t := sc.Triggers[index]
		source := m
		if from != nil {
			source = from.model
		}
		if t.Name, err = source.TextFieldValue(mapedit.KindTrigger, index, "name"); err != nil {
			return false, err
		}
		checks := map[uint32]bool{}
		for _, id := range conditionIDs(t) {
			checks[id] = id != 0 && nodeIndex(sc.Conditions, id) >= 0
		}
		added := 0
		for _, copied := range checks {
			if copied {
				added++
			}
		}
		if limits.Registers > 0 && added > 0 && len(own.Conditions)+added > limits.Checks() {
			return false, s.checkWords(errChecksFull(limits))
		}
		// Both games show a message by a page or a text section of the map.
		dialogues := s.newDialogueCopier(from)
		var steps []func(*alm.ScriptNode) error
		tc.Name = copyName(t.Name, s.inspector.word("editor.trigger.copyname"), m.TextField(alm.ScriptLabelText))
		if from != nil {
			tc.Name = t.Name
			tc.Condition = func(n *alm.ScriptNode) error { return from.rename(true, n) }
			steps = append(steps, func(n *alm.ScriptNode) error { return from.rename(false, n) })
		}
		steps = append(steps, func(n *alm.ScriptNode) error { return s.copyMessagePage(texts, n) })
		if dialogues != nil {
			steps = append(steps, dialogues.action)
		}
		if len(steps) > 0 {
			tc.Action = func(n *alm.ScriptNode) error {
				for _, step := range steps {
					if err := step(n); err != nil {
						return err
					}
				}
				return nil
			}
		}
		at, err = m.CopyTriggerOf(index, tc)
		if err == nil && dialogues != nil {
			if err = dialogues.write(m); err != nil {
				return false, err
			}
		}
		return err == nil, copyRefusal(err, s.inspector.word)
	})
	if d != nil {
		d.AddedRecord = ui.RecordRef{Kind: ui.KindTrigger, Index: at}
	}
	return d, at, err
}

// copyMessagePage points a copied message action at a new page holding the
// text of the page it names, staged with the change in progress. An action
// that shows no message, or names a page the map does not have, stays as it
// is. The page read is of texts' map, s's own or another open map's.
func (s *mapInspectionEdits) copyMessagePage(texts *mapInspectionEdits, n *alm.ScriptNode) error {
	if s.model == nil || scriptKindIn(s.model.Profile(), false, n.Opcode, n.Type, 0) != ui.ScriptMessageParameter {
		return nil
	}
	if s.stage == nil {
		return errors.New("a trigger is not copied here")
	}
	w, err := s.stage.workspace()
	if err != nil {
		return err
	}
	read := w
	if texts != s {
		if err := texts.prepareWorkspace(); err != nil {
			return err
		}
		if read = texts.workspace; read == nil {
			return nil
		}
	}
	name := fmt.Sprintf(s.row().messages.message, n.Value[0])
	text, exists := s.inspector.pageText(read, name)
	if !exists {
		return nil
	}
	n.Value[0], err = s.addMessageChecked(w, read.pageSource(name, text), false)
	return err
}

// copyRefusals are the word-book texts of the nodes a copy refuses, by
// reason and node array; each takes the node ID or the ID cap.
var copyRefusals = map[mapedit.CopyRefused]struct{ conditionWord, actionWord string }{
	mapedit.CopySharedID:  {conditionWord: "editor.trigger.copysharedcondition", actionWord: "editor.trigger.copysharedaction"},
	mapedit.CopyIDsFull:   {conditionWord: "editor.trigger.copyidsfull", actionWord: "editor.trigger.copyidsfull"},
	mapedit.CopyLongLabel: {conditionWord: "editor.trigger.copylongcondition", actionWord: "editor.trigger.copylongaction"},
}

// copyRefusal is err in the words of word when it is a node the copy
// refuses, err otherwise.
func copyRefusal(err error, word func(string) string) error {
	var r *mapedit.CopyRefusalError
	if !errors.As(err, &r) {
		return err
	}
	key := copyRefusals[r.Why].conditionWord
	if r.Kind == mapedit.KindAction {
		key = copyRefusals[r.Why].actionWord
	}
	if r.Word != "" {
		key = r.Word
	}
	return &liftedLimit{text: fmt.Sprintf(word(key), r.ID), cause: err}
}

// copyName is name in format, the copy mark's words, with as many of name's
// last characters cut as the record's name field needs. A name that already
// carries the mark keeps one mark.
func copyName(name, format string, label alm.TextField) string {
	if before, after, ok := strings.Cut(format, "%s"); ok && before+after != "" {
		if rest, ok := strings.CutPrefix(name, before); ok {
			if rest, ok := strings.CutSuffix(rest, after); ok {
				name = rest
			}
		}
	}
	runes := []rune(name)
	for n := len(runes); ; n-- {
		out := fmt.Sprintf(format, string(runes[:n]))
		if b, err := label.Encode(out); n == 0 || err == nil && len(b) < alm.ScriptLabelLen {
			return out
		}
	}
}

func scriptNodes(sc alm.Script, k mapedit.Kind) []alm.ScriptNode {
	if k == mapedit.KindCondition {
		return sc.Conditions
	}
	return sc.Actions
}

// scriptReferenced reports that a trigger, or a reply of dialogues, names the
// node of k with id.
func scriptReferenced(sc alm.Script, dialogues map[string][]byte, k mapedit.Kind, id uint32) bool {
	refs, acts := nodeRefs(sc, nil, dialogues)
	if k == mapedit.KindAction {
		refs = acts
	}
	return id != 0 && refs[id] != 0
}

// actionLinkAllowed refuses to delete action index, whose id is id, while a
// pointer or an outpost names it by that place, and says which.
func actionLinkAllowed(m *mapedit.Editor, index int, id uint32) error {
	for _, l := range m.ActionLinks() {
		switch {
		case l.Action != index:
		case l.Building < 0:
			return wordErr("editor.err.nodeoutpost", id, l.Group)
		default:
			return wordErr("editor.err.nodepointer", id, l.Building)
		}
	}
	return nil
}

// scriptDeleteAllowed refuses to delete a node something names: a trigger, a
// dialogue's reply, a pointer or an outpost, or a variable of vars that shares
// the condition's register.
func scriptDeleteAllowed(m *mapedit.Editor, vars *variableNumbers, k mapedit.Kind, index int) error {
	if !scriptKind(k) || k == mapedit.KindTrigger {
		return nil
	}
	view, err := m.Map()
	if err != nil {
		return err
	}
	sc, err := view.Script()
	if err != nil {
		return err
	}
	nodes := scriptNodes(sc, k)
	if index < 0 || index >= len(nodes) {
		return wordErr("editor.err.nonode", index)
	}
	if scriptReferenced(sc, vars.files(), k, nodes[index].ID) {
		return wordErr("editor.err.noderef", nodes[index].ID)
	}
	if k == mapedit.KindAction {
		return actionLinkAllowed(m, index, nodes[index].ID)
	}
	if k == mapedit.KindCondition && !sc.Extended {
		if cell := vars.cellOf(nodes[index].ID); vars.uses(cell) {
			return wordErr("editor.err.delvar", nodes[index].ID, vars.number(cell))
		}
	}
	return nil
}

func scriptFieldAllowed(m *mapedit.Editor, dialogues func() map[string][]byte, k mapedit.Kind, index int, key string, value int64) error {
	if !scriptKind(k) {
		return nil
	}
	view, err := m.Map()
	if err != nil {
		return err
	}
	sc, err := view.Script()
	if err != nil {
		return err
	}
	if k == mapedit.KindTrigger {
		if strings.HasPrefix(key, "left") || strings.HasPrefix(key, "right") || strings.HasPrefix(key, "action") {
			if value == 0 {
				return nil
			}
			nodes := sc.Conditions
			if strings.HasPrefix(key, "action") {
				nodes = sc.Actions
			}
			matches := 0
			for _, n := range nodes {
				if int64(n.ID) == value && !(strings.HasPrefix(key, "action") && n.Opcode >= 0x10000) {
					matches++
				}
			}
			if matches != 1 {
				return wordErr("editor.err.refresolves", value, matches)
			}
		}
		return nil
	}
	nodes := scriptNodes(sc, k)
	if index < 0 || index >= len(nodes) {
		return wordErr("editor.err.nonode", index)
	}
	if key == "opcode" {
		found := false
		for _, op := range mapload.ScriptOperations(k == mapedit.KindCondition) {
			if int64(op.Opcode) == value {
				found = true
			}
		}
		if !found {
			return wordErr("editor.err.opsupport", value)
		}
	}
	if err := againromValueAllowed(k == mapedit.KindCondition, nodes[index], key, value); err != nil {
		return err
	}
	if key == "id" {
		for i, n := range nodes {
			if i != index && int64(n.ID) == value {
				return wordErr("editor.err.nodeused", value)
			}
		}
		if scriptReferenced(sc, dialogues(), k, nodes[index].ID) {
			return wordErr("editor.err.noderename", nodes[index].ID)
		}
	}
	return nil
}

// againromValueAllowed asks sim.AgainromNodeValue about the value a plain
// field key of node n would hold (DIV-4009).
func againromValueAllowed(condition bool, n alm.ScriptNode, key string, value int64) error {
	slot, err := strconv.Atoi(strings.TrimPrefix(key, "value"))
	if !strings.HasPrefix(key, "value") || err != nil || slot < 0 || slot >= len(n.Type) || n.Type[slot] != mapload.ScriptInt {
		return nil
	}
	return sim.AgainromNodeValue(condition, int32(n.Opcode), value)
}

func scriptVariableAllowed(m *mapedit.Editor, vars *variableNumbers, k mapedit.Kind, index int) error {
	if k != mapedit.KindAction && k != mapedit.KindCondition {
		return nil
	}
	view, err := m.Map()
	if err != nil {
		return err
	}
	sc, err := view.Script()
	if err != nil {
		return err
	}
	n := scriptNodes(sc, k)[index]
	// The set may have made the node Againrom's after its values were
	// checked; its values are checked again on the node the set leaves.
	for slot := range n.Value {
		if err := againromValueAllowed(k == mapedit.KindCondition, n, "value"+strconv.Itoa(slot), int64(int32(n.Value[slot]))); err != nil {
			return err
		}
	}
	if v := scriptVariable(n); k == mapedit.KindAction && scriptAddressesVariable(false, n.Opcode) && vars.has(v) && vars.cell(v) == uint32(m.Profile().TickRegister) {
		return wordErr("editor.err.tickregister", v)
	}
	return nil
}

func scriptAddressesVariable(condition bool, opcode uint32) bool {
	return scriptprofile.AddressesRegister(condition, opcode)
}

func scriptVariable(n alm.ScriptNode) uint32 {
	if p := scriptprofile.RegisterSlot(n.Type); p >= 0 {
		return n.Value[p]
	}
	return 0
}

// scriptKindIn is the kind of a node parameter in the vocabulary of p.
func scriptKindIn(p scriptprofile.Profile, condition bool, opcode uint32, types [10]uint32, slot int) uint32 {
	return scriptprofile.SlotKind(p, condition, opcode, types, slot)
}

// scriptCoordinateAllowed holds a node parameter to the map: a coordinate to
// its size and an object identity to the type-4 objects it holds.
func scriptCoordinateAllowed(view *alm.Map, p scriptprofile.Profile, k mapedit.Kind, index int, key string, value int64) error {
	if (k != mapedit.KindAction && k != mapedit.KindCondition) || !strings.HasPrefix(key, "value") {
		return nil
	}
	slot, err := strconv.Atoi(strings.TrimPrefix(key, "value"))
	if err != nil || slot < 0 || slot >= 10 {
		return nil
	}
	sc, err := view.Script()
	if err != nil {
		return err
	}
	node := scriptNodes(sc, k)[index]
	if err := scriptSlotAllowed(view, p.Ops, node.Type[slot], value); err != nil {
		return err
	}
	node.Value[slot] = uint32(value)
	return scriptGroupOrderAllowed(p, k == mapedit.KindCondition, node.Opcode, node.Type, node.Value)
}

// scriptGroupOrderAllowed refuses a group command that names a Player's group.
// Each order is carried out through the Group record that holds a unit, and a
// Player's group is no such Group, so no order is carried out through it; Main
// Heroes is ordered through a new command Group of the heroes. A count, a stop
// and the other group nodes still take both.
func scriptGroupOrderAllowed(p scriptprofile.Profile, condition bool, opcode uint32, types, values [10]uint32) error {
	if row, ok := scriptprofile.OpRow(p.Ops, condition, opcode); ok {
		if slot, ok := row.OrderSlot(types); ok && !p.OrderGroup(values[slot]) {
			return wordErr("editor.err.groupordervalue", values[slot])
		}
	}
	return nil
}

// scriptGroupOrderSlot reports that slot of a node is the group a group
// command orders, the slot scriptGroupOrderAllowed holds.
func scriptGroupOrderSlot(p scriptprofile.Profile, condition bool, opcode uint32, types [10]uint32, slot int) bool {
	row, ok := scriptprofile.OpRow(p.Ops, condition, opcode)
	if !ok {
		return false
	}
	at, found := row.OrderSlot(types)
	return found && at == slot
}

// scriptParamAllowed is the parameter check of the narrower node write: the
// raw value of slot, of slot type typ, of a node of operation opcode. An int
// or constant is signed; the variable a variable operation names is any
// number from 0 up, every other value is held to the map.
func scriptParamAllowed(view *alm.Map, limits scriptprofile.Profile, condition bool, opcode uint32, slot int, typ, raw uint32) error {
	value := int64(raw)
	if typ == mapload.ScriptInt || typ == mapload.ScriptConst {
		value = int64(int32(raw))
	}
	if scriptAddressesVariable(condition, opcode) && slot == 0 && raw > math.MaxInt32 {
		return wordErr("editor.variables.badnumber", math.MaxInt32)
	}
	return scriptSlotAllowed(view, limits.Ops, typ, value)
}

// scriptSlotAllowed holds a value of slot type typ to the map.
func scriptSlotAllowed(view *alm.Map, ops scriptprofile.Ops, typ uint32, value int64) error {
	limit := 0
	if typ == 5 {
		limit = view.Width
	}
	if typ == 6 {
		limit = view.Height
	}
	if limit > 0 && (value < 0 || value >= int64(limit)) {
		return wordErr("editor.err.coordinate", value, limit-1)
	}
	return scriptObjectAllowed(view, ops, typ, value)
}

// scriptObjectAllowed refuses a parameter of the profile's object type whose
// value is no type-4 object identity of the map: the compile fails on it
// (R2-ENGINE-1725).
func scriptObjectAllowed(view *alm.Map, ops scriptprofile.Ops, typ uint32, value int64) error {
	if object := scriptprofile.VocabularyOf(ops).ObjectType; object != 0 && typ == object &&
		!slices.ContainsFunc(view.Objects, func(o alm.Object) bool { return int64(mapload.StructureKey(o)) == value }) {
		return wordErr("editor.err.noobjectid", value)
	}
	return nil
}
