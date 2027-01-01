package game

import (
	"image/color"
	"testing"

	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

func TestEditorCorpseKeepsOwnerColoursOnTheSharperPicture(t *testing.T) {
	var art [256]color.RGBA
	art[1] = color.RGBA{R: 1, G: 1, B: 1, A: 255}
	set := &terrain.UnitSet{HasOwnerPalettes: true}
	set.OwnerPalettes[3][1] = color.RGBA{R: 200, A: 255}
	frame := &terrain.StaticFrame{Width: 1, Height: 1, Palette: art, Dense: &terrain.DenseFrame{Table: &art}}
	frames := make([]*terrain.StaticFrame, 64)
	for i := range frames {
		frames[i] = frame
	}
	body := &terrain.UnitClass{OwnerShaded: true, Tiers: [][]*terrain.StaticFrame{frames}, Anim: terrain.UnitAnim{DyingSlot: 1}}
	var e ui.MapEntity
	(&MapInspector{units: set}).fallenDraw(&e, &terrain.UnitClass{Corpse: body}, 1, unitSheet{}, 3)
	if e.Frame == nil || e.Frame.Dense == nil || (*e.Frame.Dense.Table)[1] != set.OwnerPalettes[3][1] {
		t.Fatalf("the sharper picture of the fallen unit has not its owner's colours: %+v", e.Frame)
	}
}
