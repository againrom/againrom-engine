package sim

// areaArm is one area arm's properties; every site that asks for one reads
// this table, a row id converted with spellArm first. An absent arm has none.
type areaArm struct {
	arm uint16
	// layer is the arm's slot among the cell record's six spell-effect
	// pointers (MAGIC-MAPLAYER-040, CLOUDOWNER-155), or noAreaLayer.
	layer int8
	// blocks: an occupied slot of this layer blocks its cell (TERR-STRUCT-078).
	blocks bool
	// clears: layer arms whose cells a landing takes; yieldsTo: one it skips;
	// cancels: opposite layer arm that removes both layers on overlapping cells
	// (MAGIC-488, R2-ENGINE-794).
	clears   []uint16
	yieldsTo uint16
	cancels  uint16
	// stages and stage: the staged program's count and offsets (MAGIC-RING-048).
	stages int
	stage  func(w *World, e cellEffect, stage int) [][2]int32
	// firstStageDelay: area updates before stage zero (MAGIC-463, R2-ENGINE-1789).
	firstStageDelay uint8
	// draws: the program samples its cells from the world's stream, so the
	// painted cells cannot be produced again and a SAVE carries them.
	draws bool
	// Capabilities, one per consumer question.
	inert        bool // no payload reaches an actor or a structure
	unattributed bool
	keepsCredit  bool // the second game's tail stores no kill credit (R2-ENGINE-985)
	uncapped     bool // not counted toward a cell's six records
	sacrifice    bool // damage from the caster's pools at impact
	footprint    bool // MAGIC-FIREDIV-047
	onMiss       bool // a weapon rider applies without a living hit
	poison       bool
	attaches     bool // a cloud that lands a unit Effect (MAGIC-899)
	// heldToNextPulse: the effect a cloud pulse lands lasts at least until
	// the next pulse renews it, so a body standing in the cloud keeps it
	// between pulses (DIV-4834, DIV-4835).
	heldToNextPulse bool
	scorches        bool
	ambient         bool
	overlay         areaOverlay // MAGIC-OVERLAYART-051
}

type areaOverlay struct {
	drawn      bool
	slot       uint8
	secondPass bool
}

const noAreaLayer int8 = -1

var areaArms = [...]areaArm{
	{arm: 2, layer: noAreaLayer, clears: []uint16{7, 8}, footprint: true, onMiss: true, scorches: true},
	{arm: 3, layer: 0, clears: []uint16{3, 7, 8}, uncapped: true, scorches: true, ambient: true,
		overlay: areaOverlay{drawn: true, slot: 0}},
	{arm: 4, layer: noAreaLayer, stages: 2, stage: fireSacrificeStage, firstStageDelay: 1, sacrifice: true},
	{arm: 7, layer: 1, attaches: true, clears: []uint16{7, 3}, overlay: areaOverlay{drawn: true, slot: 2, secondPass: true}},
	{arm: 8, layer: 2, attaches: true, clears: []uint16{8}, yieldsTo: 3, poison: true,
		overlay: areaOverlay{drawn: true, slot: 3, secondPass: true}},
	{arm: 9, layer: noAreaLayer, stages: 6, stage: acidStreamStage, firstStageDelay: 1},
	{arm: 12, layer: 4, attaches: true, clears: []uint16{12, 17}, cancels: 17, unattributed: true, heldToNextPulse: true},
	{arm: 17, layer: 5, attaches: true, clears: []uint16{12, 17}, cancels: 12, heldToNextPulse: true, keepsCredit: true},
	{arm: 19, layer: 3, blocks: true, clears: []uint16{19}, inert: true, unattributed: true,
		overlay: areaOverlay{drawn: true, slot: 1}},
	{arm: 21, layer: noAreaLayer, stages: 32, stage: meteorStormStage, firstStageDelay: 1, draws: true},
}

// areaLayerSpells is the arm of each cell record layer slot.
var areaLayerSpells = func() (out [6]uint16) {
	for _, a := range areaArms {
		if a.layer != noAreaLayer {
			out[a.layer] = a.arm
		}
	}
	return out
}()

func areaArmOf(arm uint16) (areaArm, bool) {
	for _, a := range areaArms {
		if a.arm == arm {
			return a, true
		}
	}
	return areaArm{layer: noAreaLayer}, false
}

func areaRow(arm uint16) areaArm {
	a, _ := areaArmOf(arm)
	return a
}

// AreaArmLayer is the cell record slot the arm's cloud takes, if it takes one.
func AreaArmLayer(arm uint16) (uint8, bool) {
	a, _ := areaArmOf(arm)
	return uint8(a.layer), a.layer != noAreaLayer
}

// AreaArmStaged reports an arm that runs a staged program.
func AreaArmStaged(arm uint16) bool { return ringStageCount(arm) != 0 }

func layerSpell(arm uint16) bool {
	a, _ := areaArmOf(arm)
	return a.layer != noAreaLayer
}

func areaArmBlocks(arm uint16) bool {
	a, _ := areaArmOf(arm)
	return a.blocks
}

