package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The summary mode is the small mode of the one builder: the essentials of
// the detailed mode in the small order, with Experience and Position stated,
// no card, no figure, Apply, and Details as its switch.
func TestEditorUnitSummaryModeIsTheDetailedModeReduced(t *testing.T) {
	type shown struct {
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
			r := shown{label: row.Label, value: row.Value, hold: row.Hold, portrait: row.Portrait != nil}
			if f, ok := e.obj.rowField[i]; ok {
				r.key = e.obj.fields[f].Key
			}
			out = append(out, r)
		}
		return s, out
	}
	for _, lang := range []string{"en", "ru"} {
		for _, class := range []int64{300, 301} {
			name := fmt.Sprintf("%s class %d", lang, class)
			e := unitWindowEditor(t, lang, class, false)
			whole, detailed := build(e, false)
			s, summary := build(e, true)
			state := e.mcpState()
			if state["unit_view"] != "summary" {
				t.Errorf("%s: state shows %v", name, state["unit_view"])
			}
			buttons := state["buttons"].([]windowControl)
			for _, key := range []string{"apply", "details"} {
				if !slices.ContainsFunc(buttons, func(b windowControl) bool { return b.Key == key }) {
					t.Errorf("%s: missing %s", name, key)
				}
			}
			all := map[string]bool{}
			for _, r := range detailed {
				if r.key != "" {
					all[r.key] = true
				}
			}
			keys := map[string]bool{}
			for _, r := range summary {
				if r.hold == holdFigure || r.portrait {
					t.Errorf("%s: the summary shows a figure or portrait", name)
				}
				if r.key == "" {
					continue
				}
				if !slices.Contains(unitSmallKeys, r.key) || !all[r.key] {
					t.Errorf("%s: the summary shows row %q %q (%s)", name, r.label, r.value, r.key)
				}
				keys[r.key] = true
			}
			for key := range all {
				if slices.Contains(unitSmallKeys, key) && !keys[key] {
					t.Errorf("%s: the summary hides the essential field %s", name, key)
				}
			}
			lines := strings.Join(e.PopupLines(), "\n")
			for _, word := range []string{"editor.unit.field.experience", "editor.plain.position"} {
				label := e.word(word)
				if !strings.Contains(lines, label) {
					t.Errorf("%s: the summary lacks %q in %q", name, label, lines)
				}
			}
			if whole.Card == nil || s.Card != nil || len(s.Buttons) != 1 || s.Buttons[0] != e.word("editor.button.apply") || s.SwitchButton != e.word("editor.unit.details") {
				t.Errorf("%s: the summary shows card %v, buttons %q, switch %q", name, s.Card != nil, s.Buttons, s.SwitchButton)
			}
		}
	}
}
