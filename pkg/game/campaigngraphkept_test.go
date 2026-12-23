package game

import (
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// panFrames holds the shown graph's sheet and draws n frames, each after a
// pointer move that pans the sheet by a step.
func panFrames(t *testing.T, e *ui.MapEditor, screen *ebiten.Image, n int) {
	t.Helper()
	view := e.PopupCanvasView()
	if view.Empty() {
		t.Fatal("no graph view")
	}
	p := view.Min.Add(view.Size().Div(2))
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, time.Unix(1, 0))
	for i := 1; i <= n; i++ {
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y - i, PrimaryDown: true}, time.Unix(1, 0))
		_ = e.PopupLines()
		e.Draw(screen)
	}
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y - n}, time.Unix(1, 0))
}

// The graph page and its canvas are built once per change of what they read:
// the pan steps, the pointer moves and the frames after it build none, and
// each edit, language change and window resize shows in the next frame.
func TestCampaignGraphPageIsBuiltOncePerChange(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "english")
	screen := ebiten.NewImage(1280, 800)
	e.Layout(1280, 800)
	steady := func(what string) int {
		t.Helper()
		_ = e.PopupLines()
		built, flow := e.GraphBuilds(), s.draftFlow
		var sheet any
		if flow != nil {
			sheet = flow.graph
		}
		panFrames(t, e, screen, 12)
		if got := e.GraphBuilds(); got != built {
			t.Fatalf("%s: %d pan steps and frames built %d canvases", what, 12, got-built)
		}
		if flow != s.draftFlow || (flow != nil && sheet != flow.graph) {
			t.Fatalf("%s: the pan built the graph again", what)
		}
		return built
	}
	first := steady("open")
	if first == 0 {
		t.Fatal("the page built no canvas")
	}

	before := e.GraphBuilds()
	clickGraphMission(t, e, 10)
	if e.GraphBuilds() == before {
		_ = e.PopupLines()
	}
	if e.GraphBuilds() <= before {
		t.Fatal("selecting a mission shows no new canvas")
	}
	steady("selected")

	// A new link is shown in the next frame.
	texts, _ := e.PopupCanvasBoxes()
	before = e.GraphBuilds()
	graphAction(t, e, "graph.link")
	clickGraphMission(t, e, 20)
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	_ = e.PopupLines()
	if e.GraphBuilds() <= before {
		t.Fatal("a new link shows no new canvas")
	}
	steady("linked")

	// Undo shows the page as it was.
	before = e.GraphBuilds()
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	_ = e.PopupLines()
	if e.GraphBuilds() <= before {
		t.Fatal("undo shows no new canvas")
	}
	if now, _ := e.PopupCanvasBoxes(); !slices.Equal(now, texts) {
		t.Fatalf("undo shows %q, want %q", now, texts)
	}
	steady("undone")

	// A change of language shows in the next frame.
	before = e.GraphBuilds()
	e.SetWords(words.For("ru"))
	_ = e.PopupLines()
	if e.GraphBuilds() <= before {
		t.Fatal("a language change shows no new canvas")
	}
	if now, _ := e.PopupCanvasBoxes(); slices.Equal(now, texts) {
		t.Fatalf("the boxes kept their words: %q", now)
	}
	steady("russian")

	// A resize shows in the next frame: the view keeps inside the window.
	e.Layout(900, 600)
	if view := e.PopupCanvasView(); view.Empty() || view.Max.X > 900 || view.Max.Y > 600 {
		t.Fatalf("view %v after the window shrank", view)
	}
	steady("resized")
}
