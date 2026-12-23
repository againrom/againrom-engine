package ui

import (
	"image"
	"image/color"
	"slices"

	"againrom/pkg/render/terrain"
)

// MinimapPaint is the installed data the first game's minimap is painted
// from. Colours is interface/MiniMapData.bmp, the 52x14 lookup a tile word
// selects its terrain colour from (MISSION-083). OwnerShades holds, for each
// of the sixteen owner shade tables, the colour word +0x1148 of that table:
// row 8, the neutral level, of palette entry 164 (MISSION-085,
// TERR-LIGHT-018, TERR-LIGHT-060). A viewer given no MinimapPaint draws the
// symbolic minimap.
type MinimapPaint struct {
	Colours     *image.RGBA
	OwnerShades [16]color.RGBA
	// GroupColours are the colours of the tile groups a mod adds, by group;
	// a zero colour leaves the group to the lookup.
	GroupColours [32]color.RGBA
}

// minimapOriginalState is the first game's paint data and what the minimap
// keeps between repaints: the last composed picture with the counter value it
// was painted at.
type minimapOriginalState struct {
	paint         *MinimapPaint
	playerColours []uint32

	pic     *image.RGBA
	at      image.Point
	key     minimapRepaintKey
	count   uint32
	painted bool
}

// minimapRepaintKey is every engine input that repaints the minimap at once,
// whatever the counter says: the geometry, the outlined cells, the reveal and
// the loot option. The original's full repaint trigger set is open
// (MISSION-087); these are this build's own triggers (DIV-2998).
type minimapRepaintKey struct {
	box, content image.Rectangle
	view         image.Rectangle
	reveal       bool
	hideLoot     bool
	frame        *DialogFrame
	paint        *MinimapPaint
	held         bool
}

// minimapRepaintSteps is the counter difference below which the original
// keeps its last minimap picture (MISSION-087).
const minimapRepaintSteps = 11

// SetMinimapPaint gives the viewer the minimap data. Nil keeps the symbolic
// minimap. A paint without the lookup carries the mod groups' colours alone
// and also keeps the symbolic minimap; a change of those colours rebuilds its
// terrain.
func (v *Viewer) SetMinimapPaint(p *MinimapPaint) {
	if v.minimapOriginal.paint != p {
		if minimapPaintGroups(p) != minimapPaintGroups(v.minimapOriginal.paint) {
			v.minimapColours = nil
		}
		v.minimapOriginal = minimapOriginalState{paint: p, playerColours: v.minimapOriginal.playerColours}
	}
}

// minimapPaintGroups is a paint's mod group colours; none for no paint.
func minimapPaintGroups(p *MinimapPaint) [32]color.RGBA {
	if p == nil {
		return [32]color.RGBA{}
	}
	return p.GroupColours
}

// SetPlayerColours gives authored maps their roster's colour slots.
func (v *Viewer) SetPlayerColours(colours []uint32) {
	v.minimapOriginal.playerColours = slices.Clone(colours)
	v.minimapOriginal.painted = false
}

// minimapOriginalActive reports whether the minimap is painted by the first
// game's rules: the paint data and the installed crystal background are both
// present.
func (v *Viewer) minimapOriginalActive() bool {
	p := v.minimapOriginal.paint
	return p != nil && p.Colours != nil && v.dialogFrame != nil && v.dialogFrame.Minimap != nil
}

// minimapGain is one channel times factor/32, saturated (MISSION-083).
func minimapGain(c uint8, factor int) uint8 {
	return uint8(min(255, max(0, int(c)*factor>>5)))
}

// minimapFogWord is a cell's fog state as the tile word's two fog bits:
// visible 0xc000, explored 0x8000, unseen 0 (TERR-TILE-079, TERR-FOG-082).
func (v *Viewer) minimapFogWord(col, row int) uint16 {
	if v.minimapHeld {
		return 0
	}
	switch v.fogAt(col, row) {
	case FogVisible:
		if v.minimapDim {
			return 0x8000
		}
		return 0xc000
	case FogExplored:
		return 0x8000
	}
	return 0
}

// minimapBlockFog is the masked OR of the four fog words the original's block
// loop reads for map cell (col, row): i, i+1, i+W+1 and i+W+2, the lower pair
// one cell right of an ordinary quad (MISSION-084).
func (v *Viewer) minimapBlockFog(col, row int) uint16 {
	return v.minimapFogWord(col, row) | v.minimapFogWord(col+1, row) |
		v.minimapFogWord(col+1, row+1) | v.minimapFogWord(col+2, row+1)
}

// minimapMarkFog is the masked OR of the ordinary four-cell quad at an
// object's cell, the gate of every mark (MISSION-085).
func (v *Viewer) minimapMarkFog(col, row int) uint16 {
	return v.minimapFogWord(col, row) | v.minimapFogWord(col+1, row) |
		v.minimapFogWord(col, row+1) | v.minimapFogWord(col+1, row+1)
}

// minimapOwnerColour is the mark colour of an owner roster slot: its shade
// table's word +0x1148 plus the sky tint the unit sprites carry, saturated.
// Campaign maps use the slot's low nibble; authored maps supply roster colours.
// Slot 0 names no owner and has no colour. DIV-2996. The local owner takes
// table 0 while the mission screen says he holds that number (DIV-4118).
func (v *Viewer) minimapOwnerColour(owner uint32) (color.RGBA, bool) {
	if owner == 0 || v.minimapOriginal.paint == nil {
		return color.RGBA{}, false
	}
	shade := owner & 15
	if uint64(owner) <= uint64(len(v.minimapOriginal.playerColours)) {
		shade = v.minimapOriginal.playerColours[owner-1] & 15
	}
	if owner == v.localOwner && v.missionScreen.MinimapLocalRow0 {
		shade = 0
	}
	return v.lit(v.minimapOriginal.paint.OwnerShades[shade]), true
}

