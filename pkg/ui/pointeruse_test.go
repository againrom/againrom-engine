package ui

import (
	"image"
	"testing"

	"againrom/pkg/sim"
)

// A second-game Pointer with an action slot answers the hover with the use
// cursor and a card at HEALTH 1000/1000, and a click sends one structure use
// (R2-ENGINE-605, R2-ENGINE-606). By its own admission one without a slot
// answers neither; the second game's World admits it (R2-ENGINE-5135).
func TestPointerWithASlotAnswersHoverClickAndCard(t *testing.T) {
	a, v := inspectionFixture(t, image.Pt(1024, 768))
	v.structureInfo[7].ID = 0x4a
	v.entities[0].PlayerCharacter = true
	pointer := sim.Structure{Kind: 0x4a, UseAmount: 24, Width: 1, Height: 1}
	v.SetStructures([]MapStructure{{ID: 7, Kind: 0x4a, Size: image.Pt(1, 1), Cell: image.Pt(6, 6), UseAdmission: pointer}})
	var calls [][2]uint32
	v.SetStructureUseSink(func(e, s uint32) { calls = append(calls, [2]uint32{e, s}) })
	ref := InspectionSubject{InspectionStructure, 7}
	inspectionHover(t, a, v, ref)
	if name, ok := v.missionHoverCursor(); !ok || name != "town" {
		t.Fatal("Pointer cursor", name, ok)
	}
	card, ok := v.inspectionPanel(ref)
	if !ok || card.HP != 1000 || card.MaxHP != 1000 || card.Kind != InspectionStructure {
		t.Fatalf("Pointer card %+v ok %v", card, ok)
	}
	v.structureStates[0].SignAtZeroHealth = true
	if zero, ok := v.inspectionPanel(ref); !ok || zero.HP != 0 || zero.MaxHP != 1000 || zero.Name != card.Name {
		t.Fatalf("zero-health sign card %+v ok %v", zero, ok)
	}
	x, y, err := v.InspectionPoint(ref)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"press", "release"} {
		if err = a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	if len(calls) != 1 || calls[0] != [2]uint32{1, 7} {
		t.Fatal("one Pointer use", calls)
	}
	pointer.UseAmount = 0
	v.structureStates[0].UseAdmission = pointer
	if name, ok := v.missionHoverCursor(); ok && name == "town" {
		t.Fatal("a Pointer without a slot admitted use")
	}
	if _, ok := v.inspectionPanel(ref); ok {
		t.Fatal("a Pointer without a slot showed a card")
	}
}

// A structure is picked by its last explored footprint column: wholly out of
// sight it is not, partly in sight it is only when that column holds a cell in
// sight (structureSight; UNIT-579, R2-ENGINE-5376).
func TestStructurePickFollowsItsLastExploredColumn(t *testing.T) {
	const see, old, dark = FogVisible, FogExplored, FogUnseen
	for _, tc := range []struct {
		cells [2]byte
		want  bool
	}{
		{[2]byte{see, see}, true},
		{[2]byte{old, old}, false},
		{[2]byte{see, old}, false},
		{[2]byte{old, see}, true},
		{[2]byte{see, dark}, true},
	} {
		a, v := inspectionFixture(t, image.Pt(1024, 768))
		v.entities[0].PlayerCharacter = true
		v.SetMissionScreen(MissionScreen{})
		v.SetStructures([]MapStructure{{ID: 7, Kind: 0x4a, Size: image.Pt(2, 1), Cell: image.Pt(6, 6),
			UseAdmission: sim.Structure{Kind: 0x4a, UseAmount: 24, Width: 2, Height: 1}}})
		v.structureInfo[7].TileWidth = 2
		ref := InspectionSubject{InspectionStructure, 7}
		x, y, err := v.InspectionPoint(ref)
		if err != nil {
			t.Fatal(err)
		}
		fog := make([]byte, 1024)
		copy(fog[6*32+6:], tc.cells[:])
		v.SetFog(fog, 32, 32)
		if err := a.HeadlessPointer("hover", x, y); err != nil {
			t.Fatal(err)
		}
		_ = a.HeadlessStep()
		if got, hit := v.hoverAt(x, y); hit != tc.want || hit && got != ref {
			t.Errorf("cells %v: pick %+v hit %v", tc.cells, got, hit)
		}
	}
}
