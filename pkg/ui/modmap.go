package ui

import (
	"fmt"
	"image"
	"image/draw"
	"slices"
	"time"

	"againrom/pkg/modui"
	"againrom/pkg/render/terrain"
)

type modHUDLine struct {
	entry            *modui.Entry
	hidden, reported bool
	row              modui.Row
	seen             modui.Snapshot
	// filled and tick are for an entry of a corner: seen was read at tick.
	filled bool
	tick   uint64
}

// modMapHost is narrow so that the flow does not reach itself through an App.
type modMapHost interface {
	modButtons(*Viewer) windowSpec
	modHUD(*Viewer) (*image.RGBA, image.Point, bool)
	modCorner(*Viewer, *modCorner) (*image.RGBA, image.Point, bool)
	modTip(*Viewer, image.Point) tooltipTarget
}

type mapOverlay struct {
	host   modMapHost
	hud    hudPicture[modHUDKey]
	viewer *Viewer
	period uint64
	dirty  bool
	press  windowRun
	hover  int
	// corners are the small places of the map that have entries.
	corners []*modCorner
}

type modHUDKey struct {
	buttons []pushButton
	lines   []modui.Row
	bounds  image.Rectangle
	at      image.Point
	width   int
}

func modMapLayer() missionLayer {
	return pictureLayer("mods", func(v *Viewer) hudLayer { return v.modOverlay.hud.layer("") }, (*Viewer).modPresent)
}

func (a *App) updateModLines(v *Viewer) {
	if v == nil || v != a.flow.viewer {
		return
	}
	answers := v.pressAnswers
	v.pressAnswers = nil
	for _, answer := range answers {
		a.flow.pressAnswered(answer)
	}
	d := a.flow.modUI.dynamic
	o := &d.overlay
	if o.viewer != v {
		*o = mapOverlay{host: a, viewer: v, dirty: true}
		v.modOverlay = o
		for i, place := range mapPlaces {
			if !place.small {
				continue
			}
			ids := a.flow.placeEntries(place.name)
			if len(ids) == 0 {
				continue
			}
			c := &modCorner{id: i + 1}
			for _, idx := range ids {
				c.lines = append(c.lines, modHUDLine{entry: a.flow.modUI.screens[idx].Entry})
			}
			o.corners = append(o.corners, c)
		}
	}
	a.updateCorner(v)
	if len(d.hud) == 0 || d.hidden {
		return
	}
	tick, snap := v.pageSnapshot(0, false)
	dirty, period := o.dirty, o.period != tick/5
	o.period, o.dirty = tick/5, false
	n := 0
	for i := range d.hud {
		l := &d.hud[i]
		if l.hidden || n >= 3 {
			l.row = modui.Row{}
			l.seen = modui.Snapshot{}
			continue
		}
		n++
		if !dirty {
			if l.row.Read.WatchesTime() {
				if snap.Equal(l.seen) && !l.row.Read.Changed(snap.Units) {
					continue
				}
			} else if !period {
				continue
			}
		}
		l.row = modui.Row{}
		l.seen = modui.Snapshot{}
		row, err := l.entry.Fill(modui.View{Snapshot: snap})
		if err == nil {
			l.row = row
			if row.Read.WatchesTime() {
				l.seen = snap
			}
		} else {
			a.reportLine(v, l, err)
		}
	}
}

// corner returns the corner of control id, or nil.
func (o *mapOverlay) corner(id int) *modCorner {
	for _, c := range o.corners {
		if c.id == id {
			return c
		}
	}
	return nil
}

// reportLine says once that the script of l failed.
func (a *App) reportLine(v *Viewer, l *modHUDLine, err error) {
	if !l.reported {
		v.PostEngineMessage(a.flow.word("mods.failed")+": "+collapseGaps(err.Error()), MessageRed, 6*time.Second)
		l.reported = true
	}
}

// mapPlace is a place of the map for the entries of mods: where its button
// stands above the bars at floor, empty while the place is not free. A small
// place shows the button of an entry itself, every other opens a page.
type mapPlace struct {
	name  string
	rect  func(v *Viewer, floor int) image.Rectangle
	small bool
}

