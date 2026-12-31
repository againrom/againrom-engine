package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/editormcp"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// modMissionsRead is the read's answer.
func modMissionsRead(t *testing.T, must func(string, any) editormcp.Result) map[string]any {
	t.Helper()
	var out map[string]any
	r := must("read", map[string]any{"at": "mod/missions"})
	if len(r.Content) == 0 || json.Unmarshal([]byte(r.Content[0].Text), &out) != nil {
		t.Fatalf("the read answers %+v", r)
	}
	return out
}

// readRow is the mission row of key in a read answer.
func readRow(t *testing.T, read map[string]any, key string) map[string]any {
	t.Helper()
	for _, r := range read["missions"].([]any) {
		if row := r.(map[string]any); row["key"] == key {
			return row
		}
	}
	t.Fatalf("the read lists no mission %s: %v", key, read["missions"])
	return nil
}

// readGraphLines is the graph of a read answer in graphLines' words.
func readGraphLines(t *testing.T, read map[string]any) []string {
	t.Helper()
	g, ok := read["graph"].(map[string]any)
	if !ok {
		t.Fatalf("the read gives no graph: %v", read)
	}
	nodes := g["nodes"].([]any)
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	label := func(i int) string {
		n := nodes[i].(map[string]any)
		switch n["kind"] {
		case "start":
			return "start"
		case "town":
			return fmt.Sprintf("town %d", num(n["number"]))
		case "mission":
			return fmt.Sprintf("mission %d", num(n["number"]))
		}
		switch n["place"] {
		case "shop":
			return fmt.Sprintf("shop row %d", num(n["row"]))
		case "school":
			return fmt.Sprintf("school row %d", num(n["row"]))
		}
		return fmt.Sprintf("inn %d", num(n["number"]))
	}
	var out []string
	for i, v := range nodes {
		n := v.(map[string]any)
		if num(n["node"]) != i {
			t.Fatalf("node %d is numbered %v", i, n["node"])
		}
		line := fmt.Sprintf("%s at %d,%d", label(i), num(n["column"]), num(n["row"]))
		if n["empty"] == true {
			line += " empty"
		}
		marks, _ := n["marks"].([]any)
		for _, m := range marks {
			line += fmt.Sprintf(" %v", m)
		}
		if region, ok := n["region"].([]any); ok {
			held := make([]string, len(region))
			for k, h := range region {
				held[k] = label(num(h))
			}
			line += " holds " + strings.Join(held, ", ")
		}
		out = append(out, line)
	}
	for _, v := range g["edges"].([]any) {
		edge := v.(map[string]any)
		line := label(num(edge["from"])) + " > " + label(num(edge["to"]))
		if edge["marked"] == true {
			line += " (mod)"
		}
		out = append(out, line)
	}
	return out
}

// pageLinesWithoutHeroes is graphLines of page without the heroes an edge
// holds for, which the read names in words.
func pageLinesWithoutHeroes(page ui.CampaignGraphPage) []string {
	for i := range page.Edges {
		page.Edges[i].Heroes = 0
	}
	return graphLines(page)
}

