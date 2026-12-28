package ui

import (
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
)

// townLayer is a step of the town frame, the frame of every screen that is
// not the mission: a town room, the world map, the game menu over them. App.Draw
// runs the window steps, headlessFrame the CPU steps.
type townLayer = frameLayer[*App, *townWindowPass, *townCPUPass]

// townLayers is the town frame in paint order: the room's own picture with
// its children (TOWN-618: own content, then children in list order), the
// native frame widened, the detached dialogue, the game menu with its dim and
// shadow, the hover tooltip, the canvas placed in the window, the pointer.
var townLayers = []townLayer{
	{name: "room", window: (*App).layerTownRoom, cpu: (*App).cpuTownRoom},
	{name: "widen", window: (*App).layerTownWiden, cpu: (*App).cpuTownWiden},
	{name: "dialogue", window: (*App).layerTownDialogue, cpu: (*App).cpuTownDialogue},
	{name: "game menu", window: (*App).layerTownGameMenu, cpu: (*App).cpuTownGameMenu},
	{name: "tooltip", window: (*App).layerTownTooltip, cpu: (*App).cpuTownTooltip},
	{name: "canvas to window", placed: true, window: (*App).layerTownToWindow,
		cpuSkips: "the placement in the window, which headlessWindowFrame runs on every native frame, and the smoothed glyphs"},
	{name: "pointer", placed: true, window: (*App).layerTownPointer, cpuSkips: "the pointer"},
}

// townWindowPass is what the town frame's window steps pass on: the wide
// canvas once the native frame is widened.
type townWindowPass struct {
	present *ebiten.Image
}

// townCPUPass is what the town frame's CPU steps pass on: the native frame,
// the dialogue kept out of it, the wide frame and the note naming what the
// frame leaves out.
type townCPUPass struct {
	native, dialogue, wide *image.RGBA
	note                   string
}

func (a *App) layerTownRoom(_ *ebiten.Image, _ *townWindowPass) {
	if canvas := a.canvas; ensureLayerImage(&a.canvas, image.Pt(frame.W, frame.H)) != canvas {
		a.canvasLog.stale = true
	}
	a.canvasLog.begin(a.canvas.Bounds())
	a.wideDialogue = nil
	if a.textSmoothingEnabled {
		// OWNER DECISION METHOD C (DIV-1385): every glyph this switch, the
		// dialogue overlay and the tooltip below place is captured here, in
		// present's own 640x480 coordinate space (prepareWideCanvas's base
		// layout is always that exact identity mapping — wideframe.go), and
		// still rasterised. settleTextFrame then keeps only the glyphs that
		// survived into present and erases their raster before the
		// sharp-bilinear blit, so the smoothed overlay repaints exactly the
		// visible text: a tooltip or dialogue pasted over a glyph hides it.
		text.ResetCapture()
		text.SetCapture(false)
	}
	if h, ok := screenHandlers[a.flow.screen]; ok && h.Draw != nil {
		h.Draw(a)
	}
	a.canvasLog.end()
}

func (a *App) cpuTownRoom(f *townCPUPass) (err error) {
	if detached, ok := a.detachedTownDialogue(); ok {
		// A wide town separates its native room columns. Compose that room
		// without the modal so the modal can remain one centred rectangle after
		// widening, matching Draw's GPU order.
		f.native, err = a.composeTownRoom()
		f.dialogue = detached
	} else {
		f.native, err = a.composeScreen()
	}
	if err != nil {
		return fmt.Errorf("headless frame: %s screen: %w", a.Screen(), err)
	}
	return nil
}

func (a *App) layerTownWiden(_ *ebiten.Image, f *townWindowPass) {
	f.present = a.prepareWideCanvas(a.baseWideFrameLayout())
}

// cpuTownWiden: the same segment layout the windowed GPU blit consumes widens
// this CPU witness. cmd/screenshot therefore sees the actual logical width
// selected by Layout, including an anchored town column or centred native
// surface.
func (a *App) cpuTownWiden(f *townCPUPass) error {
	f.wide = a.widenNativeFrame(f.native)
	return nil
}

