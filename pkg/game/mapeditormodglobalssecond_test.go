package game

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// secondGlobalsHost is the editor of the second game's fixture map in a mod
// that declares global 4.
func secondGlobalsHost(t *testing.T) (*ui.InspectionDocument, *mapInspectionEdits) {
	t.Helper()
	dir := writeEditorMod(t, t.TempDir(), "")
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data", "globals.toml"), []byte("[[global]]\nid = 4\nname = \"goblins_driven\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	x := secondTestInspector(t)
	x.mod = &editorMod{dir: dir, id: "ambush"}
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	return d, d.Edits.(*mapInspectionEdits)
}

// On a map of the second game the editor model offers the mod's globals as
// it does on a first-game map: the Globals page is a page of the second
// game's workspace and the script's parameter choices list each declared
// global and the choice that makes a new one; outside a mod there is none.
func TestSecondGameEditorOffersTheGlobalsOfItsMod(t *testing.T) {
	d, host := secondGlobalsHost(t)
	if !editRows[alm.SecondFormat].offersScope(ui.ModGlobalsScope) {
		t.Fatal("the second game's workspace has no Globals page")
	}
	got := d.Script.Targets[ui.ScriptGlobalParameter]
	if len(got) != 2 || got[0].Value != 4 || got[0].Name != "goblins_driven" || got[1].NewChoice != ui.NewGlobalChoice {
		t.Fatalf("the second-game map's global choices %+v", got)
	}
	// A placed unit has a Name line; its name goes to the mission's units page
	// and is read back from it.
	if _, err := host.SetFields(ui.KindUnit, 0, []ui.InspectionFieldValue{{Key: placedNameField, Text: true, TextValue: "Bjorn"}}); err != nil {
		t.Fatal(err)
	}
	number, numberErr := placedNumber(host.model, namedUnit, 0)
	if numberErr != nil {
		t.Fatal(numberErr)
	}
	if page := string(host.workspace.Pages[unitNamesPage]); !strings.Contains(page, "=Bjorn") || host.ownNames(namedUnit)[number] != "Bjorn" ||
		host.nameField(namedUnit, 0, "").TextValue != "Bjorn" {
		t.Fatalf("the units page of a second-game map is %q, names %v", page, host.ownNames(namedUnit))
	}
	if !slices.ContainsFunc(unitWindow(host), func(f ui.InspectionField) bool { return f.Key == placedNameField }) {
		t.Fatal("the unit window of a second-game map has no Name line")
	}
	if len(host.WorkspaceFields(ui.ModGlobalsScope)) == 0 {
		t.Fatal("the Globals page of a second-game map lists nothing")
	}
	d, err := secondTestInspector(t).inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Script.Targets[ui.ScriptGlobalParameter]) != 0 {
		t.Fatalf("outside a mod the second-game map offers %+v", d.Script.Targets[ui.ScriptGlobalParameter])
	}
}

// A reply of a dialogue on a second-game map writes an action that adds to
// a global: the dialogues of the second game's workspace are offered, the
// reply's node is written as the second game's operation, and the file
// reads back with the node kept.
func TestSecondGameDialogueReplyWritesAGlobalAction(t *testing.T) {
	_, host := secondGlobalsHost(t)
	if !editRows[alm.SecondFormat].offersScope(ui.ModDialoguesScope) || !host.Offers(reflectTypeDialogues) {
		t.Fatal("the second game's editor offers no dialogues")
	}
	if _, err := host.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	op, _ := scriptprofile.OpRow(scriptprofile.OpsSecond, false, scriptprofile.AddGlobalOp)
	slots, _ := op.Slots(0)
	var types, values [10]uint32
	types[0], types[1] = slots[0].Type, slots[1].Type
	values[0], values[1] = 4, 3
	reply := ui.DialogueReplyData{Text: map[string]string{"en": "Agreed"},
		Actions: []ui.WizardNode{{Opcode: scriptprofile.AddGlobalOp, Types: types, Values: values}}}
	data := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Name: "ask", Text: map[string]string{"en": "Will you help?"}, Replies: []ui.DialogueReplyData{reply}}}}
	if _, err := host.WriteDialogue("ask", data); err != nil {
		t.Fatalf("the reply's global action is refused: %v", err)
	}
	sc, _ := secondAuthorScript(t, host)
	if !slices.ContainsFunc(sc.Actions, func(a alm.ScriptNode) bool {
		return a.Opcode == scriptprofile.AddGlobalOp && a.Value[0] == 4 && a.Value[1] == 3
	}) {
		t.Fatalf("the map holds no action adding 3 to global 4: %+v", sc.Actions)
	}
	read, err := host.ReadDialogue("ask")
	if err != nil || len(read.Nodes) != 1 || len(read.Nodes[0].Replies) != 1 || len(read.Nodes[0].Replies[0].Actions) != 1 {
		t.Fatalf("the dialogue reads back %+v, %v", read, err)
	}
}

var reflectTypeDialogues = reflect.TypeFor[ui.InspectionDialogues]()

func unitWindow(host *mapInspectionEdits) []ui.InspectionField {
	fields, _ := host.model.Fields(mapedit.KindUnit, 0)
	return host.unitFields(0, fields)
}
