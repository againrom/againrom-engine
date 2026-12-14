package game

import (
	"image"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// A trigger area drawn on the map becomes a box check (operation 2): the
// unit, then the box's corners as X, Y, X2, Y2, inclusive
// (TRIG-CHECKGEOM-130). It joins its trigger as one more pair, the box equal
// to a constant 1, as every shipped box pair but one is written.

// boxAreaUnit is the box check's unit: hero ordinal 0, the first player's
// primary character (TRIG-HEROORD-075). On the second game the literal is
// the actor of identity 21 while Session +0x74 is 0 (R2-ENGINE-107,
// R2-ENGINE-105). A map with player capacity above one resolves no hero, so
// the box is not drawn there; the second game has no claim for that gate.
const boxAreaUnit = 10001

// AddBoxArea adds a box check over box's cells, Max exclusive, to trigger
// as one more pair, or to a new trigger when trigger is -1, as one edit.
func (s *mapInspectionEdits) AddBoxArea(box image.Rectangle, trigger int) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(m *mapedit.Editor) (bool, error) {
		mark := m.Mark()
		if err := addBoxArea(m, box, trigger); err != nil {
			return false, err
		}
		m.Squash(mark)
		return true, nil
	})
}

func addBoxArea(m *mapedit.Editor, box image.Rectangle, trigger int) error {
	view, err := m.Map()
	if err != nil {
		return err
	}
	sc, err := view.Script()
	if err != nil {
		return err
	}
	if view.Meta.Word70 > 1 {
		return wordErr("editor.err.areahero")
	}
	if box.Empty() || !box.In(image.Rect(0, 0, min(view.Width, 256), min(view.Height, 256))) {
		return wordErr("editor.err.areabox", box)
	}
	// On an extended map the pair is one more condition of the trigger's
	// last group; on an original map it takes the first empty pair.
	limits := m.Profile()
	pair := 0
	if trigger >= 0 {
		if trigger >= len(sc.Triggers) {
			return wordErr("editor.err.notrigger", trigger+1)
		}
		pair = -1
		t := sc.Triggers[trigger]
		for k := range limits.Pairs {
			if left, right, _ := t.Pair(k); left == 0 && right == 0 || sc.Extended && k == t.Pairs() {
				pair = k
				break
			}
		}
		if pair < 0 {
			pairs := &mapedit.ScriptLimitError{Limit: mapedit.LimitPairs, Max: int64(limits.Pairs), Got: int64(limits.Pairs) + 1}
			if sc.Extended {
				return lifted(pairs, "editor.script.pairsfullx", trigger+1, limits.Pairs)
			}
			return lifted(pairs, "editor.script.pairsfull", trigger+1)
		}
	}
	one, found := unsharedConstant(sc, 1)
	if need := 1 + refCount(!found); limits.Registers > 0 && len(sc.Conditions)+need > limits.Registers {
		return errChecksFull(limits)
	}
	if err := registerCollision(sc, limits, 1+refCount(!found)); err != nil {
		return err
	}
	id, err := m.NextScriptID(mapedit.KindCondition)
	if err != nil {
		return err
	}
	if id > limits.MaxID || !found && id+1 > limits.MaxID {
		return wordErr("editor.err.nodeid", limits.MaxID)
	}
	rec, err := mapedit.NewScriptNode(mapload.ScriptOperationNameIn(limits.Ops, true, 2), 2, id,
		mapedit.ScriptParam{Type: mapload.ScriptUnit, Value: boxAreaUnit},
		mapedit.ScriptParam{Type: mapload.ScriptX, Value: uint32(box.Min.X)}, mapedit.ScriptParam{Type: mapload.ScriptY, Value: uint32(box.Min.Y)},
		mapedit.ScriptParam{Type: mapload.ScriptX, Value: uint32(box.Max.X - 1)}, mapedit.ScriptParam{Type: mapload.ScriptY, Value: uint32(box.Max.Y - 1)})
	if err != nil {
		return err
	}
	if _, err := m.Place(mapedit.KindCondition, rec); err != nil {
		return err
	}
	if !found {
		one = id + 1
		rec, err := mapedit.NewScriptNode(mapload.ScriptOperationNameIn(limits.Ops, true, mapload.ScriptConstant), mapload.ScriptConstant, one, mapedit.ScriptParam{Type: mapload.ScriptInt, Value: 1})
		if err != nil {
			return err
		}
		if _, err := m.Place(mapedit.KindCondition, rec); err != nil {
			return err
		}
	}
	if trigger < 0 {
		if _, err := addScriptRecord(m, mapedit.KindTrigger); err != nil {
			return err
		}
		trigger = m.Count(mapedit.KindTrigger) - 1
	}
	_, now, err := wizardScript(m)
	if err != nil {
		return err
	}
	t := now.Triggers[trigger]
	if now.Extended {
		t.Left, t.Right, t.Cmp = append(t.Left, id), append(t.Right, one), append(t.Cmp, 0)
		t.Group = append(t.Group, t.GroupOf(len(t.Group)-1))
		return m.SetTriggerSlots(trigger, t)
	}
	t.Left[pair], t.Right[pair], t.Cmp[pair] = id, one, 0
	return m.SetTriggerSlots(trigger, t)
}

// unsharedConstant is the id of a constant condition holding value that no
// variable reads or writes and no pair compares with a distance check: its id
// names one node, and no set-variable action or variable check addresses its
// register (TRIG-COND-003).
func unsharedConstant(sc alm.Script, value uint32) (uint32, bool) {
	ids := map[uint32]int{}
	for _, n := range sc.Conditions {
		ids[n.ID]++
	}
	variable := map[uint32]bool{}
	for _, n := range sc.Actions {
		if n.Opcode == 3 || n.Opcode == 8 {
			variable[scriptVariable(n)] = true
		}
	}
	for _, n := range sc.Conditions {
		if n.Opcode == 19 {
			variable[scriptVariable(n)] = true
		}
	}
	opcode := map[uint32]uint32{}
	for _, n := range sc.Conditions {
		opcode[n.ID] = n.Opcode
	}
	radius := map[uint32]bool{}
	for _, t := range sc.Triggers {
		for k := range t.Left {
			for _, p := range [][2]uint32{{t.Left[k], t.Right[k]}, {t.Right[k], t.Left[k]}} {
				if op := opcode[p[1]]; p[0] != 0 && (op == 7 || op == 15 || op == 16) {
					radius[p[0]] = true
				}
			}
		}
	}
	for i, n := range sc.Conditions {
		if n.Opcode == mapload.ScriptConstant && n.ID != 0 && ids[n.ID] == 1 && !variable[uint32(i)] && !radius[n.ID] &&
			(n.Type[0] == mapload.ScriptInt || n.Type[0] == mapload.ScriptConst) && n.Value[0] == value {
			return n.ID, true
		}
	}
	return 0, false
}

// refCount is 1 for true, 0 for false.
func refCount(b bool) int {
	if b {
		return 1
	}
	return 0
}