// The read gives the open mod's rows with their route and the graph the
// Graph page draws: every node and edge of the page's own reader, the picks
// of its towns and hand-outs, and a guest at its place.
func TestModMissionsGivesTheRowsAndTheGraphThePageDraws(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	_, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20})
	read := modMissionsRead(t, must)
	if first := readRow(t, read, "first"); first["kind"] != "campaign" || first["number"] != float64(10) || first["landing"] != float64(2) {
		t.Fatalf("the campaign row reads %v", first)
	}
	detour := readRow(t, read, "detour")
	if detour["kind"] != "guest" || detour["after"] != float64(20) || detour["map"] != "maps/detour.alm" || detour["landing"] == nil {
		t.Fatalf("the guest row reads %v", detour)
	}
	page := s.CampaignGraph()
	if got, want := readGraphLines(t, read), pageLinesWithoutHeroes(page); !slices.Equal(got, want) {
		t.Fatalf("the read's graph\n%s\nthe page's\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	nodes := read["graph"].(map[string]any)["nodes"].([]any)
	for i, n := range page.Nodes {
		node := nodes[i].(map[string]any)
		if pick, _ := node["pick"].(string); pick != n.Pick || n.MissionKey != "" && node["key"] != n.MissionKey {
			t.Fatalf("node %d reads %v, the page holds %+v", i, node, n)
		}
	}
	if n, ok := graphMissionOf(s, "detour"); !ok || !n.AddedMark || n.GuestAfter != 20 {
		t.Fatalf("the page shows the guest as %+v", n)
	}
}

func TestGuestMissionsByClassFromDrafts(t *testing.T) {
	f, e, s, dir := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	folder := t.TempDir()
	writeFileAll(t, filepath.Join(folder, "spur.alm"), synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "spur"}))
	must("add", map[string]any{"at": "mod/missions", "folder": folder})
	at := atMission("maps/spur.alm")
	msg := toolError(t, tool("set", map[string]any{"at": at, "fields": map[string]any{"landing": 0}}))
	for _, part := range []string{"maps/spur.alm", "draft", "set", at, "guest", "after"} {
		if !strings.Contains(msg, part) {
			t.Fatalf("draft refusal %q lacks %q", msg, part)
		}
	}
	for _, guest := range []struct{ key, class string }{{"detour", "fighter"}, {"spur", "mage"}} {
		at := atMission("maps/" + guest.key + ".alm")
		args := map[string]any{"at": at, "kind": "guest", "after": 20, "class": guest.class}
		if guest.key == "spur" {
			args["fields"] = []any{map[string]any{"key": "landing", "value": 0}, map[string]any{"key": "gold", "value": 300}}
		}
		steps := len(s.undoWorkspace)
		out := commandReport(t, must("set", args))
		fields, _ := out["changed_fields"].(map[string]any)
		if out["at"] != at || fields["class"] != guest.class || fields["after"] != float64(20) ||
			out["buttons"] != nil || out["fields"] != nil || out["missions"] != nil || out["dirty"] != true ||
			len(s.undoWorkspace) != steps+1 {
			t.Fatalf("guest write at %s gave %v", at, out)
		}
	}
	before := workspaceBytes(s.workspace)
	toolError(t, tool("set", map[string]any{"at": atMission("spur"), "kind": "guest", "after": 20, "class": "fighter"}))
	if !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatal("overlapping classes changed the mod")
	}
	out := commandReport(t, must("set", map[string]any{"at": atMission("detour"), "kind": "guest", "after": 20, "sex": "female"}))
	if !reflect.DeepEqual(out["changed_fields"], map[string]any{"sex": "female"}) || out["warnings"] == nil || out["message"] == nil || out["prompt_open"] != false {
		t.Fatalf("single field edit gave %v", out)
	}
	must("undo", map[string]any{})
	_ = e.Key("escape")
	saveMod(t, e)
	d := reopened(t, f, dir)
	fighter, ok := rowOf(d, "maps/detour.alm")
	mage, found := rowOf(d, "maps/spur.alm")
	if !ok || !found || fighter.Kind != mod.MissionGuest || mage.Kind != mod.MissionGuest ||
		fighter.After != 20 || mage.After != 20 || fighter.Class != "fighter" || fighter.Sex != "" || mage.Class != "mage" || mage.Gold != 300 {
		t.Fatalf("saved guests %+v and %+v", fighter, mage)
	}
	_, other, _, _ := graphEditFixture(t, "")
	_, add := editorMCP(t, other)
	out = commandReport(t, add("add", map[string]any{"at": "mod/missions", "path": "maps/detour.alm", "kind": "guest", "after": 20, "class": "mage"}))
	if out["buttons"] != nil || readRow(t, modMissionsRead(t, add), "detour")["class"] != "mage" {
		t.Fatalf("add guest gave %v", out)
	}
}

