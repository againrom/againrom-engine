package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"againrom/pkg/render/frame"
)

// This file is the scenario vocabulary's POINTER half (1005 round 2, seventh
// pass): the three primitive edges a mouse gesture is made of, and the hit-test
// oracles that turn a named surface into the window pixel one of those edges is
// sent at.
//
// IT INVENTS NO GEOMETRY. Every oracle below finds its pixel by asking the
// production hit test the running game asks — dollFigureSlotAt for a doll slot,
// inventoryPackCellAt for a pack cell, shopGridControlAt for a shop surface,
// inventoryCaptures for "off every inventory box" — in headlessMenuButton's own
// shape, one function up in headless.go: scan, ask, take the answer. A mask that
// moved is therefore still found, and a surface the production build no longer
// answers for is an error rather than a press landing on the background.
//
// THE THREE EDGES ARE SEPARATE STEPS rather than one drag call, because the
// gesture this story is about is decided by what happens BETWEEN them:
// v.dragMoved accumulates over every frame the button is down (dragIntent,
// viewer.go), and itemLift is what tells a tap from a drag. A scenario that could
// only say "drag" could not express a press that never moved, which is half the
// behaviour under test.

// frameToWindow finds the window pixel naming the exact mission-frame point.
// A point that the placement cannot represent is an error.
func (v *Viewer) frameToWindow(p image.Point, what string) (int, int, error) {
	wx, wy, ok := v.place.FrameToWindow(p)
	if !ok {
		return 0, 0, fmt.Errorf("%s: frame pixel (%d,%d) has no window pixel at this placement", what, p.X, p.Y)
	}
	return wx, wy, nil
}

// headlessControlPoint finds the clickable pixel nearest the control's centre.
// The inverse mapping is the pointer dispatch's; missing centre pixels are skipped.
func headlessControlPoint(r image.Rectangle, window image.Point, toWindow func(image.Point) (int, int, bool), toFrame func(int, int) (image.Point, bool), what string) (int, int, error) {
	centre := r.Min.Add(r.Max).Div(2)
	if !r.Empty() {
		if x, y, ok := toWindow(centre); ok && image.Pt(x, y).In(image.Rectangle{Max: window}) {
			if p, hit := toFrame(x, y); hit && p == centre {
				return x, y, nil
			}
		}
		best, distance := image.Point{}, -1
		for y := 0; y < window.Y; y++ {
			for x := 0; x < window.X; x++ {
				p, ok := toFrame(x, y)
				if !ok || !p.In(r) {
					continue
				}
				dx, dy := p.X-centre.X, p.Y-centre.Y
				d := dx*dx + dy*dy
				if distance < 0 || d < distance {
					best, distance = image.Pt(x, y), d
				}
			}
		}
		if distance >= 0 {
			return best.X, best.Y, nil
		}
	}
	return 0, 0, fmt.Errorf("%s: no window pixel inside %v", what, r)
}

var HeadlessPointerActions = []string{
	"hover", "press", "move", "release", "right-press", "right-move", "right-release",
	"middle-press", "middle-move", "middle-release", "wheel-up", "wheel-down",
}

func ParseHeadlessPointerAction(action string) (edge string, shifted, ctrled bool, err error) {
	edge, shifted = strings.CutPrefix(action, "shift-")
	edge, ctrled = strings.CutPrefix(edge, "ctrl-")
	if !slices.Contains(HeadlessPointerActions, edge) {
		return "", false, false, fmt.Errorf("headless pointer: unknown action %q; use %s, each with an optional shift- prefix and then an optional ctrl- prefix", action, strings.Join(HeadlessPointerActions[:len(HeadlessPointerActions)-1], ", ")+" or "+HeadlessPointerActions[len(HeadlessPointerActions)-1])
	}
	return edge, shifted, ctrled, nil
}

