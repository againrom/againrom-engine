package game

import (
	"fmt"
	"image"
	"reflect"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The script arms the editor offers a target for. A win arm is a trigger that
// runs instant 4 and a lose arm one that runs instant 5; a check 18 node loses
// the mission when its unit dies whether or not a trigger names it
// (MISSION-WIN-003, MISSION-VIP-004). The target of an arm is the unit,
// structure or group parameter of a condition node its trigger reads.
const (
	scriptOpWin       = 4
	scriptOpLose      = 5
	scriptCheckVIP    = 18
	partySlot         = 1 // the roster slot the party plays as
	scriptUnitParam   = 4
	scriptStructParam = 9
	armWin            = "Win"
	armLose           = "Lose"
	armProtect        = "Protect"
)

// goalRow is one target parameter an arm reads: the arm, the trigger that
// carries it, the condition node and parameter slot that holds it. A row with
// node -1 adds a record instead: a protect check, or the arm kind named by
// add.
type goalRow struct {
	arm           string
	trigger, node int
	slot          int
	param, value  uint32
	add           addOp
	text          string // the row's own words for an add row; "": the shared ones
}

// addOp is what a row with no node adds.
type addOp int

const (
	addNothing addOp = iota
	addProtect
	addWinUnit
	addWinGroup
	addWinStructure
	addLoseUnit
)

// addArms maps the rows that add an arm to the arm table, with the text each
// shows and the parameter type its click names.
var addArms = map[addOp]struct {
	kind  mapedit.ArmKind
	arm   string
	param uint32
	text  string
}{
	addWinUnit:      {mapedit.ArmWinUnit, armWin, scriptUnitParam, "add: the death of a unit wins"},
	addWinGroup:     {mapedit.ArmWinGroup, armWin, scriptGroupParam, "add: a group wiped out wins"},
	addWinStructure: {mapedit.ArmWinStructure, armWin, scriptStructParam, "add: a structure destroyed wins"},
	addLoseUnit:     {mapedit.ArmLoseUnit, armLose, scriptUnitParam, "add: the death of a party unit loses"},
}

// scriptGoalRows lists the target parameters of the script's win, lose and
// protect arms in trigger order, then check 18 order. Rows that add a record
// follow (node -1): the three win arms when the map has no win arm row, the
// lose arm when it has no lose arm row, and always, last, the protect check. A
// trigger names its condition nodes by id (ALM-TRIG-047).
func scriptGoalRows(sc alm.Script, reasoned bool) []goalRow {
	condition := map[uint32]int{}
	for i, n := range sc.Conditions {
		if _, ok := condition[n.ID]; !ok {
			condition[n.ID] = i
		}
	}
	action := actionOpcodes(sc, reasoned)
	var rows []goalRow
	type armSlot struct {
		arm        string
		node, slot int
	}
	seen := map[armSlot]bool{}
	add := func(arm string, trigger, node int) {
		n := sc.Conditions[node]
		for slot, tag := range n.Type {
			if tag != scriptUnitParam && tag != scriptGroupParam && tag != scriptStructParam {
				continue
			}
			key := armSlot{arm, node, slot}
			if seen[key] {
				continue
			}
			seen[key] = true
			rows = append(rows, goalRow{arm: arm, trigger: trigger, node: node, slot: slot, param: tag, value: n.Value[slot]})
		}
	}
	for ti, t := range sc.Triggers {
		var arms []string
		for _, id := range t.Acts {
			switch action[id] {
			case scriptOpWin:
				arms = append(arms, armWin)
			case scriptOpLose:
				arms = append(arms, armLose)
			}
		}
		for _, arm := range arms {
			for p := range t.Left {
				for _, id := range []uint32{t.Left[p], t.Right[p]} {
					if i, ok := condition[id]; ok && id != 0 {
						add(arm, ti, i)
					}
				}
			}
		}
	}
	for i, n := range sc.Conditions {
		if n.Opcode == scriptCheckVIP {
			add(armProtect, -1, i)
		}
	}
	has := map[string]bool{}
	for _, r := range rows {
		has[r.arm] = true
	}
	for _, op := range []addOp{addWinUnit, addWinGroup, addWinStructure, addLoseUnit} {
		if a := addArms[op]; !has[a.arm] {
			rows = append(rows, goalRow{arm: a.arm, trigger: -1, node: -1, slot: -1, param: a.param, add: op})
		}
	}
	return append(rows, goalRow{arm: armProtect, trigger: -1, node: -1, slot: -1, param: scriptUnitParam, add: addProtect})
}

// goalRows are scriptGoalRows without the rows that add an arm the map's game
// has no table row for, and with the row's own text on the rows that add one.
func goalRows(m *mapedit.Editor, sc alm.Script) []goalRow {
	row := rowFor(m)
	rows := slices.DeleteFunc(scriptGoalRows(sc, row.loseReasonMin > 0), func(g goalRow) bool {
		a, adds := addArms[g.add]
		return g.node < 0 && adds && !m.HasArm(a.kind)
	})
	for i := range rows {
		rows[i].text = row.addTexts[rows[i].add]
	}
	return rows
}

// Goals lists the arms of the map's script as the window's script panel shows
// them.
func (s *mapInspectionEdits) Goals() []ui.InspectionGoal {
	m, err := s.model.Map()
	if err != nil {
		return nil
	}
	sc, err := m.Script()
	if err != nil {
		return nil
	}
	var out []ui.InspectionGoal
	heroes := s.inspector.heroLabels(s.row().heroRoles, "party role %d", "party role %d: %s", func(s string) string { return s })
	units := mapload.ScriptUnits(m, nil, s.placementTable())
	for _, g := range goalRows(s.model, sc) {
		out = append(out, goalListing(m, sc, s.model.Profile().Ops, heroes, g, units))
	}
	return out
}

func (s *mapInspectionEdits) placementTable() *mapload.Table {
	if s.inspector == nil {
		return nil
	}
	return s.inspector.table
}

func goalListing(m *alm.Map, sc alm.Script, ops scriptprofile.Ops, heroes ui.HeroLabels, g goalRow, units map[uint16]sim.EntityID) ui.InspectionGoal {
	pick := ui.KindUnit
	if g.param == scriptStructParam {
		pick = ui.KindStructure
	}
	if g.node < 0 {
		text := "add a check that loses the mission when a unit dies"
		if g.add != addProtect {
			text = addArms[g.add].text
		}
		if g.text != "" {
			text = g.text
		}
		return ui.InspectionGoal{Arm: g.arm, Pick: pick, Index: -1, Text: text}
	}
	n := sc.Conditions[g.node]
	who := fmt.Sprintf("check %d", n.ID)
	if g.trigger >= 0 {
		who = fmt.Sprintf("trigger %q", sc.Triggers[g.trigger].Name)
	}
	target, cell, has := describeTarget(m, heroes, g.param, g.value, units)
	openKind, openIndex := ui.KindCondition, g.node
	if g.trigger >= 0 {
		openKind, openIndex = ui.KindTrigger, g.trigger
	}
	return ui.InspectionGoal{Arm: g.arm, Pick: pick, Kind: ui.KindCondition, Index: g.node, Cell: cell, HasCell: has,
		OpenKind: openKind, OpenIndex: openIndex,
		Text: fmt.Sprintf("%s: %s, %s", who, strings.ToLower(operationNameIn(ops, true, n.Opcode)), target)}
}

func (s *mapInspectionEdits) DropGoals() []ui.InspectionGoal {
	if !s.Offers(reflect.TypeFor[ui.InspectionDropZones]()) {
		return nil
	}
	m, err := s.model.Map()
	if err != nil {
		return nil
	}
	sc, err := m.Script()
	if err != nil {
		return nil
	}
	var rows []ui.InspectionGoal
	for i, n := range sc.Actions {
		if n.Opcode == 0x10002 {
			rows = append(rows, ui.InspectionGoal{Arm: "Drop", Kind: ui.KindAction, Index: i,
				OpenKind: ui.KindAction, OpenIndex: i, Cell: image.Pt(int(int32(n.Value[0])), int(int32(n.Value[1]))), HasCell: true})
		}
	}
	return rows
}

// describeTarget names what a target value points at on the map, and the cell
// it stands on; heroes names the hero band, above which a value names a unit
// no map places.
func describeTarget(m *alm.Map, heroes ui.HeroLabels, param, value uint32, units map[uint16]sim.EntityID) (string, image.Point, bool) {
	switch param {
	case scriptUnitParam:
		if value > scriptHeroTop {
			return fmt.Sprintf("named unit %d", value), image.Point{}, false
		}
		if value >= scriptHeroBand {
			return heroes.Label(int64(value), int64(value)-10000), image.Point{}, false
		}
		if id, ok := units[uint16(value)]; ok {
			c := unitCell(m.Units[id])
			return fmt.Sprintf("unit %d at %d,%d", value, c.X, c.Y), c, true
		}
		return fmt.Sprintf("unit %d (not on the map)", value), image.Point{}, false
	case scriptStructParam:
		for _, o := range slices.Backward(m.Objects) {
			if mapload.StructureKey(o) == value {
				c := image.Pt(o.Cell())
				return fmt.Sprintf("structure %d at %d,%d", value, c.X, c.Y), c, true
			}
		}
		return fmt.Sprintf("structure %d (not on the map)", value), image.Point{}, false
	}
	return groupTarget(m, value)
}

// groupTarget names a group by the units it counts and the cell of the first.
// It counts the units of the owner the number resolves to
// (mapload.NamedMapGroup) and warns about those of the others (AI-366,
// R2-ENGINE-3534).
func groupTarget(m *alm.Map, group uint32) (string, image.Point, bool) {
	holder, _ := mapload.NamedMapGroup(m.Units, group)
	n, other := 0, 0
	var at image.Point
	for _, u := range m.Units {
		switch {
		case u.GroupID != group:
		case u.Owner != holder:
			other++
		default:
			if n == 0 {
				at = unitCell(u)
			}
			n++
		}
	}
	if other != 0 {
		return fmt.Sprintf("group %d (%d units of player %d; warning: %d units of other players are not counted)", group, n, holder, other), at, true
	}
	return fmt.Sprintf("group %d (%d units)", group, n), at, n > 0
}

// targetCounts is how many records of a map hold each unit id and structure
// id, counted once for a list of targets.
type targetCounts struct{ units, structures map[uint32]int }

func countTargets(m *alm.Map) *targetCounts {
	c := &targetCounts{units: map[uint32]int{}, structures: map[uint32]int{}}
	for _, u := range m.Units {
		c.units[uint32(u.UnitID)]++
	}
	for _, o := range m.Objects {
		c.structures[mapload.StructureKey(o)]++
	}
	return c
}

// goalValue is the value the record picked on the map gives a target
// parameter: a unit's id, a unit's group id or a structure's id word. A value
// another record also holds would name that record in the script, and a unit id
// of the hero band or above it names no placed unit, so each is refused. A
// list of targets passes the map's counts, and only a shared value is looked
// for among the records.
func goalValue(m *alm.Map, profile scriptprofile.Profile, param uint32, kind ui.RecordKind, index int, counted ...*targetCounts) (uint32, error) {
	var held *targetCounts
	if len(counted) > 0 {
		held = counted[0]
	}
	switch {
	case param == scriptStructParam && kind == ui.KindStructure && index < len(m.Objects):
		id := mapload.StructureKey(m.Objects[index])
		if id == 0 {
			return 0, wordErr("editor.err.structnoid", index)
		}
		if held == nil || held.structures[id] > 1 {
			for i, o := range m.Objects {
				if i != index && mapload.StructureKey(o) == id {
					return 0, wordErr("editor.err.structdupid", id, i)
				}
			}
		}
		return id, nil
	case param == scriptUnitParam && kind == ui.KindUnit && index < len(m.Units):
		id := uint32(m.Units[index].UnitID)
		if id == 0 {
			return 0, wordErr("editor.err.unitnoid", index)
		}
		if id >= scriptHeroBand {
			return 0, wordErr("editor.err.unitheroid", id)
		}
		if held == nil || held.units[id] > 1 {
			for i, u := range m.Units {
				if i != index && uint32(u.UnitID) == id {
					return 0, wordErr("editor.err.unitdupid", id, i)
				}
			}
		}
		return id, nil
	case param == scriptGroupParam && kind == ui.KindUnit && index < len(m.Units):
		if id := m.Units[index].GroupID; id != 0 {
			if profile.ReservedGroup(id) {
				return 0, wordErr("editor.err.groupreserved", id)
			}
			if owner, ok := mapload.NamedMapGroup(m.Units, id); ok && owner != m.Units[index].Owner {
				return 0, wordErr("editor.add.group.other", id, owner)
			}
			return id, nil
		}
		return 0, wordErr("editor.err.unitnogroup", index)
	}
	want := map[uint32]wordRef{scriptUnitParam: wordRef("editor.err.target.unit"), scriptStructParam: wordRef("editor.err.target.structure"), scriptGroupParam: wordRef("editor.err.target.group")}[param]
	return 0, wordErr("editor.err.target", want)
}

// PickedTarget is the value a script parameter of type param takes of the
// record picked on the map (goalValue), or why it takes none.
func (s *mapInspectionEdits) PickedTarget(param uint32, kind ui.RecordKind, index int) (_ uint32, said error) {
	defer s.worded(&said)
	view, err := s.model.Map()
	if err != nil {
		return 0, err
	}
	return goalValue(view, s.model.Profile(), param, kind, index)
}

// SetGoalTarget points goal at the unit or structure record picked on the map,
// as one edit, or adds a protect check for a picked unit.
func (s *mapInspectionEdits) SetGoalTarget(goal int, kind ui.RecordKind, index int) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(m *mapedit.Editor) (bool, error) {
		view, err := m.Map()
		if err != nil {
			return false, err
		}
		sc, err := view.Script()
		if err != nil {
			return false, err
		}
		rows := goalRows(m, sc)
		if goal < 0 || goal >= len(rows) {
			return false, fmt.Errorf("no script arm %d", goal)
		}
		g := rows[goal]
		value, err := goalValue(view, m.Profile(), g.param, kind, index)
		if err != nil {
			return false, err
		}
		if a, ok := addArms[g.add]; ok && g.node < 0 {
			if slot := s.row().loseSlot; g.add == addLoseUnit && slot != 0 && view.Units[index].Owner != uint32(slot) {
				return false, wordErr("editor.err.loseside", slot, view.Units[index].UnitID, view.Units[index].Owner)
			}
			if g.add == addWinStructure && s.inspector != nil && s.inspector.table != nil {
				if err := structureStartsStanding(view, s.inspector.table, index); err != nil {
					return false, err
				}
			}
			err = m.AddArm(a.kind, value)
			return err == nil, err
		}
		if g.node >= 0 {
			if value == g.value {
				return false, nil
			}
			err = m.SetField(mapedit.KindCondition, g.node, fmt.Sprintf("value%d", g.slot), int64(value))
			return err == nil, err
		}
		for _, n := range sc.Conditions {
			if n.Opcode == scriptCheckVIP && n.Type[0] == scriptUnitParam && n.Value[0] == value {
				return false, wordErr("editor.err.protected", value)
			}
		}
		id, err := m.NextScriptID(mapedit.KindCondition)
		if err != nil {
			return false, err
		}
		rec, err := mapedit.NewScriptNode("Protect unit", scriptCheckVIP, id, mapedit.ScriptParam{Type: scriptUnitParam, Value: value})
		if err != nil {
			return false, err
		}
		_, err = m.Place(mapedit.KindCondition, rec)
		return err == nil, err
	})
}