// set sets fields of one row, its adjust rows among them, as one
// draft step and one undo step; undo takes them back, and the saved
// missions.toml loads in the game's mod reader as the read showed it.
func TestWriteMissionTwoFieldsIsOneUndoStep(t *testing.T) {
	_, e, s, dir := graphEditFixture(t, "")
	_, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20})
	// A new row plays the main party, whose purse is its own: a guest party
	// takes gold.
	must("set", map[string]any{"at": "mod/missions/detour", "fields": []any{map[string]any{"key": "landing", "value": "0"}}})
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	gold := readRow(t, modMissionsRead(t, must), "detour")["gold"]
	must("set", map[string]any{"at": "mod/missions/detour", "fields": []any{
		map[string]any{"key": "key", "value": "byway"}, map[string]any{"key": "gold", "value": "300"},
		map[string]any{"key": "adjust.0.add", "value": ""}, map[string]any{"key": "adjust.0.body", "value": "+5"},
		map[string]any{"key": "adjust.0.axe", "value": "40"}, map[string]any{"key": "adjust.0.wear", "value": "Wood Staff, Uncommon Dress"}}})
	if len(s.undoWorkspace) != steps+1 {
		t.Fatalf("the fields took %d undo steps", len(s.undoWorkspace)-steps)
	}
	adjust := `[map[axe:40 body:+5 hero:true wear:[Wood Staff Uncommon Dress]]]`
	if row := readRow(t, modMissionsRead(t, must), "byway"); row["gold"] != float64(300) || row["after"] != float64(20) || fmt.Sprint(row["adjust"]) != adjust {
		t.Fatalf("the written row reads %v", row)
	}
	must("undo", map[string]any{})
	if !bytes.Equal(workspaceBytes(s.workspace), before) || readRow(t, modMissionsRead(t, must), "detour")["gold"] != gold {
		t.Fatal("one undo did not take both fields back")
	}
	must("undo", map[string]any{"redo": true})
	_ = e.Key("escape")
	saveMod(t, e)
	entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	res, err := modrt.Load(entries, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatalf("the saved mod is refused: %v", err)
	}
	row, ok := rowOf(res.Missions, "maps/detour.alm")
	if !ok || row.Key != "byway" || row.Gold != 300 || row.After != 20 || row.Kind != mod.MissionGuest || len(row.Adjust) != 1 ||
		row.Adjust[0].Character != mod.PartyHero || row.Adjust[0].Stats[0] != (mod.AdjustValue{On: true, Add: true, N: 5}) ||
		row.Adjust[0].Skills[1] != (mod.AdjustValue{On: true, N: 40}) || !slices.Equal(row.Adjust[0].Wear, []string{"Wood Staff", "Uncommon Dress"}) {
		t.Fatalf("the mod reader reads %+v", row)
	}
}

// move renumbers a guest and a link set unlinks the campaign
// row's successor; each is one step and the read's graph shows it.
func TestMoveAndLinkMissionChangeTheGraphRead(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	_, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20})
	start := readGraphLines(t, modMissionsRead(t, must))
	steps := len(s.undoWorkspace)
	must("move", map[string]any{"at": "mod/missions/detour", "number": 25})
	moved := modMissionsRead(t, must)
	if readRow(t, moved, "detour")["number"] != float64(25) || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("the move left %v in %d steps", readRow(t, moved, "detour"), len(s.undoWorkspace)-steps)
	}
	if n, ok := graphMissionOf(s, "detour"); !ok || n.Number != 25 || slices.Equal(start, readGraphLines(t, moved)) {
		t.Fatalf("the graph read kept the old number: %+v", n)
	}
	must("set", map[string]any{"at": "mod/missions/first", "successor": -1})
	linked := modMissionsRead(t, must)
	if readRow(t, linked, "first")["successor"] != float64(-1) || len(s.undoWorkspace) != steps+2 {
		t.Fatalf("the unlinked row reads %v", readRow(t, linked, "first"))
	}
	lines := readGraphLines(t, linked)
	if slices.Equal(lines, readGraphLines(t, moved)) || !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "mission 10 ") && strings.Contains(l, " flow") }) {
		t.Fatalf("the graph read after the unlink:\n%s", strings.Join(lines, "\n"))
	}
	if !slices.Equal(lines, pageLinesWithoutHeroes(s.CampaignGraph())) {
		t.Fatal("the read's graph is not the page's after the unlink")
	}
	must("undo", map[string]any{})
	must("move", map[string]any{"at": "mod/missions/detour", "place": "10"})
	placedRead := modMissionsRead(t, must)
	placed := readRow(t, placedRead, "detour")
	if placed["kind"] != "campaign" || len(s.undoWorkspace) != steps+2 {
		t.Fatalf("the graph place left %v in %d steps", placed, len(s.undoWorkspace)-steps)
	}
	if lines := readGraphLines(t, placedRead); !slices.Contains(lines, fmt.Sprintf("mission 10 > mission %v (mod)", placed["number"])) {
		t.Fatalf("the graph read shows no edge from mission 10 to the placed mission:\n%s", strings.Join(lines, "\n"))
	}
	// class links the mages alone; the fighters keep the placed mission.
	must("set", map[string]any{"at": "mod/missions/first", "successor": 20, "class": "mage"})
	want := []any{map[string]any{"mission": placed["number"], "class": "fighter"}, map[string]any{"mission": float64(20), "class": "mage"}}
	if row := readRow(t, modMissionsRead(t, must), "first"); !reflect.DeepEqual(row["links"], want) || row["successor"] != nil {
		t.Fatalf("the row linked for the mages reads %v, want %v", row, want)
	}
}

