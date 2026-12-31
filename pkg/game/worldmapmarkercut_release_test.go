package game

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// TestReleaseMovedMissionMarkerIsDrawnWithoutItsGround draws the five marked
// missions of the first game through the map's painter. At the installed place
// the frame is the whole installed sheet over the map, pixel for pixel. At a
// moved place every pixel on the edge of the drawn shape differs from the
// ground the sheet was painted on, and the map elsewhere is whole. Frames of
// the moved places, as drawn before and now, go to AGAINROM_SHOT_DIR.
func TestReleaseMovedMissionMarkerIsDrawnWithoutItsGround(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	a := f.worldMapAssets()
	if a.problem != "" {
		t.Fatal(a.problem)
	}
	ground := a.modes[0].background
	ts := &townScreen{shopController: shopController{sess: &f.CampaignSession, in: &f.InstallResources}}
	compose := func(pic image.Image, at image.Point) *image.RGBA {
		return ui.ComposeWorldMap(ui.WorldMapView{Background: ground, HideParty: true, HideScrolls: true,
			Markers: []ui.WorldMapMarker{{At: at, Picture: pic}}})
	}
	shot := func(name string, img image.Image) {
		dir := os.Getenv("AGAINROM_SHOT_DIR")
		if dir == "" {
			return
		}
		out, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		if err := png.Encode(out, img); err != nil {
			t.Fatal(err)
		}
	}
	far := func(p, q *image.RGBA, x, y int) int {
		c, d := p.RGBAAt(x, y), q.RGBAAt(x, y)
		return max(int(c.R)-int(d.R), int(d.R)-int(c.R), int(c.G)-int(d.G), int(d.G)-int(c.G), int(c.B)-int(d.B), int(d.B)-int(c.B))
	}
	for _, n := range []int{50, 60, 70, 100, 110} {
		_, row, state := a.data.missionObject(n, -1)
		if state != missionValid {
			t.Fatalf("mission %d is not on the map", n)
		}
		sheet := a.marker(row.Picture)
		if sheet == nil || sheet.Bounds() != ground.Bounds() {
			t.Fatalf("mission %d has no sheet of the map's size", n)
		}

		home, at := ts.worldMarkerPicture(a, ground, n, row.Picture, image.Point{})
		want := image.NewRGBA(ground.Bounds())
		draw.Draw(want, want.Bounds(), ground, ground.Bounds().Min, draw.Src)
		draw.Draw(want, want.Bounds(), sheet, sheet.Bounds().Min, draw.Over)
		if got := compose(home, at); at != (image.Point{}) || string(got.Pix) != string(want.Pix) {
			t.Errorf("mission %d at its own place differs from the installed sheet over the map", n)
		}

		to := image.Pt(230, 330)
		f.Table.Mods.Missions.Points = []mod.MissionPoint{{Number: n, MapPoint: town.MapPoint{
			Point: []int{to.X, to.Y}, Rect: []int{to.X - 10, to.Y - 10, 20, 20}}}}
		moved, by := ts.worldMarkerPicture(a, ground, n, row.Picture, image.Point{})
		f.Table.Mods.Missions.Points = nil
		if by != to.Sub(row.Point) {
			t.Fatalf("mission %d moved by %v, want %v", n, by, to.Sub(row.Point))
		}
		cut, ok := moved.(*image.RGBA)
		if !ok {
			t.Fatalf("mission %d: the moved picture is %T", n, moved)
		}
		frame := compose(cut, by)
		drawn, patch, edgeGround := 0, 0, 0
		b := ground.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if sheet.RGBAAt(x, y).A != 0 {
					patch++
				}
				if to := image.Pt(x, y).Add(by); cut.RGBAAt(x, y).A == 0 {
					if to.In(b) && frame.RGBAAt(to.X, to.Y) != ground.RGBAAt(to.X, to.Y) {
						t.Fatalf("mission %d: the map is covered at %v outside the shape", n, to)
					}
					continue
				}
				drawn++
				if cut.RGBAAt(x, y) != sheet.RGBAAt(x, y) {
					t.Fatalf("mission %d: the shape's pixel %d,%d is not the sheet's", n, x, y)
				}
				edge := cut.RGBAAt(x-1, y).A == 0 || cut.RGBAAt(x+1, y).A == 0 || cut.RGBAAt(x, y-1).A == 0 || cut.RGBAAt(x, y+1).A == 0
				if edge && far(sheet, ground, x, y) <= markerGroundNear {
					edgeGround++
				}
			}
		}
		if edgeGround != 0 || drawn < 100 || drawn > patch*9/10 {
			t.Errorf("mission %d: %d of %d patch pixels drawn, %d ground pixels on the edge", n, drawn, patch, edgeGround)
		}
		t.Logf("mission %d, %s: %d of %d patch pixels drawn", n, row.Picture, drawn, patch)
		shot(fmt.Sprintf("mission-%d-moved-before.png", n), compose(sheet, by))
		shot(fmt.Sprintf("mission-%d-moved-after.png", n), frame)
		shot(fmt.Sprintf("mission-%d-home.png", n), compose(home, at))
	}
}
