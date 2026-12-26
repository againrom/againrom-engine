package game

import (
	"image"
	"image/color"

	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// runeFlags are the pictures of the two teams' runes: art is the entry of the
// rune-flags manifest, ground the picture's pixel on the cell's point, over its
// place from the right end of the top line over a unit (R2-ENGINE-6259).
var runeFlags = [2]struct {
	art          string
	ground, over image.Point
}{
	{"yourflag", image.Pt(0x14, 0x3c), image.Pt(-10, -0x40)},
	{"missionflag", image.Pt(5, 0x39), image.Pt(0, -0x3d)},
}

// withRuneFlags puts the two pictures in the effect bundle, none for an
// install or an edition without them.
func withRuneFlags(set *terrain.EffectSet, src terrain.EntrySource, d *Screens) *terrain.EffectSet {
	art, err := loadScreen(src, d, "rune-flags")
	if set == nil || err != nil {
		return set
	}
	for team, flag := range runeFlags {
		pic := rgbaOf(art.Picture(flag.art))
		if pic == nil {
			continue
		}
		frame := &terrain.EffectFrame{Width: pic.Rect.Dx(), Height: pic.Rect.Dy()}
		for i := 0; i+3 < len(pic.Pix); i += 4 {
			frame.Pixels = append(frame.Pixels, color.RGBA{R: pic.Pix[i], G: pic.Pix[i+1], B: pic.Pix[i+2], A: pic.Pix[i+3]})
		}
		set.Flags[team] = &terrain.EffectSheet{Frames: []*terrain.EffectFrame{frame}, Phases: 1, RotationPhases: 1,
			Clock: terrain.EffectClockDirect, CenterX: flag.ground.X, CenterY: flag.ground.Y}
	}
	return set
}

// unitFlags are the runes over the units of the players who carry them.
func (mw *mapWorld) unitFlags(ents []sim.Entity) []ui.UnitFlag {
	var out []ui.UnitFlag
	for team, flag := range runeFlags {
		frame := mw.projectiles.Flag(team).Frame(0)
		if frame == nil {
			continue
		}
		for _, e := range ents {
			if mw.world.CarriesRune(e.Owner, team) {
				out = append(out, ui.UnitFlag{ID: uint32(e.ID), Frame: frame, At: flag.over})
			}
		}
	}
	return out
}

// sackFlags are the runes on the ground.
func (mw *mapWorld) sackFlags() []ui.SpellBolt {
	if _, ok := mw.world.TeamStart(0); !ok {
		return nil // no session with runes
	}
	var out []ui.SpellBolt
	mw.world.VisitSacks(false, func(x, y int32, runes [2]bool, _ int64) {
		at := image.Pt(int(x), int(y))
		for team, lies := range runes {
			if sheet := mw.projectiles.Flag(team); lies && sheet != nil {
				out = append(out, ui.SpellBolt{Cell: at, To: at, Sheet: sheet, Pass: ui.SpellOverlayA})
			}
		}
	})
	return out
}

// drawnAsFlag reports a sack that a rune's picture stands for.
func (mw *mapWorld) drawnAsFlag(runes [2]bool) bool {
	for team, lies := range runes {
		if lies && mw.projectiles.Flag(team) != nil {
			return true
		}
	}
	return false
}
