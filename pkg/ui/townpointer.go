package ui

import "image"

// townTipOwner is the popup a held Close belongs to: its tip table row, its
// construction and what it shows.
type townTipOwner struct {
	revision uint64
	row      TipOwner
	rect     image.Rectangle
	text     string
}

// townRoomPointerState is the press state a room composes with.
type townRoomPointerState struct {
	shopPress windowRun
	tipPress  windowRun
	tipOwner  townTipOwner
}

// townSurfaceLatchID is a town surface control's id in the surface latch:
// its kind above its index.
func townSurfaceLatchID(c TownSurfaceControl) int {
	return int(c.Kind)<<16 | c.Index&0xffff
}

// townSquareLatch marks a square's control in the surface latch, apart from
// every surface control's id.
const townSquareLatch = 1 << 30

// townSquareLatchID is a square control's id in the surface latch: a pane
// corner's or a scene control's.
func townSquareLatchID(c RoomControl) int {
	if c.Pane {
		return townSquareLatch | 1<<24 | int(c.Corner)
	}
	return townSquareLatch | int(c.Square.Kind)<<16 | c.Square.Door&0xffff
}

// shopLatchID is a shop control's id in the shop latch: a command button's is
// its index, any other control's its kind above its index.
func shopLatchID(c ShopControl) int {
	if c.Kind == ShopControlButton {
		return c.Index
	}
	return int(c.Kind)<<16 | c.Index&0xffff
}

// A room of the town states the one control its picture names under the
// pointer. No key walks a room: Tab is the mode key of its pane (TOWN-355).

// townSurfaceWindow is the control of a room with a list. A cell acts at the
// press. The school's cells and buttons alone refuse a double click's second
// press (MENU-340, TAVERN-BUTTON-020, TOWN-344). A press asks the room for its
// own sound; a button of a town that names none clicks.
func (a *App) townSurfaceWindow(v TownSurfaceView, c TownSurfaceControl) windowSpec {
	cell, button := c.Kind == TownSurfaceControlCell, c.Kind == TownSurfaceControlButton
	return windowSpec{Controls: []controlSpec{{ID: townSurfaceLatchID(c), PointerOnly: true, AtPress: cell,
		Double: v.Kind != TownSurfaceSchool || !cell && !button}}, Sound: func(id int) {
		if presser, ok := a.flow.town.(TownSurfacePresser); ok {
			presser.TownSurfacePress(c)
		}
		if button && !townClicks(a.flow.town) {
			a.controlClick(id)
		}
	}}
}

// townSquareWindow is the square's control c: a corner of the hero's pane or a
// door. It takes both presses of a double click. The square sounds by the
// pointer, not by a press (TOWN-549), and a corner by its act.
func townSquareWindow(c RoomControl) windowSpec {
	return windowSpec{Controls: []controlSpec{{ID: townSquareLatchID(c), PointerOnly: true, Double: true}}}
}

// shopWindow is the shop's control c that is no cell. An arrow acts at the
// press and not at the second one of a double click (SHOP-356, R2-ENGINE-6081),
// and so does a shelf of the room picture where the layout says (TOWN-478).
// A press asks the shop for its own sound, over a button that cannot act too
// (SHOP-SOUND-136, R2-ENGINE-6089); an arrow asks at every scroll.
func (a *App) shopWindow(v ShopScreenView, c ShopControl) windowSpec {
	arrow := c.isArrow()
	atPress := arrow || c.Kind == ShopControlShelfPick && v.layout().ShelfAtPress
	return windowSpec{DisabledSound: true, Controls: []controlSpec{{ID: shopLatchID(c), PointerOnly: true, AtPress: atPress,
		Double: !atPress, Disabled: c.Kind == ShopControlButton && !v.Live[c.Index]}}, Sound: func(int) {
		if presser, ok := a.flow.town.(ShopPresser); ok && !arrow {
			presser.ShopPress(c)
		}
	}}
}

