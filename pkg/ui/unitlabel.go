package ui

import (
	"image"
	"image/color"
	"slices"

	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
)

// UnitLabel is the text over one unit: Name over Clan in Ink. An empty slot
// draws no line; a label with both slots empty draws nothing.
type UnitLabel struct {
	ID         uint32
	Name, Clan string
	Ink        color.RGBA
}

// The label inks, sampled from the owner's pictures of the original: a
// player's hero and a unit to escort in blue, a unit to kill in pink.
var (
	UnitLabelBlue = color.RGBA{R: 0x52, G: 0x79, B: 0xe7, A: 0xff}
	UnitLabelPink = color.RGBA{R: 0xe7, G: 0x55, B: 0x7b, A: 0xff}
)

// A label's rows stand unitLabelPitch apart, the top of the lowest
// unitLabelRise above the top of the unit's health bar (R2-ENGINE-5829).
const (
	unitLabelPitch = 10
	unitLabelRise  = 15
)

// unitLabel is a held label and its composed picture.
type unitLabel struct {
	UnitLabel
	pic, blit *image.RGBA
	calls     []text.DrawCall
	font      *text.Font
	smoothing bool
}

// SetUnitLabels sets the labels over the map's units, in drawing order.
func (v *Viewer) SetUnitLabels(labels []UnitLabel) {
	same := len(labels) == len(v.unitLabels)
	for i := 0; same && i < len(labels); i++ {
		same = labels[i] == v.unitLabels[i].UnitLabel
	}
	if same {
		return
	}
	v.unitLabels = v.unitLabels[:0]
	for _, l := range labels {
		if l.Name != "" || l.Clan != "" {
			v.unitLabels = append(v.unitLabels, unitLabel{UnitLabel: l})
		}
	}
}

// UnitLabels are the labels the view holds, in drawing order.
func (v *Viewer) UnitLabels() []UnitLabel {
	var out []UnitLabel
	for _, l := range v.unitLabels {
		out = append(out, l.UnitLabel)
	}
	return out
}

// SetLabelFont sets the plain small font the labels over units draw in (the
// game's font2); with none the viewer's own font is used.
func (v *Viewer) SetLabelFont(f *text.Font) {
	v.labelFont = f
}

// unitLabelFont is the font a label over a unit draws in.
func (v *Viewer) unitLabelFont() *text.Font {
	if v.labelFont != nil {
		return v.labelFont
	}
	return v.font
}

// composeOverUnit paints lines in font f centred one under another, each over
// its shadow when shadow is above zero, their tops pitch apart; a non-nil ramp
// draws the face through DrawRamp in place of ink. Nil without a font or a
// painted line.
func (v *Viewer) composeOverUnit(f *text.Font, lines []string, pitch int, ink, shade color.RGBA, shadow int, ramp *text.Ramp) *image.RGBA {
	if f == nil {
		return nil
	}
	widths := make([]int, len(lines))
	width, height := 0, 0
	for i, s := range lines {
		w, h := f.Measure(s)
		widths[i], width = w, max(width, w)
		height = i*pitch + h
	}
	if width <= 0 || height <= 0 {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, width+shadow, height+shadow))
	y := 0
	for i, s := range lines {
		x := (width - widths[i]) / 2
		if shadow > 0 {
			f.Draw(img, s, x+shadow, y+shadow, shade)
		}
		if ramp != nil {
			f.DrawRamp(img, s, x, y, *ramp)
		} else {
			f.Draw(img, s, x, y, ink)
		}
		y += pitch
	}
	return img
}

// labelLines are the label's non-empty slots, top to bottom.
func (l UnitLabel) labelLines() []string {
	var lines []string
	for _, s := range []string{l.Name, l.Clan} {
		if s != "" {
			lines = append(lines, s)
		}
	}
	return lines
}