var mapPlaces = []mapPlace{
	{name: "panel", rect: func(v *Viewer, _ int) image.Rectangle {
		return modEntryRect(v.frameW-sidebarWidth-4, hudMinimapReserve-modEntryH-2)
	}},
	{name: "hero", rect: func(v *Viewer, _ int) image.Rectangle {
		pane, ok := v.dollBox()
		if !ok {
			return image.Rectangle{}
		}
		return modEntryRect(pane.Min.X-characterPaneSeamW, pane.Min.Y+4)
	}},
	{name: "inventory", rect: func(v *Viewer, floor int) image.Rectangle {
		if _, _, ok := v.packBarShown(); !ok {
			return image.Rectangle{}
		}
		return modEntryRect(modEntryW+4, floor-modEntryPitch)
	}},
	{name: "book", rect: func(v *Viewer, floor int) image.Rectangle {
		if _, _, ok := v.spellbookBar(); !ok {
			return image.Rectangle{}
		}
		return modEntryRect(v.frameW-sidebarWidth-4, floor-modEntryPitch)
	}},
	{name: modui.Portrait, rect: modCornerRect, small: true},
	{name: modui.StatsTopLeft, rect: statsCorner(false, false), small: true},
	{name: modui.StatsTopRight, rect: statsCorner(true, false), small: true},
	{name: modui.StatsBottomLeft, rect: statsCorner(false, true), small: true},
	{name: modui.StatsBottomRight, rect: statsCorner(true, true), small: true},
}

// modEntryRect is an entry's button with its top right corner at x, y.
func modEntryRect(x, y int) image.Rectangle {
	return image.Rect(x-modEntryW, y, x, y+modEntryH)
}

func (v *Viewer) modFloor() int {
	floor := v.frameH
	if pack, _, ok := v.packBarShown(); ok {
		floor = min(floor, pack.Min.Y)
	}
	if book, _, ok := v.spellbookBar(); ok {
		floor = min(floor, book.Min.Y)
	}
	return floor
}

func (a *App) modButtons(v *Viewer) windowSpec {
	w := windowSpec{Sound: a.controlClick}
	if a.flow.modUI.dynamic == nil || v.popupOpen() || v.goldModalOpen() || v.questsShown() || a.cheatChatOpen() {
		return w
	}
	tip := v.MissionTip()
	var taken image.Rectangle
	if tip.Showing() {
		taken = tip.Rect
	}
	floor := v.modFloor()
	bigView := image.Rect(0, 0, v.frameW, floor)
	frame := image.Rect(0, 0, v.frameW, v.frameH)
	for i, place := range mapPlaces {
		view := bigView
		if place.small {
			if line, _ := a.flow.modUI.dynamic.overlay.corner(i + 1).line(); line == nil {
				continue
			}
			view = frame
		} else if len(a.flow.placeEntries(place.name)) == 0 {
			continue
		}
		rect := place.rect(v, floor)
		if !rect.Empty() && clearIn(view, rect, taken) {
			w.Controls = append(w.Controls, controlSpec{ID: i + 1, Rect: rect, Double: place.small})
		}
	}
	return w
}

// An armed order goes to the map through a mod button.
func (v *Viewer) modButtonCaptures(x, y int) bool {
	o := v.modOverlay
	if o == nil || o.viewer != v || v.missionMode() != modeNone {
		return false
	}
	_, ok := o.host.modButtons(v).at(image.Pt(x, y), true)
	return ok
}

func (a *App) stepModOverlay(v *Viewer, in appInput) bool {
	f := a.flow
	a.updateModLines(v)
	o := &f.modUI.dynamic.overlay
	if in.Unfocused || v.popupOpen() || v.goldModalOpen() || a.cheatChatOpen() || v.invGrab || v.goldInHand() || v.held || v.dragActive || v.dragging || v.rightDragging || v.middleDragging || v.missionMode() != modeNone {
		o.press.Clear()
		o.hover = 0
		return false
	}
	if in.modKey != "" {
		for i, s := range f.modUI.screens {
			if s.Entry != nil && s.Entry.Key && s.pageKey() == in.modKey {
				o.press.Clear()
				v.clearAttackMode()
				if modui.IsCorner(s.Entry.Place) {
					a.cornerKey(v, s.Entry)
				} else {
					f.openModScreen(i, ScreenMap, 0)
				}
				return true
			}
		}
	}
	w := a.modButtons(v)
	x, y := v.windowToFrame(in.CursorX, in.CursorY)
	hit, ok := w.at(image.Pt(x, y), true)
	o.hover = hit
	if o.press.Holds() {
		if in.PrimaryReleased {
			if id, take := o.press.Release(hit, ok); take {
				o.hover = 0
				if place := mapPlaces[id-1]; !place.small {
					f.openModGroup(f.groupIndex(f.placeEntries(place.name)), ScreenMap, 0, place.name)
				} else if line, _ := o.corner(id).line(); line != nil {
					a.pressCorner(v, line)
				}
			}
		}
		return true
	}
	if ok && mapPlaces[hit-1].small {
		return a.stepCorner(v, o.corner(hit), w, in)
	}
	if ok && in.PrimaryPressed {
		o.press.press(w, in, hit, true)
		return true
	}
	if ok && in.SecondaryPressed {
		a.suppressSecondaryRelease = !in.SecondaryReleased
		return true
	}
	return false
}