// A change the Maps page or the game's mod reader refuses is refused in
// its words and leaves the mod and the undo history as they were, the fields
// set before it in the same call included.
func TestMissionToolsRefuseAndLeaveTheModUnchanged(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20})
	must("set", map[string]any{"at": "mod/missions/detour", "fields": []any{map[string]any{"key": "landing", "value": "0"}}})
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	for _, c := range []struct {
		name  string
		args  map[string]any
		words string
	}{
		{"set", map[string]any{"at": "mod/missions/detour", "fields": []any{map[string]any{"key": "gold", "value": "300"}, map[string]any{"key": "after", "value": "10"}}}, "not by a town"},
		{"set", map[string]any{"at": "mod/missions/detour", "fields": []any{map[string]any{"key": "gold", "value": "300"}, map[string]any{"key": "chapter", "value": "4"}}}, "takes no value"},
		{"set", map[string]any{"at": "mod/missions/detour", "fields": []any{map[string]any{"key": "title", "value": "x"}}}, "unknown package field"},
		{"set", map[string]any{"at": "mod/missions/detour", "fields": []any{map[string]any{"key": "up", "value": ""}}}, "; move does it"},
		{"move", map[string]any{"at": "mod/missions/first", "number": 99}, ""},
		{"set", map[string]any{"at": "mod/missions/nosuch", "successor": -1}, "has no map nosuch"},
		{"remove", map[string]any{"at": "mod/missions/detour", "confirmed": true}, "asks no question"},
	} {
		msg := toolError(t, tool(c.name, c.args))
		if !strings.Contains(msg, c.words) {
			t.Fatalf("%s %v is refused with %q, want %q", c.name, c.args, msg, c.words)
		}
		if !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
			t.Fatalf("the refused %s %v changed the mod", c.name, c.args)
		}
	}
}

