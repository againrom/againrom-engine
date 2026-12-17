package ui

import (
	"image"
	"image/color"
	"testing"
)

// A class that states its own info window is shown with its name and picture
// though it has no health, and a class that refuses the window is not shown
// though it has health.
func TestStructureClassSaysItsInfoWindow(t *testing.T) {
	a, v := inspectionFixture(t, image.Pt(1024, 768))
	ref := InspectionSubject{InspectionStructure, 7}
	c := v.structureInfo[7]
	c.Name, c.Inspectable = "Stone tower", true
	c.Portrait = solidPic(80, 120, color.RGBA{R: 200, G: 180, B: 120, A: 255})
	v.SetStructures([]MapStructure{{ID: 7, Cell: image.Pt(6, 6)}})
	inspectionHover(t, a, v, ref)
	s, ok := v.InspectionPanel()
	if !ok || s.Name != "Stone tower" {
		t.Fatalf("panel %+v %v", s, ok)
	}
	if fig := v.characterPaneView(true).Figure; fig != c.Portrait {
		t.Fatalf("figure %v, want the class's picture", fig)
	}
	c.NoHover = true
	v.SetStructures([]MapStructure{{ID: 7, Health: 5, MaxHealth: 9, Cell: image.Pt(6, 6)}})
	if _, ok := v.inspectionPanel(ref); ok {
		t.Fatal("a class that refuses the window is shown")
	}
}
