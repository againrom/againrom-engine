package mapedit

import (
	"bytes"
	"fmt"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
)

// The Againrom script record in the model (DIV-4599). On a map carrying it,
// KindTrigger is the record's trigger array, so counting, reading, placing,
// deleting, reordering and the field table reach those triggers through the
// one section machinery. ExtendScript and FoldScript move a map's triggers
// between the type-7 record and this one as one edit each.

// recordTriggers is KindTrigger's row on a map carrying the record: the
// record's head counts the triggers, and the record's one trigger decoder
// measures each and holds it to the record's rules.
var recordTriggers = &section{name: "trigger", typeID: alm.ScriptRecordTypeID,
	layout:   recordTriggerLayout,
	length:   recordTriggerLength,
	cellless: func([]byte) bool { return true },
	fields: func(_ *Editor, rec []byte) []Field {
		return triggerFields(alm.ScriptRecordTriggerSlotsOf(rec), recordLabels)
	},
}

func recordTriggerLayout(e *Editor, sp span) (arrayLayout, error) {
	if sp.payloadSize < alm.ScriptRecordHeadSize {
		return arrayLayout{}, fmt.Errorf("the script record is %d bytes, under its %d-byte head", sp.payloadSize, alm.ScriptRecordHeadSize)
	}
	countAt := sp.abs(alm.ScriptRecordTriggerCount)
	n := int64(e.u32(countAt))
	if limit := int64(scriptprofile.Extended.Triggers); n > limit {
		return arrayLayout{}, fmt.Errorf("the script record counts %d triggers, past %d", n, limit)
	}
	return arrayLayout{countAt: countAt, first: alm.ScriptRecordHeadSize, n: int(n)}, nil
}

func recordTriggerLength(_ *Editor, b []byte) int {
	_, n, err := alm.DecodeScriptRecordTrigger(0, b, alm.TextField{})
	if err != nil {
		return -1
	}
	return n
}

// Extended reports that the map carries the Againrom script record.
func (e *Editor) Extended() bool { return e.locate().carries(alm.ScriptRecordTypeID) }

// Profile is the script limits and operation vocabulary of the map's game:
// its format row's operations, on the machine the script record chooses.
func (e *Editor) Profile() scriptprofile.Profile {
	return scriptprofile.For(formatRows[e.format].ops, e.Extended())
}

// OriginalProfile is the profile of the map's game on the original machine,
// the form a fold writes.
func (e *Editor) OriginalProfile() scriptprofile.Profile {
	return scriptprofile.For(formatRows[e.format].ops, false)
}

// scriptRoom refuses a write that adds checks conditions and triggers
// triggers past the map's profile, with a *ScriptLimitError.
func (e *Editor) scriptRoom(checks, triggers int) error {
	p := e.Profile()
	if n := e.Count(KindCondition); checks > 0 && p.Registers > 0 && n+checks > p.Checks() {
		return &ScriptLimitError{Limit: LimitChecks, Max: int64(p.Checks()), Got: int64(n)}
	}
	if n := e.Count(KindTrigger); n+triggers > p.Triggers {
		return &ScriptLimitError{Limit: LimitTriggers, Max: int64(p.Triggers), Got: int64(n)}
	}
	return nil
}

// NewTrigger is t as one trigger of the map's form: the 184-byte record
// NewScriptTrigger builds, or on an extended map the bytes of the next
// trigger of the Againrom record.
func (e *Editor) NewTrigger(t alm.ScriptTrigger) ([]byte, error) {
	return e.newTrigger(t, nil)
}

// newTrigger is NewTrigger where on an ordinary map a slot word the same
// slot of trigger record like holds stands unchecked; like nil checks every
// word.
func (e *Editor) newTrigger(t alm.ScriptTrigger, like []byte) ([]byte, error) {
	var kept func(f Field, v uint32) bool
	if like != nil {
		kept = heldIn(like)
	}
	return e.triggerBytes(e.Extended(), e.Count(KindTrigger), e.Profile(), t, kept)
}

// triggerBytes is the one writer of a trigger: t as trigger i of the record
// form when extended, else as the 184-byte record under p with kept words
// unchecked.
func (e *Editor) triggerBytes(extended bool, i int, p scriptprofile.Profile, t alm.ScriptTrigger, kept func(f Field, v uint32) bool) ([]byte, error) {
	if extended {
		return alm.EncodeScriptRecordTrigger(i, t, e.TextField(alm.ScriptLabelText))
	}
	return newScriptTrigger(p, e.TextField(alm.ScriptLabelText), t, kept)
}

