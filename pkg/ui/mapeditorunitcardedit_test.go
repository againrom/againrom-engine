package ui

import (
	"fmt"
	"testing"
)

// trimmedHost is the unit host of a map whose units state fewer fields: it
// drops the equipment and bag sections, as a second-game map's units do.
type trimmedHost struct{ *namedHost }

func keepShown(fields []InspectionField) []InspectionField {
	var out []InspectionField
	for _, f := range fields {
		if f.Section != "equipment" && f.Section != "inventory" {
			out = append(out, f)
		}
	}
	return out
}

func (h *trimmedHost) Fields(kind RecordKind, index int) []InspectionField {
	out := h.namedHost.Fields(kind, index)
	if kind != KindUnit {
		return out
	}
	return keepShown(out)
}

func (h *trimmedHost) UnitSettings(index int, values []InspectionFieldValue) (MapEntity, []InspectionField, *InspectionUnitPreview, error) {
	entity, fields, preview, err := h.namedHost.UnitSettings(index, values)
	return entity, keepShown(fields), preview, err
}

// Edit fields on a unit window a map click opened in its card mode leaves
// the card mode for the mode the profile chose, through the view switch, and
// focuses the first field, on a map of many fields and on one of few.
func TestEditorEditFieldsLeavesTheCardOfAMapClick(t *testing.T) {
	for _, trimmed := range []bool{false, true} {
		for _, plain := range []bool{false, true} {
			t.Run(fmt.Sprintf("trimmed=%v/plain=%v", trimmed, plain), func(t *testing.T) {
				e, named := namedUnitEditor(t, "en", 300, plain, namedField)
				if trimmed {
					host := &trimmedHost{named}
					e.open = func(string) (*InspectionDocument, error) {
						d := wideDocument(named.cardHost.wideHost)
						d.Edits = host
						return d, nil
					}
					if err := e.Open("views"); err != nil {
						t.Fatal(err)
					}
					e.props.plain = plain
					e.Layout(1920, 1080)
					e.Select(viewsUnit, false)
				}
				e.unitSummaryOpen = true
				if got := e.UnitWindowMode(); got != "summary" {
					t.Fatalf("a map click opens the %q mode", got)
				}
				if err := e.Key("field"); err != nil {
					t.Fatal(err)
				}
				want := "detailed"
				if plain {
					want = "normal"
				}
				if got := e.UnitWindowMode(); got != want {
					t.Errorf("edit fields leaves the window in the %q mode, want %q", got, want)
				}
				if e.obj.focus < 0 || e.obj.focus >= len(e.obj.fields) {
					t.Errorf("edit fields focuses no field: %d of %d", e.obj.focus, len(e.obj.fields))
				}
			})
		}
	}
}