func AreaArmInert(arm uint16) bool {
	a, _ := areaArmOf(arm)
	return a.inert
}

func AreaArmAttaches(arm uint16) bool {
	a, _ := areaArmOf(arm)
	return a.attaches
}

func AreaArmAmbient(arm uint16) bool {
	a, _ := areaArmOf(arm)
	return a.ambient
}

// AreaArmOverlay is the arm's overlay slot and pass, if it draws one.
func AreaArmOverlay(arm uint16) (slot int, secondPass, ok bool) {
	a, _ := areaArmOf(arm)
	return int(a.overlay.slot), a.overlay.secondPass, a.overlay.drawn
}

// areaArmClearsLayers reports an arm whose landing clears some layer.
func areaArmClearsLayers(arm uint16) bool {
	a, _ := areaArmOf(arm)
	return len(a.clears) != 0
}

// areaLayerConflict: a landing of incoming takes cells from layer arm old.
func areaLayerConflict(incoming, old uint16) bool {
	a, _ := areaArmOf(incoming)
	for _, arm := range a.clears {
		if arm == old {
			return true
		}
	}
	return false
}

// areaArmYieldsTo is the layer arm whose cells a landing of arm skips.
func areaArmYieldsTo(arm uint16) (uint16, bool) {
	a, _ := areaArmOf(arm)
	return a.yieldsTo, a.yieldsTo != 0
}

// areaBlockingLayer is the one layer slot whose occupancy blocks a cell.
func areaBlockingLayer() (layer int, arm uint16) {
	for _, a := range areaArms {
		if a.blocks {
			return int(a.layer), a.arm
		}
	}
	return -1, 0
}

// ringStageDraws reports a staged program that draws its cells.
func ringStageDraws(arm uint16) bool {
	a, _ := areaArmOf(arm)
	return a.draws
}

func ringStageCount(arm uint16) int {
	a, _ := areaArmOf(arm)
	return a.stages
}

func ringStageDelay(arm uint16) uint8 {
	a, _ := areaArmOf(arm)
	return a.firstStageDelay
}

// Fire Sacrifice: two fixed shells; orientation is ignored.
func fireSacrificeStage(_ *World, _ cellEffect, stage int) [][2]int32 {
	switch stage {
	case 0:
		return [][2]int32{{-1, 1}, {-1, 0}, {-1, -1}, {0, 1}, {0, -1}, {1, 1}, {1, 0}, {1, -1}}
	case 1:
		return [][2]int32{{-2, 1}, {-2, 0}, {-2, -1}, {-1, 2}, {0, 2}, {1, 2}, {-1, -2}, {0, -2}, {1, -2}, {2, 1}, {2, 0}, {2, -1}}
	}
	return nil
}

// StraightCone is the x offsets of a straight Acid Stream at each pulse; a nil
// row is the symmetric wedge (R2-ENGINE-797).
type StraightCone [5][]int32

// Acid Stream: alternating straight and diagonal wedges.
func acidStreamStage(w *World, e cellEffect, stage int) [][2]int32 {
	var offsets [][2]int32
	if stage < 0 || stage >= 6 {
		return nil
	}
	if e.Direction&1 == 0 {
		if stage < 5 {
			xs := w.build.StraightCone[stage]
			if xs == nil {
				for x := -stage; x <= stage; x++ {
					xs = append(xs, int32(x))
				}
			}
			for _, x := range xs {
				offsets = append(offsets, [2]int32{x, int32(stage)})
			}
		}
	} else {
		for i := 0; i <= stage; i++ {
			offsets = append(offsets, [2]int32{int32(stage - i), int32(i)})
		}
	}
	for i := range offsets {
		dx, dy := offsets[i][0], offsets[i][1]
		switch e.Direction & 7 {
		case 0:
			offsets[i] = [2]int32{dx, -dy}
		case 1:
			offsets[i] = [2]int32{dx, -dy}
		case 2:
			offsets[i] = [2]int32{dy, dx}
		case 3:
			offsets[i] = [2]int32{dx, dy}
		case 4:
			offsets[i] = [2]int32{-dx, dy}
		case 5:
			offsets[i] = [2]int32{-dx, dy}
		case 6:
			offsets[i] = [2]int32{-dy, dx}
		case 7:
			offsets[i] = [2]int32{-dx, -dy}
		}
	}
	return offsets
}

const meteorStormRadius = 2
const meteorStormSpan = 5

func meteorStormFootprint() [][2]int32 {
	var offsets [][2]int32
	for x := int32(-meteorStormRadius); x <= meteorStormSpan-meteorStormRadius; x++ {
		for y := int32(-meteorStormRadius); y <= meteorStormSpan-meteorStormRadius; y++ {
			offsets = append(offsets, [2]int32{x, y})
		}
	}
	return offsets
}

// Meteor Storm: one independently sampled cell per stage.
func meteorStormStage(w *World, _ cellEffect, stage int) [][2]int32 {
	if stage >= 0 && stage < 32 {
		return [][2]int32{{w.uniform(meteorStormSpan) - meteorStormRadius, w.uniform(meteorStormSpan) - meteorStormRadius}}
	}
	return nil
}
