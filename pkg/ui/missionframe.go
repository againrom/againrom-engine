package ui

import (
	"cmp"
	"image"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/text"
)

// frameLayer is one step of a frame; a layer set is a frame in paint order.
// H owns the frame, W and C are what its window and CPU steps pass on. The
// window executor (drawLayerSet) runs window; the CPU executor
// (composeLayerSet) runs cpu. missionLayers and townLayers are the sets.
type frameLayer[H, W, C any] struct {
	name string
	// placed steps draw on the window after the canvas is settled; the
	// others draw on the canvas.
	placed bool
	// editor steps also run in the map editor's frame.
	editor bool
	window func(H, *ebiten.Image, W)
	// cpu is nil for a step the CPU frame does not compose.
	cpu func(H, C) error
	// cpuSkips names what the CPU frame leaves out of the step.
	cpuSkips string
}

// missionLayer is a step of the mission frame: drawFrame runs the canvas
// steps, Viewer.Draw the placed ones, headlessMissionFrame the CPU steps.
type missionLayer = frameLayer[*Viewer, *windowPass, *cpuPass]

// drawLayerSet is the window executor: the canvas steps of set, or with
// placed the window steps, in list order; in an editor's frame only the
// editor steps.
func drawLayerSet[H, W, C any](set []frameLayer[H, W, C], h H, screen *ebiten.Image, w W, placed, editorView bool) {
	for _, l := range set {
		if l.placed == placed && (l.editor || !editorView) {
			l.window(h, screen, w)
		}
	}
}

// composeLayerSet is the CPU executor: every step of set that has a cpu,
// in list order, until one fails.
func composeLayerSet[H, W, C any](set []frameLayer[H, W, C], h H, c C) error {
	for _, l := range set {
		if l.cpu == nil {
			continue
		}
		if err := l.cpu(h, c); err != nil {
			return err
		}
	}
	return nil
}

// pictureLayer is the step of one composed picture: present answers it with
// its corner, both executors place it there, and at is the window's texture
// for it. Its glyphs are captured in the picture's own coordinates.
func pictureLayer(name string, at func(*Viewer) hudLayer, present func(*Viewer) (*image.RGBA, image.Point, bool)) missionLayer {
	return missionLayer{name: name,
		window: func(v *Viewer, screen *ebiten.Image, _ *windowPass) {
			v.paintHUD(screen, at(v), func() (*image.RGBA, image.Point, bool) { return present(v) })
		},
		cpu: func(v *Viewer, f *cpuPass) error {
			pic, at, ok := present(v)
			f.over(pic, at, ok && pic != nil)
			return nil
		},
	}
}

// markLayer is the step of marks that paint draws on either executor's canvas.
func markLayer(name string, paint func(*Viewer, markCanvas)) missionLayer {
	return missionLayer{name: name,
		window: func(v *Viewer, screen *ebiten.Image, _ *windowPass) { paint(v, windowMarks{v, screen, &v.canvasLog}) },
		cpu: func(v *Viewer, f *cpuPass) error {
			paint(v, cpuCanvas{f.canvas})
			return nil
		},
	}
}

