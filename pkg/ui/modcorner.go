package ui

import (
	"fmt"
	"image"
	"slices"

	"againrom/pkg/modui"
)

// cornerTipID starts the id of the hint of a mod's small button at a corner.
const cornerTipID = "corner/"

// modCorner is one corner of the map: a small place of mapPlaces with its
// entries in mod order. id is the control id modButtons gives it, shown the
// entry a right click chose and hud its picture.
type modCorner struct {
	id    int
	lines []modHUDLine
	shown *modui.Entry
	hud   hudPicture[pushButton]
}

// cornerAt is the rectangle of the button that shows under frame point p in
// any corner, or the empty rectangle for none.
func (v *Viewer) cornerAt(p image.Point) image.Rectangle {
	o := v.modOverlay
	if o == nil || o.viewer != v {
		return image.Rectangle{}
	}
	floor := v.modFloor()
	var controls []controlSpec
	for _, c := range o.corners {
		if line, _ := c.line(); line == nil {
			continue
		}
		if rect := mapPlaces[c.id-1].rect(v, floor); !rect.Empty() {
			controls = append(controls, controlSpec{ID: c.id, Rect: rect})
		}
	}
	w := windowSpec{Controls: controls}
	id, on := w.at(p, true)
	if !on {
		return image.Rectangle{}
	}
	c, _ := w.control(id)
	return c.Rect
}

// onModCorner reports a window position on the small button of a mod at a
// corner. The outer part of that button lies in the edge-scroll strip.
func (v *Viewer) onModCorner(x, y int) bool {
	return !v.cornerAt(image.Pt(v.windowToFrame(x, y))).Empty()
}

// modCornerRect is where the portrait's small button stands on the character
// pane: the place of the eye, on a frame that neither draws the eye nor takes
// its press. It is empty on every other frame.
func modCornerRect(v *Viewer, _ int) image.Rectangle {
	pane, ok := v.characterPaneRect()
	if !ok || !v.characterPaneModeFlag() {
		return image.Rectangle{}
	}
	eye := CharacterPaneCornerRect(pane, CharacterPaneMode)
	return image.Rect(eye.Max.X-modui.ButtonSide, eye.Max.Y-modui.ButtonSide, eye.Max.X, eye.Max.Y)
}

// cornerInset is the inset the button of the pane keeps from the edge of the
// pane.
const cornerInset = 4

// statsCorner is where a corner of the statistics card holds a small button:
// right picks the card's right edge and bottom its bottom edge. It is empty
// while the player turned the statistics on in the pane itself; it asks only
// the switch, because the view of the pane asks what the pointer hovers, and
// that asks for this rectangle.
func statsCorner(right, bottom bool) func(*Viewer, int) image.Rectangle {
	return func(v *Viewer, _ int) image.Rectangle {
		card, ok := missionCardBoxRect(image.Pt(v.frameW, v.frameH))
		if !ok || v.cardFont() == nil || v.characterPaneStatistics() {
			return image.Rectangle{}
		}
		x := card.Min.X - characterPaneSeamW
		if right {
			x = card.Max.X - modui.ButtonSide
		}
		y := card.Min.Y + cornerInset
		if bottom {
			y = card.Max.Y - cornerInset - modui.ButtonSide
		}
		return image.Rect(x, y, x+modui.ButtonSide, y+modui.ButtonSide)
	}
}

// heroFits reports whether snap has the hero that entry e asks for.
func heroFits(e *modui.Entry, snap modui.Snapshot) bool {
	return e.Hero == "" || snap.HasHero && (e.Hero == "any" || (e.Hero == "mage") == snap.Mage)
}

// cornerLayer paints the small button of corner c over the column, the card
// included.
func cornerLayer(c *modCorner) missionLayer {
	return pictureLayer("mods "+mapPlaces[c.id-1].name,
		func(*Viewer) hudLayer { return c.hud.layer("") },
		func(v *Viewer) (*image.RGBA, image.Point, bool) { return v.cornerPresent(c) })
}

func (v *Viewer) cornerPresent(c *modCorner) (*image.RGBA, image.Point, bool) {
	if v.modOverlay.viewer != v {
		return nil, image.Point{}, false
	}
	return v.modOverlay.host.modCorner(v, c)
}

func (a *App) modCorner(v *Viewer, c *modCorner) (*image.RGBA, image.Point, bool) {
	line, _ := c.line()
	if line == nil {
		return nil, image.Point{}, false
	}
	ctrl, ok := a.modButtons(v).control(c.id)
	if !ok {
		return nil, image.Point{}, false
	}
	o := v.modOverlay
	b := a.cornerButton(line, line.seen, image.Point{}).push
	b.Hover, b.Pressed = o.hover == c.id, o.press.Pressed(c.id)
	b.Inside = b.Hover
	return c.hud.present(b, recorded(func() *image.RGBA {
		pic := image.NewRGBA(image.Rectangle{Max: ctrl.Rect.Size()})
		a.drawSettingsPush(pic, b)
		return pic
	})), ctrl.Rect.Min, true
}

