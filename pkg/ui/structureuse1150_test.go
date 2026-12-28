package ui

import (
	"image"
	"testing"
)

func TestStructureUse1150RealPointerAndGates(t *testing.T) {
	a, v := inspectionFixture(t, image.Pt(1024, 768))
	v.structureInfo[7].ID, v.structureInfo[7].Usable = 28, true
	v.entities[0].PlayerCharacter = true
	v.SetStructures([]MapStructure{{ID: 7, Kind: 28, Size: image.Pt(1, 1), Health: 0, MaxHealth: 1, Cell: image.Pt(6, 6), UseAdmission: structureAdmission(28, image.Pt(1, 1))}})
	var calls [][2]uint32
	v.SetStructureUseSink(func(e, s uint32) { calls = append(calls, [2]uint32{e, s}) })
	ref := InspectionSubject{InspectionStructure, 7}
	inspectionHover(t, a, v, ref)
	if name, ok := v.missionHoverCursor(); !ok || name != "town" {
		t.Fatal("usable cursor", name, ok)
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
	if len(calls) != 1 || calls[0] != [2]uint32{1, 7} || len(v.sel) != 1 || v.sel[0] != 1 {
		t.Fatal("one click identity/selection", calls, v.sel)
	}
	v.missionScreen.Pointer.BookCastUsesTown = true
	v.showSpellBar()
	v.selectedSpell = 1
	v.armBookSpell()
	if name, ok := v.armedMissionCursorAt(x, y); !ok || name != "town" {
		t.Fatal("book over usable structure", name, ok)
	}
	for _, edge := range []string{"press", "release"} {
		if err = a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	if len(calls) != 2 || calls[1] != [2]uint32{1, 7} {
		t.Fatal("book displaced use", calls)
	}
	for _, clear := range []func(){
		func() { v.entities[0].PlayerCharacter = false },
		func() {
			v.entities[0].PlayerCharacter = true
			v.structureStates[0].UseAdmission = structureAdmission(28, image.Point{})
		},
	} {
		clear()
		if name, ok := v.missionHoverCursor(); ok && name == "town" {
			t.Fatal("unsupported actor/class admitted use")
		}
	}
}
