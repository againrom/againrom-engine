package game

import (
	"encoding/binary"
	"fmt"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mapedit"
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
