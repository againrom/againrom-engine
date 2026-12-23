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

// missionLayers is the mission frame in paint order, the original's: the map
// view's frame routine (the map, the message lines, the F12 box, then the map
// view's children in list order), the right column's children, the boxes
// pushed over the frame with the darkening under them, the pointer
// (MENU-237, MENU-238, MENU-239, MENU-242, R2-ENGINE-4175, R2-ENGINE-4176).
var missionLayers = []missionLayer{
	{name: "map", editor: true, window: (*Viewer).layerMap, cpu: (*Viewer).cpuMap, cpuSkips: "the Heal/Drain shower and the fog"},
	{name: "marks", window: (*Viewer).layerMarks, cpu: (*Viewer).cpuMarks, cpuSkips: "the pause wash and the grid"},
	{name: "path strokes", window: (*Viewer).layerPathStrokes, cpuSkips: "the route strokes"},
	{name: "numerals", window: (*Viewer).layerNumerals, cpu: (*Viewer).cpuNumerals},
	{name: "backings", window: (*Viewer).layerBackings, cpu: (*Viewer).cpuBackings},
	// The debug readout shares the message line's corner and stays under it.
	{name: "readout", window: (*Viewer).layerReadout, cpuSkips: "the debug readout"},
	// MENU-241, R2-ENGINE-4178: the message lines lie under every map view child.
	{name: "message", window: (*Viewer).layerMessage, cpu: (*Viewer).cpuMessage},
	{name: "frame rate", window: (*Viewer).layerFrameRate, cpuSkips: "the frame rate readout"},
	// The map view's children: the tip popups, the inventory and spellbook
	// bands, the chat entry (MENU-239, MENU-240, R2-ENGINE-4177, R2-ENGINE-4179).
	{name: "quest card", window: (*Viewer).layerQuestCard, cpu: (*Viewer).cpuQuestCard},
	{name: "mission tip", window: (*Viewer).layerMissionTip, cpuSkips: "the mission tip"},
	{name: "pack bar", window: (*Viewer).layerPackBar, cpu: (*Viewer).cpuPackBar},
	{name: "spellbook", window: (*Viewer).layerSpellbook, cpu: (*Viewer).cpuSpellbook},
	{name: "chat entry", window: (*Viewer).layerChatEntry, cpu: (*Viewer).cpuChatEntry},
	{name: "cursor mode", window: (*Viewer).layerCursorMode, cpuSkips: "the system cursor mode, not a picture"},
	// The right column's children; no filler paints when the card's
	// top is above the filler's bottom (MENU-237, DIV-6340).
	{name: "minimap", window: (*Viewer).layerMinimap, cpu: (*Viewer).cpuMinimap},
	{name: "command panel", window: (*Viewer).layerCommandPanel, cpu: (*Viewer).cpuCommandPanel},
	{name: "panel", window: (*Viewer).layerPanel, cpu: (*Viewer).cpuPanel},
	{name: "column filler", window: (*Viewer).layerColumnFiller, cpu: (*Viewer).cpuColumnFiller},
	{name: "mission card", window: (*Viewer).layerMissionCard, cpuSkips: "the mission card"},
	{name: "structure readout", window: (*Viewer).layerStructureReadout, cpuSkips: "the structure readout"},
	{name: "worn", window: (*Viewer).layerWorn, cpuSkips: "the worn items window"},
	// Boxes pushed over the frame, each with its darkening under it
	// (MENU-240, MENU-242, R2-ENGINE-4180).
	{name: "gold", window: (*Viewer).layerGold, cpuSkips: "the drop gold editor"},
	{name: "popup backdrop", window: (*Viewer).layerPopupBackdrop, cpu: (*Viewer).cpuPopupBackdrop, cpuSkips: "the dialogue backdrop and the notice"},
	// R2-ENGINE-4181: the pointer's hover help lies over the boxes too.
	{name: "tooltip", window: (*Viewer).layerTooltip, cpuSkips: "the hover tooltip"},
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
	paintGameMenuOverMap(out *image.RGBA)
}

// windowPass is what the window executor's steps pass on.
type windowPass struct {
	placed       windowMap
	canvas       *ebiten.Image
	op           *ebiten.DrawImageOptions
	text         []text.DrawCall
	ox, oy       float64
	readoutPic   *image.RGBA
	readoutAt    image.Point
	readoutShown bool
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
	return out
}

// drawLayers runs the window executor over frameLayers. The map editor's
// frame runs the editor steps.
func (v *Viewer) drawLayers(screen *ebiten.Image, f *windowPass, placed bool) {
	drawLayerSet(v.frameLayers(missionLayers), v, screen, f, placed, v.editorView)
}