// TriggerPlaces are the cells the condition pairs of a trigger not yet written
// name: the areas mapload.ScriptAreas finds for a script of those pairs alone.
func (s *mapInspectionEdits) TriggerPlaces(pairs []ui.WizardPair) []image.Rectangle {
	view, err := s.model.Map()
	if err != nil {
		return nil
	}
	sc, err := view.Script()
	if err != nil {
		return nil
	}
	var trial alm.Script
	put := func(n ui.WizardNode) uint32 {
		node := alm.ScriptNode{Opcode: n.Opcode, Type: n.Types, Value: n.Values}
		if n.Keep {
			i := nodeIndex(sc.Conditions, n.ID)
			if i < 0 {
				return 0
			}
			node = sc.Conditions[i]
		}
		node.ID = uint32(len(trial.Conditions) + 1)
		trial.Conditions = append(trial.Conditions, node)
		return node.ID
	}
	for _, p := range pairs {
		if p.Hero == "" {
			left, right := put(p.Left), put(p.Right)
			trial.Triggers = append(trial.Triggers, alm.ScriptTrigger{Left: []uint32{left}, Right: []uint32{right}, Cmp: []uint32{p.Cmp}})
		}
	}
	areas, _ := mapload.ScriptAreas(view, trial, s.model.Profile().Ops, s.placementTable())
	var out []image.Rectangle
	for _, a := range areas {
		out = append(out, a.Rect)
	}
	return out
}

