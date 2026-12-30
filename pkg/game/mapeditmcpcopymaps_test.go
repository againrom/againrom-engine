package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/editormcp"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// copyMapsMap is a 32x32 map of four units: a (script number 10) at 10,10,
// b and c (11 and 12) in group 7 at 11,10 and 12,10, and d (13) at 25,25.
// Its triggers show message 1: "Unit" when a is dead, "Group" by group 7,
// "Far" when d is dead and "Both" comparing a's death with d's.
func copyMapsMap(t *testing.T) []byte { return copyMapsMapWith(t, 13) }

// copyMapsMapWith is copyMapsMap with d's script number far: 10 gives a and d
// one number.
func copyMapsMapWith(t *testing.T, far uint16) []byte {
	return villageMap(t, far, false)
}

func villageMap(t *testing.T, far uint16, variable bool) []byte {
	t.Helper()
	say := scriptNode{label: "say", opcode: 2, id: 1, values: []uint32{1}, tags: []uint32{mapload.ScriptInt}}
	conditions := []scriptNode{
		{label: "dead a", opcode: 5, id: 1, values: []uint32{10}, tags: []uint32{mapload.ScriptUnit}},
		{label: "zero", opcode: mapload.ScriptConstant, id: 2, values: []uint32{0}, tags: []uint32{mapload.ScriptInt}},
		{label: "group", opcode: 1, id: 3, values: []uint32{7}, tags: []uint32{mapload.ScriptGroup}},
		{label: "dead d", opcode: 5, id: 4, values: []uint32{uint32(far)}, tags: []uint32{mapload.ScriptUnit}},
	}
	if variable {
		conditions[1] = scriptNode{label: "score", opcode: 19, id: 2, values: []uint32{20}, tags: []uint32{mapload.ScriptInt}}
	}
	o := synth.ALMOptions{Width: 32, Height: 32, Type7Payload: goalScript([]scriptNode{say}, conditions, []goalTrigger{
		{name: "Unit", left: 1, right: 2, actions: []uint32{1}},
		{name: "Group", left: 3, right: 2, actions: []uint32{1}},
		{name: "Far", left: 4, right: 2, actions: []uint32{1}},
		{name: "Both", left: 1, right: 4, actions: []uint32{1}},
	})}
	for i, c := range []image.Point{{10, 10}, {11, 10}, {12, 10}, {25, 25}} {
		o.Units = append(o.Units, synth.ALMUnit{X: uint32(c.X)*256 + 128, Y: uint32(c.Y)*256 + 128, ClassID: 40, ClassSubID: 2, UnitID: uint16(10 + i)})
	}
	m, err := mapedit.New(built(t, o, nil, func(b []byte, payload func(uint32) int) {
		binary.LittleEndian.PutUint16(b[payload(6)+3*70+0x40:], far)
	}).Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{1, 2} {
		if err := m.SetField(mapedit.KindUnit, i, "group", 7); err != nil {
			t.Fatal(err)
		}
	}
	return m.Bytes()
}

// copyMaps is an editor with copyMapsMap open twice, as the two missions of
// a mod: open map 0 the source, with page 1 written, and open map 1 the
// target, shown.
type copyMaps struct {
	e              *ui.MapEditor
	tool, must     func(string, any) editormcp.Result
	source, target *mapInspectionEdits
}

func newCopyMaps(t *testing.T) copyMaps {
	t.Helper()
	return newCopyMapsOf(t, copyMapsMap(t))
}

// newCopyMapsOf is newCopyMaps with raw as both maps.
func newCopyMapsOf(t *testing.T, raw []byte) copyMaps {
	return copyMapsForBase(t, raw, "")
}

func copyMapsForBase(t *testing.T, raw []byte, id string) copyMaps {
	t.Helper()
	f, e := workspaceFixture(t)
	if id != "" {
		f.x.archives.Base.Profile.ID = id
	}
	e.SetWords(words.For(""))
	e.Layout(1920, 1080)
	var missions strings.Builder
	for i := range 2 {
		fmt.Fprintf(&missions, "[[mission]]\nkey='m%d'\nnumber=%d\nmap='map%d.alm'\nafter=%d\nparty=[{character='npc22'}]\n", i+1, 21+i, i+1, 20+i)
	}
	dir := writeEditorMod(t, t.TempDir(), missions.String())
	for i := range 2 {
		writeTestPlayInput(t, filepath.Join(dir, fmt.Sprintf("map%d.alm", i+1)), raw)
	}
	own := filepath.Join(t.TempDir(), filepath.Base(dir))
	for _, folder := range []string{dir, own} {
		if err := workspaceField(e, "package", 0, folder); err != nil {
			t.Fatal(err)
		}
	}
	workspacePage(t, e, "event01.txt", "<part=1>\nFirst")
	if err := workspaceField(e, "package", 9, "2"); err != nil {
		t.Fatal(err)
	}
	for len(e.OpenWindows()) > 0 {
		if err := e.Key("escape"); err != nil {
			t.Fatal(err)
		}
	}
	if e.OpenMapCount() != 2 || e.ShownMap() != 1 {
		t.Fatalf("open maps %d, shown %d", e.OpenMapCount(), e.ShownMap())
	}
	c := copyMaps{e: e, target: formHost(e)}
	e.ShowOpenMap(0)
	c.source = formHost(e)
	e.ShowOpenMap(1)
	c.tool, c.must = editorMCP(t, e)
	return c
}

// both is the bytes of the two maps.
func (c copyMaps) both() []byte {
	return append(bytes.Clone(c.source.model.Bytes()), c.target.model.Bytes()...)
}

// copiedMap is the target's map.
func (c copyMaps) copiedMap(t *testing.T) (*alm.Map, alm.Script) {
	t.Helper()
	view, sc, err := wizardScript(c.target.model)
	if err != nil {
		t.Fatal(err)
	}
	return view, sc
}

// An area copy with its triggers places the area's three units five cells
// down and right as one undo step of the target, copies the two triggers
// that name only them, pointed at the copies, and lists the trigger that
// also names a unit left behind; the source stays as it was. The copy's
// message shows a page of the target's own.
func TestCopyBetweenMapsCopiesRecordsAndTheirTriggers(t *testing.T) {
	c := newCopyMaps(t)
	source, before := bytes.Clone(c.source.model.Bytes()), bytes.Clone(c.target.model.Bytes())
	report := commandReport(t, c.must("copy", map[string]any{"at": "records", "from": 0, "to": 1, "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "triggers": true}))
	if !bytes.Equal(source, c.source.model.Bytes()) || c.e.ShownMap() != 1 {
		t.Fatalf("the source changed or map %d is shown", c.e.ShownMap())
	}
	view, sc := c.copiedMap(t)
	if len(view.Units) != 7 || len(sc.Triggers) != 6 {
		t.Fatalf("the target holds %d units and %d triggers: %v", len(view.Units), len(sc.Triggers), report)
	}
	for k, want := range []image.Point{{15, 15}, {16, 15}, {17, 15}} {
		u := view.Units[4+k]
		if got := image.Pt(int(u.X>>8), int(u.Y>>8)); got != want {
			t.Fatalf("copied unit %d stands on %v, not %v", k, got, want)
		}
	}
	a, b := view.Units[4], view.Units[5]
	if a.UnitID == 10 || b.GroupID == 7 || b.GroupID == 0 || view.Units[6].GroupID != b.GroupID {
		t.Fatalf("the copies are numbered %d and grouped %d, %d", a.UnitID, b.GroupID, view.Units[6].GroupID)
	}
	named := func(trigger int) uint32 {
		left := wizNode(t, sc.Conditions, sc.Triggers[trigger].Left[0])
		return left.Value[0]
	}
	if sc.Triggers[4].Name != "Unit" || named(4) != uint32(a.UnitID) || sc.Triggers[5].Name != "Group" || named(5) != b.GroupID {
		t.Fatalf("the copied triggers %q name %d and %q names %d", sc.Triggers[4].Name, named(4), sc.Triggers[5].Name, named(5))
	}
	left, _ := report["left"].([]any)
	if len(left) != 1 || left[0].(map[string]any)["name"] != "Both" {
		t.Fatalf("left %v", report["left"])
	}
	page := wizNode(t, sc.Actions, sc.Triggers[4].Acts[0]).Value[0]
	name := fmt.Sprintf(c.target.row().messages.message, page)
	text, ok := c.target.inspector.pageText(c.target.workspace, name)
	if !ok || !strings.Contains(text, "First") {
		t.Fatalf("the copy shows page %s: %q", name, text)
	}
	if _, err := c.target.SetMessage(page, "Changed", -1); err != nil {
		t.Fatal(err)
	}
	srcText, _ := c.source.inspector.pageText(c.source.workspace, fmt.Sprintf(c.source.row().messages.message, 1))
	if !strings.Contains(srcText, "First") || strings.Contains(srcText, "Changed") {
		t.Fatalf("a text written to the copy's page left the source's page %q", srcText)
	}
	c.must("undo", map[string]any{})
	undoneOnce(t, c.must, func() []byte { return c.target.model.Bytes() }, before, "the copy")
}

// A rule and an area place what the host's copy and paste of the same
// records place, on the cell the offset names.
func TestCopyBetweenMapsPlacesWhatCopyAndPastePlace(t *testing.T) {
	for _, k := range []struct {
		name string
		arg  map[string]any
		box  image.Rectangle
	}{
		{"rule", map[string]any{"rule": map[string]any{"kinds": []string{"Unit"}, "area": []int{9, 9, 13, 11}}}, image.Rectangle{}},
		{"area", map[string]any{"area": []int{9, 9, 13, 11}}, image.Rect(9, 9, 14, 12)},
	} {
		c := newCopyMaps(t)
		before := bytes.Clone(c.target.model.Bytes())
		args := map[string]any{"at": "records", "from": 0, "to": 1, "offset": []int{5, 5}}
		maps.Copy(args, k.arg)
		c.must("copy", args)
		copied := bytes.Clone(c.target.model.Bytes())
		undoneOnce(t, c.must, func() []byte { return c.target.model.Bytes() }, before, "the "+k.name+" copy")
		refs := []ui.RecordRef{{Kind: ui.KindUnit, Index: 0}, {Kind: ui.KindUnit, Index: 1}, {Kind: ui.KindUnit, Index: 2}}
		var clip ui.InspectionClip
		var err error
		cell := image.Pt(15, 15)
		if k.box.Empty() {
			clip, _, err = c.source.CopyRecords(refs)
		} else {
			clip, _, err = c.source.CopyArea(refs, k.box)
			cell = k.box.Min.Add(image.Pt(5, 5))
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.target.PasteRecords(clip, cell); err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(before, copied) || !bytes.Equal(copied, c.target.model.Bytes()) {
			t.Fatalf("copy_between_maps by %s differs from the host's copy and paste", k.name)
		}
	}
}

// One record the target refuses refuses the call: it names the record and
// the window's reason, and neither map nor the map shown changes.
func TestCopyBetweenMapsRefusesWholeOnOneRefusal(t *testing.T) {
	c := newCopyMaps(t)
	text := refusedCall(t, c.tool, c.both, "copy", map[string]any{"at": "records", "from": 0, "to": 1, "offset": []int{10, 0}, "triggers": true, "records": []map[string]any{{"kind": "Unit", "index": 0}, {"kind": "Unit", "index": 3}}})
	if !strings.Contains(text, "Unit 3") || c.e.ShownMap() != 1 {
		t.Fatalf("the refusal %q, map %d shown", text, c.e.ShownMap())
	}
}

// the copy of maps adds another mod's map that replaces mission 30 with its
// pages, as a mission replacing 30, and the saved mod reads it back with the
// pages; a second copy of it is refused, for 30 is replaced already.
func TestCopyModMapsAddsAMapWithItsTexts(t *testing.T) {
	f, e, spare, dir := makeMapEditor(t, "")
	e.Layout(1920, 1080)
	raw := spare.model.Bytes()
	f.x.archives.Containers.Overlay("scenario/30.alm", func() ([]byte, error) { return raw, nil })
	f.x.missionHeld = nil
	other := writeNamedEditorMod(t, t.TempDir(), "other", "[[mission]]\nkind='replace'\nkey='ford'\nnumber=30\nmap='maps/ford.alm'\n")
	page := []byte("<part=1>\nFord")
	writeTestPlayInput(t, filepath.Join(other, "maps", "ford.alm"), raw)
	names := []byte("7=Old Ford\r\n")
	writeTestPlayInput(t, filepath.Join(other, "maps", "ford.text", "event01.txt"), page)
	writeTestPlayInput(t, filepath.Join(other, "maps", "ford.text", structureNamesPage), names)
	tool, must := editorMCP(t, e)
	args := map[string]any{"at": "mod/missions", "from_mod": other, "to_mod": "ambush", "maps": []string{"maps/ford.alm"}}
	t.Run("speaker warnings", func(t *testing.T) {
		const level = "maps/west.almx"
		const broken = "maps/west.dialogs/broken.toml"
		const greeting = "maps/west.text/event01.txt"
		pages := map[string][]byte{"event01.txt": page}
		data := withInside(t, insideMap(t, true), pages)
		frame, err := alm.FrameTextsRecord(pages)
		if err != nil {
			t.Fatal(err)
		}
		at := bytes.Index(data, frame)
		if at < 0 {
			t.Fatal("no embedded texts")
		}
		data[at+alm.RecordHeaderSize]++
		writeTestPlayInput(t, filepath.Join(other, level), data)
		writeTestPlayInput(t, filepath.Join(other, broken), []byte("[["))
		writeTestPlayInput(t, filepath.Join(other, greeting), []byte("<part=1 npc=20007>Hello"))
		copyArgs := maps.Clone(args)
		copyArgs["maps"] = []string{level}
		report := commandReport(t, must("copy", copyArgs))
		warnings := fmt.Sprint(report["speaker_warnings"])
		for _, want := range []string{level, broken, greeting, "20007"} {
			if !strings.Contains(warnings, want) {
				t.Fatalf("missing %s in %v", want, report)
			}
		}
		if added, _ := report["maps"].([]any); len(added) != 1 {
			t.Fatalf("copy did not add the readable bytes: %v", report)
		}
		must("undo", map[string]any{})
	})
	report := commandReport(t, must("copy", args))
	if _, warned := report["speaker_warnings"]; warned {
		t.Fatalf("stale copy warning: %v", report)
	}
	missions, _ := report["missions"].([]any)
	if len(missions) != 1 {
		t.Fatalf("the copy added %v", report)
	}
	added, _ := missions[0].(map[string]any)["map"].(string)
	if text := toolError(t, tool("copy", args)); !strings.Contains(text, "30") {
		t.Fatalf("a second copy is refused with %q", text)
	}
	_ = e.Key("escape")
	saveMod(t, e)
	d := reopened(t, f, dir)
	if row, ok := rowOf(d, added); !ok || row.Kind != "replace" || row.Number != 30 {
		t.Fatalf("the row of %s is %+v", added, row)
	}
	for name, want := range map[string][]byte{"event01.txt": page, structureNamesPage: names} {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(strings.TrimSuffix(added, ".alm")+".text/"+name)))
		if err != nil || !bytes.Equal(b, want) {
			t.Fatalf("the saved %s reads %q (%v)", name, b, err)
		}
	}
}

func TestCopyModMapsReadsTheOtherModAsDiffModsDoes(t *testing.T) {
	for name, c := range map[string]struct {
		rows, strings, file string
		number              int
	}{
		"text key":  {"[[mission]]\nkind='replace'\nkey='ford'\nnumber=30\nmap='maps/ford.alm'\ntitle='ford.title'\n", "\"ford.title\"='Ford'\n", "maps/ford.alm", 30},
		"file name": {"", "", "maps/30.alm", 30},
	} {
		t.Run(name, func(t *testing.T) {
			f, e, spare, dir := makeMapEditor(t, "")
			e.Layout(1920, 1080)
			raw := spare.model.Bytes()
			f.x.archives.Containers.Overlay("scenario/30.alm", func() ([]byte, error) { return raw, nil })
			f.x.missionHeld = nil
			other := writeNamedEditorMod(t, t.TempDir(), "other", c.rows)
			if c.strings != "" {
				writeTestPlayInput(t, filepath.Join(other, "text/en/strings.toml"), []byte(c.strings))
			}
			writeTestPlayInput(t, filepath.Join(other, filepath.FromSlash(c.file)), raw)
			_, must := editorMCP(t, e)
			report := commandReport(t, must("copy", map[string]any{"at": "mod/missions", "from_mod": filepath.Join(other, "mod.toml"), "to_mod": "ambush", "maps": []string{c.file}}))
			missions, _ := report["missions"].([]any)
			if len(missions) != 1 {
				t.Fatalf("the copy added %v", report)
			}
			added, _ := missions[0].(map[string]any)["map"].(string)
			_ = e.Key("escape")
			saveMod(t, e)
			d := reopened(t, f, dir)
			if row, ok := rowOf(d, added); !ok || row.Kind != "replace" || row.Number != c.number {
				t.Fatalf("the row of %s is %+v", added, row)
			}
		})
	}
}

func TestCopyBetweenMapsKeepsVariablesAndAttackTargets(t *testing.T) {
	actions := []scriptNode{{label: "score", opcode: 3, id: 1, values: []uint32{50, 1}, tags: []uint32{1, 1}}}
	conditions := []scriptNode{
		{label: "target", opcode: 9, id: 1, values: []uint32{10}, tags: []uint32{mapload.ScriptUnit}},
		{label: "victim", opcode: mapload.ScriptConstant, id: 2, values: []uint32{11}, tags: []uint32{mapload.ScriptInt}},
		{label: "other", opcode: mapload.ScriptConstant, id: 3, values: []uint32{11}, tags: []uint32{mapload.ScriptInt}},
		{label: "shared", opcode: mapload.ScriptConstant, id: 4, values: []uint32{11}, tags: []uint32{mapload.ScriptInt}},
		{label: "absent", opcode: mapload.ScriptConstant, id: 5, values: []uint32{99}, tags: []uint32{mapload.ScriptInt}},
		{label: "quest", opcode: 19, id: 6, values: []uint32{50}, tags: []uint32{mapload.ScriptInt}},
	}
	triggers := []goalTrigger{
		{name: "Equal", left: 1, right: 2, actions: []uint32{1}},
		{name: "Unequal", left: 3, right: 1, cmp: 1, actions: []uint32{1}},
		{name: "Shared", left: 1, right: 4},
		{name: "Absent", left: 1, right: 5},
		{name: "Quest", left: 6, right: 4},
	}
	raw := built(t, synth.ALMOptions{Width: 32, Height: 32, Type7Payload: goalScript(actions, conditions, triggers),
		Units: []synth.ALMUnit{
			{X: 10*256 + 128, Y: 10*256 + 128, ClassID: 40, ClassSubID: 2, UnitID: 10},
			{X: 11*256 + 128, Y: 10*256 + 128, ClassID: 40, ClassSubID: 2, UnitID: 11},
		}}, nil, nil).Bytes()
	c := newCopyMapsOf(t, raw)
	before := c.both()
	old := cloneWorkspace(c.target.workspace)
	args := map[string]any{"at": "records", "from": 0, "to": 1, "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "triggers": true, "dry": true}
	preview := commandReport(t, c.must("copy", args))
	if !bytes.Equal(before, c.both()) || !bytes.Equal(workspaceBytes(old), workspaceBytes(c.target.workspace)) {
		t.Fatal("dry copy wrote data")
	}
	delete(args, "dry")
	report := commandReport(t, c.must("copy", args))
	rows, _ := report["variables"].([]any)
	if len(rows) != 1 || fmt.Sprint(rows) != fmt.Sprint(preview["variables"]) || fmt.Sprint(report["triggers"]) != fmt.Sprint(preview["triggers"]) {
		t.Fatalf("dry %v, copy %v", preview, report)
	}
	move := rows[0].(map[string]any)
	fresh := uint32(move["to"].(float64))
	if move["from"] != float64(50) || fresh == 50 {
		t.Fatalf("variable %v", move)
	}
	placed, sc := c.copiedMap(t)
	if len(placed.Units) != 4 || len(sc.Triggers) != 9 {
		t.Fatalf("copy %v", report)
	}
	vars := c.target.numbers()
	for _, tr := range sc.Triggers[5:7] {
		node := wizNode(t, sc.Actions, tr.Acts[0])
		if got := vars.number(node.Value[0]); got != fresh {
			t.Fatalf("variable %d, want %d", got, fresh)
		}
	}
	if vars.number(wizNode(t, sc.Conditions, 6).Value[0]) != 50 {
		t.Fatal("target variable moved")
	}
	victim := uint32(placed.Units[3].UnitID)
	if victim == 11 {
		t.Fatal("victim kept its number")
	}
	for i, want := range []uint32{victim, victim, 11, 99} {
		tr := sc.Triggers[5+i]
		a, b := tr.Left[0], tr.Right[0]
		if i == 1 {
			a, b = b, a
		}
		if wizNode(t, sc.Conditions, a).Value[0] != uint32(placed.Units[2].UnitID) || wizNode(t, sc.Conditions, b).Value[0] != want {
			t.Fatalf("target pair %d, want %d", i, want)
		}
	}
	shared, _ := report["triggers"].([]any)[2].(map[string]any)["shared_constants"].([]any)
	if len(shared) != 1 || shared[0].(map[string]any)["condition"] != float64(4) {
		t.Fatalf("shared %v", shared)
	}
	undoneOnce(t, c.must, c.both, before, "copy with triggers")
}

// A dry call answers each record's cell and the triggers that would come
// and changes nothing.
func TestCopyBetweenMapsDryRunChangesNothing(t *testing.T) {
	c := newCopyMaps(t)
	before := c.both()
	report := commandReport(t, c.must("copy", map[string]any{"at": "records", "from": 0, "to": 1, "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "triggers": true, "dry": true}))
	records, _ := report["records"].([]any)
	triggers, _ := report["triggers"].([]any)
	if !bytes.Equal(before, c.both()) || c.e.ShownMap() != 1 || report["dry"] != true || len(records) != 3 || len(triggers) != 2 {
		t.Fatalf("the dry call changed the maps or answered %v", report)
	}
	if cell := records[0].(map[string]any)["cell"]; fmt.Sprint(cell) != "[15 15]" {
		t.Fatalf("the first record would stand on %v", cell)
	}
}