// setRecordTrigger writes t over record trigger i, whose bytes are rec,
// keeping its name.
func (e *Editor) setRecordTrigger(i int, rec []byte, t alm.ScriptTrigger) error {
	old, _, err := alm.DecodeScriptRecordTrigger(i, rec, e.TextField(alm.ScriptLabelText))
	if err != nil {
		return err
	}
	t.Name = old.Name
	next, err := e.triggerBytes(true, i, e.Profile(), t, nil)
	if err != nil || bytes.Equal(next, rec) {
		return err
	}
	w, err := e.walkIndex(KindTrigger, "rewrite", i)
	if err != nil {
		return err
	}
	at, l := w.at(i)
	ed := edit{replace(at, e.data[at:at+l], next)}
	if len(next) != l {
		ed = append(ed, e.sizeWordPart(w.span, len(next)-l))
	}
	e.apply(ed)
	return nil
}

// ScriptVariables is an extended map's variable count; 0 on an original map.
func (e *Editor) ScriptVariables() int {
	sp, ok := e.locate().at(alm.ScriptRecordTypeID)
	if !ok || sp.payloadSize < alm.ScriptRecordHeadSize {
		return 0
	}
	return int(e.u32(sp.abs(alm.ScriptRecordVariables)))
}

// SetScriptVariables sets an extended map's variable count to n as one edit.
func (e *Editor) SetScriptVariables(n int) error {
	sp, err := e.locate().optional("set the variable count", alm.ScriptRecordTypeID)
	if err != nil {
		return err
	}
	if limit := scriptprofile.Extended.Variables; n < 0 || n > limit {
		return &ScriptLimitError{Limit: LimitVariables, Max: int64(limit), Got: int64(n - 1)}
	}
	at := sp.abs(alm.ScriptRecordVariables)
	if old := int(e.u32(at)); old != n {
		e.apply(edit{e.wordPart(at, n-old)})
	}
	return nil
}

// cmpNotEqual is the comparison code "differs" (TRIG-CMP-006): a condition
// compared with itself under it never holds.
const cmpNotEqual = 1

// scriptForms is what moving triggers between the forms reads of the
// nodes: the action ids that name drop cells only, which run nothing on
// either machine (TRIG-DROP-013), and a condition id to stand in a pair
// that only one of the forms needs.
type scriptForms struct {
	dropOnly map[uint32]bool
	anyCheck uint32
}

func scriptFormsOf(sc alm.Script) scriptForms {
	f := scriptForms{dropOnly: map[uint32]bool{}, anyCheck: 1}
	other := map[uint32]bool{}
	for _, n := range sc.Actions {
		if n.Opcode == dropOpcode {
			f.dropOnly[n.ID] = true
		} else {
			other[n.ID] = true
		}
	}
	for id := range other {
		delete(f.dropOnly, id)
	}
	for _, n := range sc.Conditions {
		if n.ID != 0 && n.ID <= scriptprofile.MaxID && (f.anyCheck == 1 || n.ID < f.anyCheck) {
			f.anyCheck = n.ID
		}
	}
	return f
}

// runs reports that acts names an action that runs.
func (f scriptForms) runs(acts []uint32) bool {
	return slices.ContainsFunc(acts, func(id uint32) bool { return id != 0 && !f.dropOnly[id] })
}

// original is pairless trigger t as the type-7 record holds it: with no action
// that runs it is spelled with first left ID 0, so the game drops it. Bound, it
// would hold always and run the first built action (TRIG-BINDORDER-101).
func (f scriptForms) original(t alm.ScriptTrigger) alm.ScriptTrigger {
	if t.Pairs() == 0 && !f.runs(t.Acts) {
		t.Left = []uint32{0}
	}
	return t
}

// originals is ts as the type-7 record holds them, each through original. A
// trigger that runs gives its drop zones up, each to a trigger of its own at
// the end as the game's maps have them: in a running trigger the zone's slot
// would run the first built action (TRIG-BINDORDER-101). A zone another
// trigger that never runs names stays with that one (TRIG-DROP-013). False
// when most triggers leave no room for a zone's own.
func (f scriptForms) originals(ts []alm.ScriptTrigger, most int) ([]alm.ScriptTrigger, bool) {
	mixed := func(t alm.ScriptTrigger) bool {
		if t.Pairs() == 0 {
			return f.runs(t.Acts)
		}
		first, _, _ := t.Pair(0)
		return first != 0
	}
	placed := map[uint32]bool{}
	for _, t := range ts {
		for _, id := range t.Acts {
			placed[id] = placed[id] || !mixed(t)
		}
	}
	var out, zones []alm.ScriptTrigger
	for _, t := range ts {
		if mixed(t) {
			var acts []uint32
			for _, id := range t.Acts {
				if f.dropOnly[id] && !placed[id] {
					if len(ts)+len(zones) >= most {
						return nil, false
					}
					zones, placed[id] = append(zones, f.original(dropZoneTrigger(id))), true
				}
				if !f.dropOnly[id] {
					acts = append(acts, id)
				}
			}
			t.Acts = acts
		}
		out = append(out, f.original(t))
	}
	return append(out, zones...), true
}