// HeadlessPointer dispatches one pointer edge at one window pixel through
// App.step, the same dispatch a windowed session's Update produces.
//
// action is `press`, `move` or `release` for the primary button and
// `right-press`, `right-move` or `right-release` for the secondary and
// `middle-press`, `middle-move` or `middle-release` for the middle. A press and
// a move both carry that button's Down flag on the viewer half, so the viewer's
// own drag accumulator sees a held button; a release carries neither, which is
// what ends the gesture. Dispatch uses App's shared headless clock.
//
// A `shift-` prefix sends the same edge with either Shift key held on that
// frame: readAppInput's ShiftHeld and readInput's Shift, the key's two reads.
//
// A `ctrl-` prefix, after any `shift-`, holds Ctrl on the map's read only.
//
// `wheel-up` and `wheel-down` send one wheel notch away from and toward the
// user at that pixel, on the picker's read and the map's read alike.
func (a *App) HeadlessPointer(action string, x, y int) error {
	if a == nil || a.flow == nil {
		return fmt.Errorf("headless pointer: nil application")
	}
	in := appInput{CursorX: x, CursorY: y, Viewer: Input{CursorX: x, CursorY: y}, Unfocused: a.headlessUnfocused}
	edge, shifted, ctrled, err := ParseHeadlessPointerAction(action)
	if err != nil {
		return err
	}
	in.ShiftHeld, in.Viewer.Shift = shifted, shifted
	// A `ctrl-` prefix holds Ctrl on the map's read, the cursor cascade's Ctrl.
	in.Viewer.Ctrl = ctrled
	switch edge {
	case "hover":
		// A pointer update with neither button held, through the live map door.
	case "press":
		in.PrimaryPressed = true
		in.Viewer.PrimaryDown = true
	case "move":
		in.Viewer.PrimaryDown = true
	case "release":
		in.PrimaryReleased = true
	case "right-press":
		in.SecondaryPressed = true
		in.Viewer.SecondaryDown = true
	case "right-move":
		in.Viewer.SecondaryDown = true
	case "right-release":
		in.SecondaryReleased = true
	case "middle-press", "middle-move":
		in.Viewer.MiddleDown = true
	case "middle-release":
	case "wheel-up":
		in.WheelY, in.Viewer.WheelY = 1, 1
	case "wheel-down":
		in.WheelY, in.Viewer.WheelY = -1, -1
	}
	a.headlessPointer, a.hasHeadlessPointer = image.Pt(x, y), true
	if a.step(in, a.headlessAt()) {
		return fmt.Errorf("headless pointer %s requested application exit", action)
	}
	return nil
}

// HeadlessDollSlotPoint is a window pixel the map screen's own doll figure
// answers for equipment slot (1..12), or an error naming what the doll is
// showing instead.
//
// THE PIXEL IS THE MIDDLE ONE OF THE SLOT'S OWN RUN, in raster order, rather
// than the first: a layer's first pixel is on its boundary, where a one-pixel
// error in either direction lands on the neighbouring layer, and the middle of
// the run is the furthest a cheap choice gets from both edges.
func (a *App) HeadlessDollSlotPoint(slot int) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	if slot < 1 || slot > PanelWornSlots {
		return 0, 0, fmt.Errorf("headless doll slot %d: the doll has slots 1 to %d", slot, PanelWornSlots)
	}
	box, ok := v.dollBox()
	if !ok {
		// THE REFUSAL NAMES WHICH GATE CLOSED, because the box has two and a
		// scenario author cannot see either of them: the display switch and the
		// selection the doll is drawn for.
		_, subject := v.dollSubject()
		return 0, 0, fmt.Errorf("headless doll slot %d: this frame draws no doll box "+
			"(switch on: %v, subject: %v, frame %dx%d, selected: %d of %d entities)",
			slot, v.hudShown(hudPanelDoll), subject, v.frameW, v.frameH,
			len(presentSelected(v.sel, v.entities)), len(v.entities))
	}
	var hits []image.Point
	doll := v.dollHover()
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if got, ok := dollSlotAt(doll, image.Pt(x, y)); ok && got == slot-1 {
				hits = append(hits, image.Pt(x, y))
			}
		}
	}
	if len(hits) == 0 {
		return 0, 0, fmt.Errorf("headless doll slot %d: the figure's mask answers no pixel for it", slot)
	}
	p := hits[len(hits)/2]
	return v.frameToWindow(p, "headless doll slot")
}