// unitLabelPlacements place each label of a living, visible unit centred
// over its health bar, which stands higher over a taller unit; the picture
// keeps its native size at any zoom.
func (v *Viewer) unitLabelPlacements() []numeralPlacement {
	var out []numeralPlacement
	for i := range v.unitLabels {
		l := &v.unitLabels[i]
		e, ok := v.entityByID(l.ID)
		if !ok || e.Life == LifeDead || !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
			continue
		}
		bar, ok := terrain.StatusBarRect(terrain.HealthBar, e.Cell.X, e.Cell.Y, v.grid.Width, v.grid.Height, e.Art)
		if !ok {
			continue
		}
		bar = bar.Add(v.entityShift(e))
		top := image.Pt(bar.Min.X+bar.Dx()/2, bar.Min.Y)
		r, vis := v.placeArm(e.Cell, image.Rectangle{Min: top, Max: top.Add(image.Pt(1, 1))})
		if !vis {
			continue
		}
		lf := v.unitLabelFont()
		smooth := v.textSmoothingEnabled && lf != nil
		if l.pic == nil || l.font != lf || l.smoothing != smooth {
			l.pic, l.blit, l.calls = glyphPicture(smooth, func() *image.RGBA {
				return v.composeOverUnit(lf, l.labelLines(), unitLabelPitch, l.Ink, color.RGBA{}, 0, nil)
			})
			l.font, l.smoothing = lf, smooth
		}
		if l.pic == nil {
			continue
		}
		above := unitLabelRise + unitLabelPitch*(len(l.labelLines())-1)
		at := image.Pt(int(r.X)-l.pic.Bounds().Dx()/2, int(r.Y)-above)
		out = append(out, numeralPlacement{Pic: l.pic, At: at, Blit: l.blit, Calls: l.calls})
	}
	return append(out, v.groupBadgePlacements()...)
}

// groupDigits is the digits of the groups that hold unit id, ascending.
func (v *Viewer) groupDigits(id uint32) string {
	var digits []byte
	for n := range v.groups {
		if slices.Contains(v.groups[n], id) {
			digits = append(digits, byte('0'+n))
		}
	}
	return string(digits)
}

// hasGroupBadges reports whether any group holds a member.
func (v *Viewer) hasGroupBadges() bool {
	for n := range v.groups {
		if len(v.groups[n]) > 0 {
			return true
		}
	}
	return false
}

// groupBadgePlacements place the digit of each numbered group a living,
// visible unit of the local player belongs to,
// above and left of the top-left corner of the unit's selection box, in the
// label font over a shadow at native size at any zoom.
func (v *Viewer) groupBadgePlacements() []numeralPlacement {
	if !v.hasGroupBadges() {
		return nil
	}
	var out []numeralPlacement
	for _, e := range v.entities {
		if e.Life == LifeDead || !localOwns(v.localOwner, e.Owner) || !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
			continue
		}
		digits := v.groupDigits(e.ID)
		if digits == "" {
			continue
		}
		corner, ok := terrain.StatusBarRect(terrain.HealthBar, e.Cell.X, e.Cell.Y, v.grid.Width, v.grid.Height, e.Art)
		if !ok {
			continue
		}
		if foot, in := terrain.CellFootprint(e.Cell.X, e.Cell.Y, v.grid.Width, v.grid.Height, terrain.CellSize); in {
			if c := e.Art; c != nil && c.Selection.Dx() > 0 {
				corner.Min = foot.Min.Add(image.Pt(terrain.CellSize/2, terrain.CellSize/2)).
					Add(c.Selection.Min).Sub(image.Pt(c.CenterX, c.CenterY))
			}
		}
		corner = corner.Add(v.entityShift(e))
		r, vis := v.placeArm(e.Cell, image.Rectangle{Min: corner.Min, Max: corner.Min.Add(image.Pt(1, 1))})
		if !vis {
			continue
		}
		lf := v.unitLabelFont()
		smooth := v.textSmoothingEnabled && lf != nil
		if v.groupBadges == nil {
			v.groupBadges = map[string]*unitLabel{}
		}
		b := v.groupBadges[digits]
		if b == nil {
			b = &unitLabel{}
			v.groupBadges[digits] = b
		}
		if b.pic == nil || b.font != lf || b.smoothing != smooth {
			b.pic, b.blit, b.calls = glyphPicture(smooth, func() *image.RGBA {
				return v.composeOverUnit(lf, []string{digits}, 0, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, DamageNumeralShadowColor, 1, nil)
			})
			b.font, b.smoothing = lf, smooth
		}
		if b.pic == nil {
			continue
		}
		bb := b.pic.Bounds()
		at := image.Pt(int(r.X)-bb.Dx(), int(r.Y)-bb.Dy())
		out = append(out, numeralPlacement{Pic: b.pic, At: at, Blit: b.blit, Calls: b.calls})
	}
	return out
}