// updateCorner fills every corner whose rectangle is not empty.
func (a *App) updateCorner(v *Viewer) {
	o := &a.flow.modUI.dynamic.overlay
	floor := v.modFloor()
	var free []*modCorner
	for _, c := range o.corners {
		if !mapPlaces[c.id-1].rect(v, floor).Empty() {
			free = append(free, c)
		}
	}
	if len(free) == 0 {
		return
	}
	tick, snap := v.pageSnapshot(0, false)
	for _, c := range free {
		for i := range c.lines {
			a.fillCorner(v, &c.lines[i], tick, snap)
		}
	}
}

// fillCorner fills entry l again when what it reads has changed.
func (a *App) fillCorner(v *Viewer, l *modHUDLine, tick uint64, snap modui.Snapshot) {
	snap = snapshotFor(l.entry, snap)
	if !heroFits(l.entry, snap) {
		l.row, l.seen, l.filled = modui.Row{}, modui.Snapshot{}, false
		return
	}
	if l.filled && snap.Equal(l.seen) && (tick == l.tick || !l.row.Read.Changed(snap.Units)) {
		l.tick = tick
		return
	}
	row, err := l.entry.Fill(modui.View{Snapshot: snap})
	l.row, l.seen, l.tick, l.filled = row, snap, tick, true
	if err != nil {
		l.row = modui.Row{}
		a.reportLine(v, l, err)
	}
}

// line is the entry of the corner that shows its button, and the one a right
// click shows next, nil when there is no other.
func (c *modCorner) line() (line, next *modHUDLine) {
	if c == nil {
		return nil, nil
	}
	var ready []*modHUDLine
	at := 0
	for i := range c.lines {
		l := &c.lines[i]
		if l.row.Kind == "" {
			continue
		}
		if l.entry == c.shown {
			at = len(ready)
		}
		ready = append(ready, l)
	}
	switch len(ready) {
	case 0:
		return nil, nil
	case 1:
		return ready[0], nil
	}
	return ready[at], ready[(at+1)%len(ready)]
}

// cornerButton is the button of entry l for what snap says.
func (a *App) cornerButton(l *modHUDLine, snap modui.Snapshot, at image.Point) smallButton {
	f, e, row := a.flow, l.entry, l.row
	view := modui.View{Snapshot: snap}
	option := func(r modui.Row) LiveOption {
		return entryOption(e.Mod, func(hero bool) []LiveOption { return f.viewOptions(view, hero) }, r)
	}
	return a.smallButton(row, at, option, f.entryWaits(e, row.ID, -1), func() {
		f.clearMessage()
		f.pressEntry(e, view, row, -1)
	})
}

// pressCorner presses the button of entry l as it is now.
func (a *App) pressCorner(v *Viewer, l *modHUDLine) {
	tick, snap := v.pageSnapshot(0, false)
	if !heroFits(l.entry, snap) {
		a.flow.sayView(a.flow.word("mods.need."+l.entry.Hero), MessageWhite)
		return
	}
	a.fillCorner(v, l, tick, snap)
	if l.row.Kind == "" {
		return
	}
	if b := a.cornerButton(l, l.seen, image.Point{}); b.act != nil {
		b.act()
	}
}

// cornerKey presses the button of corner entry e, shown or not.
func (a *App) cornerKey(v *Viewer, e *modui.Entry) {
	o := &a.flow.modUI.dynamic.overlay
	for _, c := range o.corners {
		if i := slices.IndexFunc(c.lines, func(l modHUDLine) bool { return l.entry == e }); i >= 0 {
			a.pressCorner(v, &c.lines[i])
			return
		}
	}
}

// stepCorner takes the mouse over the button of corner c.
func (a *App) stepCorner(v *Viewer, c *modCorner, w windowSpec, in appInput) bool {
	o := &a.flow.modUI.dynamic.overlay
	line, next := c.line()
	switch {
	case line == nil:
		return false
	case in.PrimaryPressed:
		o.press.press(w, in, c.id, a.cornerButton(line, line.seen, image.Point{}).act != nil)
	case in.SecondaryPressed:
		a.suppressSecondaryRelease = !in.SecondaryReleased
		if next != nil {
			c.shown = next.entry
		}
	default:
		return in.PrimaryReleased
	}
	return true
}

func (a *App) cornerTip(c *modCorner) tooltipTarget {
	line, next := c.line()
	if line == nil {
		return tooltipTarget{}
	}
	hint := a.cornerButton(line, line.seen, image.Point{}).hint
	if next != nil {
		hint = captionHint(hint, a.flow.menuText(fmt.Sprintf(a.flow.word("mods.corner.next"), next.entry.Caption)))
	}
	return tooltipTarget{tooltipText, cornerTipID + mapPlaces[c.id-1].name + "/" + line.entry.Mod + "/" + line.entry.Name, tooltipLines(hint), a.tooltip.baseFont}
}
