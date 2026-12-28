package game

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// globalNodeAt is one node of a map: its array and index.
type globalNodeAt struct {
	k mapedit.Kind
	i int
}

// The mill fixture's nodes that name mill_coins, global 2: the mill's
// check 2 and actions 2 and 4, the yard's check 2 and action 1.
var (
	millCoinNodes = []globalNodeAt{{mapedit.KindCondition, 2}, {mapedit.KindAction, 2}, {mapedit.KindAction, 4}}
	yardCoinNodes = []globalNodeAt{{mapedit.KindCondition, 2}, {mapedit.KindAction, 1}}
)

// withNodeValue is map b with v in each node's first slot, by the model.
func withNodeValue(t *testing.T, b []byte, v int64, at []globalNodeAt) []byte {
	t.Helper()
	m, err := mapedit.New(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range at {
		if err := m.SetFields(n.k, n.i, mapedit.FieldSet{Key: "value0", Value: v}); err != nil {
			t.Fatal(err)
		}
	}
	return m.Bytes()
}

const millCoinMaps = `[{"map":"maps/mill.almx","nodes":3,"open":true},{"map":"maps/yard.almx","nodes":2,"open":false}]`

// mill_coins moves from 2 to 7 on the page, the open mill and the yard
// draft, nothing else changing, as one undo step; Save writes it.
func TestRenumberGlobalMovesThePageRowAndTheNodesOfEveryMap(t *testing.T) {
	e, _, own := globalsMillEditor(t, "")
	if err := modMapsOpen(t, e, 1); err != nil {
		t.Fatal(err)
	}
	s := formHost(e)
	_, must := editorMCP(t, e)
	yard := []byte(tree(t, own)["maps/yard.almx"])
	mill, image, steps, rows := s.model.Bytes(), workspaceBytes(s.workspace), len(s.undoWorkspace), heldGlobals(t, s)
	report := commandReport(t, must("renumber", map[string]any{"kind": "global", "from": 2, "to": 7}))
	maps, _ := json.Marshal(report["maps"])
	if string(maps) != millCoinMaps || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("renumber answers %v in %d steps", report, len(s.undoWorkspace)-steps)
	}
	want := slices.Clone(rows)
	want[1].ID = 7
	if got := heldGlobals(t, s); !reflect.DeepEqual(bareGlobals(got), bareGlobals(want)) {
		t.Fatalf("the page holds %+v, want %+v", got, want)
	}
	movedYard := withNodeValue(t, yard, 7, yardCoinNodes)
	if !bytes.Equal(s.model.Bytes(), withNodeValue(t, mill, 7, millCoinNodes)) || !bytes.Equal(s.workspace.Project.Files["maps/yard.almx"], movedYard) {
		t.Fatal("a map's nodes did not move, or another byte changed")
	}
	must("undo", map[string]any{})
	if !bytes.Equal(s.model.Bytes(), mill) || !bytes.Equal(workspaceBytes(s.workspace), image) {
		t.Fatal("one undo leaves part of the move")
	}
	must("renumber", map[string]any{"kind": "global", "from": 2, "to": 7})
	saveMod(t, e)
	saved := tree(t, own)
	if saved["maps/yard.almx"] != string(movedYard) || !strings.Contains(saved[mod.GlobalsFile], "id = 7\nname = \"mill_coins\"") {
		t.Fatalf("the save holds the globals file %q and a yard that differs from the moved one", saved[mod.GlobalsFile])
	}
}

// A taken number names its holder, one out of range the range; a dry call
// lists the row and the maps. None changes anything.
func TestRenumberGlobalRefusesATakenNumberAndDryChangesNothing(t *testing.T) {
	e, _, _ := globalsMillEditor(t, "")
	if err := modMapsOpen(t, e, 1); err != nil {
		t.Fatal(err)
	}
	s := formHost(e)
	tool, must := editorMCP(t, e)
	mill, image, steps := s.model.Bytes(), workspaceBytes(s.workspace), len(s.undoWorkspace)
	unchanged := func(what string) {
		t.Helper()
		if !bytes.Equal(s.model.Bytes(), mill) || !bytes.Equal(workspaceBytes(s.workspace), image) || len(s.undoWorkspace) != steps {
			t.Fatalf("%s changed the mod or the map", what)
		}
	}
	for _, c := range []struct {
		from, to int
		says     string
	}{{2, 1, "goblins_driven holds it"}, {2, 1025, "from 1 to 1024"}, {9, 8, "declares no global 9"}} {
		msg := toolError(t, tool("renumber", map[string]any{"kind": "global", "from": c.from, "to": c.to}))
		if !strings.Contains(msg, c.says) {
			t.Fatalf("renumber %d to %d is refused with %q, want %q", c.from, c.to, msg, c.says)
		}
		unchanged(msg)
	}
	report := commandReport(t, must("renumber", map[string]any{"kind": "global", "from": 2, "to": 7, "dry": true}))
	maps, _ := json.Marshal(report["maps"])
	row, _ := report["row"].(map[string]any)
	if string(maps) != millCoinMaps || row["name"] != "mill_coins" || row["id"] != float64(2) || report["dry"] != true {
		t.Fatalf("the dry call answers %v", report)
	}
	unchanged("the dry call")
}