// extended is type-7 trigger t as the record holds it, firing as the
// original fires it: a pair with an empty side and an empty action slot
// go; a trigger the original never fires (first left id 0, or a used pair
// whose code is past the alphabet) keeps one condition that never holds,
// unless no action of it runs.
func (f scriptForms) extended(t alm.ScriptTrigger) (alm.ScriptTrigger, error) {
	x := alm.ScriptTrigger{Name: t.Name}
	if t.Once != 0 {
		x.Once = 1
	}
	maxID := uint32(scriptprofile.MaxID)
	for _, id := range t.Acts {
		if id > maxID {
			return x, &ScriptLimitError{Limit: LimitID, Max: int64(maxID), Got: int64(id)}
		}
		if id != 0 {
			x.Acts = append(x.Acts, id)
		}
	}
	first, _, _ := t.Pair(0)
	fires := first != 0
	for k := range t.Pairs() {
		left, right, cmp := t.Pair(k)
		switch {
		case left == 0 || right == 0:
			continue
		case cmp > scriptprofile.MaxCompare:
			fires = false
			continue
		case left > maxID || right > maxID:
			return x, &ScriptLimitError{Limit: LimitID, Max: int64(maxID), Got: int64(max(left, right))}
		}
		x.Left, x.Right, x.Cmp = append(x.Left, left), append(x.Right, right), append(x.Cmp, cmp)
	}
	if !fires {
		x.Left, x.Right, x.Cmp = nil, nil, nil
		if f.runs(x.Acts) {
			x.Left, x.Right, x.Cmp = []uint32{f.anyCheck}, []uint32{f.anyCheck}, []uint32{cmpNotEqual}
		}
	}
	return x, nil
}

type extendedNodeKey struct {
	condition bool
	id        uint32
	opcode    uint32
}

type extendedRowCount struct {
	total int
	nodes map[extendedNodeKey]int
}

// ExtendedOnly is the one refusal of script sc in the original record: the
// first row of scriptprofile.ExtendedOps to which sc adds a node not in held
// while holding more than o.Held, with Got the nodes in sc. Nil where the
// original record can hold sc. p supplies the game's binding rule.
func ExtendedOnly(p scriptprofile.Profile, held, sc alm.Script) *ScriptLimitError {
	was, now := extendedNodes(p, held), extendedNodes(p, sc)
	for i, o := range scriptprofile.ExtendedOps {
		if now[i].total <= o.Held {
			continue
		}
		for k, n := range now[i].nodes {
			if n > was[i].nodes[k] {
				return &ScriptLimitError{Limit: LimitExtendedOnly, Max: int64(o.Held), Got: int64(now[i].total), Op: o}
			}
		}
	}
	return nil
}

// extendedNodes counts sc's nodes per row of scriptprofile.ExtendedOps, in
// total and by node key, reading message parameters under profile p.
func extendedNodes(p scriptprofile.Profile, sc alm.Script) []extendedRowCount {
	rows := make([]extendedRowCount, len(scriptprofile.ExtendedOps))
	record := func(i int, k extendedNodeKey) {
		rows[i].total++
		if rows[i].nodes == nil {
			rows[i].nodes = map[extendedNodeKey]int{}
		}
		rows[i].nodes[k]++
	}
	for _, c := range sc.Conditions {
		if i := scriptprofile.ExtendedOpAt(true, c.Opcode, false); i >= 0 {
			record(i, extendedNodeKey{condition: true, id: c.ID, opcode: c.Opcode})
		}
	}
	for _, a := range sc.Actions {
		if i := scriptprofile.ExtendedOpAt(false, a.Opcode, a.InteractiveMessage()); i >= 0 {
			record(i, extendedNodeKey{condition: false, id: a.ID, opcode: a.Opcode})
		}
	}
	return rows
}

