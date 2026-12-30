package ui

import (
	"fmt"
	"image"
	"slices"

	"againrom/pkg/modui"
	"againrom/pkg/render/frame"
)

type townModHost interface {
	ModPlace() string
	ModTurnWaiting() bool
	ModAct() modui.Act
	TownModSnapshot(bool) (uint64, modui.Snapshot)
	TownModOptions(bool, uint32) []LiveOption
}

type townModButton struct {
	squares  map[int][]controlSpec
	warnings []string
	over     int
	place    string
	press    windowRun
	hover    bool
	picture  hudPicture[modHUDKey]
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
	run, side := a.townEntries(b, place)
	rect := run.Controls[0].Rect
	hit, over := a.townButtonAt(run, in.CursorX, in.CursorY)
	b.over = hit
	b.hover = over && hit == 1
	key := in.AltLetter == 'M' && !in.Viewer.PrimaryDown && !in.PrimaryPressed && !in.PrimaryReleased
	if !key && !b.press.Holds() && !(over && in.PrimaryPressed) {
		return false
	}
	if picked, take := b.press.point(run, in, hit, over); take || key {
		if key {
			run.ask(1)
		}
		b.press.Clear()
		b.hover = false
		f := a.flow
		id := f.groupIndex(side)
		if key {
			id = f.groupIndex(f.placeEntries(place))
			if rect.Empty() || len(run.Controls) > 1 {
				id = len(f.modUI.screens)
			}
		} else if picked > 1 {
			id = picked - 2
		}
		if !key && picked == 1 && len(run.Controls) > 1 && len(side) > 1 {
			f.openModGroup(id, ScreenTown, 0, place, side)
		} else {
			f.openModGroup(id, ScreenTown, 0, place)
		}
	}
	return true
}

func (a *App) townModPicture() (*hudPicture[modHUDKey], float64, float64) {
	b, place := a.townModGroup()
	if place == "" {
		return nil, 0, 0
	}
	run, side := a.townEntries(b, place)
	rect := run.Controls[0].Rect
	if rect.Empty() {
		return nil, 0, 0
	}
	over := b.hover && b.place == place
	button := a.entryButton(a.flow.groupIndex(side), image.Rectangle{Max: rect.Size()}, over, b.place == place && b.press.Pressed(1))
	key := modHUDKey{bounds: rect, buttons: []pushButton{button}}
	b.picture.refresh(key, recorded(func() *image.RGBA { return a.modHUDPicture(key) }))
	x, y := a.place.Origin()
	return &b.picture, x + float64(rect.Min.X)*a.place.Scale(), y + float64(rect.Min.Y)*a.place.Scale()
}

func (a *App) ModEntryWarnings() []string {
	if d := a.flow.modUI.dynamic; d != nil && d.town != nil {
		return d.town.warnings
	}
	return nil
}

func (a *App) placeTownButtons(b *townModButton) error {
	f := a.flow
	if !slices.ContainsFunc(f.modUI.screens, func(s ModScreen) bool { return s.Entry != nil && s.Entry.At != nil }) {
		return nil
	}
	frameRect := image.Rect(0, 0, frame.W, frame.H)
	b.squares = map[int][]controlSpec{}
	var failure error
	measured := make([]bool, len(f.modUI.screens))
	check := func(square ModSquare) {
		if failure != nil {
			return
		}
		var taken []image.Rectangle
		for i, s := range f.modUI.screens {
			e := s.Entry
			if e == nil || e.At == nil || square.ID == 0 && measured[i] || square.ID != 0 && !f.entryInTown(e, square.Key) {
				continue
			}
			measured[i] = true
			size := image.Pt(min(160, max(80, a.modMeasure(e.Caption)+16)), 36)
			if e.Style == "plate" && square.Plate != nil {
				if p := a.plateArt(square.Plate()); p != nil {
					size = p.size(a, e.Caption)
				}
			}
			r := image.Rectangle{Min: *e.At, Max: e.At.Add(size)}
			if !clearIn(frameRect, r) {
				failure = fmt.Errorf("%s/%s: entry outside 640x480", e.Mod, e.Source)
				return
			}
			if square.ID == 0 {
				continue
			}
			if !clearOf(r, taken...) || square.Occupied != nil && square.Occupied(r) {
				b.warnings = append(b.warnings, fmt.Sprintf("%s/%s: town %d (%s) at %v occupied, using side button and Alt+M", s.Mod, e.Source, square.ID, square.Key, r.Min))
				continue
			}
			taken = append(taken, r)
			b.squares[square.ID] = append(b.squares[square.ID], controlSpec{ID: i + 2, Rect: r, Double: true})
		}
	}
	if host, ok := f.town.(modRoomHost); ok {
		host.ModSquares(check)
	}
	check(ModSquare{})
	return failure
}

func (a *App) townEntries(b *townModButton, place string) (windowSpec, []int) {
	f := a.flow
	side := f.placeEntries(place)
	run := windowSpec{Sound: a.controlClick, Controls: []controlSpec{{ID: 1, Double: true}}}
	if host, ok := f.town.(modRoomHost); ok && place == "town" && len(b.squares) > 0 {
		id, _ := host.ModTownKey()
		for _, button := range b.squares[id] {
			run.Controls = append(run.Controls, button)
			side = slices.DeleteFunc(side, func(i int) bool { return i == button.ID-2 })
		}
	}
	if len(side) > 0 {
		rect := a.townModRect()
		if !rect.Empty() && len(side) == 1 {
			e := f.modUI.screens[side[0]].Entry
			if p := a.modPlate(e.Style); p != nil {
				size := p.size(a, e.Caption)
				rect.Max.X = rect.Min.X + min(rect.Dx(), size.X)
				rect.Min.Y = rect.Max.Y - size.Y
			}
		}
		run.Controls[0].Rect = rect
	}
	return run, side
}

func (a *App) drawTownEntries(dst *image.RGBA) {
	b, place := a.townModGroup()
	if place != "town" || dst == nil {
		return
	}
	run, _ := a.townEntries(b, place)
	for _, c := range run.Controls[1:] {
		a.drawSettingsPush(dst, a.entryButton(c.ID-2, c.Rect, b.over == c.ID, b.press.Pressed(c.ID)))
	}
}

func (a *App) townButtonAt(run windowSpec, x, y int) (int, bool) {
	if p, ok := a.place.WindowToFrameExtended(x, y); ok && (controlLayout{{rect: run.Controls[0].Rect}}).holds(0, p) {
		return 1, true
	}
	run.Controls = run.Controls[1:]
	return run.at(a.windowToNativeFrame(x, y))
}