// HeadlessPackCellPoint is a window pixel the map screen's own pack bar answers
// for visible cell index cell (0-based, the bar's own left-to-right order under
// the current scroll).
func (a *App) HeadlessPackCellPoint(cell int) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	bar, ok := v.packBarArea()
	if !ok {
		return 0, 0, fmt.Errorf("headless pack cell %d: this frame draws no pack bar", cell)
	}
	var hits []image.Point
	for y := bar.Min.Y; y < bar.Max.Y; y++ {
		for x := bar.Min.X; x < bar.Max.X; x++ {
			if got, ok := v.inventoryPackCellAt(x, y); ok && got == cell {
				hits = append(hits, image.Pt(x, y))
			}
		}
	}
	if len(hits) == 0 {
		return 0, 0, fmt.Errorf("headless pack cell %d: the bar answers no pixel for it", cell)
	}
	p := hits[len(hits)/2]
	return v.frameToWindow(p, "headless pack cell")
}

// HeadlessWornBoxFixture extends a headless frame to include the latent worn
// grid. Windowed layout always keeps the shipped mission-frame height.
func (a *App) HeadlessWornBoxFixture() error {
	v, err := a.headlessViewer()
	if err != nil {
		return err
	}
	height := MissionFrameH + wornBoxSize().Y
	a.Layout(MissionFrameW, height)
	v.frameW, v.frameH = MissionFrameW, height
	v.place = frame.Fit(v.frameW, v.frameH, a.winW, a.winH)
	v.syncMapViewport()
	return nil
}

// HeadlessWornCellPoint returns a window pixel in a visible worn-box cell.
func (a *App) HeadlessWornCellPoint(cell int) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	cells := v.wornHover().Cells
	if cell < 0 || cell >= len(cells) || cells[cell].Empty() {
		return 0, 0, fmt.Errorf("headless worn cell %d: no visible cell", cell)
	}
	return headlessControlPoint(cells[cell], v.place.WindowSize(), v.place.FrameToWindow, v.place.WindowToFrame, "headless worn cell")
}

// HeadlessDollBoxPoint is a window pixel inside the doll BOX but not on any
// slot of the figure — the destination a pack-origin drag is released on
// (command.go's own `onPane && p.In(box)` arm), which is the pane's whole
// rectangle in figure and in statistics mode alike.
func (a *App) HeadlessDollBoxPoint() (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	box, ok := v.heldItemBox()
	if !ok {
		return 0, 0, fmt.Errorf("headless doll box: this frame draws none")
	}
	return headlessControlPoint(box, v.place.WindowSize(), v.place.FrameToWindow, v.place.WindowToFrame, "headless doll box")
}

