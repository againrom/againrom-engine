package game

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// checkInspector holds the tables the rules read: two unit classes, one item
// the name table holds, and structure kind 1 as a 2x2 footprint that takes
// every cell it covers.
func checkInspector() *MapInspector {
	row := func(slots map[int]int32) dbEntry {
		p := make([]int32, 40)
		for k, v := range slots {
			p[k] = v
		}
		return dbEntry{name: "row", params: p}
	}
	t := &mapload.Table{
		Units:  dbCollection{{}, row(map[int]int32{0x1d: 40, 0x1e: 2}), row(map[int]int32{0x1d: 41, 0x1e: 2})},
		Humans: dbCollection{{}, row(map[int]int32{0x10: 5, 0x18: 1234})},
	}
	t.Names = data.ItemNames{data.ItemCode(0x0101): "Sword"}
	t.Buildings = dbCollection{{}, {name: "Hut", params: []int32{2, 2, 0, 100, 0, -1}}}
	set := &terrain.StructureSet{}
	set.Classes[1] = &terrain.StructureClass{}
	return &MapInspector{table: t, structures: set}
}

// scriptNode is one action or condition of a synthetic type-7 payload.
type scriptNode struct {
	label        string
	opcode, id   uint32
	values, tags []uint32
}

// scriptPayloadWithDrop is scriptPayload for a fixture the party can start on
// and win: a script with no drop cell gets one after its actions, then an
// instant 4 and one trigger that runs it. A test of the drop-cell or the
// victory rule lays the payload out itself.
func scriptPayloadWithDrop(actions, conditions []scriptNode) []byte {
	if !slices.ContainsFunc(actions, func(n scriptNode) bool { return n.opcode == dropActionOpcode }) {
		actions = append(slices.Clone(actions), scriptNode{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}})
	}
	actions = append(slices.Clone(actions), scriptNode{label: "Mission complete", opcode: scriptOpWin, id: winActionID})
	const zero = 98
	conditions = append(slices.Clone(conditions), scriptNode{label: "Zero", opcode: mapload.ScriptConstant, id: zero, tags: []uint32{1}})
	return goalScript(actions, conditions, []goalTrigger{{name: "Win", left: zero, right: zero, actions: []uint32{winActionID}}})
}

// winActionID is the id of the fixtures' instant 4.
const winActionID = 97

// winTrigger is a 184-byte trigger record named name that runs action id
// once.
func winTrigger(name string, id uint32) []byte {
	rec := make([]byte, 184)
	copy(rec, name)
	binary.LittleEndian.PutUint32(rec[0x98:], id)
	binary.LittleEndian.PutUint32(rec[0xb4:], 1)
	return rec
}

func scriptPayload(actions, conditions []scriptNode) []byte {
	var b []byte
	put := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	for _, family := range [][]scriptNode{actions, conditions} {
		put(uint32(len(family)))
		for _, n := range family {
			rec := make([]byte, 796)
			copy(rec, n.label)
			binary.LittleEndian.PutUint32(rec[0x40:], n.opcode)
			binary.LittleEndian.PutUint32(rec[0x44:], n.id)
			for i, v := range n.values {
				binary.LittleEndian.PutUint32(rec[0x4c+4*i:], v)
			}
			for i, v := range n.tags {
				binary.LittleEndian.PutUint32(rec[0x74+4*i:], v)
			}
			b = append(b, rec...)
		}
	}
	return append(b, 0, 0, 0, 0)
}

// cleanOptions is a 32x32 map every rule passes: two units owned by the one
// side, with their own unit and group ids, and a script that holds only the
// drop cell.
// errorOptions is cleanOptions with one structure, whose owner a test sets
// outside the roster to make the report hold one error.
func errorOptions() synth.ALMOptions {
	o := cleanOptions()
	o.Objects = []synth.ALMObject{{X: 14*256 + 128, Y: 12*256 + 128, Kind: 1, Field12: 7}}
	return o
}

func cleanOptions() synth.ALMOptions {
	return synth.ALMOptions{Width: 32, Height: 32, Type7Payload: scriptPayloadWithDrop(nil, nil), Units: []synth.ALMUnit{
		{X: 12*256 + 128, Y: 12*256 + 128, ClassID: 40, ClassSubID: 2},
		{X: 16*256 + 128, Y: 18*256 + 128, ClassID: 40, ClassSubID: 2},
	}}
}

// payloadOffsets maps each record type of the file b to the offset of its payload.
func payloadOffsets(t *testing.T, b []byte) map[uint32]int {
	t.Helper()
	offsets := map[uint32]int{}
	off := 20
	for n := binary.LittleEndian.Uint32(b[12:]); n > 0 && off+20 <= len(b); n-- {
		offsets[binary.LittleEndian.Uint32(b[off+12:])] = off + 20
		off += 20 + int(binary.LittleEndian.Uint32(b[off+8:]))
	}
	return offsets
}

