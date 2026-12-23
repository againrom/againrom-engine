package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"time"

	"againrom/pkg/render/frame"
)

// menuWindowPlacement places a window the menu hosts: its panels, its wash
// and its host, whose operations are what every surface asks. Its frame is
// missionMenuRect.
type menuWindowPlacement struct {
	menuWindowHost
	mission, town image.Rectangle
	wash          color.RGBA
}

// frame is the menu window frame s as the panel's picture draws it: without
// its shadow, which falls on the scene under the panel.
func (pl menuWindowPlacement) frame(s frameSpec) dialogFrame {
	return dialogFrame{Spec: s, Body: true}
}

// menuWindowHost is one row of where a hosted window stands, given as the
// operations a surface calls: the map held under it, the art behind it, the
// mapping between window and frame, and where its hover tip is painted.
type menuWindowHost struct {
	centred    bool
	underlay   menuUnderlay
	backdrop   menuBackdrop
	transform  menuTransform
	tipOnPanel menuTip
}

type (
	// menuUnderlay is the mission map held and drawn under the window, or none.
	menuUnderlay int
	// menuBackdrop is the menu art composed behind the window, or none.
	menuBackdrop int
	// menuTransform maps between the window and the frame, with its offset.
	menuTransform int
	// menuTip is the canvas the hover tip is painted on.
	menuTip int
)

const (
	noUnderlay menuUnderlay = iota
	mapUnderlay
)

const (
	menuArtBackdrop menuBackdrop = iota
	noBackdrop
)

const (
	wideFrameTransform menuTransform = iota
	missionViewTransform
)

const (
	tipOnFrame menuTip = iota
	tipOnWindowPanel
)

// wideFrameHost is the first game's; missionViewHost centres every hosted
// window over the held mission view.
var (
	wideFrameHost   = menuWindowHost{}
	missionViewHost = menuWindowHost{centred: true, underlay: mapUnderlay, backdrop: noBackdrop,
		transform: missionViewTransform, tipOnPanel: tipOnWindowPanel}
)

// wideFramePlacement is the first game's.
var wideFramePlacement = menuWindowPlacement{menuWindowHost: wideFrameHost,
	mission: image.Rect(gameMenuPanelLeft, gameMenuMissionTop, gameMenuPanelLeft+gameMenuPanelW, gameMenuMissionTop+gameMenuMissionH),
	town:    image.Rect(gameMenuPanelLeft, gameMenuTownTop, gameMenuPanelLeft+gameMenuPanelW, gameMenuTownTop+gameMenuTownH)}

// placement is the placement builder.
func (p GameMenuProfile) placement() menuWindowPlacement {
	pl := wideFramePlacement
	if p.NativeMissionWindows {
		pl.menuWindowHost = missionViewHost
	}
	pl.wash = p.MissionBackdrop
	return pl
}

func (pl menuWindowPlacement) placement() menuWindowPlacement { return pl }

type menuPlacer interface{ placement() menuWindowPlacement }

func placementOf(at []menuPlacer) menuWindowPlacement {
	if len(at) > 0 {
		return at[0].placement()
	}
	return wideFramePlacement
}

func (pl menuWindowPlacement) panel(s gameMenuSurface) image.Rectangle {
	h, r := gameMenuMissionH, pl.mission
	if s == gameMenuTown {
		h, r = gameMenuTownH, pl.town
	}
	if pl.centred {
		return newDialogGeometry(gameMenuPanelW, h).Body()
	}
	return r
}

// grow lengthens panel p to need; a centred panel is centred again with its
// shadow in the native canvas.
func (pl menuWindowPlacement) grow(p image.Rectangle, need int) image.Rectangle {
	p.Max.Y = p.Min.Y + need
	if pl.centred {
		box := windowFrame(p, nil).rect()
		p = p.Add(image.Pt(0, (frame.H-box.Dy())/2-box.Min.Y))
	}
	return p
}

// widen gives a centred panel whole dialog tiles of width until it is need
// wide or the next tile would leave the native canvas, and centres it again.
func (pl menuWindowPlacement) widen(p image.Rectangle, need int) image.Rectangle {
	if !pl.centred {
		return p
	}
	for p.Dx() < need && p.Dx()+dialogSnapTileW+dialogShadowBand <= frame.W {
		p.Max.X += dialogSnapTileW
	}
	box := windowFrame(p, nil).rect()
	return p.Add(image.Pt((frame.W-box.Dx())/2-box.Min.X, 0))
}

