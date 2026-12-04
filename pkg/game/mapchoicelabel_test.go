package game

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

// choiceSelectors are the font selectors the editor's labels are written under.
var choiceSelectors = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}

// Choice labels encode per rune and keep ASCII.
func TestChoiceLabelEncodingIsPerRuneAndPlainInASCII(t *testing.T) {
	var ascii strings.Builder
	for r := rune(0x20); r < 0x7f; r++ {
		ascii.WriteRune(r)
	}
	names := []string{"Repeat while true", "At most once", "Empty", "Remove this item", "Remove this effect"}
	for _, n := range mapload.ScriptParameterNames {
		names = append(names, n)
	}
	for _, n := range mapload.ScriptComparisons {
		names = append(names, n)
	}
	for _, condition := range []bool{false, true} {
		for _, op := range mapload.ScriptOperations(condition) {
			names = append(names, op.Name)
		}
	}
	names = append(names, ascii.String())
	named := []string{"Ünïcode", "Привет", "中文 name", "é", "Straße", ""}
	for _, selector := range choiceSelectors {
		x := &MapInspector{font: &text.Font{Selector: selector}}
		for _, n := range names {
			if got := x.textChoice(3, n); got != (ui.InspectionChoice{Value: 3, Label: n}) {
				t.Errorf("selector %d writes %q as %q", selector, n, got.Label)
			}
		}
		for _, n := range []int{0, 7, 65535} {
			for _, name := range named {
				want := fmt.Sprintf("%d: %s", n, x.inspectionUTF8(name))
				if got := x.textChoice(int64(n), fmt.Sprintf("%d: %s", n, name)); got.Label != want || got.Value != int64(n) {
					t.Errorf("selector %d numbered %q is %q, want %q", selector, name, got.Label, want)
				}
				if got := x.textChoice(1, strconv.Itoa(n)); got.Label != strconv.Itoa(n) {
					t.Errorf("selector %d number %d is %q", selector, n, got.Label)
				}
			}
		}
		for _, a := range named {
			for _, b := range named {
				if got, want := x.inspectionUTF8(a+" ("+b+")"), x.inspectionUTF8(a)+" ("+x.inspectionUTF8(b)+")"; got != want {
					t.Errorf("selector %d joins %q and %q as %q, want %q", selector, a, b, got, want)
				}
			}
		}
		for _, id := range []string{"editor.mod.default", "editor.inventory.choose"} {
			if got := x.wordChoice(2, id); got != x.textChoice(2, x.word(id)) {
				t.Errorf("selector %d word %s is %+v", selector, id, got)
			}
		}
	}
}
