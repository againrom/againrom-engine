package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/words"
)

func TestRegionCopyCarriesLocalTriggersAndSpeakersInOneUndo(t *testing.T) {
	raw := villageMap(t, 13, true)
	c := copyMapsForBase(t, raw, base.ROM1EN)
	dir := writeNamedEditorMod(t, t.TempDir(), "village", "[[mission]]\nkey='ford'\nnumber=21\nmap='maps/ford.alm'\nafter=20\nparty=[{character='npc22'}]\n")
	source := filepath.Join(dir, "maps", "ford.alm")
	writeTestPlayInput(t, source, raw)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "ford.text", "event01.txt"), []byte("<part=1>\nCross here"))
	writeTestPlayInput(t, filepath.Join(dir, "maps", "ford.text", unitNamesPage), []byte("10=Guard\r\n"))
	pic := speakerPictureFile(mod.FirstModSpeaker)
	writeTestPlayInput(t, filepath.Join(dir, mod.SpeakersFile), []byte(fmt.Sprintf("[[speaker]]\nid=%d\nname='Ann'\npicture='%s'\nmap='maps/ford.alm'\nunit=10\n", mod.FirstModSpeaker, pic)))
	args := map[string]any{"at": "records", "from_mod": dir, "from_map": "ford", "to_mod": "ambush", "to_map": c.target.ownMap(), "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "dry": true}
	before := c.both()
	mapCount := len(c.target.modMaps())
	old := cloneWorkspace(c.target.workspace)
	preview := commandReport(t, c.must("copy", args))
	if !strings.Contains(fmt.Sprint(preview["refusals"]), pic) {
		t.Fatalf("missing portrait: %v", preview)
	}
	args["dry"] = false
	if why := toolError(t, c.tool("copy", args)); !strings.Contains(why, pic) {
		t.Fatalf("refusal: %s", why)
	}
	file := filepath.Join(dir, filepath.FromSlash(pic))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	png := speakerPNG(t, file, color.RGBA{R: 150, A: 255})
	args["dry"] = true
	preview = commandReport(t, c.must("copy", args))
	counts, _ := preview["record_counts"].(map[string]any)
	if counts["Unit"] != float64(3) || counts["Trigger"] != float64(2) {
		t.Fatalf("record counts: %v", counts)
	}
	rows := func(key string) []any { r, _ := preview[key].([]any); return r }
	if len(rows("records")) != 3 || len(rows("groups")) != 2 || len(rows("variables")) != 1 || len(rows("triggers")) != 2 || len(rows("left")) != 1 || len(rows("imports")) != 2 || len(rows("refusals")) != 0 {
		t.Fatalf("preview: %v", preview)
	}
	if !bytes.Equal(c.both(), before) || !bytes.Equal(workspaceBytes(old), workspaceBytes(c.target.workspace)) || c.e.OpenMapCount() != 2 {
		t.Fatal("preview or refusal changed the maps")
	}
	delete(args, "dry")
	result := commandReport(t, c.must("copy", args))
	m, sc := c.copiedMap(t)
	if len(m.Units) != 7 || len(sc.Triggers) != 6 || len(c.target.modMaps()) != mapCount || c.e.OpenMapCount() != 2 {
		t.Fatalf("copy: %v", result)
	}
	first := rows("groups")[0].(map[string]any)
	if first["from"] != float64(20) || m.Units[4].GroupID != uint32(first["to"].(float64)) {
		t.Fatalf("first group %v", first)
	}
	group := rows("groups")[1].(map[string]any)
	if group["from"] != float64(7) || group["collision"] != float64(1) || m.Units[5].GroupID != uint32(group["to"].(float64)) || m.Units[5].GroupID == 7 {
		t.Fatalf("group %v", group)
	}
	vars := c.target.numbers()
	want := uint32(rows("variables")[0].(map[string]any)["to"].(float64))
	for _, trigger := range sc.Triggers[4:] {
		right := wizNode(t, sc.Conditions, trigger.Right[0])
		if got := vars.number(right.Value[0]); got != want || got == 20 {
			t.Fatalf("variable %d, preview %d", got, want)
		}
	}
	page := wizNode(t, sc.Actions, sc.Triggers[4].Acts[0]).Value[0]
	body, _ := c.target.inspector.pageText(c.target.workspace, fmt.Sprintf(c.target.row().messages.message, page))
	files := c.target.project0().Files
	speech, err := mod.ParseSpeakers("ambush", mod.SpeakersFile, files[mod.SpeakersFile])
	if err != nil || len(speech.Speakers) != 1 || speech.Speakers[0].Unit != int32(m.Units[4].UnitID) || speech.Speakers[0].Map != c.target.ownMap() || !bytes.Equal(files[pic], png) || !strings.Contains(body, "Cross here") || c.target.ownNames(namedUnit)[m.Units[4].UnitID] != "Guard" {
		t.Fatalf("speaker %v (%v), page %q, names %v", speech, err, body, c.target.ownNames(namedUnit))
	}
	c.must("undo", map[string]any{})
	saved, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(saved, raw) || !bytes.Equal(before, c.both()) || !bytes.Equal(workspaceBytes(old), workspaceBytes(c.target.workspace)) {
		t.Fatal("one undo did not restore the map, pages and imports or the source changed")
	}
	t.Run("source portrait draft", func(t *testing.T) {
		const other = "village"
		draft := &editorModDocument{Selected: -1, Files: map[string][]byte{
			mod.SpeakersFile: []byte(fmt.Sprintf("[[speaker]]\nid=%d\nname='Ann'\npicture='%s'\n", mod.FirstModSpeaker, pic)),
			pic:              assetPNG(t, speakerPictureSize().X, speakerPictureSize().Y, color.RGBA{G: 200, A: 255}),
		}}
		host := &mapInspectionEdits{inspector: &MapInspector{mod: &editorMod{dir: dir, id: other}},
			workspace: &editorWorkspaceState{Project: draft}}
		p := &regionPlan{source: host.references(host.workspace).forChange(), refs: map[copyReference]uint32{}}
		p.speaker(mod.FirstModSpeaker)
		p.planSpeakers(&selectionClip{host: host}, c.target)
		if len(p.Refused) != 0 || len(p.speakers) != 1 {
			t.Fatalf("plan refused %v, speakers %v", p.Refused, p.speakers)
		}
		next := cloneWorkspace(c.target.workspace)
		step := kindFiles{s: c.target.editsOver(next), w: next}
		r := p.speakers[0]
		if err := step.importMapSpeakers(p.source, []mod.Speaker{mod.NewSpeaker(r.ID, r.Name, r.Picture)}); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(next.Project.Files[pic], draft.Files[pic]) || bytes.Equal(next.Project.Files[pic], png) {
			t.Fatal("the import lost the draft portrait")
		}
	})
	conditions := []scriptNode{
		{label: "guard", opcode: 5, id: 1, values: []uint32{10}, tags: []uint32{mapload.ScriptUnit}},
		{label: "population", opcode: 8, id: 2, values: []uint32{4}, tags: []uint32{mapload.ScriptPlayer}},
		{label: "near", opcode: 15, id: 3, values: []uint32{4, 11, 10}, tags: []uint32{mapload.ScriptPlayer, mapload.ScriptX, mapload.ScriptY}},
		{label: "far", opcode: 15, id: 4, values: []uint32{4, 25, 25}, tags: []uint32{mapload.ScriptPlayer, mapload.ScriptX, mapload.ScriptY}},
	}
	actions := []scriptNode{
		{label: "give", opcode: 23, id: 1, values: []uint32{5, 100}, tags: []uint32{mapload.ScriptPlayer, mapload.ScriptInt}},
		{label: "relation", opcode: 10, id: 2, values: []uint32{5, 4, 1}, tags: []uint32{1, 1, 1}},
		{label: "move", opcode: 27, id: 3, values: []uint32{10, 27, 27}, tags: []uint32{4, 5, 6}},
		{label: "objective", opcode: 36, id: 4, values: []uint32{3, 1}, tags: []uint32{1, 1}},
		{label: "say", opcode: 2, id: 5, values: []uint32{1}, tags: []uint32{1}},
	}
	write := func(ids ...uint32) {
		o := synth.ALMOptions{Width: 32, Height: 32, Players: make([]synth.ALMPlayer, 6),
			Units: []synth.ALMUnit{{X: 10*256 + 128, Y: 10*256 + 128, ClassID: 40, ClassSubID: 2, UnitID: 10, Owner: 5}},
			Type7Payload: goalScript(actions, conditions, []goalTrigger{
				{name: "Guard", left: 1, right: 2, actions: ids},
				{name: "Greeting", left: 3, right: 4, actions: []uint32{5}},
			})}
		writeTestPlayInput(t, source, synth.ALM(o))
	}
	writeTestPlayInput(t, filepath.Join(dir, "maps", "ford.text", "event01.txt"), []byte("<part=1 npc=10000>\nHalt"))
	write(2, 3, 4, 5)
	args["offset"] = []int{3, 4}
	args["dry"] = true
	preview = commandReport(t, c.must("copy", args))
	delete(args, "dry")
	why := toolError(t, c.tool("copy", args))
	for _, name := range []string{"player 5", "player 4", "Guard", "27,27", "mission task 3", "map speaker 10000"} {
		if !strings.Contains(fmt.Sprint(preview["refusals"]), name) || !strings.Contains(why, name) {
			t.Fatalf("missing %s in %v or %s", name, preview, why)
		}
	}
	if !strings.Contains(fmt.Sprint(preview["left"]), "Greeting") || !bytes.Equal(before, c.both()) {
		t.Fatalf("left or maps: %v", preview)
	}
	actions[2].values = []uint32{10, 11, 10}
	actions = append(actions, scriptNode{label: "group", opcode: 22, id: 6, values: []uint32{scriptprofile.PlayerGroupValue(5), 4}, tags: []uint32{mapload.ScriptGroup, mapload.ScriptPlayer}})
	write(1, 2, 3, 6)
	args["players"] = map[string]int{"5": 1, "4": 1}
	args["dry"] = true
	preview = commandReport(t, c.must("copy", args))
	if len(rows("players")) != 2 || len(rows("refusals")) != 0 || strings.Count(fmt.Sprint(preview["left"]), "Greeting") != 1 {
		t.Fatalf("mapped preview: %v", preview)
	}
	delete(args, "dry")
	result = commandReport(t, c.must("copy", args))
	m, sc = c.copiedMap(t)
	if strings.Count(fmt.Sprint(result["left"]), "Greeting") != 1 {
		t.Fatalf("omitted triggers: %v", result["left"])
	}
	for _, trigger := range sc.Triggers {
		if trigger.Name == "Greeting" {
			t.Fatal("copied Greeting despite listing it in left")
		}
	}
	last := sc.Triggers[len(sc.Triggers)-1]
	action := func(i int) [10]uint32 { return wizNode(t, sc.Actions, last.Acts[i]).Value }
	if m.Units[4].Owner != 1 || wizNode(t, sc.Conditions, last.Right[0]).Value[0] != 1 || action(0)[0] != 1 ||
		action(1)[0] != 1 || action(1)[1] != 1 || action(2)[1] != 14 || action(2)[2] != 14 ||
		action(3)[0] != scriptprofile.PlayerGroupValue(1) || action(3)[1] != 1 {
		t.Fatalf("mapped unit %v and actions %v", m.Units[4], sc.Actions)
	}
	c.must("undo", map[string]any{})
	c.e.ShowOpenMap(0)
	c.must("add", map[string]any{"at": "Enchantment", "x": 12, "y": 11, "values": map[string]any{"spell": 13, "power": 40}})
	c.e.ShowOpenMap(1)
	args["from_mod"], args["from_map"], args["dry"] = "ambush", "m1", true
	delete(args, "players")
	preview = commandReport(t, c.must("copy", args))
	if !strings.Contains(fmt.Sprint(preview["left"]), "12,11") {
		t.Fatalf("unnamed trap: %v", preview)
	}
}