func (a *App) layerTownDialogue(_ *ebiten.Image, f *townWindowPass) {
	if a.wideDialogue == nil {
		return
	}
	calls, span := text.Stream(), a.wideDialogueCalls
	placed := planDetachedDialogue(f.present.Bounds(), a.wideDialogue, a.dialogueBackdrop.policy)
	target := windowDialogueTarget{dst: f.present, log: &a.presentLog, under: calls[:span[0]], room: calls[span[1]:]}
	planTownDialogueOverlay(a.flow.town, placed).run(target, &a.dialogueBackdrop)
}

func (a *App) cpuTownDialogue(f *townCPUPass) error {
	if f.dialogue != nil {
		placed := planDetachedDialogue(f.wide.Bounds(), f.dialogue, a.dialogueBackdrop.policy)
		planTownDialogueOverlay(a.flow.town, placed).run(rgbaDialogueTarget{dst: f.wide}, &a.dialogueBackdrop)
	}
	return nil
}

// townDialogueOverlay is the open town dialogue over a room: the backdrop,
// the room glyphs it recolours, the frame shadow, then the placed picture.
// run is that order for the native frame, the headless wide frame and the
// window's wide frame; a target runs each step on its own surface.
type townDialogueOverlay struct {
	placed detachedDialoguePlan
	shows  uint64
	art    *DialogFrame
	body   image.Rectangle
}

// townDialogueTarget is the surface a townDialogueOverlay paints.
type townDialogueTarget interface {
	bounds() image.Rectangle
	roomCalls() []text.DrawCall
	backdrop(s *dialogueBackdropState, shows uint64)
	frameShadows(s *dialogueBackdropState, art *DialogFrame, body image.Rectangle, at image.Point)
	picture(p detachedDialoguePlan)
}

func planTownDialogueOverlay(t TownScreen, placed detachedDialoguePlan) townDialogueOverlay {
	art, body := townDialogueFrame(t)
	return townDialogueOverlay{placed: placed, shows: townDialogueShows(t), art: art, body: body}
}

func (o townDialogueOverlay) run(dst townDialogueTarget, s *dialogueBackdropState) {
	dst.backdrop(s, o.shows)
	remap := s.plan(dst.bounds(), o.shows)
	remapCaptured(dst.roomCalls(), remap.rect, remap.table, remap.shows)
	dst.frameShadows(s, o.art, o.body, o.placed.at)
	dst.picture(o.placed)
}

// rgbaDialogueTarget is a CPU picture; room are the glyphs captured on it.
type rgbaDialogueTarget struct {
	dst  *image.RGBA
	room []text.DrawCall
}

func (t rgbaDialogueTarget) bounds() image.Rectangle    { return t.dst.Bounds() }
func (t rgbaDialogueTarget) roomCalls() []text.DrawCall { return t.room }
func (t rgbaDialogueTarget) backdrop(s *dialogueBackdropState, shows uint64) {
	s.apply(t.dst, shows)
}
func (t rgbaDialogueTarget) frameShadows(s *dialogueBackdropState, art *DialogFrame, body image.Rectangle, at image.Point) {
	s.applyFrameShadows(t.dst, art, body, at, t.room)
}
func (t rgbaDialogueTarget) picture(p detachedDialoguePlan) { p.paint(t.dst) }

// windowDialogueTarget is the window's wide canvas: under are the glyphs
// captured before the dialogue, room those of the room composed after it.
type windowDialogueTarget struct {
	dst         *ebiten.Image
	log         *pixelLog
	under, room []text.DrawCall
}

func (t windowDialogueTarget) bounds() image.Rectangle    { return t.dst.Bounds() }
func (t windowDialogueTarget) roomCalls() []text.DrawCall { return t.room }
func (t windowDialogueTarget) backdrop(s *dialogueBackdropState, shows uint64) {
	s.drawWithCalls(t.dst, t.log, shows, t.under)
}
func (t windowDialogueTarget) frameShadows(s *dialogueBackdropState, art *DialogFrame, body image.Rectangle, at image.Point) {
	s.drawFrameShadows(t.dst, t.log, art, body, at, 1, t.under)
	if mask := s.shadowMask; mask != nil && art.valid() {
		remapCapturedMask(t.room, mask.Rect, s.shadowTable(), mask, mask.Rect.Min, true)
	}
}
func (t windowDialogueTarget) picture(p detachedDialoguePlan) { p.draw(t.dst, t.log) }