// hold runs the map's held step under a window over the mission.
func (u menuUnderlay) hold(a *App, in appInput, now time.Time) {
	if u == mapUnderlay {
		a.holdMapUnderMenu(in, now)
	}
}

// raise raises the viewer's half of the popup answer under a window over the
// mission.
func (u menuUnderlay) raise(f *flow) {
	if u == mapUnderlay {
		f.setMenuUp(true)
	}
}

// layer is a hosted window's own picture, drawn over the held map; nil when
// no map is held under it.
func (u menuUnderlay) layer(a *App) *image.RGBA {
	if u != mapUnderlay {
		return nil
	}
	pic, _ := a.composeScreen()
	return pic
}

// shows is the screen showing under a window: the map when it is held there,
// else s.
func (u menuUnderlay) shows(s Screen) Screen {
	if u == mapUnderlay {
		return ScreenMap
	}
	return s
}

// drawOver runs draw when a menu layer stands over the map: every window held
// over the mission, and the game menu's own list.
func (u menuUnderlay) drawOver(f *flow, draw func()) {
	if u == mapUnderlay || f.screen == ScreenGameMenu && f.menuList != nil {
		draw()
	}
}

// paint composes the menu art over dst; a window over the mission keeps its
// transparent backing.
func (b menuBackdrop) paint(a *App, dst *image.RGBA) {
	if b == menuArtBackdrop && a.assets != nil {
		draw.Draw(dst, dst.Bounds(), a.assets.Compose(a.sel.State()), image.Point{}, draw.Src)
	}
}

// place is the window's placement and the frame offset its window is drawn at.
func (t menuTransform) place(a *App) (frame.Placement, image.Point) {
	if t == missionViewTransform && a.flow.viewer != nil {
		v, r := a.flow.viewer, a.missionMenuRect()
		return v.place, image.Pt((v.frameW-r.Dx())/2-r.Min.X, (v.frameH-r.Dy())/2-r.Min.Y)
	}
	at, _ := newWideFrameLayout(a.wideFrameWidth(), wideFrameCentered).nativeToWide(image.Point{})
	return a.place, at
}

// toFrame maps a window point to the native frame.
func (t menuTransform) toFrame(a *App, x, y int) (image.Point, bool) {
	if t == missionViewTransform {
		place, at := t.place(a)
		p, ok := place.WindowToFrame(x, y)
		p = p.Sub(at)
		return p, ok && p.In(image.Rect(0, 0, frame.W, frame.H))
	}
	wide, ok := a.place.WindowToFrame(x, y)
	if !ok {
		return image.Point{}, false
	}
	return a.inputWideFrameLayout().wideToNative(wide)
}

// toWindow maps a native frame point to the window.
func (t menuTransform) toWindow(a *App, p image.Point) (int, int, bool) {
	if t == missionViewTransform {
		place, at := t.place(a)
		return place.FrameToWindow(p.Add(at))
	}
	wide, ok := a.inputWideFrameLayout().nativeToWide(p)
	if !ok {
		return 0, 0, false
	}
	return a.place.FrameToWindow(wide)
}

// tip maps a window point onto the canvas the hover tip is painted on: the
// wide composite, or the window's panel over the mission.
func (t menuTransform) tip(a *App, x, y int) (image.Point, bool) {
	if t == missionViewTransform {
		return t.toFrame(a, x, y)
	}
	return a.place.WindowToFrame(x, y)
}

// placedPanel is the window's panel placed into the window, the CPU frame of
// a window over the mission; nil on the wide frame or without a panel.
func (t menuTransform) placedPanel(a *App) *image.RGBA {
	if t != missionViewTransform {
		return nil
	}
	pic := a.GameMenuPanel()
	if pic == nil {
		return nil
	}
	place, at := t.place(a)
	dst := image.NewRGBA(image.Rectangle{Max: place.WindowSize()})
	for y := range dst.Bounds().Dy() {
		for x := range dst.Bounds().Dx() {
			if p, ok := place.WindowToFrame(x, y); ok {
				dst.Set(x, y, pic.At(p.X-at.X, p.Y-at.Y))
			}
		}
	}
	return dst
}