// ExtendScript moves the map's type-7 triggers into the Againrom script
// record as one edit, in map order, each as extended reads it, with the
// hundred registers as the record's first variables; the type-7 record
// keeps the nodes. The record goes after the stream's last record, as
// alm.AppendScriptRecord puts it.
func (e *Editor) ExtendScript() error {
	if e.Extended() {
		return fmt.Errorf("mapedit: the map's script is already extended")
	}
	w, err := e.walkSection(KindTrigger, "extend the script")
	if err != nil {
		return err
	}
	m, err := e.Map()
	if err != nil {
		return err
	}
	sc, err := m.Script()
	if err != nil {
		return err
	}
	forms := scriptFormsOf(sc)
	r := alm.ScriptRecord{Variables: e.OriginalProfile().Registers}
	for i, t := range sc.Triggers {
		x, err := forms.extended(t)
		if err != nil {
			return fmt.Errorf("mapedit: cannot extend trigger %d: %w", i, err)
		}
		r.Triggers = append(r.Triggers, x)
	}
	framed, err := alm.FrameScriptRecord(r, e.TextField(alm.ScriptLabelText))
	if err != nil {
		return err
	}
	last := w.frame.physical[len(w.frame.physical)-1]
	ed := edit{replace(last.payloadOff+last.payloadSize, nil, framed), e.wordPart(alm.FileRecordCount, 1)}
	if start, end := w.span.abs(w.starts[0]), w.span.abs(w.starts[w.n()]); end > start {
		ed = append(ed, replace(start, e.data[start:end], nil), e.wordPart(w.countAt, -w.n()), e.sizeWordPart(w.span, start-end))
		ed = append(ed, e.tallyParts(w, -w.n())...)
	}
	e.apply(ed)
	return nil
}

// FoldScript moves an extended map's triggers back into the type-7 record
// as one edit, each written by NewScriptTrigger, and removes the Againrom
// record, so the original opens the map. A script the original record
// cannot hold is a *ScriptLimitError and nothing is written.
func (e *Editor) FoldScript() error {
	f := e.locate()
	sp, err := f.optional("fold the script", alm.ScriptRecordTypeID)
	if err != nil {
		return err
	}
	r, err := alm.DecodeScriptRecord(e.data[sp.payloadOff:sp.payloadOff+sp.payloadSize], e.TextField(alm.ScriptLabelText))
	if err != nil {
		return err
	}
	first := e.OriginalProfile()
	if r.Variables > first.Registers {
		return &ScriptLimitError{Limit: LimitVariables, Max: int64(first.Registers), Got: int64(r.Variables - 1)}
	}
	if len(r.Triggers) > first.Triggers {
		return &ScriptLimitError{Limit: LimitTriggers, Max: int64(first.Triggers), Got: int64(len(r.Triggers))}
	}
	if n := e.Count(KindCondition); n > first.Checks() {
		return &ScriptLimitError{Limit: LimitChecks, Max: int64(first.Checks()), Got: int64(n)}
	}
	var forms scriptForms
	if m, err := e.Map(); err == nil {
		if sc, err := m.Script(); err == nil {
			forms = scriptFormsOf(sc)
			if limit := ExtendedOnly(first, alm.Script{}, sc); limit != nil {
				return limit
			}
		}
	}
	row, err := originalSection(KindTrigger, f)
	if err != nil {
		return err
	}
	w, err := e.walkRow(f, row, "fold the script")
	if err != nil {
		return err
	}
	var recs []byte
	triggers, room := forms.originals(r.Triggers, first.Triggers)
	if !room {
		return &ScriptLimitError{Limit: LimitTriggers, Max: int64(first.Triggers), Got: int64(len(r.Triggers))}
	}
	for _, t := range triggers {
		b, err := e.triggerBytes(false, 0, first, t, nil)
		if err != nil {
			return err
		}
		recs = append(recs, b...)
	}
	at, frameEnd := w.span.abs(w.starts[w.n()]), sp.payloadOff+sp.payloadSize
	ed := edit{e.wordPart(w.countAt, len(triggers)), e.sizeWordPart(w.span, len(recs)), e.wordPart(alm.FileRecordCount, -1)}
	ed = append(ed, e.tallyParts(w, len(triggers))...)
	if at == sp.headerOff {
		ed = append(ed, replace(at, e.data[at:frameEnd], recs))
	} else {
		ed = append(ed, replace(at, nil, recs), replace(sp.headerOff, e.data[sp.headerOff:frameEnd], nil))
	}
	e.apply(ed)
	return nil
}
