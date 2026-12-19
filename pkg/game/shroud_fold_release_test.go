package game

import (
	"image"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

// With every cell unseen the shroud is level 16 over every pixel the terrain
// draws (TERR-FOG-084: level 16 is exactly black). A cliff quad whose bottom
// edge folds above its top edge still paints terrain, so the shroud must cover
// it too.
func TestReleaseShroudCoversFoldedTerrain(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	app := f.App("shroud fold")
	t.Cleanup(app.StopAudio)
	app.Layout(1024, 768)
	if err := app.OpenMission(f.MissionOpener(41)); err != nil {
		t.Fatal(err)
	}
	v := f.live.view
	m := f.live.mission.state.Map
	v.SetFog(make([]byte, m.Width*m.Height), m.Width, m.Height)
	v.SetFogReveal(false)
	saved := *v.Camera()
	defer func() { *v.Camera() = saved }()
	const w, h = 864, 768
	bare, frames := 0, 0
	for row := 12; row < m.Height; row += 20 {
		for col := 12; col < m.Width; col += 20 {
			cell := image.Pt(col, row)
			v.HeadlessCentreOn(cell, w, h)
			mask, err := v.HeadlessShroudMask()
			if err != nil {
				t.Fatal(err)
			}
			art, _ := effectRimArt(t, v, ui.MapEntity{})
			frame, _, err := v.HeadlessMapFrame(cell, w, h)
			if err != nil {
				t.Fatal(err)
			}
			frames++
			for y := range h {
				for x := range w {
					if p := frame.RGBAAt(x, y); p.R|p.G|p.B != 0 && art.RGBAAt(x, y).A == 0 && mask.RGBAAt(x, y).A != 255 {
						bare++
					}
				}
			}
		}
	}
	if frames == 0 || bare != 0 {
		t.Fatalf("%d terrain pixels left unshrouded over %d all-unseen frames", bare, frames)
	}
}
