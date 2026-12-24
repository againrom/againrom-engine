package ui

import (
	"fmt"
	"image"
)

func (e *MapEditor) script() (InspectionScript, bool) {
	if !e.editable() {
		return nil, false
	}
	s, ok := Seam[InspectionScript](e.doc.Edits)
	return s, ok
}

// scriptKey handles D, which arms the drop cell on the next clicked cell, and
// G, which opens the script panel or closes it.
func (e *MapEditor) scriptKey(key string) {
	s, ok := e.script()
	if !ok || e.catalog {
		return
	}
	if key == "drop" {
		if e.pick == pickDrop {
			e.leave(leavePick)
			return
		}
		e.leave(leaveDrag | leaveReport)
		e.armPick(pickDrop)
		e.dropSel = 0
		if len(e.doc.Drops) == 1 {
			e.dropSel = 1
		}
		return
	}
	if len(e.report.goals) > 0 {
		e.leave(leaveDrag | leaveReport)
		return
	}
	e.leave(leaveDrag | leavePick | leavePrompt)
	e.openGoals(s, 0)
}

func (e *MapEditor) openGoals(s InspectionScript, sel int, follow ...bool) {
	goals := s.Goals()
	if drops, ok := s.(interface{ DropGoals() []InspectionGoal }); ok {
		goals = append(goals, drops.DropGoals()...)
	}
	rows := make([]InspectionFinding, len(goals))
	for i, g := range goals {
		rows[i] = InspectionFinding{Rule: g.Arm, Kind: g.Kind, Index: g.Index, Cell: g.Cell, HasCell: g.HasCell, Text: g.Text}
	}
	e.openReport(rows, fmt.Sprintf(e.word("editor.arms.count"), len(goals)), goals)
	if len(goals) > 0 && (len(follow) == 0 || follow[0]) {
		e.selectFinding(max(0, min(sel, len(goals)-1)))
	}
}

// goalLabel is a script arm as one list row.
func goalLabel(g InspectionGoal) string { return g.Arm + ": " + g.Text }

func (e *MapEditor) goalText(g InspectionGoal) string {
	arm := map[string]string{"Win": e.word("editor.arms.Win"), "Lose": e.word("editor.arms.Lose"), "Protect": e.word("editor.arms.Protect")}[g.Arm]
	if g.Arm == "Drop" {
		return fmt.Sprintf(e.word("editor.arms.dropcell"), g.Cell.X, g.Cell.Y)
	}
	if g.OpenKind != "" {
		format := e.word("editor.arms.Condition")
		if g.OpenKind == KindTrigger {
			format = e.word("editor.arms.Trigger")
		}
		label := fmt.Sprintf(format, g.OpenIndex+1)
		if g.OpenKind == KindTrigger && e.doc.Script != nil && g.OpenIndex < len(e.doc.Script.Triggers) {
			label += "  " + e.doc.Script.Triggers[g.OpenIndex].Name
		}
		if g.HasCell {
			label += fmt.Sprintf(e.word("editor.arms.at"), g.Cell.X, g.Cell.Y)
		}
		return arm + ": " + label
	}
	key := map[string]string{
		"add: the death of a unit wins":                       e.word("editor.arms.add.winunit"),
		"add: a group wiped out wins":                         e.word("editor.arms.add.wingroup"),
		"add: a structure destroyed wins":                     e.word("editor.arms.add.winstructure"),
		"add: the death of a party unit loses":                e.word("editor.arms.add.loseunit"),
		"add: the death of a unit loses":                      e.word("editor.arms.add.loseunitany"),
		"add a check that loses the mission when a unit dies": e.word("editor.arms.add.protect"),
	}[g.Text]
	if key != "" {
		return arm + ": " + key
	}
	return goalLabel(g)
}

func (e *MapEditor) goalButton(l popupLayout, row int) image.Rectangle {
	top, count := e.model.Visible()
	if row < top || row >= top+count || e.goalRecord(row) < 0 {
		return image.Rectangle{}
	}
	r := l.List.Row(row - top)
	return image.Rect(l.Aside.Min.X, r.Min.Y, l.Aside.Max.X, r.Max.Y)
}