// structureStartsStanding refuses a structure the game builds with no health:
// its health check would hold at the first pass and win the mission at once.
func structureStartsStanding(m *alm.Map, t *mapload.Table, index int) error {
	built := mapload.Structures(m, t)
	if index < 0 || index >= len(built) {
		return fmt.Errorf("no structure %d", index)
	}
	if int16(built[index].Field42) <= 0 {
		return wordErr("editor.err.structnohealth", index)
	}
	return nil
}

// errChecksFull refuses a check beyond the profile's register file, a limit
// the extended record lifts: there each check owns a result of its own.
func errChecksFull(limits scriptprofile.Profile) error {
	return lifted(&mapedit.ScriptLimitError{Limit: mapedit.LimitChecks, Max: int64(limits.Checks()), Got: int64(limits.Checks())},
		"editor.wizard.checksfull", limits.Checks())
}

// SetDropCell moves the map's drop cell to cell as one edit, or adds a drop
// action when the map has none (MISSION-DROP-002).
func (s *mapInspectionEdits) SetDropCell(cell image.Point) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if !s.Offers(reflect.TypeFor[ui.InspectionDropZones]()) {
		return nil, s.refuse()
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		if err := s.admitCell(m, cell, wordRef("editor.cell.drop"), ringDrop, admitAdd); err != nil {
			return false, err
		}
		view, err := m.Map()
		if err != nil {
			return false, err
		}
		if cells := mapload.DropCells(view); len(cells) > 0 && cells[0] == (mapload.Cell{X: int32(cell.X), Y: int32(cell.Y)}) {
			return false, nil
		}
		err = m.SetDropCell(uint32(cell.X), uint32(cell.Y))
		return err == nil, err
	})
}