// A global node whose first slot is no plain number refuses the call,
// naming the map and the node.
func TestRenumberGlobalRefusesANodeItCannotRead(t *testing.T) {
	e, _, _ := globalsMillEditor(t, "")
	if err := modMapsOpen(t, e, 1); err != nil {
		t.Fatal(err)
	}
	s := formHost(e)
	if _, err := s.SetField(ui.KindAction, 4, "type0", 2); err != nil {
		t.Fatal(err)
	}
	tool, _ := editorMCP(t, e)
	mill, image, steps := s.model.Bytes(), workspaceBytes(s.workspace), len(s.undoWorkspace)
	msg := toolError(t, tool("renumber", map[string]any{"kind": "global", "from": 2, "to": 7}))
	if !strings.Contains(msg, "maps/mill.almx action 4") {
		t.Fatalf("the call is refused with %q, want the map and the node", msg)
	}
	if !bytes.Equal(s.model.Bytes(), mill) || !bytes.Equal(workspaceBytes(s.workspace), image) || len(s.undoWorkspace) != steps {
		t.Fatal("the refused call changed the mod or the map")
	}
}

// A game saved before the renumber loads the global at its default value:
// the reply of a real and of a dry call says so.
func TestRenumberGlobalReplyNamesWhatAnOldSaveLoses(t *testing.T) {
	e, _, _ := globalsMillEditor(t, "")
	if err := modMapsOpen(t, e, 1); err != nil {
		t.Fatal(err)
	}
	_, must := editorMCP(t, e)
	for _, dry := range []bool{true, false} {
		report := commandReport(t, must("renumber", map[string]any{"kind": "global", "from": 2, "to": 7, "dry": dry}))
		note, _ := report["note"].(string)
		if !strings.Contains(note, "saved before this renumber loads the global at its default value") {
			t.Fatalf("the reply of dry %v carries note %q", dry, note)
		}
	}
}

