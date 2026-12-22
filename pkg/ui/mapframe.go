package ui

import (
	"againrom/pkg/render/camera"
	"againrom/pkg/render/terrain"
)

// terrainFrameState is what the terrain pass draws, as one value, but the
// camera: the cells and their heights, the tile set, the light and every
// plane that tints a cell (fog, cheat, scorch). Two frames whose digests and
// cameras agree draw the same terrain pixels.
type terrainFrameState struct {
	proj        terrain.Projection
	flat        bool
	unshaded    bool
	grid        terrain.Grid
	set         *terrain.Tileset
	levels      []uint8
	sun         terrain.Light
	graphics    GraphicsOptions
	animate     bool
	animCount   uint32
	phaseUS     int
	phasePeriod int
	lightKey    uint64
	fog         []byte
	fogCols     int
	fogRows     int
	fogReveal   bool
	cheat       []byte
	cheatShown  bool
	cheatSource []byte
	scorched    []uint16
	mission     MissionScreen
}

// mapFrameState is what the art pass draws over the terrain: the object,
// structure and sack art, the unit the pointer lights and the tint the
// sprites paint under. The terrain is named by its digest.
type mapFrameState struct {
	terrain      uint64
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
	pinned       pinnedHover
	tints        []spriteTint
}

// terrainFrameKey is the digest of what the terrain pass draws: cells
// without the camera and frame with it.
func (v *Viewer) terrainFrameKey() (cells, frame uint64) {
	var cam camera.Camera
	if v.cam != nil {
		cam = *v.cam
	}
	var count uint32
	if v.animate && v.anim != nil {
		count = v.anim.Count()
	}
	var proj terrain.Projection
	if v.proj != nil {
		proj = *v.proj
	}
	state := terrainFrameState{
		proj: proj, flat: v.flat, unshaded: v.unshaded,
		grid: v.grid, set: v.set, levels: v.levels, sun: v.sun, graphics: v.graphics,
		animate: v.animate, animCount: count, phaseUS: v.phaseUS, phasePeriod: v.phasePeriodUS,
		lightKey: v.frameLightKey,
		fog:      v.fogPlane, fogCols: v.fogCols, fogRows: v.fogRows, fogReveal: v.fogReveal,
		cheat: v.cheatExplored, cheatShown: v.cheatVisible, cheatSource: v.cheatFogSource,
		scorched: v.scorchedCells, mission: v.missionScreen,
	}
	var d chromeDigest
	cells = d.sum(state)
	return cells, d.sum(cells, cam)
}

// mapFrameKey is the digest of what drawMapLayers draws in the editor's view
// over a terrain of digest terrainKey, but the camera: the map's own state
// and the tint the editor laid over its units and structures, a function
// digested by the tint it answers for each subject the map draws. The
// pointer reaches the art only through the unit it lights (hoverSpriteFactor),
// which the map's pictures name beside this key (litUnit).
func (v *Viewer) mapFrameKey(terrainKey uint64) uint64 {
	statics, staticAnim, structures, structAnim := v.staticsFlat, v.animFlat, v.structuresFlat, v.structureAnimFlat
	if v.Mode() == ModeDisplaced {
		statics, staticAnim, structures, structAnim = v.staticsDisplaced, v.animDisplaced, v.structuresDisplaced, v.structureAnimDisplaced
	}
	state := mapFrameState{
		terrain: terrainKey,
		ownArt:  v.ownArt, staticArt: v.showStaticArt, staticMarks: v.showStaticMarkers,
		structureArt: v.showStructureArt, sackOutline: v.sackHighlight,
		sackFrames: v.sackFrames, sacks: v.sacks,
		statics: statics, staticAnim: staticAnim, structures: structures, structAnim: structAnim,
		structureInf: v.structureInfo, structureSet: v.structureSet, states: v.structureStates,
		ruined: v.ruinedStructures, ruinedIDs: v.ruinedStructureIDs, phases: v.structurePhase,
		planeOrder: v.planeOrder, entities: v.entities, spells: v.spellBolts,
		pinned: v.pinnedHover,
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

// litUnit is the ID plus one of the unit the pointer lights the way
// hoverSpriteFactor answers it, and zero when it lights none.
func (v *Viewer) litUnit() uint64 {
	if v.graphics.DisableLighting || v.unshaded {
		return 0
	}
	ref, ok := v.hoverInspection()
	if !ok || ref.Kind != InspectionUnit {
		return 0
	}
	return uint64(ref.ID) + 1
}