// stepShopControl runs an edge over the shop's control at p that is no cell.
func (a *App) stepShopControl(v ShopScreenView, in appInput, p image.Point, inside bool) {
	c, hit := shopScreenControlAt(v, p)
	_, activated := a.shopButtonPress.point(a.shopWindow(v, c), in, shopLatchID(c), inside && hit)
	switch {
	case !activated:
	case c.isArrow():
		a.pressShopArrow(c, in)
	default:
		c.Shift = in.ShiftHeld && c.Kind != ShopControlButton
		a.clickShop(c)
		a.syncViewerLayout()
	}
}

// townSurfacePressed is the control the surface latch holds.
func (a *App) townSurfacePressed() TownSurfaceControl {
	id, held := a.townSurfacePress.Latched()
	if !held || id&townSquareLatch != 0 {
		return TownSurfaceControl{}
	}
	return TownSurfaceControl{Kind: TownSurfaceControlKind(id >> 16), Index: id & 0xffff}
}

// latchTownTip latches owner's tip close button; clearTownTip drops it.
func (a *App) latchTownTip(owner townTipOwner) {
	a.townTipPress.Clear()
	a.townTipPress.Press(int(TipControlClose), true)
	a.townTipPressOwner = owner
}

func (a *App) clearTownTip() {
	a.townTipPress.Clear()
	a.townTipPressOwner = townTipOwner{}
}

func tipPanelOwner(v TipPanelView) townTipOwner {
	return townTipOwner{revision: v.Revision, row: v.Owner, rect: v.Rect, text: v.Text}
}

func tipPanelWithPointer(v TipPanelView, p image.Point, inside bool, press windowRun, owner townTipOwner) TipPanelView {
	v.Pointer, v.PointerOK = p, inside
	v.CloseHover = inside && p.In(TipPanelCloseRect(v.Rect))
	v.ClosePressed = press.Holds() && owner == tipPanelOwner(v)
	return v
}

func (a *App) currentTownTip() (TipPanelView, townTipOwner) {
	var v TipPanelView
	if a.flow.screen == ScreenChargen && a.flow.chargen != nil {
		v = a.flow.chargen.TipPanel()
	} else if a.flow.screen == ScreenTown {
		if _, open := townDialogue(a.flow.town); open {
			return v, townTipOwner{}
		}
		if surface, ok := townSurfaceScreen(a.flow.town); ok {
			v = surface.Tip
		} else if shop, ok := townShopScreen(a.flow.town); ok {
			v = shop.TipPanel
		} else if square, ok := townSquareView(a.flow.town); ok {
			v = square.Tip
		}
	}
	return v, tipPanelOwner(v)
}

// cancelTownTipPointer drops a held Close; a town popup's cancelled press
// also swallows its release, which the generator page takes itself.
func (a *App) cancelTownTipPointer() {
	if a.townTipPress.Holds() && a.townTipPressOwner.row.Pointer == "town" {
		a.suppressPrimaryRelease = true
	}
	a.clearTownTip()
}

func (a *App) observeChargenTipPress(in appInput) {
	if in.PrimaryPressed {
		a.clearTownTip()
		v, owner := a.currentTownTip()
		if p, inside := a.windowToNativeFrame(in.CursorX, in.CursorY); inside && v.Showing() && p.In(TipPanelCloseRect(v.Rect)) {
			a.latchTownTip(owner)
		}
	}
	if in.PrimaryReleased {
		a.clearTownTip()
	}
}

// validateTipPointer drops a held Close of a tip panel, the town's and the
// mission's, when the window loses focus or closes, a key or the right button
// answers, a film starts or the panel is no longer the one pressed.
func (a *App) validateTipPointer(in appInput) {
	dropped := in.Unfocused || in.Close || in.Escape || in.Enter || in.SecondaryPressed || a.cutscene != nil
	if v := a.flow.viewer; v != nil && (dropped || a.flow.screen != ScreenMap) {
		v.mtip.closePress.Clear()
	}
	if !a.townTipPress.Holds() {
		return
	}
	v, owner := a.currentTownTip()
	if dropped || !v.Showing() || owner != a.townTipPressOwner {
		a.cancelTownTipPointer()
	}
}

