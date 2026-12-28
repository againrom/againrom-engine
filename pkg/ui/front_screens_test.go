package ui

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/render/text"
)

// detailedTooltipApp is an application showing d's detailed generator page
// with a one-pixel skill mask at column point (10,10) for the class's first
// skill and the hover words the tests read.
func detailedTooltipApp(t *testing.T, d *GeneratorDescription) (*App, image.Point) {
	t.Helper()
	stats := make([]ChargenStat, 4)
	for i := range stats {
		stats[i] = ChargenStat{Floor: 0, Ceiling: 50, Start: 10 + i}
	}
	art := &ChargenPresentation{Layout: d, Font: messageFont()}
	art.ColumnMask[0] = chargenMask(320, 480)
	art.ColumnMask[0].SetColorIndex(10, 10, uint8(d.Detail.Classes[0].Skills[0].Mask))
	c := NewChargen(ChargenSetup{
		Name:      "Danath",
		PreCreate: &ChargenPreCreate{Art: art},
		Choices:   []ChargenChoice{{Options: []string{"male", "female"}, Parent: -1}},
		Stats:     stats, Cost: triangular(50), Budget: 5000,
	})
	c.Forward()
	if c.Stage() != DetailedStage {
		t.Fatal("fixture did not reach DetailedStage")
	}
	a := NewApp("chargen", nil, nil, nil)
	a.Layout(640, 480)
	a.flow.chargen, a.flow.screen = c, ScreenChargen
	a.flow.words.Hover[171], a.flow.words.Hover[273] = "SKILL TEXT", "FREE POOL"
	return a, d.Detail.ColumnRect.Rectangle().Min.Add(image.Pt(10, 10))
}

// The first game's weapon pictures open no tooltip; the second game's open
// the text of the slot its description names (HERO-ROUTE-182).
func TestGeneratorSkillPicturesTooltipByDescription(t *testing.T) {
	first, at := detailedTooltipApp(t, testGenerator())
	if got := first.chargenTooltip(at); len(got.lines) != 0 {
		t.Errorf("first game: skill picture tooltip %v, want none", got.lines)
	}
	second, at := detailedTooltipApp(t, secondTestGenerator(t))
	if got := second.chargenTooltip(at); !reflect.DeepEqual(got.lines, tooltipLines("SKILL TEXT")) {
		t.Errorf("second game: skill picture tooltip %v, want its text", got.lines)
	}
}

// The free-points readout shows the installed word of its tooltip slot in
// both games (HERO-ROUTE-182).
func TestGeneratorFreePoolReadoutTooltip(t *testing.T) {
	for name, d := range map[string]*GeneratorDescription{"first": testGenerator(), "second": secondTestGenerator(t)} {
		a, _ := detailedTooltipApp(t, d)
		pool := d.Detail.Stats.Pool.Rectangle()
		got := a.chargenTooltip(pool.Min.Add(pool.Size().Div(2)))
		if !reflect.DeepEqual(got.lines, tooltipLines("FREE POOL")) {
			t.Errorf("%s game: pool readout tooltip %v, want FREE POOL", name, got.lines)
		}
	}
}

// The first game's command captions take the original's tan at rest and
// bright yellow under the pointer, measured from the original's frames of the
// detailed page (HERO-ROUTE-182); the second game's keep their own.
func TestGeneratorCommandInkByDescription(t *testing.T) {
	want := map[string][2]color.RGBA{
		"first":  {{189, 158, 74, 255}, {255, 255, 115, 255}},
		"second": {{185, 159, 73, 255}, {255, 255, 116, 255}},
	}
	for name, d := range map[string]*GeneratorDescription{"first": testGenerator(), "second": secondTestGenerator(t)} {
		a, _ := detailedTooltipApp(t, d)
		for _, hover := range []bool{false, true} {
			ctl := chargenReset
			panel := chargenCommandPanel(a.flow.chargen, map[bool]chargenControl{false: chargenNone, true: ctl}[hover], chargenNone)
			var found bool
			for _, b := range panel.buttons {
				if b.Hover != hover {
					continue
				}
				found = true
				if got := b.ink(); got != want[name][map[bool]int{false: 0, true: 1}[hover]] {
					t.Errorf("%s game hover=%v: caption ink %v, want %v", name, hover, got, want[name][map[bool]int{false: 0, true: 1}[hover]])
				}
			}
			if !found {
				t.Errorf("%s game hover=%v: no button in that state", name, hover)
			}
		}
	}
}