// missionLayers is the mission frame in paint order, the original's: the map
// view's frame routine (the map, the message lines, the F12 box, then the map
// view's children in list order), the right column's children, the boxes
// pushed over the frame with the darkening under them, the pointer
// (MENU-237, MENU-238, MENU-239, MENU-242, R2-ENGINE-4175, R2-ENGINE-4176).
var missionLayers = []missionLayer{
	{name: "map", editor: true, window: (*Viewer).layerMap, cpu: (*Viewer).cpuMap},
	{name: "marks", window: (*Viewer).layerMarks, cpu: (*Viewer).cpuMarks},
	markLayer("path strokes", (*Viewer).paintPathStrokes),
	{name: "numerals", window: (*Viewer).layerNumerals, cpu: (*Viewer).cpuNumerals},
	{name: "map debug labels", window: (*Viewer).layerMapDebug, cpu: (*Viewer).cpuMapDebug},
	markLayer("backings", (*Viewer).paintBackings),
	// The debug readout shares the message line's corner and stays under it.
	{name: "readout", window: (*Viewer).layerReadout, cpuSkips: "the debug readout"},
	// MENU-241, R2-ENGINE-4178: the message lines lie under every map view child.
	pictureLayer("message", func(v *Viewer) hudLayer { return v.messageHUD.layer("") }, (*Viewer).messagePresent),
	{name: "frame rate", window: (*Viewer).layerFrameRate, cpuSkips: "the frame rate readout"},
	pictureLayer("map debug box", func(v *Viewer) hudLayer { return v.mapDebug.boxHUD.layer("") }, (*Viewer).mapDebugBoxPresent),
	// The map view's children: the tip popups, the inventory and spellbook
	// bands, the chat entry (MENU-239, MENU-240, R2-ENGINE-4177, R2-ENGINE-4179).
	pictureLayer("quest card", func(v *Viewer) hudLayer { return v.questCard.layer("") }, (*Viewer).questCardPresent),
	pictureLayer("mission tip", func(v *Viewer) hudLayer { return v.mtip.card.layer("") }, (*Viewer).missionTipPresent),
	pictureLayer("pack bar", func(v *Viewer) hudLayer { return hudLayer{img: &v.packImg} }, (*Viewer).packBarPresent),
	pictureLayer("spellbook", func(v *Viewer) hudLayer { return hudLayer{img: &v.spellbookImg} }, (*Viewer).spellbookPresent),
	pictureLayer("chat entry", func(v *Viewer) hudLayer { return hudLayer{img: &v.chatImg} }, (*Viewer).chatEntryPresent),
	{name: "cursor mode", window: (*Viewer).layerCursorMode, cpuSkips: "the system cursor mode, not a picture"},
	// The right column's children; no filler paints when the card's
	// top is above the filler's bottom (MENU-237).
	pictureLayer("minimap", func(v *Viewer) hudLayer { return hudLayer{img: &v.minimapImg, column: "minimap"} }, (*Viewer).minimapPresent),
	pictureLayer("command panel", func(v *Viewer) hudLayer { return hudLayer{img: &v.commandPanelImg, column: "controlPanel"} }, (*Viewer).commandPanelPresent),
	pictureLayer("panel", func(v *Viewer) hudLayer { return v.panelHUD.layer("panel") }, (*Viewer).panelPresent),
	pictureLayer("column filler", func(v *Viewer) hudLayer { return v.fillerHUD.layer("filler") }, (*Viewer).columnFillerPresent),
	pictureLayer("mission card", func(v *Viewer) hudLayer { return v.cardHUD.layer("missionCard") }, (*Viewer).missionCardDrawn),
	pictureLayer("structure readout", func(v *Viewer) hudLayer { return v.structHUD.layer("structureReadout") }, (*Viewer).structureReadoutPresent),
	pictureLayer("worn", func(v *Viewer) hudLayer { return v.wornHUD.layer("worn") }, (*Viewer).wornPresent),
	// Boxes pushed over the frame, each with its darkening under it
	// (MENU-240, MENU-242, R2-ENGINE-4180).
	pictureLayer("gold", func(v *Viewer) hudLayer { return hudLayer{img: &v.goldImg} }, (*Viewer).goldModalPresent),
	{name: "popup backdrop", window: (*Viewer).layerPopupBackdrop, cpu: (*Viewer).cpuPopupBackdrop},
	// R2-ENGINE-4181: the pointer's hover help lies over the boxes too.
	pictureLayer("tooltip", func(v *Viewer) hudLayer { return hudLayer{img: &v.itemPopupImg} }, (*Viewer).tooltipPresent),
	{name: "map to window", placed: true, editor: true, window: (*Viewer).layerMapToWindow, cpu: (*Viewer).cpuMapToWindow},
	{name: "canvas to window", placed: true, editor: true, window: (*Viewer).layerCanvasToWindow, cpu: (*Viewer).cpuCanvasToWindow},
	{name: "text overlay", placed: true, editor: true, window: (*Viewer).layerTextOverlay, cpuSkips: "the window-resolution text overlay"},
	{name: "game menu", placed: true, window: (*Viewer).layerGameMenu, cpu: (*Viewer).cpuGameMenu, cpuSkips: "the menu's smoothed glyphs"},
	// AI-CURSOR-219, R2-ENGINE-4181: the pointer is drawn at every present, over every surface.
	{name: "pointer", placed: true, window: (*Viewer).layerPointer, cpuSkips: "the pointer"},
}