// HeadlessGroundPoint is a window pixel the map screen owns outright: inside
// no inventory box and no other HUD surface — groundSurfaceCaptures' own
// single question (inventory.go), which is the release `ITEM-DROP-008`'s
// ground drop is judged by (command.go's own two ground-drop arms).
//
// groundSurfaceCaptures, NOT its own three named disjuncts (round-2
// adversarial review, tenth pass): this scan used to ask inventoryCaptures,
// hudToggleCaptures and spellbookCaptures by name and left out
// minimapCaptures and panelCaptures, so a scenario asking for ground COULD
// have landed inside the minimap or the unit panel — the same two surfaces
// production's own ground-drop gate was missing until this pass. Reading the
// one shared function keeps the two in step: a fourth HUD surface added to
// groundSurfaceCaptures widens this scan for free, rather than needing its
// own name added here again.
//
// The scan excludes the window's edge-scroll bands. A generic ground gesture
// must not pan the camera after release and hide the next actor to inspect.
// A cell argument requests a press on that cell through the hover and tip gates.
func (a *App) HeadlessGroundPoint(cells ...image.Point) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	step := 4
	if len(cells) != 0 {
		step = 1
	}
	xMin, xMax := step, v.cam.ViewW
	if len(cells) != 0 {
		x0, _ := v.cellScreenCorner(cells[0].X, cells[0].Y)
		x1, _ := v.cellScreenCorner(cells[0].X+1, cells[0].Y)
		xMin = max(step, int(math.Floor(min(x0, x1)))-1)
		xMax = min(xMax, int(math.Ceil(max(x0, x1)))+1)
	}
	for y := step; y < v.cam.ViewH; y += step {
		for x := xMin; x < xMax; x += step {
			if v.groundSurfaceCaptures(x, y) {
				continue
			}
			if len(cells) != 0 {
				col, row, inside := v.groundCellAt(float64(x), float64(y))
				if !inside || image.Pt(col, row) != cells[0] {
					continue
				}
			}
			wx, wy, err := v.frameToWindow(image.Pt(x, y), "headless ground point")
			if err != nil {
				// This frame pixel has no window pixel of its own, which
				// happens only below 1:1. Another one further along may.
				continue
			}
			win := v.place.WindowSize()
			left, right, top, bottom := missionEdgeBands(wx, wy, win.X, win.Y, v.edgeMargin())
			if left || right || top || bottom {
				continue
			}
			if len(cells) != 0 {
				fx, fy := v.windowToFrame(wx, wy)
				col, row, inside := v.groundCellAt(float64(fx), float64(fy))
				if !inside || image.Pt(col, row) != cells[0] || !v.gameAreaAt(fx, fy) {
					continue
				}
				if _, hit := v.hoverAt(fx, fy); hit {
					continue
				}
				if _, armed := v.armedMissionCursorAt(fx, fy); !armed {
					if c := v.gestureCursorAt(fx, fy); c != "move" && c != "pickup" {
						continue
					}
				}
				if _, blocked := TipPanelEventAt(v.MissionTip(), image.Pt(fx, fy), false); blocked {
					continue
				}
				if _, blocked := TipPanelEventAt(v.MissionTip(), image.Pt(fx, fy), true); blocked {
					continue
				}
			}
			return wx, wy, nil
		}
	}
	return 0, 0, fmt.Errorf("headless ground point: no ground pixel outside HUD and edge-scroll bands")
}

// HeadlessDropCell is the world cell a release at a window pixel resolves to,
// through the same dropCellAt the ground drop itself reads.
func (a *App) HeadlessDropCell(x, y int) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	fx, fy := v.windowToFrame(x, y)
	dx, dy := v.dropCellAt(fx, fy)
	return int(dx), int(dy), nil
}

// HeadlessSpellPoint locates a visible spellbook entry. It does not select it;
// callers send the ordinary pointer press/release through App afterwards.
func (a *App) HeadlessSpellPoint(spell uint32) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	bar, cols, shown := v.spellbookBar()
	if shown {
		cells := bookCellRects(bar, cols)
		for i, entry := range v.spellbook {
			if entry.ID == spell && i < len(cells) {
				return headlessControlPoint(cells[i], v.place.WindowSize(), v.place.FrameToWindow, v.place.WindowToFrame, "headless spell point")
			}
		}
	}
	return 0, 0, fmt.Errorf("headless spell point: spell %d is not visible", spell)
}

// HeadlessSpellAutocast reports whether the viewer's book entry for spell is
// marked with the autocast frame on the frame about to be drawn.
func (a *App) HeadlessSpellAutocast(spell uint32) (bool, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return false, err
	}
	for _, entry := range v.spellbook {
		if entry.ID == spell {
			return entry.Autocast, nil
		}
	}
	return false, fmt.Errorf("headless spell autocast: spell %d is not in the book", spell)
}