func (e *MapEditor) drawGoalLinks(pic *image.RGBA, s popupSpec) {
	if e.listKind() != "report" || len(e.report.goals) == 0 {
		return
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	for row := range e.report.goals {
		if r := e.goalButton(l, row); !r.Empty() {
			drawPushButton(pic, e.bodyFont(), pushButton{Press: &e.buttonPress, Rect: r, Label: e.word("editor.button.open"), Literal: true,
				LabelRaise: labelRaise(e.bodyFont()), Hover: pointerIn(e.pointer, e.pointerOK, r)})
		}
	}
}

// goalPress opens the arm or drop row whose Open button p lies on.
func (e *MapEditor) goalPress(p image.Point) bool {
	for row := range e.report.goals {
		if r, ok := e.controlGoalOpenRect(row); ok && p.In(r) {
			e.openGoal(row)
			return true
		}
	}
	return false
}

// controlGoalOpenRect is the visible arm or drop row's Open button.
func (e *MapEditor) controlGoalOpenRect(row int) (image.Rectangle, bool) {
	if e.listKind() != "report" || len(e.report.goals) == 0 {
		return image.Rectangle{}, false
	}
	s, _ := e.listSpec()
	r := e.goalButton(layoutPopup(s, e.font, e.bodyFont()), row)
	return r, !r.Empty()
}

func (e *MapEditor) goalRecord(row int) int {
	if row < 0 || row >= len(e.report.goals) {
		return -1
	}
	g := e.report.goals[row]
	for i, r := range e.doc.Records {
		if g.OpenKind != "" && r.Kind == g.OpenKind && r.Index == g.OpenIndex {
			return i
		}
	}
	return -1
}

func (e *MapEditor) openGoal(row int) {
	record := e.goalRecord(row)
	if record < 0 {
		return
	}
	record, ok := e.draftBeforeRecord(record)
	if !ok {
		return
	}
	if row != e.report.sel || len(e.objectBack) > 0 {
		e.selectFinding(row)
	}
	p := e.objectPlace()
	p.goals, p.goalRow, p.hidden = true, row, e.objectHidden
	e.listSpec()
	p.listTop, _ = e.model.Visible()
	e.openObjectRecord(record, false)
	if len(e.objectBack) > 0 {
		e.objectBack[len(e.objectBack)-1] = p
	}
}

// armGoal arms the pick of the selected script arm's target.
func (e *MapEditor) armGoal() {
	if len(e.report.goals) == 0 || e.report.sel >= len(e.report.goals) {
		return
	}
	if e.report.goals[e.report.sel].Pick == "" {
		e.openGoal(e.report.sel)
		return
	}
	e.armPick(pickGoal)
}

// goalAt gives the selected script arm the unit or structure under p as its
// target, then shows the panel again with the arm still selected.
func (e *MapEditor) goalAt(p image.Point) {
	s, ok := e.script()
	if !ok || e.report.sel >= len(e.report.goals) {
		return
	}
	sel := e.report.sel
	g := e.report.goals[sel]
	for _, id := range e.hitsAt(p) {
		r := e.doc.Records[id]
		if r.Kind != g.Pick {
			continue
		}
		if ch, err := e.commandSetGoalTarget(goalTarget{Goal: sel, Target: RecordRef{Kind: r.Kind, Index: r.Index}}); err != nil {
			e.message = err.Error()
		} else if ch.doc != nil {
			e.openGoals(s, sel)
		}
		return
	}
	if g.Pick == KindStructure {
		e.message = e.plainWord("editor.goal.clickstructure")
		return
	}
	e.message = e.plainWord("editor.goal.clickunit")
}

// dropMarkers are the cells the script drops the party on.
func (e *MapEditor) dropMarkers() []image.Point {
	if e.doc == nil {
		return nil
	}
	return e.doc.Drops
}
