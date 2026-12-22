package ui

import (
	"slices"
	"testing"

	"againrom/pkg/scriptprofile"
)

// secondCatalog is the second game's catalog as the host builds it from the
// operation rows: each offered row, its group commands and its slots.
func secondCatalog() InspectionScriptCatalog {
	family := func(condition bool) []InspectionScriptOperation {
		var out []InspectionScriptOperation
		for _, op := range scriptprofile.OpRows(scriptprofile.OpsSecond, condition) {
			if op.Offered {
				out = append(out, InspectionScriptOperation{Opcode: op.ID, Named: op.Decoded})
			}
		}
		return out
	}
	group, _ := scriptprofile.GroupRow(scriptprofile.OpsSecond)
	return InspectionScriptCatalog{Checks: family(true), Actions: family(false), GroupCommands: group.Values(),
		Signature: func(condition bool, opcode, command uint32) ([10]InspectionScriptSlot, bool) {
			var out [10]InspectionScriptSlot
			op, ok := scriptprofile.OpRow(scriptprofile.OpsSecond, condition, opcode)
			if !ok {
				return out, false
			}
			slots, ok := op.Slots(command)
			for s, slot := range slots {
				out[s] = InspectionScriptSlot{Type: slot.Type, Role: slot.Role}
			}
			return out, ok
		}}
}

// On a second-game map the trigger wizard offers a ready row for each
// operation row whose slots and effect a claim reads: check 2 with a box,
// check 21 with a structure, action 6 under every group command, actions 21
// and 24, and the landing point action 65538. Action 25, whose terrain effect
// is unread, and the compiler parameter are not offered. A stored action the
// rows read shows as its row, a new row is added, not refused, and Apply
// writes it as the second game's operation with its slots.
func TestSecondGameTriggerWizardOffersTheOperationRows(t *testing.T) {
	e, host := wizardChoiceEditor(t)
	e.Layout(1920, 1080)
	e.doc.Script.Limits = scriptprofile.Second
	e.doc.Script.Catalog = secondCatalog()
	v, ok := e.scriptPopup()
	if !ok || v.trigger == nil {
		t.Fatal("no trigger popup")
	}
	e.loadWizard(v)
	items := func(condition bool) map[uint32]wizItem {
		out := map[uint32]wizItem{}
		for _, it := range e.wizItems(condition) {
			if !it.variant {
				out[it.opcode] = it
			}
		}
		return out
	}
	checks, actions := items(true), items(false)
	for _, id := range []uint32{2, 21} {
		if _, ok := checks[id]; !ok {
			t.Errorf("no ready row for check %d", id)
		}
	}
	for _, id := range []uint32{6, 21, 24, 25} {
		if _, ok := actions[id]; !ok {
			t.Errorf("no ready row for action %d", id)
		}
	}
	if it, ok := actions[0x10002]; !ok || it.labelWord != "editor.wizard.a.drop" || it.subject != subjectMission {
		t.Errorf("the landing point row is %+v", it)
	}
	if p := checks[2].params; len(p) < 2 || p[1].kind != wpBox || checks[21].params[0].kind != wpStructure {
		t.Errorf("check 2 parameters %+v, check 21 %+v", p, checks[21].params)
	}
	row, _ := scriptprofile.GroupRow(scriptprofile.OpsSecond)
	for _, c := range e.doc.Script.Catalog.GroupCommands {
		if e.commandItem(false, slices.IndexFunc(e.wizItems(false), func(it wizItem) bool { return it.opcode == row.ID }), c) < 0 {
			t.Errorf("group command %d has no ready row", c)
		}
	}
	w := e.obj.wiz
	if r := w.rows; len(r) != 4 || r[2].item < 0 || e.wizItems(false)[r[2].item].labelWord != "editor.wizard.a.win" || r[3].item != -1 {
		t.Fatalf("the stored rows read %+v", r)
	}
	e.wizardRowButton(actAddAct, 0, false)
	if e.obj.note != "" || len(w.rows) != 5 {
		t.Fatalf("a new action row: note %q, %d rows", e.obj.note, len(w.rows))
	}
	cast := slices.IndexFunc(e.wizItems(false), func(it wizItem) bool { return it.opcode == 24 })
	wizardChoose(t, e, "a2.item", int64(cast))
	e.obj.open = -1
	e.applyWizard(v)
	if len(host.plans) != 1 {
		t.Fatalf("%d writes, note %q", len(host.plans), e.obj.note)
	}
	p := host.plans[0]
	if len(p.Actions) != 3 || !p.Actions[0].Keep || !p.Actions[1].Keep {
		t.Fatalf("the write is %+v", p)
	}
	if n := p.Actions[2]; n.Keep || n.Opcode != 24 || n.Types != [10]uint32{5, 6, 4, 1, 1} || n.Values != [10]uint32{32, 32, 10001, 1, 1} {
		t.Fatalf("the new action is written as %+v", n)
	}
}