// layerTownGameMenu runs the game menu plan on the wide canvas: the dim, the
// frame shadow, then the native panel and its message line.
func (a *App) layerTownGameMenu(_ *ebiten.Image, f *townWindowPass) {
	p, ok := a.planGameMenu(f.present.Bounds(), menuOnWideCanvas)
	if !ok {
		return
	}
	if p.dimmed {
		paintPopupDim(f.present, &a.presentLog, p.dim)
	}
	a.dialogueBackdrop.drawShadowPlan(f.present, &a.presentLog, p.shadow, text.Stream())
	a.composeMenuCanvas(menuCompose{message: (*App).wideMenuMessageShown})
	blitNativeIntoWide(f.present, a.menuCanvas, p.blits)
	logNativeIntoWide(&a.presentLog, &a.menuLog, p.blits)
}

// cpuTownGameMenu runs the same plan on the CPU wide frame with the menu's
// panel picture.
func (a *App) cpuTownGameMenu(f *townCPUPass) error {
	p, ok := a.planGameMenu(f.wide.Bounds(), menuOnWideCanvas)
	if !ok {
		return nil
	}
	panel := a.GameMenuPanel()
	if panel == nil {
		f.note = "the in-game menu's dim and panel are not in this frame: paintGameMenu draws with ebiten's vector package, no CPU composite"
		return nil
	}
	if p.dimmed {
		paintPopupDimRGBA(f.wide, p.dim)
	}
	p.shadow.paint(f.wide, nil)
	p.blits.paint(f.wide, panel, pictureOver)
	return nil
}

func (a *App) layerTownTooltip(_ *ebiten.Image, f *townWindowPass) {
	a.drawTooltip(f.present)
}

func (a *App) cpuTownTooltip(f *townCPUPass) error {
	a.paintTooltip(f.wide)
	return nil
}

func (a *App) layerTownToWindow(screen *ebiten.Image, f *townWindowPass) {
	present := f.present
	a.presentLog.end()
	var capturedText []text.DrawCall
	if a.textSmoothingEnabled {
		text.StopCapture()
		capturedText = append(capturedText, text.Stream()...)
	}
	a.textLayers = append(a.textLayers[:0], textLayer{calls: capturedText, bounds: present.Bounds(), log: &a.presentLog})
	if a.place.Valid() {
		ox, oy := a.place.Origin()
		var op ebiten.DrawImageOptions
		op.GeoM.Scale(a.place.Scale(), a.place.Scale())
		op.GeoM.Translate(ox, oy)
		op.Filter = ebiten.FilterNearest
		// The final blit of the native composite to the window, through the
		// owner's FrameSmoothing scaler. See drawFinalFrame.
		a.textCaptured = text.Glyphs(capturedText)
		present, capturedText = settleText(present, &a.presentLog, capturedText, &a.textEraser,
			&a.settledBuf, &a.settledTex, &a.textSettleFallbacks)
		a.textKept = len(capturedText)
		drawFinalFrame(screen, present, &op, &townCompositeSharpBuf, a.frameFilter())
		if h, x, y := a.townModPicture(); h != nil {
			if h.fresh {
				uploadLayerImage(&h.img, h.pic)
				h.fresh = false
			}
			var button ebiten.DrawImageOptions
			button.GeoM.Scale(a.place.Scale(), a.place.Scale())
			button.GeoM.Translate(x, y)
			screen.DrawImage(h.img, &button)
		}
		if len(capturedText) > 0 {
			a.textOverlay.draw(screen, capturedText, a.place.Scale(), ox, oy)
		}
	}
}

func (a *App) layerTownPointer(screen *ebiten.Image, _ *townWindowPass) {
	a.drawCursor(screen)
}