// paint paints the hover tip onto the panel picture of a window over the
// mission; on the wide frame the composite carries the tip.
func (t menuTip) paint(a *App, pic *image.RGBA) {
	if t == tipOnWindowPanel && pic != nil {
		a.paintTooltip(pic)
	}
}

// menuPlacement is the profile's over a mission, else the wide frame's; the
// profile's town root panel stands for the town root only.
func (f *flow) menuPlacement() menuWindowPlacement {
	if f == nil {
		return wideFramePlacement
	}
	pl := f.pages.menu.placement()
	if f.screen == ScreenDocuments {
		// The sheet is a window over the standing map (MENU-DOC-009, MENU-272).
		pl.menuWindowHost = missionViewHost
		return pl
	}
	if f.menuBack != ScreenMap || !f.menuWindowShown() {
		pl.menuWindowHost = wideFrameHost
	}
	if f.pages.menu.TownRootPanel != (image.Rectangle{}) && f.menuPageRow().root {
		pl.town = f.pages.menu.TownRootPanel
	}
	return pl
}

func (f *flow) menuWindowShown() bool {
	switch f.screen {
	case ScreenGameMenu:
		return true
	case ScreenSave:
		return f.saveScreen != nil && f.saveScreen.page.overMenu()
	case ScreenLoad:
		return f.loadBack == ScreenGameMenu
	case ScreenMod:
		return f.modUI.back == ScreenGameMenu
	}
	return false
}

func (f *flow) menuGeometryProfile() menuWindowPlacement { return f.menuPlacement() }

// menuWindow names a window drawn in the menu's frame; each has one panel
// rectangle, which its draw and the mission menu's rectangle both read.
type menuWindow int

const (
	windowGameMenu menuWindow = iota
	windowSave
	windowLoad
	windowMod
	windowQuest
	windowSettings
	windowDocuments
)

// windowPanel is the rectangle a page draws its window frame in: its own frame
// where it has one, else its panel.
func (p SavePage) windowPanel() image.Rectangle {
	if !p.frame.Empty() {
		return p.frame
	}
	return p.Panel
}

// shownWindow is the window the current screen and menu page show.
func (f *flow) shownWindow() menuWindow {
	switch {
	case f.screen == ScreenDocuments:
		return windowDocuments
	case f.screen == ScreenSave && f.saveScreen != nil:
		return windowSave
	case f.screen == ScreenLoad:
		return windowLoad
	case f.screen == ScreenMod:
		return windowMod
	case f.settingsShown():
		return windowSettings
	}
	return f.menuPageRow().window
}

func (f *flow) settingsShown() bool {
	_, ok := f.settingsPage()
	return ok
}

// windowPanel is the one panel rectangle of a window. A settings window is
// framed by its own dialog, so its rectangle is the dialog's.
func (f *flow) windowPanel(w menuWindow) image.Rectangle {
	switch w {
	case windowSave:
		return f.saveScreen.page.windowPanel()
	case windowLoad:
		return f.loadView().page.windowPanel()
	case windowMod:
		return modPanel
	case windowQuest:
		return f.questLayout().Panel
	case windowSettings:
		p, _ := f.settingsPage()
		return p.dialog.Rectangle
	case windowDocuments:
		return docSheetRect
	}
	return gameMenuPanelRectFor(f.menuPanelSurface(), f.menuRows(), f.menuGeometryProfile())
}

// menuWindowFrame is the frame of the window the game menu shows: a settings
// page's own dialog, else the shown window's panel.
func (f *flow) menuWindowFrame() frameSpec {
	if p, ok := f.settingsPage(); ok {
		return p.dialog.frame(f.menuArt)
	}
	return windowFrame(f.windowPanel(f.shownWindow()), f.menuArt)
}

