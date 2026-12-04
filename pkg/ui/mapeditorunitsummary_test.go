package ui

import (
	"fmt"
	"testing"
)

// The summary mode is the detailed mode reduced by the one builder: its rows
// are the detailed mode's rows, in order, less every field row, heading and
// card row, so only the doll column's figure and portrait stand; it shows no
// card and no edit button, and its switch reads Details.
func TestEditorUnitSummaryModeIsTheDetailedModeReduced(t *testing.T) {
	type shown struct {
		kind         popupRowKind
		label, value string
		hold         popupHold
		portrait     bool
		key          string
	}
	build := func(e *MapEditor, summary bool) (popupSpec, []shown) {
		e.unitSummaryOpen = summary
		s, _, ok := e.objectSpec()
		if !ok {
			t.Fatal("no unit window")
		}
		var out []shown
		for i, row := range s.Rows {
			r := shown{kind: row.Kind, label: row.Label, value: row.Value, hold: row.Hold, portrait: row.Portrait != nil}
			if f, ok := e.obj.rowField[i]; ok {
				r.key = e.obj.fields[f].Key
			}
			out = append(out, r)
		}
		return s, out
	}
	faces := 0
	defer func() {
		if faces == 0 {
			t.Error("no unit's summary shows a face")
		}
	}()
	for _, lang := range []string{"en", "ru"} {
		for _, class := range []int64{300, 301} {
			name := fmt.Sprintf("%s class %d", lang, class)
			e := unitWindowEditor(t, lang, class, false)
			whole, detailed := build(e, false)
			s, summary := build(e, true)
			at, figures := 0, 0
			for _, r := range summary {
				if r.key != "" || r.hold != holdFigure && !r.portrait {
					t.Errorf("%s: the summary shows row %q %q (%s)", name, r.label, r.value, r.key)
				}
				for at < len(detailed) && detailed[at] != r {
					at++
				}
				if at == len(detailed) {
					t.Fatalf("%s: the summary's row %q is not the detailed mode's, in its order", name, r.label)
				}
				at++
			}
			for _, d := range detailed {
				if d.hold == holdFigure || d.portrait {
					figures++
				}
			}
			faces += figures
			if figures != len(summary) {
				t.Errorf("%s: the summary shows %d of the detailed mode's %d figure and portrait rows", name, len(summary), figures)
			}
			if whole.Card == nil || s.Card != nil || len(s.Buttons) != 0 || s.SwitchButton != e.word("editor.unit.details") {
				t.Errorf("%s: the summary shows card %v, buttons %q, switch %q", name, s.Card != nil, s.Buttons, s.SwitchButton)
			}
		}
	}
}
