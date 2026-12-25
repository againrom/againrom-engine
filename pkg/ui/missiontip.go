package ui

import (
	"image"

	"againrom/pkg/render/text"
)

// missionTip is the mission tip popup, child 0x10 of the campaign window
// (TRIG-TIPS-087): one at a time at its tip table row's rectangle, built by
// the shared tip panel. It does not stop the world; its Close and checkbox take their own
// presses and its body passes them to the map (TOWN-480).
type missionTip struct {
	text       string
	dress      MissionTipDress
	closePress windowRun
	card       hudPicture[TipPanelView]
	// open is set while the popup stands, which may be with no text.
	open bool
}

// MissionTipDress is what the mission popup draws with: its tip table row's
// rectangle and owner, the shared tip panel art and font, the Close and
// checkbox labels (main.txt 127 and 128), and the TipsMode word its checkbox
// reads and writes (MENU-135). An empty Rect draws no popup.
type MissionTipDress struct {
	Rect                    image.Rectangle
	Owner                   TipOwner
	TextPasses              bool
	Art                     *TipPanelArt
	Font                    *text.Font
	CloseLabel, ToggleLabel string
	TipsOn                  func() bool
	SetTipsOn               func(bool)
}

// tipControls is a tip's two controls: the check box acts at the press and is
// silent, Close clicks at the press and acts on its release (TOWN-480,
// TOWN-547). No key walks them; a town's Space is stepTownTipPointer's.
func tipControls(click func(int)) windowSpec {
	return windowSpec{Controls: []controlSpec{
		{ID: int(TipControlClose), PointerOnly: true, Double: true},
		{ID: int(TipControlToggle), PointerOnly: true, Double: true, AtPress: true},
	}, Sound: func(id int) {
		if id == int(TipControlClose) {
			click(id)
		}
	}}
}

// stepTip runs one tick of the edges over control kind of a tip.
func (r *windowRun) stepTip(click func(int), in appInput, kind TipControlKind) (TipControlKind, bool) {
	id, activated := r.point(tipControls(click), in, int(kind), kind != TipControlNone)
	if r.Pressed(int(TipControlToggle)) {
		r.Clear() // the check box has acted
	}
	return TipControlKind(id), activated
}

// SetMissionTipDress dresses the mission popup.
func (v *Viewer) SetMissionTipDress(d MissionTipDress) {
	dropLayerImage(&v.mtip.card.img)
	v.mtip.card.pic = nil
	if v.mtip.dress.Art != d.Art {
		v.messageHUD.pic = nil
	}
	v.mtip.dress = d
}

// ShowMissionTip shows text in the mission popup, replacing an open one.
func (v *Viewer) ShowMissionTip(text string) {
	v.mtip.text, v.mtip.open = text, true
	v.mtip.closePress.Clear()
}

// ClearMissionTip deletes the mission popup.
func (v *Viewer) ClearMissionTip() {
	v.mtip.text, v.mtip.open = "", false
	v.mtip.closePress.Clear()
}

// MissionTip is the mission popup as it would draw now.
func (v *Viewer) MissionTip() TipPanelView {
	if v == nil || !v.mtip.open {
		return TipPanelView{}
	}
	d := v.mtip.dress
	font := d.Font
	if font == nil {
		font = v.font
	}
	on := true
	if d.TipsOn != nil {
		on = d.TipsOn()
	}
	view := TipPanelView{
		Rect:        d.Rect,
		Text:        v.mtip.text,
		Open:        true,
		ToggleOn:    on,
		CloseLabel:  d.CloseLabel,
		ToggleLabel: d.ToggleLabel,
		Art:         d.Art,
		Font:        font,
		Owner:       d.Owner,
		TextPasses:  d.TextPasses,
	}
	if v.hasCursor {
		view.Pointer, view.PointerOK = image.Pt(v.cursorX, v.cursorY), true
		view.CloseHover = view.Pointer.In(TipPanelCloseRect(view.Rect))
		view.ClosePressed = view.CloseHover && v.mtip.closePress.Pressed(int(TipControlClose))
	}
	return view
}

// missionTipGesture runs the popup's controls for one tick of primary edges
// in frame pixels and reports whether it took the edge: the checkbox writes
// TipsMode on the press, Close deletes the popup on a release that follows its
// own press, and a release on the list is consumed.
func (v *Viewer) missionTipGesture(p image.Point, pressed, released bool) bool {
	view := v.MissionTip()
	if !view.Showing() {
		v.mtip.closePress.Clear()
		return false
	}
	if !pressed && !released {
		return false
	}
	if pressed {
		v.mtip.closePress.Clear()
	}
	armed := v.mtip.closePress.Holds()
	kind, consumed := TipPanelEventAt(view, p, pressed)
	in := appInput{CursorX: p.X, CursorY: p.Y, PrimaryPressed: pressed, PrimaryReleased: released && !pressed}
	id, activated := v.mtip.closePress.stepTip(func(int) { v.PlayUISound(UISoundCommonControl) }, in, kind)
	switch {
	case activated && id == TipControlClose:
		v.ClearMissionTip()
		return true
	case activated && v.mtip.dress.SetTipsOn != nil:
		v.mtip.dress.SetTipsOn(!view.ToggleOn)
	}
	// A held item let go over the text drops through (R2-ENGINE-5968).
	return consumed && (pressed || !v.dragActive) || armed
}

// missionTipPresent is the popup's picture and its place on the frame.
func (v *Viewer) missionTipPresent() (*image.RGBA, image.Point, bool) {
	view := v.MissionTip()
	if !view.Showing() {
		return nil, image.Point{}, false
	}
	r := view.Rect
	pic := v.mtip.card.present(view, recorded(func() *image.RGBA {
		local := view
		local.Rect = r.Sub(r.Min)
		local.Pointer = view.Pointer.Sub(r.Min)
		pic := image.NewRGBA(local.Rect)
		ComposeTipPanel(pic, local)
		return pic
	}))
	return pic, r.Min, true
}

// ComposeMissionTip composes the viewer's mission popup alone on a
// transparent canvas of the given size, for witnesses without a window.
func ComposeMissionTip(v *Viewer, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if v != nil {
		ComposeTipPanel(dst, v.MissionTip())
	}
	return dst
}

// MissionTipsMode is the TipsMode word as the popup's checkbox shows it; with
// no dress it reads the original's default, set (MENU-135).
func (v *Viewer) MissionTipsMode() bool {
	if v == nil || v.mtip.dress.TipsOn == nil {
		return true
	}
	return v.mtip.dress.TipsOn()
}