// frameHost paints the steps an App session owns inside the mission frame:
// the chat entry among the map view's children and the game menu window over
// the frame. A standalone viewer has none and draws neither.
type frameHost interface {
	cheatChatOpen() bool
	cheatChatPicture() (*image.RGBA, image.Point)
	drawGameMenuOverMap(screen *ebiten.Image)
	paintGameMenuOverMap(out *image.RGBA, native bool)
}

// windowPass is what the window executor's steps pass on.
type windowPass struct {
	placed windowMap
	canvas *ebiten.Image
	op     *ebiten.DrawImageOptions
	text   []text.DrawCall
	ox, oy float64
}

const mapChildCount = 5

// mapChildren are the map view's children in missionLayers' order, each with
// whether it is open.
var mapChildren = [mapChildCount]struct {
	layer string
	open  func(v *Viewer) bool
}{
	{"quest card", (*Viewer).questsShown},
	{"mission tip", func(v *Viewer) bool { return v.MissionTip().Showing() }},
	{"pack bar", func(v *Viewer) bool { return v.hudShown(hudPanelPack) }},
	{"spellbook", func(v *Viewer) bool { return v.hudShown(hudPanelBook) }},
	{"chat entry", func(v *Viewer) bool { return v.host != nil && v.host.cheatChatOpen() }},
}

// stepMapChildren numbers each child when it opens.
func (v *Viewer) stepMapChildren() {
	for i, c := range mapChildren {
		if !c.open(v) {
			v.childOpened[i] = 0
		} else if v.childOpened[i] == 0 {
			v.childSerial++
			v.childOpened[i] = v.childSerial
		}
	}
}

// frameLayers is set with the map view's children in the order they were
// opened: a later one paints over an earlier one (MENU-239, R2-ENGINE-4177).
// One not numbered yet opened last.
func (v *Viewer) frameLayers(set []missionLayer) []missionLayer {
	first := slices.IndexFunc(set, func(l missionLayer) bool { return l.name == mapChildren[0].layer })
	if first < 0 {
		return set
	}
	at := func(l missionLayer) int {
		for i, c := range mapChildren {
			if c.layer == l.name && v.childOpened[i] != 0 {
				return v.childOpened[i]
			}
		}
		return math.MaxInt
	}
	out := slices.Clone(set)
	slices.SortStableFunc(out[first:first+len(mapChildren)], func(a, b missionLayer) int { return cmp.Compare(at(a), at(b)) })
	if v.modOverlay != nil {
		at := slices.IndexFunc(out, func(l missionLayer) bool { return l.name == "message" })
		if at >= 0 {
			out = slices.Insert(out, at, modMapLayer())
			if p := v.modPortrait(); p != nil && p.open {
				out = slices.Insert(out, first+len(mapChildren)+1, pictureLayer("portrait", func(v *Viewer) hudLayer { return v.modOverlay.portrait.hud.layer("") }, (*Viewer).portraitPresent))
			}
		}
	}
	return out
}

// drawLayers runs the window executor over frameLayers. The map editor's
// frame runs the editor steps.
func (v *Viewer) drawLayers(screen *ebiten.Image, f *windowPass, placed bool) {
	drawLayerSet(v.frameLayers(missionLayers), v, screen, f, placed, v.editorView)
}
