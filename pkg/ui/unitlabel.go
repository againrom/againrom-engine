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
// keeps its native size at any zoom. The names switch hides the labels and
// leaves the group digits.
func (v *Viewer) unitLabelPlacements() []numeralPlacement {
	var out []numeralPlacement
	for i := range v.unitLabels {
		if v.graphics.HideNames {
			break
		}
		l := &v.unitLabels[i]
		r, ok := v.overUnit(l.ID, 1, 2)
		if !ok {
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
	return append(append(out, v.unitFlagPlacements()...), v.groupBadgePlacements()...)
}

// overUnit is the screen point num/den along the top line of a living, visible
// unit's health bar.
func (v *Viewer) overUnit(id uint32, num, den int) (screenRect, bool) {
	e, ok := v.entityByID(id)
	if !ok || e.Life == LifeDead || !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
		return screenRect{}, false
	}
	bar, ok := terrain.StatusBarRect(terrain.HealthBar, e.Cell.X, e.Cell.Y, v.grid.Width, v.grid.Height, e.Art)
	if !ok {
		return screenRect{}, false
	}
	bar = bar.Add(v.entityShift(e))
	top := image.Pt(bar.Min.X+bar.Dx()*num/den, bar.Min.Y)
	return v.placeArm(e.Cell, image.Rectangle{Min: top, Max: top.Add(image.Pt(1, 1))})
}

// UnitFlag is a picture over one unit, its corner At from the right end of the
// unit's top line.
type UnitFlag struct {
	ID    uint32
	Frame *terrain.EffectFrame
	At    image.Point
}

// SetUnitFlags sets the pictures over the map's units, in drawing order.
func (v *Viewer) SetUnitFlags(flags []UnitFlag) { v.unitFlags = flags }

// UnitFlags are the pictures the view holds over units.
func (v *Viewer) UnitFlags() []UnitFlag { return v.unitFlags }

func (v *Viewer) unitFlagPlacements() []numeralPlacement {
	var out []numeralPlacement
	for _, f := range v.unitFlags {
		r, ok := v.overUnit(f.ID, 1, 1)
		if !ok {
			continue
		}
		pic := v.flagPics[f.Frame]
		if pic == nil {
			if v.flagPics == nil {
				v.flagPics = map[*terrain.EffectFrame]*image.RGBA{}
			}
			pic = f.Frame.RGBA()
			v.flagPics[f.Frame] = pic
		}
		out = append(out, numeralPlacement{Pic: pic, At: image.Pt(int(r.X), int(r.Y)).Add(f.At)})
	}
	return out
}

// groupDigit is the lowest group that holds unit id, "" for none.
func (v *Viewer) groupDigit(id uint32) string {
	for n := range v.groups {
		if slices.Contains(v.groups[n], id) {
			return string(rune('0' + n))
		}
	}
	return ""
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

// groupBadgeDrop is how far the digit stands below the last bar's top row.
const groupBadgeDrop = 6

// groupBadgePlacements place the group digit of each living, visible unit of
// the local player at the left end of its last bar (R2-ENGINE-6021), in the
// label font over a shadow, at native size at any zoom. DIV-6604
func (v *Viewer) groupBadgePlacements() []numeralPlacement {
	if !v.hasGroupBadges() {
		return nil
	}
	var out []numeralPlacement
	for _, e := range v.entities {
		if e.Life == LifeDead || !localOwns(v.localOwner, e.Owner) || !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
			continue
		}
		digits := v.groupDigit(e.ID)
		if digits == "" {
			continue
		}
		last := terrain.HealthBar
		if e.MaxMana > 0 {
			last = terrain.ManaBar
		}
		bar, ok := terrain.StatusBarRect(last, e.Cell.X, e.Cell.Y, v.grid.Width, v.grid.Height, e.Art)
		if !ok {
			continue
		}
		corner := bar.Min.Add(v.entityShift(e)).Add(image.Pt(0, groupBadgeDrop))
		r, vis := v.placeArm(e.Cell, image.Rectangle{Min: corner, Max: corner.Add(image.Pt(1, 1))})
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
		out = append(out, numeralPlacement{Pic: b.pic, At: image.Pt(int(r.X), int(r.Y)), Blit: b.blit, Calls: b.calls})
	}
	return out
}
