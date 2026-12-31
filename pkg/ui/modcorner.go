package ui

import (
	"fmt"
	"image"
	"slices"

	"againrom/pkg/modui"
)

// cornerTipID starts the id of the hint of a mod's small button on the pane.
const cornerTipID = "corner/"

// onModCorner reports a window position on the small button of a mod. The
// outer part of that button lies in the edge-scroll strip.
func (v *Viewer) onModCorner(x, y int) bool {
	o := v.modOverlay
	if o == nil || o.viewer != v {
		return false
	}
	line, _ := o.cornerLine()
	w := windowSpec{Controls: []controlSpec{{ID: 1, Rect: modCornerRect(v, 0)}}}
	_, on := w.at(image.Pt(v.windowToFrame(x, y)), true)
	return line != nil && on
}

// modCornerRect is where a mod's small button stands on the character pane:
// the place of the eye, on a frame that neither draws the eye nor takes its
// press. It is empty on every other frame.
func modCornerRect(v *Viewer, _ int) image.Rectangle {
	pane, ok := v.characterPaneRect()
	if !ok || !v.characterPaneModeFlag() {
		return image.Rectangle{}
	}
	eye := CharacterPaneCornerRect(pane, CharacterPaneMode)
	return image.Rect(eye.Max.X-modui.ButtonSide, eye.Max.Y-modui.ButtonSide, eye.Max.X, eye.Max.Y)
}

// heroFits reports whether snap has the hero that entry e asks for.
func heroFits(e *modui.Entry, snap modui.Snapshot) bool {
	return e.Hero == "" || snap.HasHero && (e.Hero == "any" || (e.Hero == "mage") == snap.Mage)
}

// cornerLayer paints the small button of the portrait over the character pane,
// which is painted after the other buttons of mods.
func cornerLayer() missionLayer {
	return pictureLayer("mods corner", func(v *Viewer) hudLayer { return v.modOverlay.cornerHUD.layer("") }, (*Viewer).cornerPresent)
}

func (v *Viewer) cornerPresent() (*image.RGBA, image.Point, bool) {
	if v.modOverlay.viewer != v {
		return nil, image.Point{}, false
	}
	return v.modOverlay.host.modCorner(v)
}

func (a *App) modCorner(v *Viewer) (*image.RGBA, image.Point, bool) {
	o := v.modOverlay
	for _, c := range a.modButtons(v).Controls {
		if !mapPlaces[c.ID-1].small {
			continue
		}
		line, _ := o.cornerLine()
		b := a.cornerButton(line, line.seen, image.Point{}).push
		b.Hover, b.Pressed = o.hover == c.ID, o.press.Pressed(c.ID)
		b.Inside = b.Hover
		return o.cornerHUD.present(b, recorded(func() *image.RGBA {
			pic := image.NewRGBA(image.Rectangle{Max: c.Rect.Size()})
			a.drawSettingsPush(pic, b)
			return pic
		})), c.Rect.Min, true
	}
	return nil, image.Point{}, false
}

// updateCorner fills the entries of the portrait while their place is free.
func (a *App) updateCorner(v *Viewer) {
	o := &a.flow.modUI.dynamic.overlay
	if len(o.corner) == 0 || modCornerRect(v, 0).Empty() {
		return
	}
	tick, snap := v.pageSnapshot(0, false)
	for i := range o.corner {
		a.fillCorner(v, &o.corner[i], tick, snap)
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

// cornerLine is the entry of the portrait that shows its button, and the one a
// right click shows next, nil when there is no other.
func (o *mapOverlay) cornerLine() (line, next *modHUDLine) {
	var ready []*modHUDLine
	at := 0
	for i := range o.corner {
		l := &o.corner[i]
		if l.row.Kind == "" {
			continue
		}
		if l.entry == o.shown {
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

// cornerKey presses the button of the portrait entry e, shown or not.
func (a *App) cornerKey(v *Viewer, e *modui.Entry) {
	o := &a.flow.modUI.dynamic.overlay
	if i := slices.IndexFunc(o.corner, func(l modHUDLine) bool { return l.entry == e }); i >= 0 {
		a.pressCorner(v, &o.corner[i])
	}
}

// stepCorner takes the mouse over the button of the portrait.
func (a *App) stepCorner(v *Viewer, w windowSpec, in appInput, id int) bool {
	o := &a.flow.modUI.dynamic.overlay
	line, next := o.cornerLine()
	switch {
	case line == nil:
		return false
	case in.PrimaryPressed:
		o.press.press(w, in, id, a.cornerButton(line, line.seen, image.Point{}).act != nil)
	case in.SecondaryPressed:
		a.suppressSecondaryRelease = !in.SecondaryReleased
		if next != nil {
			o.shown = next.entry
		}
	default:
		return in.PrimaryReleased
	}
	return true
}

func (a *App) cornerTip() tooltipTarget {
	line, next := a.flow.modUI.dynamic.overlay.cornerLine()
	if line == nil {
		return tooltipTarget{}
	}
	hint := a.cornerButton(line, line.seen, image.Point{}).hint
	if next != nil {
		hint = captionHint(hint, a.flow.menuText(fmt.Sprintf(a.flow.word("mods.corner.next"), next.entry.Caption)))
	}
	return tooltipTarget{tooltipText, cornerTipID + line.entry.Mod + "/" + line.entry.Name, tooltipLines(hint), a.tooltip.baseFont}
}