// HeadlessShopPoint is a window pixel the OPEN SHOP ROOM answers for one of its
// four drag surfaces: `doll` slot 1..12, `shelf` cell, `pack` cell or `table`
// place, each index 0-based except the doll's, which is the equipment slot's own
// 1..12 numbering. It also answers for the member picker's own two buttons,
// `picker_prev` and `picker_next`, which are not drag surfaces at all: they are
// ordinary controls, so a press and release on one is a click. `shelf_pick`
// and `button` address the ordinary selector and footer. `doll_box` names
// no slot — the doll's own drawn area, for a release the mask-driven
// scan below cannot answer because no slot is marked at the point chosen.
//
// It asks shopGridControlAt, the production hit test app.go's own press arm
// asks, over the shop's own frame rectangle, and converts the answer back into
// window pixels through the same placement the press will be resolved by. The
// picker's two buttons come from ShopControlAt, which is the hit test the
// release arm asks for a control that is not a grid cell. `doll_box` asks
// neither: it is the shared character figure's own middle, unconditionally.
// An open tip panel takes the clicks over it, so a pixel beside it goes first.
func (a *App) HeadlessShopPoint(kind string, index int) (int, int, error) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenTown {
		return 0, 0, fmt.Errorf("headless shop point: the town screen is not showing")
	}
	view, inShop := townShopScreen(a.flow.town)
	if !inShop {
		return 0, 0, fmt.Errorf("headless shop point: no shop room is open")
	}
	if kind == "doll_box" {
		// The pane figure's middle, no particular slot and no mask consulted:
		// the destination of a drag whose release names no marked slot, which
		// the mask-driven scan below can never answer for.
		figure := shopDollArea(view)
		return headlessControlPoint(figure, image.Pt(a.winW, a.winH), a.nativeFrameToWindow, a.windowToNativeFrame, "headless shop doll box")
	}
	want := ShopControl{Index: index}
	grid := true
	dollSlot := -1
	switch kind {
	case "doll":
		if index < 1 || index > 12 {
			return 0, 0, fmt.Errorf("headless shop doll slot %d: the doll has slots 1 to 12", index)
		}
		want = ShopControl{Kind: ShopControlDoll, Index: index - 1}
		dollSlot = index - 1
	case "shelf":
		want.Kind = ShopControlShelfCell
	case "pack":
		want.Kind = ShopControlPackCell
	case "table":
		want.Kind = ShopControlTableCell
	case "picker_prev":
		want, grid = ShopControl{Kind: ShopControlPickerPrev}, false
	case "picker_next":
		want, grid = ShopControl{Kind: ShopControlPickerNext}, false
	case "shelf_pick":
		want, grid = ShopControl{Kind: ShopControlShelfPick, Index: index}, false
	case "button":
		want, grid = ShopControl{Kind: ShopControlButton, Index: index}, false
	case "merchant":
		want, grid = ShopControl{Kind: ShopControlMerchant}, false
	default:
		return 0, 0, fmt.Errorf("headless shop point: unknown surface %q; doll, doll_box, shelf, "+
			"pack, table, picker_prev, picker_next, shelf_pick, button and merchant are supported", kind)
	}
	region := shopWantRegion(view, want)
	hits := shopHitPixels(view, want, grid, dollSlot, region)
	if len(hits) == 0 {
		return 0, 0, fmt.Errorf("headless shop point: the open room answers no pixel for %s %d", kind, index)
	}
	p := hits[len(hits)/2]
	wx, wy, ok := a.nativeFrameToWindow(p)
	if !ok {
		return 0, 0, fmt.Errorf("headless shop point: %s %d stands outside the placed frame", kind, index)
	}
	return wx, wy, nil
}