// A Hall of Fame row whose score is zero prints 0 (FAME-SCORE-004).
func TestHallScoreZeroPrintsZero(t *testing.T) {
	for score, want := range map[int32]string{0: "0", 7: "7", 18114: "18,114", -1234: "-1,234"} {
		if got := hallScoreText(score); got != want {
			t.Errorf("hallScoreText(%d) = %q, want %q", score, got, want)
		}
	}
}

// screensCutsceneLayout reads a game's View Cutscenes geometry from its screen
// description file.
func screensCutsceneLayout(t *testing.T, game string) CutsceneLibraryLayout {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "game", "screens", game+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Manifests []struct {
			Screen       string                 `json:"screen"`
			CutsceneList *CutsceneLibraryLayout `json:"cutscene-list"`
		} `json:"manifests"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	for _, m := range d.Manifests {
		if m.Screen == "menu-media" && m.CutsceneList != nil {
			return *m.CutsceneList
		}
	}
	t.Fatalf("%s names no cutscene list geometry", game)
	return CutsceneLibraryLayout{}
}

// The View Cutscenes list: the first game draws a bevel on each of its eight
// row slots, the last cut short by the list's bottom; the second game draws
// nine rows with no rule, its chosen row shaded, and its own scroll bar and
// buttons (MENU-ROUTE-163, R2-ENGINE-6408).
func TestCutsceneLibraryRulesRowsAndButtonsByLayout(t *testing.T) {
	for game, rows := range map[string]int{"rom1": 8, "rom2": 9} {
		layout := screensCutsceneLayout(t, game)
		if layout.Rows != rows {
			t.Fatalf("%s: %d rows, want %d", game, layout.Rows, rows)
		}
		a := NewApp("cutscenes", nil, nil, nil)
		a.Layout(640, 480)
		a.flow.menuFont = shippedShapeFont()
		a.SetCutsceneLibraryLayout(layout)
		a.SetCutsceneLibrary([]CutsceneEntry{{"a", "A"}}, []string{"a"}, nil, CutsceneLibraryWords{})
		a.openCutsceneLibrary()
		box := a.movieListBox()
		if box.Rows != rows || box.Framed != (game == "rom1") || box.Ruled || box.Pitch != 19 {
			t.Fatalf("%s: list box %d rows ruled %v framed %v", game, box.Rows, box.Ruled, box.Framed)
		}
		var pic *image.RGBA
		calls := recordWidgets(t, func() { pic = a.composeCutsceneLibrary() })
		if len(calls) == 0 || calls[0].kind != widgetFrame || calls[0].rect != image.Rect(124, 60, 516, 420) {
			t.Fatalf("%s: expected a centred 392x360 frame, got %v", game, calls)
		}
		x := box.Rect.Min.X + 3*box.Rect.Dx()/4
		for i := 0; i < rows; i++ {
			r := box.Row(i)
			if game == "rom1" {
				// Each row's own bevel: the selected first row darkens its light
				// line, and the list ends above the last one (SESS-296).
				light, dark := pic.RGBAAt(x, r.Max.Y-2) == editLight, pic.RGBAAt(x, r.Min.Y) == editShade
				want := i > 0 && i < rows-1
				if light != want || !dark {
					t.Errorf("%s: row %d light=%v dark=%v, want %v", game, i, light, dark, want)
				}
				continue
			}
			if pic.RGBAAt(x, r.Max.Y-3) == listRuleLight || pic.RGBAAt(x, r.Max.Y-1) == listRuleDark {
				t.Errorf("%s: row %d draws a rule", game, i)
			}
		}
		for button, r := range map[int]image.Rectangle{movieOKButton: layout.OK.Rectangle(), movieCancelButton: layout.Cancel.Rectangle()} {
			if got, ok := a.movieWindow().at(r.Min, true); !ok || got != button {
				t.Errorf("%s: button %d not at its rectangle %v", game, button, r)
			}
		}
	}
	first := screensCutsceneLayout(t, "rom1")
	if first.Panel.Rectangle() != image.Rect(120, 62, 520, 424) || first.OK.Rectangle() != image.Rect(180, 360, 292, 384) || first.Cancel.Rectangle() != image.Rect(348, 360, 460, 384) ||
		first.ListAt.Pt() != image.Pt(164, 147) || first.ListHeight != 150 || first.ListWidth != 288 {
		t.Errorf("first game layout %+v does not match the original's page", first)
	}
	second := screensCutsceneLayout(t, "rom2")
	if second.Title.Rectangle() != image.Rect(148, 88, 492, 116) || second.ListAt.Pt() != image.Pt(164, 128) ||
		second.ListWidth != 288 || second.ListHeight != 173 || second.Bar.Rectangle() != image.Rect(452, 128, 476, 308) ||
		second.Shade != 10 || second.OK.Rectangle() != image.Rect(180, 360, 292, 384) ||
		second.Cancel.Rectangle() != image.Rect(348, 360, 460, 384) {
		t.Errorf("second game layout %+v does not match the original's page", second)
	}
	a := NewApp("cutscenes", nil, nil, nil)
	a.Layout(640, 480)
	font := shippedShapeFont()
	a.flow.menuFont = font
	a.SetCutsceneLibraryLayout(second)
	a.SetCutsceneLibrary([]CutsceneEntry{{"a", "A"}, {"b", "B"}}, []string{"a", "b"}, nil, CutsceneLibraryWords{})
	a.openCutsceneLibrary()
	box, rows := a.movieListBox(), a.movieList()
	ground := color.RGBA{132, 121, 99, 255}
	pic := image.NewRGBA(image.Rect(0, 0, 640, 480))
	draw.Draw(pic, pic.Bounds(), &image.Uniform{C: ground}, image.Point{}, draw.Src)
	drawListBox(pic, font, nil, box, rows, nil, image.Point{}, false)
	chosen, other := box.Row(0), box.Row(1)
	at := image.Pt(chosen.Min.X+chosen.Dx()-4, chosen.Min.Y+chosen.Dy()/2)
	if got, want := pic.RGBAAt(at.X, at.Y), mustLevel(t, uint8(second.Shade)).Color(ground); got != want {
		t.Errorf("chosen row pixel %v, want %v", got, want)
	}
	if got := pic.RGBAAt(at.X, at.Y+other.Min.Y-chosen.Min.Y); got != ground {
		t.Errorf("other row pixel %v, want the ground %v", got, ground)
	}
	rowInk := func(row int, unlit bool) (col color.RGBA) {
		b := box
		b.Unlit = unlit
		p := image.NewRGBA(image.Rect(0, 0, 640, 480))
		r := box.Row(row)
		for _, c := range text.Record(func() {
			drawListBox(p, font, nil, b, rows, nil, image.Point{}, false)
		}) {
			if image.Pt(c.X, c.Y).In(r) {
				col = c.Color
			}
		}
		return col
	}
	if got := rowInk(0, false); got != listSelectedInk {
		t.Errorf("chosen row ink with the list focused = %v, want %v", got, listSelectedInk)
	}
	if got := rowInk(0, true); got != listRowInk {
		t.Errorf("chosen row ink without the focus = %v, want the other rows' %v", got, listRowInk)
	}
	if got := rowInk(1, false); got != listRowInk {
		t.Errorf("other row ink = %v, want %v", got, listRowInk)
	}
}