// built is a synthetic map after the model's own edits and a raw patch.
func built(t *testing.T, o synth.ALMOptions, edit func(*mapedit.Editor), patch func(b []byte, payload func(typeID uint32) int)) *mapedit.Editor {
	t.Helper()
	m, err := mapedit.New(synth.ALM(o))
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(m)
	}
	b := m.Bytes()
	spans := payloadOffsets(t, b)
	// Every unit gets owner slot 1, its own unit id and its own group id.
	for i := 0; i < len(o.Units); i++ {
		rec := spans[6] + i*70
		binary.LittleEndian.PutUint32(b[rec+0x14:], 1)
		binary.LittleEndian.PutUint16(b[rec+0x40:], uint16(10+i))
		binary.LittleEndian.PutUint32(b[rec+0x42:], uint32(20+i))
	}
	for i := range o.Objects {
		rec := spans[4] + i*20
		if o.Objects[i].Kind == 0x21 {
			rec = spans[4] + i*28
		}
		if o.Objects[i].Field0E == 0 {
			binary.LittleEndian.PutUint32(b[rec+0x0e:], 1)
		}
	}
	if patch != nil {
		patch(b, func(id uint32) int { return spans[id] })
	}
	m, err = mapedit.New(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func findings(t *testing.T, x *MapInspector, m *mapedit.Editor, source string) []ui.InspectionFinding {
	t.Helper()
	rows, err := x.CheckMap(m, source)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func ofRule(rows []ui.InspectionFinding, rule string) []ui.InspectionFinding {
	var out []ui.InspectionFinding
	for _, f := range rows {
		if f.Rule == rule {
			out = append(out, f)
		}
	}
	return out
}

// A unit of an owner the roster lacks is named by a warning, not an error, so
// the save it accompanies is not stopped.
func TestMapReportWarnsOfAUnitTheMissionWillNotPlace(t *testing.T) {
	m := built(t, cleanOptions(), nil, func(b []byte, payload func(uint32) int) {
		binary.LittleEndian.PutUint32(b[payload(6)+0x14:], 2)
	})
	rows := findings(t, checkInspector(), m, "x")
	if len(rows) != 1 || rows[0].Error || rows[0].Rule != "unit-owner" || rows[0].Kind != ui.KindUnit || rows[0].Index != 0 ||
		!strings.Contains(rows[0].Text, "owner slot 2") || !strings.Contains(rows[0].Text, "does not place") {
		t.Fatalf("findings %+v", rows)
	}
	if errs, _ := ui.CountFindings(rows); errs != 0 {
		t.Fatalf("%d errors would stop the save", errs)
	}
}

// A change-doll action naming a doll the open mod does not have is a warning
// on its trigger, and the same action naming a declared doll is not.
func TestMapCheckWarnsOfADollTheOpenModDoesNotHave(t *testing.T) {
	value := mod.DollValue("ffighter", 71)
	actions := []scriptNode{
		{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}},
		{label: "Mission complete", opcode: scriptOpWin, id: 97},
		{label: "Knight", opcode: scriptprofile.MissionDollOp, id: 1, values: []uint32{10, uint32(value)}, tags: []uint32{4, 1}},
		{label: "Reset", opcode: scriptprofile.MissionDollOp, id: 2, values: []uint32{10, 0}, tags: []uint32{4, 1}},
	}
	o := synth.ALMOptions{Width: 40, Height: 40, Units: extendedUnits, Type7Payload: scriptPayload(actions, nil)}
	b := built(t, o, nil, nil).Bytes()
	raw, err := alm.AppendScriptRecord(b, alm.ScriptRecord{Variables: 100, Triggers: []alm.ScriptTrigger{
		{Name: "Dolls", Once: 1, Acts: []uint32{99, 97, 1, 2}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	dir := func(withDoll bool) string {
		d := globalsMillCopy(t, raw, nil)
		if withDoll {
			writeFileAll(t, filepath.Join(d, "data", "dolls.toml"),
				[]byte(fmt.Sprintf("[[doll]]\nfigure = \"ffighter\"\nface = 71\npicture = \"assets/dolls/knight.png\"\n")))
			writeFileAll(t, filepath.Join(d, "assets", "dolls", "knight.png"), dollFixturePNG(t, dollPictureSize(), 255))
		}
		return d
	}
	for _, c := range []struct {
		name     string
		declared bool
		want     bool
	}{{"missing doll", false, true}, {"declared doll", true, false}} {
		t.Run(c.name, func(t *testing.T) {
			x, s := contextEditor(t)
			n := firstModMapEdits(t, openInW(t, s, dir(c.declared)))
			if x.mod == nil {
				t.Fatal("the mod did not open")
			}
			rows := ofRule(n.Report(), "doll-value")
			if !c.want {
				if len(rows) != 0 {
					t.Fatalf("declared doll findings %+v", rows)
				}
				return
			}
			if len(rows) != 1 || rows[0].Error || rows[0].Kind != ui.KindTrigger || rows[0].Index != 0 ||
				!strings.Contains(rows[0].Text, fmt.Sprint(value)) {
				t.Fatalf("doll findings %+v, want one warning on trigger 0 naming %d", rows, value)
			}
			if errs, _ := ui.CountFindings(n.Report()); errs != 0 {
				t.Fatalf("%d errors would stop the save", errs)
			}
		})
	}
}

func TestMapRuleTableIsDataWithAKindPerRow(t *testing.T) {
	errs := []string{"terrain-planes", "texts-folder", "map-decode", "mission-build", "record-outside", "script-reference", "item-code", "structure-kind", "global-undeclared", "player-count"}
	warnings := []string{"owner-slot", "document-copy", "doll-value", "wear-item", "unit-face", "extended-name", "unit-terrain", "left-out", "unit-owner", "registry-enemy", ui.RulePlayerSight, "structure-overlap", "structure-border", "sack-unreadable", "sack-duplicate", "drop-cell", "script-cell", "victory", "stock-link", "mod-message-text", ruleDialogueFile, "outside-campaign", ui.RuleVariableCell, "build-action-slot", "message-overlap"}
	var gotErrs, gotWarnings []string
	seen := map[string]bool{}
	for _, r := range mapRules {
		if seen[r.ID] || r.Authority == "" || r.Meaning == "" || r.run == nil {
			t.Fatalf("rule row %+v is incomplete or repeated", r.ID)
		}
		seen[r.ID] = true
		if r.Error {
			gotErrs = append(gotErrs, r.ID)
		} else {
			gotWarnings = append(gotWarnings, r.ID)
		}
	}
	if !slices.Equal(errs, gotErrs) || !slices.Equal(warnings, gotWarnings) {
		t.Fatalf("rule kinds: errors %v warnings %v", gotErrs, gotWarnings)
	}
	docs := checkInspector()
	docs.table.Mods.Documents.Registers = []mod.DocumentRegister{{Mod: "letters", ID: 1, Source: "game"}}
	node := func(op, id uint32) scriptNode {
		return scriptNode{opcode: op, id: id, values: []uint32{1, 1}, tags: []uint32{mapload.ScriptInt, mapload.ScriptInt}}
	}
	options := cleanOptions()
	options.Type7Payload = scriptPayloadWithDrop([]scriptNode{node(scriptprofile.AddEntryOp, 33)}, []scriptNode{node(scriptprofile.EntryReadOp, 34)})
	model := built(t, options, nil, nil)
	pages := mod.Mission{Mod: "letters"}.HeldPages()
	if got := ofRule(docs.report(model, "letters", pages, nil), "document-copy"); len(got) != 0 {
		t.Errorf("no loaded mod set: %+v", got)
	}
	docs.table.Mods.Set.Mods = []mod.SetEntry{{ID: "letters"}}
	rows := ofRule(docs.report(model, "letters", pages, nil), "document-copy")
	if len(rows) != 2 || rows[0].Error || rows[1].Error || rows[0].Kind != ui.KindAction || rows[1].Kind != ui.KindCondition {
		t.Fatalf("copy script warnings %+v", rows)
	}
	give := node(scriptprofile.GiveFolderOp, 35)
	give.tags[0], give.values[0], give.values[1] = mapload.ScriptUnit, 10, 5
	open := node(scriptprofile.RegisterOpenedOp, 36)
	open.values[0] = 5
	add, read := node(scriptprofile.AddEntryOp, 37), node(scriptprofile.EntryReadOp, 38)
	add.values[1], read.values[1] = 9, 9
	variable := node(scriptprofile.EntryReadOp, 39)
	variable.tags[0], variable.values[0] = scriptprofile.ParamVariable, 5
	dynamic := node(scriptprofile.AddEntryOp, 40)
	dynamic.tags[1], dynamic.values[1] = scriptprofile.ParamVariable, 9
	options.Type7Payload = scriptPayloadWithDrop([]scriptNode{give, add, dynamic, node(scriptprofile.AddEntryOp, 41)}, []scriptNode{open, read, variable})
	model = built(t, options, nil, nil)
	docs.table.Mods.Documents.Registers = nil
	if got := ofRule(docs.report(model, "letters", pages, nil), "document-copy"); len(got) != 6 {
		t.Fatalf("no registers: %+v", got)
	}
	docs.table.Mods.Documents.Registers = []mod.DocumentRegister{
		{Mod: "letters", ID: 1, Entries: []mod.DocumentEntry{{ID: 1}}},
		{Mod: "other", ID: 5},
	}
	rows = ofRule(docs.report(model, "letters", pages, nil), "document-copy")
	if len(rows) != 4 {
		t.Fatalf("missing registers and entries: %+v", rows)
	}
	for _, row := range rows {
		want := map[int]string{0: "5", 1: "9"}[row.Index]
		if row.Error || want == "" || !strings.Contains(row.Text, want) {
			t.Errorf("document warning %+v", row)
		}
	}
	if got := ofRule(findings(t, docs, model, "loose.alm"), "document-copy"); len(got) != 0 {
		t.Errorf("loose map: %+v", got)
	}
	foreign := mod.Mission{Mod: "unloaded"}.HeldPages()
	if got := ofRule(docs.report(model, "other", foreign, nil), "document-copy"); len(got) != 0 {
		t.Errorf("pages of an unloaded mod: %+v", got)
	}
	dir := t.TempDir()
	writeModText(t, dir, mod.DocumentsFile, "[[register]]\nid = 1\nname = \"copy\"\nsource = \"game\"\n[[register]]\nid = 2\nname = \"book\"\n")
	writeModText(t, dir, mod.StringsFile("en"), "\"copy\" = \"Copy\"\n\"book\" = \"Book\"\n")
	docs.mod = &editorMod{dir: dir, id: "letters"}
	missing := node(scriptprofile.AddEntryOp, 42)
	missing.values[0] = 2
	options.Type7Payload = scriptPayloadWithDrop([]scriptNode{give, add, missing}, []scriptNode{open, read})
	rows = ofRule(findings(t, docs, built(t, options, nil, nil), "loose.alm"), "document-copy")
	if len(rows) != 2 || rows[0].Kind != ui.KindAction || rows[1].Kind != ui.KindCondition || rows[0].Index != 1 || rows[1].Index != 1 {
		t.Fatalf("undeclared map in an open mod: %+v", rows)
	}
	// A rule moves between kinds by its row alone.
	x := checkInspector()
	m := built(t, cleanOptions(), nil, func(b []byte, payload func(uint32) int) {
		binary.LittleEndian.PutUint32(b[payload(6)+0x14:], 0)
	})
	if rows := findings(t, x, m, "x"); len(rows) != 1 || rows[0].Error || rows[0].Rule != "unit-owner" {
		t.Fatalf("default table: %+v", rows)
	}
	moved := slices.Clone(mapRules)
	for i := range moved {
		if moved[i].ID == "unit-owner" {
			moved[i].Error = true
		}
	}
	x.rules = moved
	if rows := findings(t, x, m, "x"); len(rows) != 1 || !rows[0].Error {
		t.Fatalf("unit-owner moved to an error: %+v", rows)
	}
	x.rules = []mapRule{}
	if rows := findings(t, x, m, "x"); len(rows) != 0 {
		t.Fatalf("empty table: %+v", rows)
	}
}

func TestMapRulesFindTheirDefectAndNothingInTheCleanMap(t *testing.T) {
	x := checkInspector()
	damaged := mod.Mission{Map: "maps/old.alm", MapBytes: damagedSacksMap()}
	if rows := ofRule(x.CheckModMap(damaged, "old.alm"), "sack-unreadable"); len(rows) != 1 || rows[0].Error || rows[0].Text != x.word("editor.check.sack.unreadable") {
		t.Fatalf("damaged sacks: %+v", rows)
	}
	if rows := findings(t, x, built(t, cleanOptions(), nil, nil), "x"); len(rows) != 0 {
		t.Fatalf("the clean map reports %+v", rows)
	}
	ground := func(m *mapedit.Editor, cx, cy uint32, item uint16) {
		if _, err := m.Place(mapedit.KindLoot, m.GroundSack(cx*256+128, cy*256+128, uint32(item))); err != nil {
			t.Fatal(err)
		}
	}
	hut := func(cx, cy uint32, kind uint32) synth.ALMObject {
		return synth.ALMObject{X: cx*256 + 128, Y: cy*256 + 128, Kind: kind, Field12: 7}
	}
	with := func(f func(*synth.ALMOptions)) synth.ALMOptions {
		o := cleanOptions()
		f(&o)
		return o
	}
	scriptWith := func(actions, conditions []scriptNode) synth.ALMOptions {
		return with(func(o *synth.ALMOptions) { o.Type7Payload = scriptPayloadWithDrop(actions, conditions) })
	}
	alive := func(unit uint32) []scriptNode {
		return []scriptNode{{label: "alive", opcode: 5, id: 3, values: []uint32{unit}, tags: []uint32{4}}}
	}
	for _, tc := range []struct {
		name, rule string
		kind       string
		index      int
		defect     func() *mapedit.Editor
		control    func() *mapedit.Editor
	}{
		{"a unit outside the map", "record-outside", "Unit", 1,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Units[1].X = 40*256 + 5 }), nil, nil)
			},
			func() *mapedit.Editor { return built(t, cleanOptions(), nil, nil) }},
		{"a structure outside the map", "record-outside", "Structure", 0,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(60, 12, 1)} }), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(14, 12, 1)} }), nil, nil)
			}},
		{"a structure footprint that leaves the map", "record-outside", "Structure", 0,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(31, 31, 1)} }), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(22, 22, 1)} }), nil, nil)
			}},
		{"a structure footprint that meets the border ring", "structure-border", "Structure", 0,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(23, 12, 1)} }), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(22, 12, 1)} }), nil, nil)
			}},
		{"a sack outside the map", "record-outside", "Sack", 0,
			func() *mapedit.Editor {
				return built(t, cleanOptions(), func(m *mapedit.Editor) { ground(m, 40, 12, 0x0101) }, nil)
			},
			func() *mapedit.Editor {
				return built(t, cleanOptions(), func(m *mapedit.Editor) { ground(m, 14, 14, 0x0101) }, nil)
			}},
		{"a script naming a unit the map lacks", "script-reference", "Condition", 0,
			func() *mapedit.Editor { return built(t, scriptWith(nil, alive(77)), nil, nil) },
			func() *mapedit.Editor { return built(t, scriptWith(nil, alive(10)), nil, nil) }},
		{"a script naming a unit above the hero band", "script-reference", "Condition", 0,
			func() *mapedit.Editor { return built(t, scriptWith(nil, alive(12345)), nil, nil) },
			func() *mapedit.Editor { return built(t, scriptWith(nil, alive(10)), nil, nil) }},
		{"a role beyond the last hero section", "script-reference", "Condition", 0,
			func() *mapedit.Editor { return built(t, scriptWith(nil, alive(10236)), nil, nil) },
			func() *mapedit.Editor { return built(t, scriptWith(nil, alive(10235)), nil, nil) }},
		{"a script naming a structure the map lacks", "script-reference", "Condition", 0,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) {
					o.Objects = []synth.ALMObject{hut(14, 12, 1)}
					o.Type7Payload = scriptPayloadWithDrop(nil, []scriptNode{{label: "structure", opcode: 21, id: 3, values: []uint32{99}, tags: []uint32{9}}})
				}), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) {
					o.Objects = []synth.ALMObject{hut(14, 12, 1)}
					o.Type7Payload = scriptPayloadWithDrop(nil, []scriptNode{{label: "structure", opcode: 21, id: 3, values: []uint32{7}, tags: []uint32{9}}})
				}), nil, nil)
			}},
		{"a script naming a group no unit holds", "script-reference", "Action", 0,
			func() *mapedit.Editor {
				return built(t, scriptWith([]scriptNode{{label: "group", opcode: 6, id: 4, values: []uint32{99}, tags: []uint32{2}}}, nil), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, scriptWith([]scriptNode{{label: "group", opcode: 6, id: 4, values: []uint32{21}, tags: []uint32{2}}}, nil), nil, nil)
			}},
		{"a unit with an owner outside the roster", "unit-owner", "Unit", 0,
			func() *mapedit.Editor {
				return built(t, cleanOptions(), nil, func(b []byte, payload func(uint32) int) {
					binary.LittleEndian.PutUint32(b[payload(6)+0x14:], 2)
				})
			},
			func() *mapedit.Editor { return built(t, cleanOptions(), nil, nil) }},
		{"more players than the game has", "player-count", "Player", 16,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Players = make([]synth.ALMPlayer, 17) }), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Players = make([]synth.ALMPlayer, 16) }), nil, nil)
			}},
		{"a structure with an owner outside the roster", "owner-slot", "Structure", 0,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(14, 12, 1)} }), nil, func(b []byte, payload func(uint32) int) {
					binary.LittleEndian.PutUint32(b[payload(4)+0x0e:], 0)
				})
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(14, 12, 1)} }), nil, nil)
			}},
		{"a sack of an item the tables lack", "item-code", "Sack", 0,
			func() *mapedit.Editor {
				return built(t, cleanOptions(), func(m *mapedit.Editor) { ground(m, 14, 14, 0x0999) }, nil)
			},
			func() *mapedit.Editor {
				return built(t, cleanOptions(), func(m *mapedit.Editor) { ground(m, 14, 14, 0x0101) }, nil)
			}},
		{"a structure kind the tables lack", "structure-kind", "Structure", 0,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(14, 12, 77)} }), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(14, 12, 1)} }), nil, nil)
			}},
		{"a unit on a cell it cannot enter", "unit-terrain", "Unit", 0,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) {
					o.Overlay = make([]uint8, 32*32)
					o.Overlay[12*32+12] = 1
				}), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) {
					o.Overlay = make([]uint8, 32*32)
					o.Overlay[20*32+20] = 1
				}), nil, nil)
			}},
		{"structures over the same cells", "structure-overlap", "Structure", 1,
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(14, 12, 1), hut(15, 13, 1)} }), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, with(func(o *synth.ALMOptions) { o.Objects = []synth.ALMObject{hut(14, 12, 1), hut(20, 12, 1)} }), nil, nil)
			}},
		{"two sacks on one cell", "sack-duplicate", "Sack", 1,
			func() *mapedit.Editor {
				return built(t, cleanOptions(), func(m *mapedit.Editor) { ground(m, 14, 14, 0x0101); ground(m, 14, 14, 0x0101) }, nil)
			},
			func() *mapedit.Editor {
				return built(t, cleanOptions(), func(m *mapedit.Editor) { ground(m, 14, 14, 0x0101); ground(m, 15, 14, 0x0101) }, nil)
			}},
		{"a drop cell outside the map", "drop-cell", "Action", 0,
			func() *mapedit.Editor {
				return built(t, scriptWith([]scriptNode{{label: "drop", opcode: 0x10002, id: 1, values: []uint32{40, 40}, tags: []uint32{5, 6}}}, nil), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, scriptWith([]scriptNode{{label: "drop", opcode: 0x10002, id: 1, values: []uint32{14, 14}, tags: []uint32{5, 6}}}, nil), nil, nil)
			}},
		{"a condition with a cell off the map", "script-cell", "Condition", 0,
			func() *mapedit.Editor {
				return built(t, scriptWith(nil, []scriptNode{{label: "sack", opcode: 14, id: 3, values: []uint32{^uint32(3), 12}, tags: []uint32{5, 6}}}), nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, scriptWith(nil, []scriptNode{{label: "sack", opcode: 14, id: 3, values: []uint32{14, 12}, tags: []uint32{5, 6}}}), nil, nil)
			}},
		{"a drop cell on blocked ground", "drop-cell", "Action", 0,
			func() *mapedit.Editor {
				o := scriptWith([]scriptNode{{label: "drop", opcode: 0x10002, id: 1, values: []uint32{14, 14}, tags: []uint32{5, 6}}}, nil)
				o.Overlay = make([]uint8, 32*32)
				o.Overlay[14*32+14] = 1
				return built(t, o, nil, nil)
			},
			func() *mapedit.Editor {
				return built(t, scriptWith([]scriptNode{{label: "drop", opcode: 0x10002, id: 1, values: []uint32{14, 14}, tags: []uint32{5, 6}}}, nil), nil, nil)
			}},
		{"a unit whose stock link names another unit's stock", "stock-link", "Unit", 0,
			func() *mapedit.Editor { return stockLinked(t, 11).Editor },
			func() *mapedit.Editor { return stockLinked(t, 10).Editor }},
		{"a unit whose stock link names no record", "stock-link", "Unit", 0,
			func() *mapedit.Editor { return stockLinked(t, 10).withLink(t, 9) },
			func() *mapedit.Editor { return stockLinked(t, 10).Editor }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ofRule(findings(t, x, tc.defect(), "scenario/10.alm"), tc.rule)
			if len(got) != 1 || string(got[0].Kind) != tc.kind || got[0].Index != tc.index {
				t.Fatalf("%s findings: %+v; want one on %s #%d", tc.rule, got, tc.kind, tc.index)
			}
			if rows := findings(t, x, tc.control(), "scenario/10.alm"); len(rows) != 0 {
				t.Fatalf("the map without the defect reports %+v", rows)
			}
		})
	}
	items := checkInspector()
	gear := wrTable(t)
	items.table.Shapes, items.table.Materials, items.table.Weapons, items.table.Armors = gear.Shapes, gear.Materials, gear.Weapons, gear.Armors
	const potion = data.ItemCode(0x0e01)
	items.table.Names = data.ItemNames{potion: "Tonic", data.ItemCode(wrMageCode): "Shoes", data.ItemCode(wrFighterCode): "Boots"}
	wear := func(code data.ItemCode) scriptNode {
		return scriptNode{label: "Wear", opcode: scriptprofile.WearOp, id: 1, values: []uint32{10, mapload.ScriptItemValue(code)}, tags: []uint32{mapload.ScriptUnit, mapload.ScriptItem}}
	}
	for _, code := range []data.ItemCode{potion, data.ItemCode(wrMageCode), data.ItemCode(wrFighterCode), 0x0e02} {
		model := built(t, scriptWith([]scriptNode{wear(code)}, nil), nil, nil)
		rows := ofRule(findings(t, items, model, "x"), "wear-item")
		if code == potion {
			if len(rows) != 1 || rows[0].Error || rows[0].Kind != ui.KindAction || !strings.Contains(rows[0].Text, "Tonic") {
				t.Errorf("unworn item warning %+v", rows)
			}
			if err := model.Delete(mapedit.KindTrigger, 0); err != nil {
				t.Fatal(err)
			}
			raw, err := alm.AppendScriptRecord(model.Bytes(), alm.ScriptRecord{Variables: 100, Triggers: []alm.ScriptTrigger{{Name: "Wear", Once: 1, Acts: []uint32{1, 1}}}})
			if err != nil {
				t.Fatal(err)
			}
			used, err := mapedit.New(raw)
			if err != nil {
				t.Fatal(err)
			}
			hit := ofRule(findings(t, items, used, "x.almx"), "wear-item")
			if len(hit) != 1 || hit[0].Error || hit[0].Kind != ui.KindTrigger || hit[0].Index != 0 || !strings.Contains(hit[0].Text, "Tonic") {
				t.Errorf("trigger warning %+v", hit)
			}
		} else if len(rows) != 0 {
			t.Errorf("item %d: unexpected warning %+v", code, rows)
		}
	}
	// The party is not a placed unit.
	if rows := findings(t, x, built(t, scriptWith(nil, alive(10001)), nil, nil), "x"); len(rows) != 0 {
		t.Fatalf("a condition naming the party: %+v", rows)
	}
	o := cleanOptions()
	o.Objects = []synth.ALMObject{hut(16, 16, 1)}
	for _, block := range []int32{1, 0} {
		x.table.Buildings = dbCollection{{}, {name: "Hut", params: []int32{1, 1, 0, 100, block, 1}}}
		o.Overlay = make([]uint8, 32*32)
		if block == 0 {
			o.Overlay[16*32+16] = 1
		}
		rows := ofRule(findings(t, x, built(t, o, nil, nil), "x"), ui.RuleDropCell)
		if len(rows) != int(block) || block == 1 && rows[0].Cell != image.Pt(16, 16) {
			t.Errorf("drop inside hut with blocking mask %d: %+v", block, rows)
		}
	}
}