func shopWantRegion(view ShopScreenView, want ShopControl) image.Rectangle {
	l, pane := view.layout(), shopCharacterView(view).paneRect()
	frame := image.Rect(0, 0, shopScreenW, shopScreenH)
	region := frame
	switch want.Kind {
	case ShopControlDoll:
		region = frame.Intersect(shopDollArea(view))
	case ShopControlShelfCell:
		region = frame.Intersect(l.ShelfCellRect(want.Index))
	case ShopControlPackCell:
		region = frame.Intersect(l.PackCellRect(want.Index))
	case ShopControlTableCell:
		region = frame.Intersect(l.TableCellRect(want.Index))
	case ShopControlPickerPrev:
		region = frame.Intersect(CharacterPaneCornerRect(pane, CharacterPanePrev))
	case ShopControlPickerNext:
		region = frame.Intersect(CharacterPaneCornerRect(pane, CharacterPaneNext))
	case ShopControlMerchant:
		region = frame.Intersect(l.Merchant)
	case ShopControlButton:
		region = image.Rectangle{}
		if want.Index >= 0 && want.Index < len(l.Button) {
			region = frame.Intersect(l.Button[want.Index])
		}
	case ShopControlShelfPick:
		region = image.Rectangle{}
		if want.Index >= 0 && want.Index < len(l.ShelfPick) {
			region = frame.Intersect(l.ShelfPick[want.Index])
		}
	}
	return region
}

func shopHitPixels(view ShopScreenView, want ShopControl, grid bool, dollSlot int, region image.Rectangle) []image.Point {
	var hits, covered []image.Point
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			p := image.Pt(x, y)
			var got ShopControl
			var ok bool
			switch {
			case dollSlot >= 0:
				// The doll surface is asked of OrdinaryDollMask, never the
				// possibly suppressed SlotMask, as shopReleaseIsOrigin does: a
				// drag armed on the same slot has cleared it in SlotMask.
				n, hit := dollSlotAt(shopDollHover(view, view.OrdinaryDollMask), p)
				got, ok = ShopControl{Kind: ShopControlDoll, Index: n}, hit
			case grid:
				got, ok = shopGridControlAt(view, p)
			default:
				got, ok = shopScreenControlAt(view, p)
			}
			if !ok || got != want {
				continue
			}
			_, pressed := TipPanelEventAt(view.TipPanel, p, true)
			if _, released := TipPanelEventAt(view.TipPanel, p, false); pressed || released {
				covered = append(covered, p)
			} else {
				hits = append(hits, p)
			}
		}
	}
	if len(hits) == 0 {
		return covered
	}
	return hits
}

// HeadlessShopIdlePoint is a window pixel inside the shop frame that names no
// grid surface at all — the release a drag ends on when it lands on nothing,
// and the point a move step passes through without arming anything.
func (a *App) HeadlessShopIdlePoint() (int, int, error) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenTown {
		return 0, 0, fmt.Errorf("headless shop idle point: the town screen is not showing")
	}
	view, inShop := townShopScreen(a.flow.town)
	if !inShop {
		return 0, 0, fmt.Errorf("headless shop idle point: no shop room is open")
	}
	for y := 0; y < shopScreenH; y += 2 {
		for x := 0; x < shopScreenW; x += 2 {
			p := image.Pt(x, y)
			if _, ok := shopGridControlAt(view, p); ok {
				continue
			}
			if _, ok := shopScreenControlAt(view, p); ok {
				continue
			}
			if wx, wy, ok := a.nativeFrameToWindow(p); ok {
				return wx, wy, nil
			}
		}
	}
	return 0, 0, fmt.Errorf("headless shop idle point: every pixel of the room names a control")
}

func (a *App) headlessViewer() (*Viewer, error) {
	if a == nil || a.flow == nil || a.flow.viewer == nil {
		return nil, fmt.Errorf("headless pointer: no map screen is open")
	}
	if a.flow.screen != ScreenMap {
		return nil, fmt.Errorf("headless pointer: screen is %s, not the map", a.flow.screen)
	}
	return a.flow.viewer, nil
}

// headlessWorldMap is the open world map screen's own presentation snapshot,
// the same one WorldMapClick and WorldMapHover are dispatched against
// (stepTownAt, app.go). An error names why there is none: the town screen is
// not showing, or it is showing something other than the world map.
func (a *App) headlessWorldMap() (WorldMapView, error) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenTown {
		return WorldMapView{}, fmt.Errorf("headless world map point: the town screen is not showing")
	}
	world, onMap := townWorldMapScreen(a.flow.town)
	if !onMap {
		return WorldMapView{}, fmt.Errorf("headless world map point: the world map is not open")
	}
	return world.WorldMapView(), nil
}

