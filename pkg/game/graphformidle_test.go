package game

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

func graphFormState(t *testing.T) (*ui.MapEditor, *mapInspectionEdits) {
	t.Helper()
	return graphFormStateIn(t, "")
}

// graphFormStateIn is graphFormState over the mod in dir, a new one for "".
func graphFormStateIn(t *testing.T, dir string) (*ui.MapEditor, *mapInspectionEdits) {
	t.Helper()
	firstgame.SkipOnSecondGame(t)
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS")
	}
	x, err := NewMapInspector(root)
	if err != nil {
		t.Fatal(err)
	}
	e := x.Editor()
	e.Layout(2000, 1087)
	for _, m := range x.Maps {
		if n, _ := missionNumber(m); n == 10 && m.FromArchive {
			if err := e.Open(ui.MapSourceKey(ui.SourceScenario, m.Source)); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if dir == "" {
		dir = fileFormMod(t, map[string][]byte{"10.almx": graphExtendedMap(t), "11.almx": graphExtendedMap(t), "12.almx": graphExtendedMap(t)})
	}
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	showGraph(t, e)
	s := e.Document().Edits.(*mapInspectionEdits)
	graphAction(t, e, "graph.edit")
	for _, n := range []int{11, 12} {
		graphAction(t, e, ui.GraphOfferPrefix+strconv.Itoa(n)+".almx")
		graphAction(t, e, ui.GraphAddOK)
	}
	texts, rects := e.PopupCanvasBoxes()
	i10 := slices.IndexFunc(texts, func(s string) bool { return strings.Contains(s+" ", " 10 ") && !strings.Contains(s, ",") })
	if i10 < 0 {
		t.Fatal("no mission 10")
	}
	var row []int
	for i, r := range rects {
		if r.Min.Y == rects[i10].Min.Y && r.Min.X > rects[i10].Min.X {
			row = append(row, i)
		}
	}
	slices.SortFunc(row, func(a, b int) int { return rects[a].Min.X - rects[b].Min.X })
	if len(row) < 2 {
		t.Fatalf("the graph row of mission 10 has %d boxes after it", len(row))
	}
	clickCanvasBox(t, e, row[1])
	return e, s
}

func TestCampaignGraphFormIdleFrameBuildsNothing(t *testing.T) {
	e, s := graphFormState(t)
	screen := ebiten.NewImage(2000, 1087)
	frame := func() {
		_ = e.PopupLines()
		e.Draw(screen)
	}
	for range 3 {
		frame()
	}
	if !e.ModWindowOpen() {
		t.Fatal("the mod window is not open")
	}
	builds, flow := e.GraphBuilds(), s.draftFlow
	var sheet any
	if flow != nil {
		sheet = flow.graph
	}
	e.Pointer(ui.Input{CursorX: 700, CursorY: 400}, time.Unix(1, 0))
	for range 10 {
		frame()
	}
	if got := e.GraphBuilds(); got != builds {
		t.Fatalf("idle frames built %d graph canvases", got-builds)
	}
	if flow != s.draftFlow || (flow != nil && sheet != flow.graph) {
		t.Fatal("idle frames built the draft again")
	}
}
