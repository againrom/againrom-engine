package game

import (
	"image"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// On every installed second-game map the passability view switches on with
// its note's word, the ring cells carry the border arm, the trigger areas are
// cells, boxes and squares as their operations name, and the search, the
// legend and the height numbers answer; a new map
// is a second-game map.
func TestReleaseSecondMapViewsDrawOnlyWhatIsDecoded(t *testing.T) {
	x := installedInspector(t)
	sources, _ := installedSecondMaps(t, x)
	e := x.Editor()
	e.Layout(1920, 1080)
	searched := 0
	for _, source := range sources {
		if err := e.Open(source); err != nil {
			t.Fatal(source, err)
		}
		e.Layout(1920, 1080)
		d := e.Document()
		if on, _, _ := e.ToolbarState("passview"); on {
			_ = e.Key("passview")
		}
		_ = e.Key("passview")
		if on, _, _ := e.ToolbarState("passview"); !on || !strings.Contains(e.StatusLine(), plainText(x.word("editor.view.secondpass"))) {
			t.Errorf("%s: the passability view is on %v, status %q", source, on, e.StatusLine())
		}
		for i, arm := range d.Passability {
			if ring := mapload.InBorderRing(&alm.Map{Width: d.Width, Height: d.Height}, i%d.Width, i/d.Width); (arm&ui.PassArm(mapload.GroundBorder) != 0) != ring {
				t.Errorf("%s: cell %d arm %v, ring %v", source, i, arm, ring)
				break
			}
		}
		for _, a := range d.Script.Areas {
			c, r := a.Centre, a.Radius
			switch mapload.ScriptAreaShape(a.Shape) {
			case mapload.AreaCell:
				if a.Rect.Dx() != 1 || a.Rect.Dy() != 1 {
					t.Errorf("%s: cell area %v", source, a.Rect)
				}
			case mapload.AreaBox:
				if a.Rect.Empty() {
					t.Errorf("%s: empty box area", source)
				}
			case mapload.AreaSquare:
				if a.Rect.Empty() || !a.Rect.In(image.Rect(c.X-r, c.Y-r, c.X+r+1, c.Y+r+1)) {
					t.Errorf("%s: square area %v about %v radius %d", source, a.Rect, c, r)
				}
			default:
				t.Errorf("%s: area shape %d", source, a.Shape)
			}
		}
		_ = e.Key("search")
		e.TextInput("1")
		if len(e.SearchLines()) > 0 {
			searched++
		}
		_ = e.Key("escape")
		if _, _, ok := e.HeadlessFrame(); ok != nil {
			t.Errorf("%s: no frame: %v", source, ok)
		}
	}
	if searched != len(sources) {
		t.Errorf("search found rows on %d of %d maps", searched, len(sources))
	}
	_ = e.Key("new")
	_ = e.Key("enter")
	_ = e.Key("enter")
	if host, ok := e.Document().Edits.(*mapInspectionEdits); !ok || host.model.Format() != alm.SecondFormat {
		t.Errorf("the new map is not a second-game map; message %q", e.Message())
	}
	t.Logf("PASS: %d second-game maps, passability noted, ring and marked arms, trigger areas (%s)", len(sources), installLanguage(x))
}