// remove of a guest another guest follows asks the Maps page's
// reconnect question and changes nothing; confirmed removes the row,
// reconnects the follower and keeps the map as a draft. add of a folder
// adds the follower's map from a folder of the computer.
func TestRemoveMissionAsksBeforeItActs(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	folder := t.TempDir()
	writeFileAll(t, filepath.Join(folder, "spur.alm"), synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "spur"}))
	added := commandReport(t, must("add", map[string]any{"at": "mod/missions", "folder": folder}))
	if maps, _ := added["maps"].([]any); len(maps) != 1 || maps[0] != "maps/spur.alm" {
		t.Fatalf("add of a folder added %v", added["maps"])
	}
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20})
	number := readRow(t, modMissionsRead(t, must), "detour")["number"].(float64)
	must("set", map[string]any{"at": "mod/missions/maps~1spur.alm", "kind": "guest", "after": int(number)})
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	asked := commandReport(t, must("remove", map[string]any{"at": "mod/missions/detour"}))
	asks, _ := asked["asks"].(map[string]any)
	if asks == nil || asks["mission"] != "detour" || asks["key"] != "remove" || !strings.Contains(fmt.Sprint(asks["question"]), "reconnect") {
		t.Fatalf("remove asks %v", asked)
	}
	if !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatal("the question changed the mod")
	}
	if msg := toolError(t, tool("remove", map[string]any{"at": "mod/missions/spur", "confirmed": true})); !strings.Contains(msg, "asks no question") {
		t.Fatalf("confirmed for another mission is refused with %q", msg)
	}
	removed := func(how string) {
		t.Helper()
		read := modMissionsRead(t, must)
		if spur := readRow(t, read, "spur"); spur["after"] != float64(20) || len(s.undoWorkspace) != steps+1 {
			t.Fatalf("%s: the follower reads %v after the remove", how, spur)
		}
		if readRow(t, read, "first")["number"] != float64(10) || slices.ContainsFunc(read["missions"].([]any), func(r any) bool { return r.(map[string]any)["key"] == "detour" }) {
			t.Fatalf("%s: the rows after the remove: %v", how, read["missions"])
		}
	}
	// W's own answer, the confirm button's key, acts on the asked mission,
	// not on the chosen row.
	must("set", map[string]any{"at": "mod/package", "fields": map[string]any{"remove": "confirmed"}})
	removed("set")
	must("undo", map[string]any{})
	if !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatal("undo did not bring the removed row back")
	}
	must("remove", map[string]any{"at": "mod/missions/detour"})
	must("remove", map[string]any{"at": "mod/missions/detour", "confirmed": true})
	removed("remove_mission")
}

// set at a hand-out sets two fields of one hand-out as one step and answers the
// hand-out it leaves; add at mod/handout adds a tavern hand-out to a town and
// sets its chapter as one step; a refused field leaves the mod unchanged.
func TestWriteHandoutAndTownOfferAreOneStepEach(t *testing.T) {
	e, s, _ := handoutEditFixture(t, "", "")
	tool, must := editorMCP(t, e)
	pickOf := func(prefix string) string {
		t.Helper()
		for _, v := range modMissionsRead(t, must)["graph"].(map[string]any)["nodes"].([]any) {
			if pick, _ := v.(map[string]any)["pick"].(string); strings.HasPrefix(pick, prefix) {
				return pick
			}
		}
		t.Fatalf("the read gives no pick %q", prefix)
		return ""
	}
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	msg := toolError(t, tool("set", map[string]any{"at": atHandout(pickOf("row shop")), "fields": []any{
		map[string]any{"key": "won", "value": "20"}, map[string]any{"key": "town", "value": "2"}}}))
	if !strings.Contains(msg, "town 2 is not a town of the catalog") || !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatalf("the refused town reads %q and changed the mod", msg)
	}
	left := commandReport(t, must("set", map[string]any{"at": atHandout(pickOf("row school")), "fields": []any{
		map[string]any{"key": "from", "value": "1"}, map[string]any{"key": "building", "value": "1"}}}))
	if pick, _ := left["pick"].(string); !strings.HasPrefix(pick, "row shop") || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("set at a hand-out left %v in %d steps", left["pick"], len(s.undoWorkspace)-steps)
	}
	rows, _, err := s.handoutRows(s.workspace)
	if err != nil || !slices.ContainsFunc(rows, func(r town.OfferRow) bool { return r.Place == "shop" && r.From == 30 && r.Topic == 32 }) {
		t.Fatalf("the hand-outs after the write: %+v %v", rows, err)
	}
	made := commandReport(t, must("add", map[string]any{"at": "mod/handout", "town": 30, "building": "tavern", "npc": 8, "mission": 32, "fields": []any{map[string]any{"key": "chapter", "value": "40"}}}))
	if pick, _ := made["pick"].(string); !strings.HasPrefix(pick, "row tavern 1 40 8") || len(s.undoWorkspace) != steps+2 {
		t.Fatalf("add at mod/handout left %v in %d steps", made["pick"], len(s.undoWorkspace)-steps-1)
	}
	if pickOf("row tavern 1 40 8") == "" {
		t.Fatal("the graph shows no new hand-out")
	}
}