// HeadlessWorldMapMissionPoint is a window pixel the world map screen's own
// scroll cards answer for mission number number, the surface WorldMapClick
// reads to select a mission and start travel to it (`TOWN-118`). Only a
// mission on the CURRENT card page can be reached, exactly as a real cursor
// is limited by WorldMapCardAt itself; a mission that exists but sits on
// another page is refused rather than silently resolved against the wrong
// card.
func (a *App) HeadlessWorldMapMissionPoint(number int) (int, int, error) {
	view, err := a.headlessWorldMap()
	if err != nil {
		return 0, 0, err
	}
	for i, m := range view.Missions {
		if m.Number != number {
			continue
		}
		if i < view.CardBase || i >= view.CardBase+worldMapCardPage {
			return 0, 0, fmt.Errorf("headless world map mission %d: not on the current card page (base %d)",
				number, view.CardBase)
		}
		r := WorldMapCardRect(i - view.CardBase)
		return headlessControlPoint(r, image.Pt(a.winW, a.winH), a.nativeFrameToWindow, a.windowToNativeFrame, fmt.Sprintf("headless world map mission %d", number))
	}
	return 0, 0, fmt.Errorf("headless world map mission %d: no such mission is offered", number)
}

// HeadlessWorldMapTownPoint is a window pixel the world map screen's own
// separate return-to-town card answers for — WorldMapCardAt's slot -1.
func (a *App) HeadlessWorldMapTownPoint() (int, int, error) {
	view, err := a.headlessWorldMap()
	if err != nil {
		return 0, 0, err
	}
	if view.NoTownCard {
		return 0, 0, fmt.Errorf("headless world map: the town card is absent")
	}
	r := WorldMapCardRect(-1)
	return headlessControlPoint(r, image.Pt(a.winW, a.winH), a.nativeFrameToWindow, a.windowToNativeFrame, "headless world map town card")
}

// HeadlessWorldMapMissPoint is a window pixel the world map screen answers
// for neither a scroll card nor a mission region — WorldMapClick's own skip
// arm, the click a scenario sends to fast-forward the route reveal to its
// own end while travel is in progress (`TOWN-121`). It is searched over the
// view's own 640x480 frame, the size ComposeWorldMap always draws.
func (a *App) HeadlessWorldMapMissPoint() (int, int, error) {
	view, err := a.headlessWorldMap()
	if err != nil {
		return 0, 0, err
	}
	for y := 4; y < 480; y += 4 {
		for x := 4; x < 640; x += 4 {
			p := image.Pt(x, y)
			if _, ok := WorldMapCardAt(view, p); ok {
				continue
			}
			if _, ok := WorldMapRegionAt(view, p); ok {
				continue
			}
			if wx, wy, ok := a.nativeFrameToWindow(p); ok {
				return wx, wy, nil
			}
		}
	}
	return 0, 0, fmt.Errorf("headless world map miss point: every pixel of this frame names a card or a region")
}