type linkedMap struct{ *mapedit.Editor }

// stockLinked is the clean map with one stock record owned by unit id owner and
// unit 0's stock link naming it.
func stockLinked(t *testing.T, owner uint32) linkedMap {
	t.Helper()
	return linkedMap{built(t, cleanOptions(), func(m *mapedit.Editor) {
		rec := m.GroundSack(0, 0, 0x0101)
		binary.LittleEndian.PutUint32(rec[0x04:], owner)
		if _, err := m.Place(mapedit.KindLoot, rec); err != nil {
			t.Fatal(err)
		}
	}, func(b []byte, payload func(uint32) int) {
		binary.LittleEndian.PutUint32(b[payload(6)+0x18:], 1)
	})}
}

// withLink returns the map with unit 0's stock link set to link.
func (l linkedMap) withLink(t *testing.T, link uint32) *mapedit.Editor {
	t.Helper()
	b := l.Bytes()
	binary.LittleEndian.PutUint32(b[payloadOffsets(t, b)[6]+0x18:], link)
	m, err := mapedit.New(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func worldFS(t *testing.T, files ...synth.File) *vfs.FS {
	t.Helper()
	path := filepath.Join(t.TempDir(), WorldArchive)
	if err := os.WriteFile(path, synth.Archive(files), 0o600); err != nil {
		t.Fatal(err)
	}
	fsys, err := vfs.Open([]string{path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fsys
}

func TestMapCheckAndTriggersUseTheLoadedScript(t *testing.T) {
	payload := goalScript([]scriptNode{
		{label: "start", opcode: dropActionOpcode, id: 8, values: []uint32{270, 14, 99}, tags: []uint32{5, 6, 3}},
		{label: "win", opcode: scriptOpWin, id: 9},
	}, []scriptNode{
		{label: "constant", opcode: mapload.ScriptConstant, id: 1, values: []uint32{99}, tags: []uint32{3}},
		{label: "player", opcode: 5, id: 2, values: []uint32{1}, tags: []uint32{3}},
		{label: "late", opcode: 5, id: 3, values: []uint32{8001}, tags: []uint32{3}},
	}, []goalTrigger{
		{name: "ignored", right: 1, actions: []uint32{8}},
		{name: "win", left: 1, right: 1, actions: []uint32{9}},
	})
	o := cleanOptions()
	o.Type7Payload = payload
	b := secondFixtureMap()
	offset := secondPayloads(b)(7)
	binary.LittleEndian.PutUint32(b[offset-alm.RecordHeaderSize+alm.RecordPayloadSize:], uint32(len(payload)))
	second, err := mapedit.New(append(b[:offset], payload...))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		x         *MapInspector
		model     *mapedit.Editor
		badPlayer bool
	}{
		{"rom1", checkInspector(), built(t, o, nil, nil), true},
		{"rom2", secondTestInspector(t), second, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := tc.model.ViewCopy()
			if err != nil {
				t.Fatal(err)
			}
			sc, err := m.Script()
			if err != nil {
				t.Fatal(err)
			}
			c := mapCheck{x: tc.x, model: tc.model, m: m, script: sc}
			report, err := c.compiledScript()
			if err != nil || !slices.Equal(report.DroppedTriggers, []int{0}) || len(c.buildActionSlot()) != 0 ||
				!slices.Equal(report.PackedCoordinates, []uint16{0x0e0e}) ||
				!slices.Equal(mapload.DropCells(m), []mapload.Cell{{X: 14, Y: 14}}) {
				t.Fatalf("start or trigger changed: %+v, %v", report, err)
			}
			hits := c.scriptReference()
			if len(hits) > 1 || (len(hits) == 1) != tc.badPlayer || len(hits) == 1 && (hits[0].Kind != ui.KindCondition || hits[0].Index != 2) {
				t.Fatalf("player references: %+v", hits)
			}
			d := &ui.InspectionDocument{}
			inspectScript(d, m, sc, tc.model.Profile(), plainText, alm.PlayerNameText, tc.x.table)
			for _, r := range d.Records {
				if r.Kind == ui.KindTrigger {
					continue
				}
				want := tc.badPlayer && r.Kind == ui.KindCondition && r.Index == 2
				if strings.Contains(r.Warning, "Unresolved player") != want {
					t.Errorf("%s %d: %s", r.Kind, r.Index, r.Warning)
				}
				if r.Kind == ui.KindAction && r.Index == 0 && (len(r.References) != 1 || len(r.References[0].Targets) != 1 || r.References[0].Targets[0].Cell != image.Pt(14, 14)) {
					t.Errorf("start links: %+v", r.References)
				}
			}
		})
	}
	for _, tc := range []struct {
		name              string
		extended, refused bool
	}{
		{"original records", false, false},
		{"extended endpoints", true, false},
		{"compile error", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := cleanOptions()
			actions := []scriptNode{
				{label: "group", opcode: 6, id: 21, values: []uint32{77}, tags: []uint32{mapload.ScriptGroup}},
				{label: "start", opcode: dropActionOpcode, id: 22, values: []uint32{15, 0}, tags: []uint32{5, 6}},
				{label: "zero", opcode: 6, id: 23, values: []uint32{0}, tags: []uint32{mapload.ScriptGroup}},
			}
			if tc.refused {
				actions[0].opcode = mapload.AgainromScriptOperation(false)
			}
			o.Type7Payload = scriptPayloadWithDrop(actions, []scriptNode{
				{label: "player", opcode: 5, id: 31, values: []uint32{1, 99}, tags: []uint32{mapload.ScriptInt, mapload.ScriptPlayer}},
			})
			model := built(t, o, nil, nil)
			if tc.extended {
				if err := model.ExtendScript(); err != nil {
					t.Fatal(err)
				}
			}
			m, err := model.ViewCopy()
			if err != nil {
				t.Fatal(err)
			}
			sc, err := m.Script()
			if err != nil {
				t.Fatal(err)
			}
			c := mapCheck{x: checkInspector(), model: model, m: m, script: sc}
			report, err := c.compiledScript()
			if (err != nil) != tc.refused {
				t.Fatalf("compile error: %v", err)
			}
			if tc.extended {
				_, group := report.ActionOf[21]
				_, zero := report.ActionOf[23]
				_, player := report.CheckOf[31]
				if !group || !zero || !player || len(report.Unresolved)+len(report.OmittedActions)+len(report.OmittedChecks) != 0 {
					t.Fatalf("extended bindings: %+v", report)
				}
			}
			hits := c.scriptReference()
			if tc.refused {
				if len(hits) == 0 || !strings.Contains(hits[0].Text, "names no unit") {
					t.Fatalf("missing compile error: %+v", hits)
				}
				hits = hits[1:]
			}
			if !tc.extended {
				if len(hits) != 3 || !strings.Contains(hits[1].Text, "names group 0,") {
					t.Fatalf("original group zero: %+v", hits)
				}
				hits = slices.Delete(hits, 1, 2)
			}
			if len(hits) != 2 || hits[0].Kind != ui.KindAction || hits[0].Index != 0 || !strings.Contains(hits[0].Text, "names group 77,") ||
				hits[1].Kind != ui.KindCondition || hits[1].Index != 0 || !strings.Contains(hits[1].Text, "parameter 1 names player 99,") {
				t.Fatalf("missing records: %+v", hits)
			}
			d := &ui.InspectionDocument{}
			inspectScript(d, m, sc, model.Profile(), plainText, alm.PlayerNameText, c.x.table)
			if !strings.Contains(d.Records[d.Script.Actions[0].Record].Warning, "Unresolved Group 77") ||
				!strings.Contains(d.Records[d.Script.Conditions[0].Record].Warning, "Unresolved player slot 99") {
				t.Fatalf("panel warnings: %+v", d.Records)
			}
			drops := c.dropCell()
			if len(drops) != 2 || drops[0].HasCell || drops[1].Kind != ui.KindAction || drops[1].Index != 1 ||
				!drops[1].HasCell || drops[1].Cell != image.Pt(15, 0) || drops[1].Text != c.say("editor.check.drop.blocked", 15, 0)+c.tail("drop-cell", "") {
				t.Fatalf("fallback and authored cell: %+v", drops)
			}
		})
	}
}

func TestMapReportRunsTheMissionBuildAndNamesItsRefusal(t *testing.T) {
	// A unit definition row too short for the columns the build reads is a
	// refusal of the mission build; the same map over whole rows builds.
	x := checkInspector()
	m := built(t, cleanOptions(), nil, nil)
	if rows := findings(t, x, m, "scenario/10.alm"); len(rows) != 0 {
		t.Fatalf("whole rows: %+v", rows)
	}
	o := cleanOptions()
	o.Type7Payload = scriptPayloadWithDrop([]scriptNode{
		{label: "Undying", opcode: mapload.AgainromScriptOperation(false), id: 51, values: []uint32{1}, tags: []uint32{mapload.ScriptInt}},
	}, nil)
	rows := findings(t, x, built(t, o, nil, nil), "scenario/10.alm")
	if len(rows) != 1 || !rows[0].Error || rows[0].Rule != "script-reference" || !strings.Contains(rows[0].Text, "node 51") || !strings.Contains(rows[0].Text, "names no unit") {
		t.Fatalf("unlinked action prevents compilation: %+v", rows)
	}
	x.table = authoringTable()
	got := ofRule(findings(t, x, m, "scenario/10.alm"), "mission-build")
	if len(got) != 1 || !got[0].Error || got[0].Kind != "" || !strings.Contains(got[0].Text, "slots 0 to 37 are required") {
		t.Fatalf("short rows: %+v", got)
	}
}

func TestMapReportRunsTheInstalledTerrainRefusal(t *testing.T) {
	x := checkInspector()
	x.archives = &Archives{Containers: worldFS(t, synth.File{Path: "data/map.reg", Data: synth.Reg(0, nil)})}
	small := built(t, synth.ALMOptions{Width: 4, Height: 4, Type7Payload: make([]byte, 12)}, nil, nil)
	got := ofRule(findings(t, x, small, "x"), "terrain-planes")
	if len(got) != 1 || got[0].Kind != "" || !got[0].Error || !strings.Contains(got[0].Text, "dimensions in 8..256") {
		t.Fatalf("a 4x4 map: %+v", got)
	}
	// The mission-build rule leaves the refusal to the rule that names it.
	if rows := findings(t, x, small, "x"); len(ofRule(rows, "mission-build")) != 0 {
		t.Fatalf("the refusal is reported twice: %+v", rows)
	}
	tiles := synth.ALMOptions{Width: 32, Height: 32, Type7Payload: make([]byte, 12)}
	if rows := findings(t, x, built(t, tiles, nil, nil), "x"); len(ofRule(rows, "terrain-planes")) != 0 {
		t.Fatalf("a 32x32 map: %+v", rows)
	}
	// Terrain pairs of strip groups 13 to 15 were never initialised.
	bad := built(t, tiles, nil, func(b []byte, payload func(uint32) int) {
		binary.LittleEndian.PutUint16(b[payload(1)+2*17:], 13<<6)
	})
	if got := ofRule(findings(t, x, bad, "x"), "terrain-planes"); len(got) != 1 || !strings.Contains(got[0].Text, "uninitialized terrain pair") {
		t.Fatalf("a tile of strip group 13: %+v", got)
	}
}

func TestMapReportIsMemoisedOnTheBytesAndGatesNoSave(t *testing.T) {
	x := checkInspector()
	o := errorOptions()
	o.Objects[0].Kind = 77
	m := built(t, o, nil, nil)
	s := &mapInspectionEdits{inspector: x, model: m, source: "scenario/20.alm", saved: m.Bytes()}
	first := s.Report()
	if len(first) != 1 || &first[0] != &s.Report()[0] {
		t.Fatalf("report %+v is not kept for the same bytes", first)
	}
	target := filepath.Join(t.TempDir(), "out.alm")
	if got, err := s.SaveAs(target); err != nil || got != target {
		t.Fatalf("Save As: %q %v", got, err)
	}
	dir := writeEditorMod(t, t.TempDir(), editorModMissions)
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	s.source = "scenario/20.alm"
	got, err := s.SaveIntoMod()
	if err != nil {
		t.Fatalf("Save into the mod: %v", err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatal(err)
	}
	// An edit changes the bytes, so the report is made again.
	if err := s.model.SetField(mapedit.KindStructure, 0, "kind", 1); err != nil {
		t.Fatal(err)
	}
	if rows := s.Report(); len(rows) != 0 {
		t.Fatalf("after the kind was set: %+v", rows)
	}
	target = filepath.Join(t.TempDir(), "repaired.alm")
	if at, err := s.SaveAs(target); err != nil || at != got {
		t.Fatalf("Save As of the repaired map leaves %q open: %v", at, err)
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != string(mustSaveBytes(t, s)) {
		t.Fatalf("the copy of the repaired map: %v", err)
	}
}

func TestMapReportKeepsInstalledFactsAsWarnings(t *testing.T) {
	// A report of only warnings does not refuse a save.
	x := checkInspector()
	m := built(t, cleanOptions(), func(m *mapedit.Editor) {
		for i := 0; i < 2; i++ {
			if _, err := m.Place(mapedit.KindLoot, m.GroundSack(14*256+128, 14*256+128, 0x0101)); err != nil {
				t.Fatal(err)
			}
		}
	}, nil)
	s := &mapInspectionEdits{inspector: x, model: m, source: "x", saved: m.Bytes()}
	rows := s.Report()
	if errs, warnings := ui.CountFindings(rows); errs != 0 || warnings != 1 {
		t.Fatalf("%+v", rows)
	}
	if err := s.gate(); err != nil {
		t.Fatal(err)
	}
}

// The unit-terrain warning for a ring unit names the inner cell the game
// moves it to, which is the cell that refuses it.
func TestMapRuleUnitInTheBorderRingNamesTheCellTheGameMovesItTo(t *testing.T) {
	x := checkInspector()
	const ring = "the game moves it to cell 8,12"
	for _, c := range []struct {
		name   string
		x, y   int
		closed image.Point
		ring   bool
	}{
		{"a unit in the ring", 3, 12, image.Pt(8, 12), true},
		{"a unit on blocked ground inside the ring", 12, 12, image.Pt(12, 12), false},
	} {
		o := cleanOptions()
		o.Units = []synth.ALMUnit{{X: uint32(c.x*256 + 128), Y: uint32(c.y*256 + 128), ClassID: 40, ClassSubID: 2}}
		o.Overlay = make([]uint8, 32*32)
		o.Overlay[c.closed.Y*32+c.closed.X] = 1
		rows := ofRule(findings(t, x, built(t, o, nil, nil), "x"), "unit-terrain")
		if len(rows) != 1 || strings.Contains(rows[0].Text, ring) != c.ring {
			t.Errorf("%s: unit-terrain findings %+v, want one, naming the move: %v", c.name, rows, c.ring)
		}
	}
}