// lit is a player colour under the light's tint.
func (v *Viewer) lit(c color.RGBA) color.RGBA {
	tint := v.lightTint()
	return color.RGBA{
		R: uint8(min(255, int(c.R)+int(tint[0]))),
		G: uint8(min(255, int(c.G)+int(tint[1]))),
		B: uint8(min(255, int(c.B)+int(tint[2]))),
		A: 0xff,
	}
}

// minimapInstalledRules is the first game's picture. A cell's colour is the
// MiniMapData sample of its tile word: index t = word & 0x1fff samples
// (t>>4, t&15), and a sample outside the lookup is terrain.PlaceholderColor
// (DIV-2995). Its brightness factor is 96 minus the truncated mean of the
// cell's four corner levels, 32 (the identity) without a level plane; each
// channel becomes min(255, channel*factor>>5) (MISSION-083). A pixel shows
// that colour where the block fog OR has bit 14, the average of it and the
// CrystalR background pixel under it where the OR is exactly 0x8000, and the
// background pixel where it is zero (MISSION-084).
//
// Every mark needs its quad's fog OR to be 0xc000 and an owner with a colour;
// a unit is one cell and needs a corpse stage of at most 1 (MISSION-085). The
// outline is the camera's cells, unclipped (MISSION-086). The picture stands
// at (72-width/2, 82-height/2) in the widget, with arithmetic shifts.
func (v *Viewer) minimapInstalledRules() minimapRules {
	back, lookup := v.dialogFrame.Minimap, v.minimapOriginal.paint.Colours
	lb := lookup.Bounds()
	source := minimapColourSource{lookup: lookup}
	if len(v.levels) > 0 {
		source.levels = &v.levels[0]
	}
	return minimapRules{
		source: source,
		sample: func(word uint16, _, _ int) color.RGBA {
			t := int(word & terrain.TileGroupBits)
			x, y := t>>4, t&15
			if x < lb.Dx() && y < lb.Dy() {
				return lookup.RGBAAt(lb.Min.X+x, lb.Min.Y+y)
			}
			return terrain.PlaceholderColor
		},
		shade: func(c color.RGBA, col, row int) color.RGBA {
			factor, cols, rows := 32, v.grid.Width, v.grid.Height
			if len(v.levels) >= cols*rows {
				lv := terrain.CornerLevels(v.levels, cols, rows, col, row)
				factor = 96 - (int(lv[0])+int(lv[1])+int(lv[2])+int(lv[3]))/4
			}
			return color.RGBA{R: minimapGain(c.R, factor), G: minimapGain(c.G, factor), B: minimapGain(c.B, factor), A: 0xff}
		},
		fog: func(t color.RGBA, col, row int, p image.Point) color.RGBA {
			fog := v.minimapBlockFog(col, row)
			if fog&0x4000 != 0 {
				return t
			}
			bg := color.RGBA{A: 0xff}
			if p.In(back.Bounds()) {
				bg = back.RGBAAt(p.X, p.Y)
				bg.A = 0xff
			}
			if fog == 0 {
				return bg
			}
			return color.RGBA{R: bg.R>>1 + t.R>>1, G: bg.G>>1 + t.G>>1, B: bg.B>>1 + t.B>>1, A: 0xff}
		},
		marks: minimapMarkRules{
			colour: v.minimapOwnerColour,
			unit: func(e MapEntity) bool {

				return e.CorpseStage <= 1 && v.minimapMarkFog(e.Cell.X, e.Cell.Y) == 0xc000
			},
			structure: func(s MapStructure) bool { return v.minimapMarkFog(s.Cell.X, s.Cell.Y) == 0xc000 },
			unitSize:  image.Pt(1, 1),
		},
		outline: func(view, _ image.Rectangle) image.Rectangle { return view },
		edges:   minimapViewSpan,
		origin:  func(size image.Point, _ int) image.Point { return image.Pt(72-size.X>>1, 82-size.Y>>1) },
		repaint: minimapRepaintSteps,
	}
}

// minimapViewSpan is the output pixels of the camera's cell range: the scaled
// origin and the separately scaled span, each truncated toward zero and not
// clipped to the picture (MISSION-086).
func minimapViewSpan(view image.Rectangle, num, den int, _ image.Point) image.Rectangle {
	if view.Empty() || den <= 0 {
		return image.Rectangle{}
	}
	at := image.Pt(minimapCellPixel(view.Min.X, num, den), minimapCellPixel(view.Min.Y, num, den))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(max(1, minimapCellPixel(view.Dx(), num, den)), max(1, minimapCellPixel(view.Dy(), num, den))))}
}

// minimapMarkColours is the local participant's mark colour and the set of
// every other owner's mark colour now on the map, for the headless mark
// witness. A colour another owner shares with the local one counts as local.
func (v *Viewer) minimapMarkColours() (color.RGBA, map[color.RGBA]bool) {
	if !v.minimapOriginalActive() {
		return minimapLocalColor, map[color.RGBA]bool{minimapOtherColor: true}
	}
	local, _ := v.minimapOwnerColour(v.localOwner)
	others := map[color.RGBA]bool{}
	add := func(owner uint32) {
		if c, ok := v.minimapOwnerColour(owner); ok && owner != v.localOwner && c != local {
			others[c] = true
		}
	}
	for _, e := range v.entities {
		add(e.Owner)
	}
	for _, s := range v.structureStates {
		add(s.Owner)
	}
	return local, others
}