// save at mod/package over unsaved changes asks to save first; confirmed saves and
// writes the packed mod into the output folder. Published again, it asks to
// replace the file; confirmed with no question pending is refused.
func TestPublishModAsksAndPublishes(t *testing.T) {
	_, e, _, dir := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20})
	if msg := toolError(t, tool("save", map[string]any{"at": "mod/package", "confirmed": true})); !strings.Contains(msg, "asks no question") {
		t.Fatalf("confirmed with no question is refused with %q", msg)
	}
	out := t.TempDir()
	asks, _ := commandReport(t, must("save", map[string]any{"at": "mod/package", "output": out}))["asks"].(map[string]any)
	if asks["key"] != "publish-save" {
		t.Fatalf("publish over unsaved changes asks %v", asks)
	}
	done := commandReport(t, must("save", map[string]any{"at": "mod/package", "confirmed": true}))
	packed := filepath.Join(out, mod.PackedName(filepath.Base(dir)))
	if _, err := os.Stat(packed); err != nil || !strings.Contains(fmt.Sprint(done["published"]), packed) {
		t.Fatalf("publish wrote %v (%v), reports %v", packed, err, done)
	}
	if asks, _ := commandReport(t, must("save", map[string]any{"at": "mod/package"}))["asks"].(map[string]any); asks["key"] != "publish-replace" {
		t.Fatalf("publish over the packed file asks %v", asks)
	}
	must("save", map[string]any{"at": "mod/package", "confirmed": true})
}

// A map of seventeen players plays: a mod's LOAD warns of it, and only the
// editor refuses to pack it.
func TestAModMapOfSeventeenPlayersLoadsAndIsNotPacked(t *testing.T) {
	f, e, _, dir := graphEditFixture(t, "")
	many := synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "many", Players: make([]synth.ALMPlayer, 17)})
	// The map of mission 10.
	writeFileAll(t, filepath.Join(dir, "maps", "first.alm"), many)
	// The editor takes the files written beside it on a new opening.
	if err := f.x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(filepath.Join(dir, "maps", "first.alm")); err != nil {
		t.Fatal(err)
	}
	tool, _ := editorMCP(t, e)
	if msg := toolError(t, tool("save", map[string]any{"at": "mod/package", "output": t.TempDir()})); !strings.Contains(msg, "17 players") {
		t.Fatalf("packing answers %q", msg)
	}
	d := campaignFlowRows(t, campaignFlowRow(20, `map = "many.alm"`))
	d.Missions[0].MapBytes = many
	notes, err := campaignFlowFront(t, d).checkModMaps(d)
	if err != nil || !slices.ContainsFunc(notes, func(s string) bool { return strings.Contains(s, "17 players") }) {
		t.Fatalf("the LOAD notes %q (%v)", notes, err)
	}
}

func TestPublishModConfirmedRefusesOtherOutput(t *testing.T) {
	_, e, _, dir := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	first, other := t.TempDir(), t.TempDir()
	must("save", map[string]any{"at": "mod/package", "output": first})
	if asks, _ := commandReport(t, must("save", map[string]any{"at": "mod/package"}))["asks"].(map[string]any); asks["key"] != "publish-replace" {
		t.Fatalf("publish over the packed file asks %v", asks)
	}
	kept := filepath.Join(other, mod.PackedName(filepath.Base(dir)))
	if err := os.WriteFile(kept, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg := toolError(t, tool("save", map[string]any{"at": "mod/package", "output": other, "confirmed": true})); msg == "" {
		t.Fatal("confirmed with another output is refused")
	}
	if b, err := os.ReadFile(kept); err != nil || string(b) != "keep" {
		t.Fatalf("the other folder's packed file changed: %q (%v)", b, err)
	}
}