// townTipFocus is the control of a town popup the pointer passed over last. It
// keeps the focus until the pointer passes over the other one, and a new popup
// has none (R2-ENGINE-7105, TOWN-817).
type townTipFocus struct {
	owner   townTipOwner
	control TipControlKind
}

func (a *App) stepTownTipPointer(in appInput, v TipPanelView, p image.Point, inside bool) bool {
	if inside && !in.Unfocused {
		if kind, _ := TipPanelControlAt(v, p); kind != TipControlNone {
			a.townTipFocus = townTipFocus{owner: tipPanelOwner(v), control: kind}
		}
	}
	if v.SpaceToggles && in.Typed == " " && !in.Unfocused && a.townTipFocus == (townTipFocus{owner: tipPanelOwner(v), control: TipControlToggle}) {
		a.flow.toggleTips()
	}
	if !in.PrimaryPressed && !in.PrimaryReleased {
		return false
	}
	_, owner := a.currentTownTip()
	if in.PrimaryPressed || a.townTipPressOwner != owner {
		a.clearTownTip()
	}
	armed := a.townTipPress.Holds()
	kind, consumed := TipControlNone, false
	if inside {
		kind, consumed = TipPanelEventAt(v, p, in.PrimaryPressed)
	}
	// A click whose press and release arrive in one frame still acts.
	id, activated := a.townTipPress.stepTip(a.controlClick, in, kind)
	if a.townTipPress.Holds() {
		a.townTipPressOwner = owner
	} else {
		a.townTipPressOwner = townTipOwner{}
	}
	switch {
	case activated && id == TipControlClose:
		a.flow.closeTip()
	case activated:
		a.flow.toggleTips()
	}
	if !in.PrimaryReleased {
		return consumed
	}
	pressed := in.PrimaryPressed && consumed
	if in.PrimaryPressed && inside {
		kind, consumed = TipPanelEventAt(v, p, false)
	}
	// A held item let go over the text drops through to the shop
	// (R2-ENGINE-5968). A Close released without its press is the room's.
	held := a.shopDragArmed && a.shopDragMoved >= itemLift
	return pressed || armed || consumed && kind != TipControlClose && !held
}

func (a *App) townPaintAllowed() bool {
	if state, ok := a.flow.town.(interface{ TownDialogueShows() uint64 }); ok {
		if state.TownDialogueShows() != 0 {
			return false
		}
	} else if _, shown := townDialogue(a.flow.town); shown {
		return false
	}
	return a.townPaintAdmission == nil || a.townPaintAdmission()
}

// SetTownPaintAdmission supplies the client paint-blocking policy. Nil admits.
func (a *App) SetTownPaintAdmission(admit func() bool) {
	a.townPaintAdmission = admit
}

func (a *App) townEntryState() (bool, uint64) {
	active := a.flow.screen == ScreenTown && atTownSquare(a.flow.town)
	var revision uint64
	if t, ok := a.flow.town.(interface{ TownSquareEntryRevision() uint64 }); ok {
		revision = t.TownSquareEntryRevision()
	}
	return active, revision
}

func (a *App) paintTownEntry(before bool, revision uint64, active bool) {
	after, next := a.townEntryState()
	if _, open := townDialogue(a.flow.town); open {
		return
	}
	if !active || !after || before && revision == next || !a.townPaintAllowed() {
		return
	}
	if t, ok := a.flow.town.(TownSquareAnimator); ok {
		t.TownSquareActive(true)
	}
	_, _ = a.composeTownRoom()
}

func (a *App) resetTownSurfacePair() {
	a.townSurfacePress.Clear()
}
