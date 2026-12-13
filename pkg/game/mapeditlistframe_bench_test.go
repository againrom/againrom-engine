package game

import (
	"image"
	"os"
	"testing"
	"time"

	"againrom/pkg/formats/alm"
	"againrom/pkg/ui"
	"github.com/hajimehoshi/ebiten/v2"
)

func BenchmarkMapEditorListFrame(b *testing.B) {
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		b.Skip("no AGAINROM_ASSETS: needs lawful install")
	}
	x, err := NewMapInspector(root)
	if err != nil {
		b.Fatal(err)
	}
	key, most := "", -1
	t := &testing.T{}
	keys, maps := installedMapBytes(t, x)
	for n, raw := range maps {
		if m, err := alm.Open(raw); err == nil && len(m.Units) > most {
			key, most = keys[n], len(m.Units)
		}
	}
	b.Logf("map %s with %d units", key, most)
	clicker := &editorClicker{t: t}
	for _, bar := range []string{"", "units", "groups", "sacks", "cellspells", "structures", "objects", "trees"} {
		b.Run("window="+bar, func(b *testing.B) {
			e := x.Editor()
			e.SetPanelProfile(nil, nil, func([]byte) error { return nil })
			e.Layout(1920, 1080)
			if err := e.Open(key); err != nil {
				b.Fatal(err)
			}
			_ = e.Key("escape")
			if bar != "" {
				r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlBar, Key: bar})
				clicker.click(e, r, ok, bar)
			}
			switch os.Getenv("LISTFRAME_STATE") {
			case "hover":
				r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPlaceGridCell, N: 3})
				if !ok {
					b.Fatal("no grid cell")
				}
				e.Pointer(ui.Input{CursorX: (r.Min.X + r.Max.X) / 2, CursorY: (r.Min.Y + r.Max.Y) / 2}, clicker.now)
			case "select":
				for i, r := range e.Document().Records {
					if r.Kind == ui.KindUnit && i > 900 {
						e.Select(i, true)
						break
					}
				}
			case "all":
				e.Fit()
				w, h := e.Document().Viewer.Camera().WorldW()/32, e.Document().Viewer.Camera().WorldH()/32
				p, q := e.CellPoint(image.Pt(1, 1)), e.CellPoint(image.Pt(int(w)-2, int(h)-2))
				now := time.Unix(1, 0)
				e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, now)
				e.Pointer(ui.Input{CursorX: q.X, CursorY: q.Y, PrimaryDown: true}, now)
				e.Pointer(ui.Input{CursorX: q.X, CursorY: q.Y}, now)
				b.Logf("selected %d", len(e.SelectedRecords()))
			case "tree":
				for n := 0; n < 6; n++ {
					if r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlTreeRow, N: n}); ok {
						clicker.click(e, r, ok, "tree row")
					}
				}
			}
			screen := ebiten.NewImage(1920, 1080)
			e.Draw(screen)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = e.Update()
				e.Draw(screen)
			}
		})
	}
}
