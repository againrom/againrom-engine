package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// The map check names each thing of the map the game leaves out, in the
// language of the install.
func TestMapCheckNamesWhatTheGameLeavesOut(t *testing.T) {
	for _, lang := range []string{"english", "russian"} {
		book, x := words.For(lang), checkInspector()
		x.archives = &Archives{}
		x.archives.Base.Profile.Language = lang

		o := cleanOptions()
		o.Units = append(o.Units,
			synth.ALMUnit{X: 12*256 + 128, Y: 12*256 + 128, ClassID: 41, ClassSubID: 2},
			synth.ALMUnit{X: 14*256 + 128, Y: 14*256 + 128, ClassID: 77, ClassSubID: 2})
		script := scriptPayload(nil, []scriptNode{{label: "alive", opcode: 5, id: 3}})
		trigger := winTrigger("Half", 0)
		binary.LittleEndian.PutUint32(trigger[0x80:], 3)
		o.Type7Payload = append(binary.LittleEndian.AppendUint32(script[:len(script)-4], 1), trigger...)
		m := built(t, o, func(m *mapedit.Editor) {
			if _, err := m.Place(mapedit.KindLoot, m.GroundSack(20*256+128, 20*256+128, 0x0001)); err != nil {
				t.Fatal(err)
			}
		}, nil)
		want := []struct {
			kind  ui.RecordKind
			index int
			text  string
		}{
			{ui.KindUnit, 2, fmt.Sprintf(book.Text("editor.check.leftout.taken"), 12, 12, 0)},
			{ui.KindUnit, 3, book.Text("editor.check.leftout.class")},
			{ui.KindSack, 0, fmt.Sprintf(book.Text("editor.check.leftout.item"), 0)},
			{ui.KindTrigger, 0, book.Text("editor.check.leftout.once")},
			{ui.KindTrigger, 0, fmt.Sprintf(book.Text("editor.check.leftout.halfright"), "Half", 1)},
		}
		rows := ofRule(findings(t, x, m, "x"), "left-out")
		if len(rows) != len(want) {
			t.Fatalf("%s: findings %+v, want %d", lang, rows, len(want))
		}
		for i, w := range want {
			if r := rows[i]; r.Error || r.Kind != w.kind || r.Index != w.index || r.Text != w.text ||
				cyrillic.MatchString(r.Text) != (lang == "russian") {
				t.Errorf("%s: finding %d is %+v, want %+v", lang, i, r, w)
			}
		}
	}
}