// HeadlessDocumentPoint is a window pixel the campaign documents panel's own
// hit test answers for one of its three controls: `left`, `right` or `ok`.
//
// IT ASKS THE PRODUCTION HIT TEST, this file's own rule: the centre of the
// named control's rectangle is offered to documentControlAt, and a rectangle
// that moved is therefore still found. The mapping out is a.place's, the same
// 640x480 town-family placement stepDocuments maps the cursor in through, so a
// scenario's pixel and the production read of it are one conversion.
func (a *App) HeadlessDocumentPoint(control string) (int, int, error) {
	if a == nil || a.flow == nil {
		return 0, 0, fmt.Errorf("headless document point: nil application")
	}
	if a.flow.screen != ScreenDocuments {
		return 0, 0, fmt.Errorf("headless document point %q: the documents panel is not open (screen is %s)",
			control, a.flow.screen)
	}
	var want int
	switch strings.ToLower(strings.TrimSpace(control)) {
	case "left":
		want = docControlLeft
	case "right":
		want = docControlRight
	case "ok":
		want = docControlOK
	default:
		return 0, 0, fmt.Errorf("headless document point %q: left, right and ok are the three", control)
	}
	rect := docControlRect(want)
	mid := image.Pt((rect.Min.X+rect.Max.X)/2, (rect.Min.Y+rect.Max.Y)/2)
	if got, ok := documentControlAt(mid.X, mid.Y); !ok || got != want {
		return 0, 0, fmt.Errorf("headless document point %q: the panel's hit test does not answer for its own rectangle's middle", control)
	}
	return headlessControlPoint(rect, image.Pt(a.winW, a.winH), a.nativeFrameToWindow, a.windowToNativeFrame, "headless document point "+control)
}

// HeadlessHelpBarPoint is a window pixel on the open help panel's scroll bar:
// the middle of the `up` or `down` arrow, of the `thumb`, or the bottom of the
// `track`, at the scroll the panel stands at.
func (a *App) HeadlessHelpBarPoint(part string) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	if !v.HelpOpen() {
		return 0, 0, fmt.Errorf("headless help bar: no help panel is open")
	}
	l := v.noticeLayout()
	if l.Scrollbar.Empty() {
		return 0, 0, fmt.Errorf("headless help bar: the help text fits and draws no scroll bar")
	}
	g := v.helpGeo()
	up, down, track, thumb := helpBarParts(l.Scrollbar, v.help.scroll, g.lines, g.visible)
	var r image.Rectangle
	switch part {
	case "up":
		r = up
	case "down":
		r = down
	case "thumb":
		r = thumb
	case "track":
		r = image.Rect(track.Min.X, track.Max.Y-4, track.Max.X, track.Max.Y)
	default:
		return 0, 0, fmt.Errorf("headless help bar: unknown part %q; use up, down, thumb or track", part)
	}
	_, at, scale, ok := v.noticePresent()
	if !ok {
		return 0, 0, fmt.Errorf("headless help bar: the help panel draws no picture")
	}
	r = image.Rect(int(math.Ceil(float64(r.Min.X)*scale)), int(math.Ceil(float64(r.Min.Y)*scale)),
		int(math.Ceil(float64(r.Max.X)*scale)), int(math.Ceil(float64(r.Max.Y)*scale))).Add(at)
	return headlessControlPoint(r, v.place.WindowSize(), v.place.FrameToWindow, v.place.WindowToFrame, "headless help bar "+part)
}

// HeadlessCellPoint is the window pixel at the centre of one drawn map cell.
func (a *App) HeadlessCellPoint(col, row int) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	sx, sy := v.cellScreenCentre(image.Pt(col, row))
	if c, r, inside := v.groundCellAt(sx, sy); !inside || c != col || r != row {
		return 0, 0, fmt.Errorf("headless cell point: cell (%d,%d) is not under frame point (%.0f,%.0f)", col, row, sx, sy)
	}
	return v.frameToWindow(image.Pt(int(sx), int(sy)), "headless cell point")
}

// HeadlessTipClosePoint is a window pixel on the Close button of the tip
// panel showing over the town or the generation screen, found from the same
// panel the production hit test reads.
func (a *App) HeadlessTipClosePoint() (int, int, error) {
	if a == nil || a.flow == nil {
		return 0, 0, fmt.Errorf("headless tip close point: nil application")
	}
	v, _ := a.currentTownTip()
	if !v.Showing() {
		return 0, 0, fmt.Errorf("headless tip close point: no tip panel is showing on screen %s", a.flow.screen)
	}
	r := TipPanelCloseRect(v.Rect)
	return headlessControlPoint(r, image.Pt(a.winW, a.winH), a.nativeFrameToWindow, a.windowToNativeFrame, "headless tip close point")
}