// A node whose first slot has the X or Y type is read by the game as a plain
// number, so the renumber moves it like an int; a slot of another type is
// refused naming that type.
func TestRenumberGlobalMovesAnXYSlotAndNamesAnyOtherType(t *testing.T) {
	for _, typ := range []int64{5, 6} {
		e, _, _ := globalsMillEditor(t, "")
		if err := modMapsOpen(t, e, 1); err != nil {
			t.Fatal(err)
		}
		s := formHost(e)
		if _, err := s.SetField(ui.KindAction, 4, "type0", typ); err != nil {
			t.Fatal(err)
		}
		_, must := editorMCP(t, e)
		mill := s.model.Bytes()
		report := commandReport(t, must("renumber", map[string]any{"kind": "global", "from": 2, "to": 7}))
		maps, _ := json.Marshal(report["maps"])
		if string(maps) != millCoinMaps || !bytes.Equal(s.model.Bytes(), withNodeValue(t, mill, 7, millCoinNodes)) {
			t.Fatalf("slot type %d: the node did not move: %v", typ, report)
		}
	}
	e, _, _ := globalsMillEditor(t, "")
	if err := modMapsOpen(t, e, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := formHost(e).SetField(ui.KindAction, 4, "type0", 2); err != nil {
		t.Fatal(err)
	}
	tool, _ := editorMCP(t, e)
	msg := toolError(t, tool("renumber", map[string]any{"kind": "global", "from": 2, "to": 7}))
	if !strings.Contains(msg, "slot type 2") {
		t.Fatalf("the call is refused with %q, want the slot type", msg)
	}
}

// A map naming the global in another tab refuses the call, naming the map.
func TestRenumberGlobalRefusesAMapOpenInAnotherTab(t *testing.T) {
	e, _, _ := globalsMillEditor(t, "")
	for _, n := range []int{1, 2} {
		if err := modMapsOpen(t, e, n); err != nil {
			t.Fatal(err)
		}
	}
	s := formHost(e)
	tool, _ := editorMCP(t, e)
	if e.OpenMapCount() != 2 || s.ownMap() != "maps/yard.almx" {
		t.Fatalf("%d maps open, the yard shown: %q", e.OpenMapCount(), s.ownMap())
	}
	image, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	msg := toolError(t, tool("renumber", map[string]any{"kind": "global", "from": 2, "to": 7}))
	if !strings.Contains(msg, "maps/mill.almx names global 2 and is open in another tab") || !bytes.Equal(workspaceBytes(s.workspace), image) || len(s.undoWorkspace) != steps {
		t.Fatalf("the call is refused with %q or changed the mod", msg)
	}
}

// A hand-out whose condition names the global moves with it.
func TestRenumberGlobalMovesTheHandoutCondition(t *testing.T) {
	first := string(synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "first", Type7Payload: make([]byte, 12)}))
	towns := "[[shop]]\ntown = 1\nchapter = 30\nmission = 32\nwhen = [{ global = 3, cmp = 4, value = 2 }]\n"
	fameTalk := "# fame talk\n[[node]]\nid = 1\nen = \"Need 3\" # global 3\n\n[[reply]]\nen = \"Go\"\nwhen = [\n  # check fame\n  { global = 3, value = 3, cmp = 4 },\n]\nset = [{ value = 3, global = 3 }]\n"
	plainTalk := "# plain talk\n[[node]]\nid = 1\nen = \"Hello\"\n\n[[reply]]\nen = \"Bye\"\n"
	e, s, _ := handoutEditFixture(t, "english", towns, append(slices.Clone(fameFiles),
		[2]string{"maps/first.alm", first},
		[2]string{mod.ModDialogs + "/fame.toml", fameTalk},
		[2]string{mod.ModDialogs + "/plain.toml", plainTalk})...)
	if _, err := s.SetWorkspaceField("handout", "select", rowPick(town.OfferKey{Table: town.SchoolTable, Town: 1, Chapter: 30, Topic: 32})); err != nil {
		t.Fatal(err)
	}
	pickGlobalCondition(t, s)
	_, must := editorMCP(t, e)
	report := commandReport(t, must("renumber", map[string]any{"kind": "global", "from": 3, "to": 9}))
	s = formHost(e)
	i := slices.IndexFunc(s.workspace.Project.Towns, func(r mod.OfferRecord) bool { return r.Table == town.SchoolTable })
	if offers, _ := report["offers"].([]any); len(offers) != 3 || i < 0 || s.workspace.Project.Towns[i].Row.Global().ID != 9 {
		t.Fatalf("renumber answers %v and leaves the hand-out rows %+v", report, s.workspace.Project.Towns)
	}
	wantTalk := strings.ReplaceAll(fameTalk, "global = 3", "global = 9")
	if got := string(s.workspace.Project.Files[mod.ModDialogs+"/fame.toml"]); got != wantTalk {
		t.Fatalf("fame talk:\n%s\nwant:\n%s", got, wantTalk)
	}
	if _, drafted := s.workspace.Project.Files[mod.ModDialogs+"/plain.toml"]; drafted {
		t.Fatalf("untouched talk was drafted")
	}
	// The row that states its global in when moves too, and no row is left
	// at the old number for the check to refuse.
	held := heldGlobals(t, s)
	rules := offerRules{declares: func(_ string, n int32) bool {
		return slices.ContainsFunc(held, func(g mod.Global) bool { return g.ID == n })
	}}
	stated := 0
	for _, r := range s.workspace.Project.Towns {
		for _, c := range r.Row.Globals() {
			stated++
			if c.Global.ID != 9 {
				t.Fatalf("row %v keeps global %d", r.Key(), c.Global.ID)
			}
		}
		if err := rules.check(r.Row, r.Table); err != nil {
			t.Fatalf("row %v fails the check after the renumber: %v", r.Key(), err)
		}
	}
	if stated != 2 {
		t.Fatalf("%d global conditions after the renumber, want 2", stated)
	}
	if got := heldGlobals(t, s); len(got) != 1 || got[0].ID != 9 || got[0].Name != "fame" {
		t.Fatalf("the page holds %+v", got)
	}
}