func TestMapCheckScriptSlotsDialoguesAndCastingIdentity(t *testing.T) {
	t.Run("script slots and duplicate ids", func(t *testing.T) {
		const mark = math.MaxUint32
		x, book := checkInspector(), words.For("english")
		actions := []scriptNode{
			{label: "Drop", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}},
			{label: "Win", opcode: scriptOpWin, id: 10},
			{label: "WinDup", opcode: scriptOpWin, id: 10},
		}
		conditions := []scriptNode{
			{label: "C1", opcode: mapload.ScriptConstant, id: 1, tags: []uint32{1}},
			{label: "C2", opcode: mapload.ScriptConstant, id: 2, tags: []uint32{1}},
			{label: "C2Dup", opcode: mapload.ScriptConstant, id: 2, tags: []uint32{1}},
			{label: "Unbuilt", opcode: 5, id: 3, values: []uint32{77}, tags: []uint32{4}},
		}
		origTriggers := []alm.ScriptTrigger{
			{Name: "DropLeft", Left: []uint32{0}, Right: []uint32{1}, Acts: []uint32{10}},
			{Name: "HalfSides", Left: []uint32{1, 0, 1}, Right: []uint32{2, 1, 0}, Acts: []uint32{10}},
			{Name: "Missing", Left: []uint32{1}, Right: []uint32{555}, Acts: []uint32{777}},
			{Name: "Silent", Left: []uint32{1, mark, 0}, Right: []uint32{mark, 2, 0}, Acts: []uint32{mark, 99, 10}},
			{Name: "EmptyDrop", Left: []uint32{0}, Right: []uint32{0}},
			{Name: "UnbuiltRef", Left: []uint32{1}, Right: []uint32{3}, Acts: []uint32{10}},
		}
		extTriggers := []alm.ScriptTrigger{
			{Name: "Missing", Left: []uint32{1}, Right: []uint32{555}, Acts: []uint32{777}},
			{Name: "Silent", Left: []uint32{1}, Right: []uint32{2}, Acts: []uint32{99, 10}},
			{Name: "Empty"},
			{Name: "UnbuiltRef", Left: []uint32{1}, Right: []uint32{3}, Acts: []uint32{10}},
		}
		type wantRow struct {
			kind  ui.RecordKind
			index int
			text  string
		}
		for _, extended := range []bool{false, true} {
			o := cleanOptions()
			nodes := scriptPayload(actions, conditions)
			var m *mapedit.Editor
			var want []wantRow
			if !extended {
				payload := binary.LittleEndian.AppendUint32(nodes[:len(nodes)-4], uint32(len(origTriggers)))
				for _, tr := range origTriggers {
					rec := make([]byte, alm.ScriptTriggerSize)
					alm.ScriptTriggerSlots.Write(rec, []byte(tr.Name), tr)
					payload = append(payload, rec...)
				}
				o.Type7Payload = payload
				m = built(t, o, nil, nil)
				want = []wantRow{
					{ui.KindTrigger, 0, fmt.Sprintf(book.Text("editor.check.leftout.halfleft.drop"), "DropLeft", 1)},
					{ui.KindTrigger, 1, fmt.Sprintf(book.Text("editor.check.leftout.halfleft"), "HalfSides", 2)},
					{ui.KindTrigger, 1, fmt.Sprintf(book.Text("editor.check.leftout.halfright"), "HalfSides", 3)},
					{ui.KindTrigger, 2, fmt.Sprintf(book.Text("editor.check.leftout.misscond"), "Missing", 1)},
					{ui.KindTrigger, 2, fmt.Sprintf(book.Text("editor.check.leftout.missact"), "Missing", 1)},
					{"", 0, fmt.Sprintf(book.Text("editor.check.leftout.dupid"), 2)},
				}
			} else {
				o.Type7Payload = nodes
				raw, err := alm.AppendScriptRecord(built(t, o, nil, nil).Bytes(), alm.ScriptRecord{Variables: 100, Triggers: extTriggers})
				if err != nil {
					t.Fatal(err)
				}
				if m, err = mapedit.New(raw); err != nil {
					t.Fatal(err)
				}
				want = []wantRow{
					{ui.KindTrigger, 0, fmt.Sprintf(book.Text("editor.check.leftout.misscond.extended"), "Missing", 1)},
					{ui.KindTrigger, 0, fmt.Sprintf(book.Text("editor.check.leftout.missact.extended"), "Missing", 1)},
					{"", 0, fmt.Sprintf(book.Text("editor.check.leftout.dupid"), 2)},
				}
			}
			rows := ofRule(findings(t, x, m, "x"), "left-out")
			if len(rows) != len(want) {
				t.Fatalf("extended=%v: left-out findings %+v, want %d", extended, rows, len(want))
			}
			for i, w := range want {
				if r := rows[i]; r.Error || r.Kind != w.kind || r.Index != w.index || r.Text != w.text {
					t.Errorf("extended=%v finding %d = %+v, want %+v", extended, i, r, w)
				}
			}
		}
	})

	t.Run("missing dialogue file", func(t *testing.T) {
		s := dialogueTrigger(t, "mill", "ghost")
		s.inspector.rules, s.reported = nil, nil
		rows := ofRule(s.Report(), ruleDialogueFile)
		if len(rows) != 1 || rows[0].Error || rows[0].Kind != ui.KindAction || !strings.Contains(rows[0].Text, "ghost") {
			t.Fatalf("workspace missing dialogue findings %+v", rows)
		}
		err := s.dialoguesGate()
		if err == nil || !strings.Contains(s.inspector.inLanguage(err).Error(), "A trigger starts the dialogue ghost, which has no file") {
			t.Fatalf("dialoguesGate = %v, want missing-file refusal", err)
		}
		if _, err := s.WriteDialogue("ghost", ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Text: map[string]string{"en": "Hi"}}}}); err != nil {
			t.Fatal(err)
		}
		if got := ofRule(s.Report(), ruleDialogueFile); len(got) != 0 {
			t.Fatalf("after adding dialogue file: %+v", got)
		}
		if err := s.dialoguesGate(); err != nil {
			t.Fatalf("dialoguesGate after adding file: %v", err)
		}

		raw := s.model.Bytes()
		x := checkInspector()
		m, err := mapedit.New(raw)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		loose := filepath.Join(dir, "quest.almx")
		writeFileAll(t, loose, raw)
		if got := ofRule(findings(t, x, m, loose), ruleDialogueFile); len(got) != 2 || got[0].Error || got[1].Error {
			t.Fatalf("loose map without dialogue folder: %+v", got)
		}
		talk := []byte("[[node]]\nid = 1\nen = \"Hi\"\n")
		writeFileAll(t, filepath.Join(dir, "quest.dialogs", "mill.toml"), talk)
		writeFileAll(t, filepath.Join(dir, "quest.dialogs", "ghost.toml"), talk)
		if got := ofRule(findings(t, x, m, loose), ruleDialogueFile); len(got) != 0 {
			t.Fatalf("loose map with dialogue files: %+v", got)
		}
		if got := ofRule(x.CheckModMap(mod.Mission{Map: "maps/quest.almx", MapBytes: raw}, "mod/x"), ruleDialogueFile); len(got) != 2 {
			t.Fatalf("CheckModMap without dialogue files: %+v", got)
		}
		if got := ofRule(x.CheckModMap(mod.Mission{Map: "maps/quest.almx", MapBytes: raw, DialogueFiles: map[string][]byte{"mill": talk, "ghost": talk}}, "mod/x"), ruleDialogueFile); len(got) != 0 {
			t.Fatalf("CheckModMap with dialogue files: %+v", got)
		}
		if got := ofRule(findings(t, x, m, "x"), ruleDialogueFile); len(got) != 0 {
			t.Fatalf("synthetic source gave false dialogue findings: %+v", got)
		}
		s.workspace.Dialogues["mill"] = []byte("[[node]]\nid = 7\nen = \"Hi\"\n[[reply]]\nen = \"Yes\"\ndo = [555]\n")
		s.reported = nil
		if got := ofRule(s.Report(), ruleDialogueFile); len(got) != 1 || got[0].Error || got[0].Kind != "" {
			t.Fatalf("missing reply action: %+v", got)
		}
		if err := s.dialoguesGate(); err != nil {
			t.Fatalf("reply warning blocked saving: %v", err)
		}
	})

	t.Run("reply node IDs", func(t *testing.T) {
		x := secondTestInspector(t)
		talk := []byte(`[[node]]
id = 7
en = "Hello"
[[reply]]
en = "Yes"
do = [21, 555]
when = [{ left = 2, right = 555 }, { hero = "mage" }]
[[reply]]
en = "Again"
do = [555]
when = [{ left = 555, right = 555 }]
`)
		m := mod.Mission{Map: "maps/quest.almx", MapBytes: secondMillMap(t, 1),
			DialogueFiles: map[string][]byte{"mill": talk, "broken": []byte("[[node]")}}
		rows := ofRule(x.CheckModMap(m, "mod/x"), ruleDialogueFile)
		if len(rows) != 2 {
			t.Fatalf("reply findings %+v", rows)
		}
		for i, word := range []string{"editor.check.kind.action", "editor.check.kind.condition"} {
			want := fmt.Sprintf(x.word("editor.check.dialogue.node"), "mill", 7, x.word(word), 555)
			if rows[i].Error || rows[i].Text != want {
				t.Errorf("reply finding %+v, want warning %q", rows[i], want)
			}
		}
	})

	t.Run("structure identity keeps casting records", func(t *testing.T) {
		for _, version := range []uint32{990, 989} {
			o := errorOptions()
			raw := built(t, o, nil, nil).Bytes()
			binary.LittleEndian.PutUint32(raw[alm.FileFormatVersion:], version)
			m, err := mapedit.New(raw)
			if err != nil {
				t.Fatal(err)
			}
			castIdx, err := m.AddSpellFrom(mapedit.SpellConstructor(4), 14, 12, 7)
			if err != nil {
				t.Fatal(err)
			}
			unitIdx, err := m.AddSpellFrom(mapedit.SpellConstructor(8), 12, 12, 7)
			if err != nil {
				t.Fatal(err)
			}
			trapIdx, err := m.AddSpellFrom(mapedit.SpellConstructor(0), 15, 15, 7)
			if err != nil {
				t.Fatal(err)
			}
			lootIdx, err := m.Place(mapedit.KindLoot, m.GroundSack(18*256+128, 18*256+128, 0x0101))
			if err != nil {
				t.Fatal(err)
			}
			recipeIdx, err := m.AddItemRecipe(lootIdx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if err := m.SetField(mapedit.KindEnchantment, recipeIdx, "head", 4); err != nil {
				t.Fatal(err)
			}
			if err := m.SetField(mapedit.KindEnchantment, recipeIdx, "base", 7); err != nil {
				t.Fatal(err)
			}
			before := m.Bytes()
			if err := m.SetField(mapedit.KindStructure, 0, "identity", 19); err != nil {
				t.Fatalf("version %d: SetField identity: %v", version, err)
			}
			spells, err := objectSpells(m, mapedit.KindStructure, 0)
			if err != nil || len(spells) != 1 || spells[0] != castIdx {
				t.Fatalf("version %d: objectSpells after rename = %v, %v; want [%d]", version, spells, err, castIdx)
			}
			view, err := m.Map()
			if err != nil {
				t.Fatal(err)
			}
			keyOf := func(i int) uint32 { return uint32(view.Enchantments[i].B) | uint32(view.Enchantments[i].C)<<16 }
			if keyOf(castIdx) != 19 || keyOf(unitIdx) != 7 || keyOf(trapIdx) != 7 || keyOf(recipeIdx) != 7 {
				t.Fatalf("version %d: keys cast=%d unit=%d trap=%d recipe=%d", version, keyOf(castIdx), keyOf(unitIdx), keyOf(trapIdx), keyOf(recipeIdx))
			}
			if !m.Undo() || !bytes.Equal(before, m.Bytes()) {
				t.Fatalf("version %d: one Undo did not restore the bytes", version)
			}
		}
	})
}