func (v *Viewer) modPresent() (*image.RGBA, image.Point, bool) {
	o := v.modOverlay
	if o.viewer != v {
		return nil, image.Point{}, false
	}
	return o.host.modHUD(v)
}

func (a *App) modHUD(v *Viewer) (*image.RGBA, image.Point, bool) {
	o, f := v.modOverlay, a.flow
	d := f.modUI.dynamic
	if d == nil || v.popupOpen() || v.goldModalOpen() || v.questsShown() {
		return nil, image.Point{}, false
	}
	w := a.modButtons(v)
	width := v.frameW - sidebarWidth - 8
	if width <= 0 {
		return nil, image.Point{}, false
	}
	var bounds image.Rectangle
	// The small button of a corner is a picture of its own: see cornerLayer.
	w.Controls = slices.DeleteFunc(w.Controls, func(c controlSpec) bool { return mapPlaces[c.ID-1].small })
	for _, c := range w.Controls {
		bounds = bounds.Union(c.Rect)
	}
	y := 8
	if !v.messages.network && v.messageFont() != nil {
		y += (v.messageFont().Height() + messageLinePad) * len(v.MessageLines())
	}
	pitch := a.modLineHeight() + terrain.StatusBarHeight
	var lines []modui.Row
	if !d.hidden && !v.MissionTip().Showing() {
		for _, l := range d.hud {
			r := l.row
			if r.Kind == "" || y+(len(lines)+1)*pitch >= hudMinimapReserve-modEntryPitch {
				continue
			}
			r.Label = l.entry.Mod + "  " + r.Label
			switch r.Kind {
			case "value":
				r.Label += "  " + r.Labels[0]
			case "progress":
				r.Label += fmt.Sprintf("  %d/%d", r.Value, r.Max)
			}
			lines = append(lines, r)
		}
	}
	if len(lines) > 0 {
		bounds = bounds.Union(image.Rect(4, y, width+4, y+len(lines)*pitch))
	}
	if bounds.Empty() {
		return nil, image.Point{}, false
	}
	key := modHUDKey{lines: lines, bounds: bounds, width: width}
	for _, c := range w.Controls {
		rect := c.Rect.Sub(bounds.Min)
		over, pressed := o.hover == c.ID, o.press.Pressed(c.ID)
		id := a.flow.groupIndex(a.flow.placeEntries(mapPlaces[c.ID-1].name))
		key.buttons = append(key.buttons, a.entryButton(id, rect, over, pressed))
	}
	if len(lines) > 0 {
		key.at = image.Pt(4, y).Sub(bounds.Min)
	}
	return o.hud.present(key, recorded(func() *image.RGBA { return a.modHUDPicture(key) })), bounds.Min, true
}

func (a *App) entryButton(id int, rect image.Rectangle, over, pressed bool) pushButton {
	b, _ := a.entryPush(id, rect)
	b.Hover, b.Inside, b.Pressed = over, over, pressed
	return b
}

func (a *App) entryPush(id int, rect image.Rectangle) (pushButton, string) {
	f := a.flow
	style := "button"
	if id < len(f.modUI.screens) {
		if e := f.modUI.screens[id].Entry; e != nil && e.Style != "" {
			style = e.Style
		}
	}
	b, cut := a.modPush(style, f.modEntryLabel(id), "", rect)
	if b.Face == nil && cut != "" {
		b.Label = f.menuWord("menu.mods")
	}
	return b, cut
}

func (a *App) modHUDPicture(key modHUDKey) *image.RGBA {
	width, pitch := key.width, a.modLineHeight()+terrain.StatusBarHeight
	pic := image.NewRGBA(image.Rectangle{Max: key.bounds.Size()})
	for _, b := range key.buttons {
		a.drawSettingsPush(pic, b)
	}
	for i, r := range key.lines {
		at := key.at.Add(image.Pt(0, i*pitch))
		label := a.fitModText(r.Label, width)
		if label != r.Label {
			label = a.fitModText(r.Label, width-a.modMeasure("...")) + "..."
		}
		span := a.modMeasure(label) + 8
		if r.Kind == "progress" {
			span = max(span, modEntryW)
		}
		rect := image.Rectangle{Min: at, Max: at.Add(image.Pt(min(span, width), pitch))}
		draw.Draw(pic, rect, image.NewUniform(editShade), image.Point{}, draw.Src)
		a.drawSettingsControl(pic, settingsControl{kind: settingsValue, label: label, rect: rect}, -1, false, image.Point{}, false)
		if r.Kind == "progress" {
			drawModProgress(pic, rect.Add(image.Pt(0, a.modLineHeight())), r)
		}
	}
	return pic
}

// NoteSettingDropped tells the open mod page that an order of a live setting
// did not apply.
func (v *Viewer) NoteSettingDropped() { v.settingDropped = true }
