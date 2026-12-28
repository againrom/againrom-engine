package ui

import (
	"image"

	"againrom/pkg/modui"
	"againrom/pkg/render/frame"
)

type townModHost interface {
	ModPlace() string
	ModTurnWaiting() bool
	TownModSnapshot(bool) (uint64, modui.Snapshot)
	TownModOptions(bool, uint32) []LiveOption
}

type townModButton struct {
	place   string
	press   windowRun
	hover   bool
	picture hudPicture[modHUDKey]
}

func (f *flow) townModBlocked() bool {
	if host, ok := f.town.(townModHost); ok && host.ModTurnWaiting() {
		return true
	}
	if f.cover.up && f.viewer != nil && f.viewer.NoticeOpen() {
		return true
	}
	if box, ok := f.town.(TownBoxScreen); ok && box.TownBox() != "" {
		return true
	}
	_, open := townDialogue(f.town)
	return open
}

func (f *flow) currentTownPlace() string {
	host, ok := f.town.(townModHost)
	if !ok || f.townModBlocked() {
		return ""
	}
	return host.ModPlace()
}

func (f *flow) townModHost() townModHost {
	if f.modUI.townPlace == "" {
		return nil
	}
	host, _ := f.town.(townModHost)
	return host
}

func (a *App) townModRect() image.Rectangle {
	if !a.place.Valid() {
		return image.Rectangle{}
	}
	x, _ := a.place.Origin()
	width := min(modEntryW, int(x/a.place.Scale())-8)
	if width < 80 {
		return image.Rectangle{}
	}
	return image.Rect(frame.W+4, frame.H-modEntryH-4, frame.W+4+width, frame.H-4)
}

func (a *App) townModGroup() (*townModButton, string) {
	f := a.flow
	d := f.modUI.dynamic
	if d == nil || d.town == nil {
		return nil, ""
	}
	place := ""
	if f.screen == ScreenTown && a.cutscene == nil && !a.cutsceneDrain && !a.shopDragArmed {
		place = f.currentTownPlace()
		if place != "" && len(f.placeEntries(place)) == 0 {
			place = ""
		}
	}
	return d.town, place
}

func (a *App) stepTownMods(in appInput) bool {
	if d := a.flow.modUI.dynamic; d != nil && d.suspended != nil && d.suspended.state.back == ScreenTown {
		if a.flow.resumeModPage() {
			return true
		}
	}
	b, place := a.townModGroup()
	if b == nil {
		return false
	}
	if b.place != place || in.Unfocused {
		b.press.Clear()
		b.place, b.hover = place, false
	}
	if place == "" || in.Unfocused {
		return false
	}
	rect := a.townModRect()
	run := windowSpec{Sound: a.controlClick, Controls: []controlSpec{{ID: 1, Rect: rect, Double: true}}}
	p, ok := a.place.WindowToFrameExtended(in.CursorX, in.CursorY)
	hit, over := run.at(p, ok)
	b.hover = over
	key := in.AltLetter == 'M' && !in.Viewer.PrimaryDown && !in.PrimaryPressed && !in.PrimaryReleased
	if !key && !b.press.Holds() && !(over && in.PrimaryPressed) {
		return false
	}
	if _, take := b.press.point(run, in, hit, over); take || key {
		if key {
			run.ask(1)
		}
		b.press.Clear()
		b.hover = false
		f := a.flow
		id := f.groupIndex(f.placeEntries(place))
		if rect.Empty() {
			id = len(f.modUI.screens)
		}
		f.openModGroup(id, ScreenTown, 0, place)
	}
	return true
}

func (a *App) townModPicture() (*hudPicture[modHUDKey], float64, float64) {
	b, place := a.townModGroup()
	if place == "" {
		return nil, 0, 0
	}
	rect := a.townModRect()
	if rect.Empty() {
		return nil, 0, 0
	}
	over := b.hover && b.place == place
	button := a.modPushButton(place, image.Rectangle{Max: rect.Size()}, over, b.place == place && b.press.Pressed(1))
	key := modHUDKey{bounds: rect, buttons: []pushButton{button}}
	b.picture.refresh(key, recorded(func() *image.RGBA { return a.modHUDPicture(key) }))
	x, y := a.place.Origin()
	return &b.picture, x + float64(rect.Min.X)*a.place.Scale(), y + float64(rect.Min.Y)*a.place.Scale()
}