// The second game's wizard offers the common checks as the first game's rows:
// a group's member count, a unit in a rectangle, a unit's health, a unit
// alive or dead, the distances, the ground sack, the bag, the loss check, the
// variables and the constant (R2-ENGINE-1696, R2-ENGINE-1730, R2-ENGINE-2916,
// R2-ENGINE-4150, R2-ENGINE-4152). The health row written is check 4 on the
// unit with selector 6.
func TestSecondGameTriggerWizardOffersTheCommonCheckRows(t *testing.T) {
	e, host := wizardChoiceEditor(t)
	e.Layout(1920, 1080)
	e.doc.Script.Limits = scriptprofile.Second
	e.doc.Script.Catalog = secondCatalog()
	v, ok := e.scriptPopup()
	if !ok || v.trigger == nil {
		t.Fatal("no trigger popup")
	}
	e.loadWizard(v)
	items := e.wizItems(true)
	row := func(op uint32, word string) int {
		return slices.IndexFunc(items, func(it wizItem) bool { return it.opcode == op && it.labelWord == word })
	}
	for _, r := range []struct {
		op   uint32
		word string
	}{{1, "editor.wizard.c2.groupcount"}, {2, "editor.wizard.c2.unitarea"}, {4, "editor.wizard.c.health"},
		{5, "editor.wizard.c.unitdead"}, {5, "editor.wizard.c.unitalive"}, {8, "editor.wizard.c2.playercount"},
		{3, "editor.wizard.c.unitnear"}, {6, "editor.wizard.c.unitnearunit"}, {7, "editor.wizard.c.unitcell"}, {14, "editor.wizard.c.sacklies"},
		{15, "editor.wizard.c.playernear"}, {17, "editor.wizard.c.lacksitem"}, {18, "editor.wizard.c.losetwo"}, {19, "editor.wizard.c.variables"},
		{scriptConstantOp, "editor.wizard.c.always"}} {
		if row(r.op, r.word) < 0 {
			t.Errorf("no ready row %s of check %d", r.word, r.op)
		}
	}
	health := row(4, "editor.wizard.c.health")
	e.wizardRowButton(actAddPair, 0, false)
	n := 0
	for e.WizardField("c"+string(rune('0'+n+1))+".item") >= 0 {
		n++
	}
	wizardChoose(t, e, "c"+string(rune('0'+n))+".item", int64(health))
	e.obj.open = -1
	e.applyWizard(v)
	if len(host.plans) != 1 {
		t.Fatalf("%d writes, note %q", len(host.plans), e.obj.note)
	}
	p := host.plans[0].Pairs
	if l := p[len(p)-1].Left; l.Keep || l.Opcode != 4 || l.Types[1] != scriptInt || l.Values[1] != 6 {
		t.Fatalf("the health check is written as %+v", p[len(p)-1])
	}
}
