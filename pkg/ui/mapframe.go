package ui

import (
	"againrom/pkg/render/camera"
	"againrom/pkg/render/terrain"
)

// mapFrameState is what the map layer draws, as one value: the camera, the
// terrain and its light, the object, structure and sack art, the hover and
// the tint the sprites paint under. Two frames whose digests agree draw the
// same map pixels, so the picture kept from the first is drawn again.
type mapFrameState struct {
	cam          camera.Camera
	proj         *terrain.Projection
	flat         bool
	unshaded     bool
	grid         terrain.Grid
	set          *terrain.Tileset
	levels       []uint8
	sun          terrain.Light
	graphics     GraphicsOptions
	animate      bool
	animCount    uint32
	phaseUS      int
	phasePeriod  int
	ownArt       bool
	staticArt    bool
	staticMarks  bool
	structureArt bool
	sackOutline  bool
	sackFrames   []*terrain.StaticFrame
	sacks        []MapSack
	statics      []terrain.StaticPlacement
	staticAnim   []int
	structures   []terrain.StructurePlacement
	structAnim   []int
	structureInf map[uint32]*terrain.StructureClass
	structureSet *terrain.StructureSet
	states       []MapStructure
	ruined       bool
	ruinedIDs    map[uint32]bool
	phases       map[uint32]uint32
	planeOrder   []terrain.PlaneRef
	entities     []MapEntity
	spells       []SpellBolt
	lightKey     uint64
	fog          []byte
	fogCols      int
	fogRows      int
	fogReveal    bool
	cheat        []byte
	cheatShown   bool
	cheatSource  []byte
	mission      MissionScreen
	hover        hoverCache
	pinned       pinnedHover
	profile      HoverProfile
	popup        bool
	hasCursor    bool
	cursorX      int
	cursorY      int
	hasWinCursor bool
	winCursorX   int
	winCursorY   int
	primary      bool
	secondary    bool
	dragging     bool
	rightDrag    bool
	middleDrag   bool
	held         bool
	invGrab      bool
	dragCand     uint8
	dragActive   bool
	tints        []spriteTint
}

// mapFrameKey is the digest of what drawMapLayers draws in the editor's
// view: the map's own state and the tint the editor laid over its units and
// structures, which is a function and is digested by the tint it answers
// for each subject the map draws.
func (v *Viewer) mapFrameKey() uint64 {
	var cam camera.Camera
	if v.cam != nil {
		cam = *v.cam
	}
	statics, staticAnim, structures, structAnim := v.staticsFlat, v.animFlat, v.structuresFlat, v.structureAnimFlat
	if v.Mode() == ModeDisplaced {
		statics, staticAnim, structures, structAnim = v.staticsDisplaced, v.animDisplaced, v.structuresDisplaced, v.structureAnimDisplaced
	}
	var count uint32
	if v.animate && v.anim != nil {
		count = v.anim.Count()
	}
	state := mapFrameState{
		cam: cam, proj: v.proj, flat: v.flat, unshaded: v.unshaded,
		grid: v.grid, set: v.set, levels: v.levels, sun: v.sun, graphics: v.graphics,
		animate: v.animate, animCount: count, phaseUS: v.phaseUS, phasePeriod: v.phasePeriodUS,
		ownArt: v.ownArt, staticArt: v.showStaticArt, staticMarks: v.showStaticMarkers,
		structureArt: v.showStructureArt, sackOutline: v.sackHighlight,
		sackFrames: v.sackFrames, sacks: v.sacks,
		statics: statics, staticAnim: staticAnim, structures: structures, structAnim: structAnim,
		structureInf: v.structureInfo, structureSet: v.structureSet, states: v.structureStates,
		ruined: v.ruinedStructures, ruinedIDs: v.ruinedStructureIDs, phases: v.structurePhase,
		planeOrder: v.planeOrder, entities: v.entities, spells: v.spellBolts, lightKey: v.frameLightKey,
		fog: v.fogPlane, fogCols: v.fogCols, fogRows: v.fogRows, fogReveal: v.fogReveal,
		cheat: v.cheatExplored, cheatShown: v.cheatVisible, cheatSource: v.cheatFogSource,
		mission: v.missionScreen, hover: v.hover, pinned: v.pinnedHover, profile: v.hoverProfile,
		popup: v.popupOpen(), hasCursor: v.hasCursor, cursorX: v.cursorX, cursorY: v.cursorY,
		hasWinCursor: v.hasWinCursor, winCursorX: v.winCursorX, winCursorY: v.winCursorY,
		primary: v.primaryDown, secondary: v.secondaryDown, dragging: v.dragging,
		rightDrag: v.rightDragging, middleDrag: v.middleDragging, held: v.held, invGrab: v.invGrab,
		dragCand: v.dragCandKind, dragActive: v.dragActive,
	}
	for _, e := range v.entities {
		state.tints = append(state.tints, v.tintOf(InspectionSubject{Kind: InspectionUnit, ID: e.ID}))
	}
	for _, p := range structures {
		state.tints = append(state.tints, v.tintOf(InspectionSubject{Kind: InspectionStructure, ID: p.StructureID}))
	}
	var d chromeDigest
	return d.sum(state)
}