func TestRegionCopyOpensOnlyTheClosedSecondGameTarget(t *testing.T) {
	x, dir, _ := secondProject(t)
	x.archives.Base.Profile.ID = base.ROM2EN
	second := func(folder string) {
		file := filepath.Join(folder, mod.ManifestName)
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		writeTestPlayInput(t, file, bytes.ReplaceAll(b, []byte("rom1"), []byte("rom2")))
	}
	second(dir)
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	e := x.Editor()
	e.SetWords(words.For(""))
	e.Layout(1280, 800)
	if err := e.Open(filepath.Join(dir, "map1.alm")); err != nil {
		t.Fatal(err)
	}
	other := writeNamedEditorMod(t, t.TempDir(), "river", "[[mission]]\nkind='replace'\nkey='bank'\nnumber=5\nmap='bank.alm'\n")
	writeTestPlayInput(t, filepath.Join(other, "bank.alm"), secondFixtureMap())
	tool, must := editorMCP(t, e)
	args := map[string]any{"at": "map", "from_mod": other, "from_map": "bank.alm", "to_mod": "ambush", "to_map": "m2", "area": []int{18, 18, 18, 18}, "offset": []int{2, 2}, "dry": true}
	if why := toolError(t, tool("copy", args)); !strings.Contains(why, "different game") {
		t.Fatalf("cross-game refusal: %q", why)
	}
	second(other)
	spells, _ := secondCellRecordsMap()
	writeTestPlayInput(t, filepath.Join(other, "bank.alm"), spells)
	args["area"] = []int{10, 11, 12, 20}
	refused := commandReport(t, must("copy", args))
	for _, name := range []string{"trap 0", "teleport 1", "destination 14,9"} {
		if !strings.Contains(fmt.Sprint(refused["refusals"]), name) {
			t.Fatalf("missing %s in %v", name, refused)
		}
	}
	for _, building := range []struct {
		kind  uint32
		goods string
	}{{0x22, "stock 1"}, {0x43, "offer 1"}} {
		m := secondRuleMap(t, func(b []byte, payload func(uint32) int) {
			binary.LittleEndian.PutUint32(b[payload(alm.TypeObjects)+alm.ObjectKind:], building.kind)
		})
		if _, err := m.AddStock(mapedit.KindStructure, 0); err != nil {
			t.Fatal(err)
		}
		writeTestPlayInput(t, filepath.Join(other, "bank.alm"), m.Bytes())
		args["area"] = []int{12, 12, 12, 12}
		report := commandReport(t, must("copy", args))
		if !strings.Contains(fmt.Sprint(report["refusals"]), building.goods) {
			t.Fatalf("missing %s in %v", building.goods, report)
		}
	}
	writeTestPlayInput(t, filepath.Join(other, "bank.alm"), secondFixtureMap())
	args["area"] = []int{18, 18, 18, 18}
	preview := commandReport(t, must("copy", args))
	if e.OpenMapCount() != 1 || preview["count"] != float64(1) || preview["changed"] != false {
		t.Fatalf("preview: %v", preview)
	}
	delete(args, "dry")
	must("copy", args)
	s := formHost(e)
	view, err := s.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	loot, err := view.Loot()
	if err != nil || len(loot.Records) != 2 || loot.Records[1].CellX() != 20 || loot.Records[1].CellY() != 20 || loot.Records[1].Gold != 100 || e.OpenMapCount() != 2 || s.ownMap() != "map2.alm" || len(s.modMaps()) != 4 {
		t.Fatalf("target %q, sacks %v, %v", s.ownMap(), loot, err)
	}
	must("undo", map[string]any{})
	if !bytes.Equal(s.model.Bytes(), secondFixtureMap()) {
		t.Fatal("undo left a copy in the target")
	}
}