// menuShadowPlan is the game menu window's frame shadow over the scene under
// the panel, whose frame origin stands at at scaled by scale (DLG-PANEL-035,
// R2-ENGINE-5747). It is empty when no panel picture is drawn.
func (a *App) menuShadowPlan(at image.Point, scale float64, bounds image.Rectangle) frameShadowPlan {
	f := a.flow
	if f == nil || f.screen != ScreenGameMenu || f.menuFont == nil {
		return frameShadowPlan{}
	}
	return planFrameShadows(f.menuWindowFrame(), at, scale, bounds, shadowRemap, a.dialogueBackdrop.shadowTable)
}

// menuTarget is the surface a game menu plan stands on: the window over the
// mission frame, or the wide town canvas before it is placed in the window.
type menuTarget int

const (
	menuOverMission menuTarget = iota
	menuOnWideCanvas
)

// gameMenuPlan is the game menu window over a frame: the position of its
// frame origin on the target, its scale, its frame shadow and the transform
// that places its panel; on the wide canvas also the dim under it and the
// blits that place the native panel.
type gameMenuPlan struct {
	x, y, scale float64
	shadow      frameShadowPlan
	transform   menuTransform
	dim         popupDimPlan
	dimmed      bool
	blits       wideFramePlan
}

// planGameMenu plans the game menu window on target in a surface of bounds,
// or false when no menu layer stands there. On the wide canvas the town
// stays visible under one dim and the native panel stands centred, never
// stretched.
func (a *App) planGameMenu(bounds image.Rectangle, target menuTarget) (p gameMenuPlan, ok bool) {
	placement := a.flow.menuPlacement()
	if target == menuOnWideCanvas {
		if a.flow.screen != ScreenGameMenu {
			return p, false
		}
		layout := newWideFrameLayout(bounds.Dx(), wideFrameCentered)
		at, _ := layout.nativeToWide(image.Point{})
		p.x, p.y, p.scale, p.transform = float64(at.X), float64(at.Y), 1, placement.transform
		p.dim, p.dimmed = popupDim(bounds, AuthoredNoticeBackdrop())
		p.shadow = a.menuShadowPlan(at, 1, bounds)
		p.blits = layout.plan()
		return p, true
	}
	if !a.place.Valid() {
		return p, false
	}
	placement.underlay.drawOver(a.flow, func() { ok = true })
	if !ok {
		return p, false
	}
	place, menuAt := a.missionMenuPlacement()
	ox, oy := place.Origin()
	p.scale, p.transform = place.Scale(), placement.transform
	p.x, p.y = ox+float64(menuAt.X)*p.scale, oy+float64(menuAt.Y)*p.scale
	p.shadow = a.menuShadowPlan(image.Pt(int(p.x), int(p.y)), p.scale, bounds)
	return p, true
}

// paintGameMenuOverMap runs the plan on the CPU frame: the frame shadow, then
// the window's panel. native is the mission frame at its own size: the plan
// is taken back from the window through the mission's placement.
func (a *App) paintGameMenuOverMap(out *image.RGBA, native bool) {
	p, ok := a.planGameMenu(out.Bounds(), menuOverMission)
	if !ok {
		return
	}
	var panel *image.RGBA
	if native {
		place := a.flow.viewer.place
		ox, oy := place.Origin()
		s := place.Scale()
		p.x, p.y, p.scale = (p.x-ox)/s, (p.y-oy)/s, p.scale/s
		p.shadow = a.menuShadowPlan(image.Pt(int(math.Round(p.x)), int(math.Round(p.y))), p.scale, out.Bounds())
	} else {
		panel = p.transform.placedPanel(a)
	}
	if panel == nil {
		pic := a.GameMenuPanel()
		if pic == nil {
			return
		}
		panel = image.NewRGBA(out.Bounds())
		referenceNearest(panel, pic, p.scale, p.x, p.y)
	}
	p.shadow.paint(out, nil)
	draw.Draw(out, out.Bounds(), panel, image.Point{}, draw.Over)
}

func (a *App) missionMenuRect() image.Rectangle {
	f := a.flow
	w := f.shownWindow()
	if w == windowSettings || w == windowDocuments {
		return f.windowPanel(w)
	}
	return windowFrame(f.windowPanel(w), f.menuArt).rect()
}

func (a *App) missionMenuPlacement() (frame.Placement, image.Point) {
	return a.flow.menuPlacement().transform.place(a)
}
