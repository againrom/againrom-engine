package ui

import (
	"image"
	"testing"
)

func TestStripCellsFitOrScroll(t *testing.T) {
	box := image.Rect(0, 0, 400, 80)
	fit, first := stripCells(box, 4, 3, 20)
	if len(fit) != 6 || !fit[0].Empty() || !fit[1].Empty() || first != 0 {
		t.Fatalf("four cells of 80 must fit with no arrows: %v first %d", fit, first)
	}
	wide, first := stripCells(box, 20, 99, 20)
	shown := len(wide) - 2
	if wide[0].Empty() || wide[1].Empty() || shown != 4 || first != 16 {
		t.Fatalf("twenty cells must scroll with arrows, last page from 16: shown %d first %d", shown, first)
	}
	for _, c := range wide[2:] {
		if !c.In(box) {
			t.Fatalf("cell %v outside %v", c, box)
		}
	}
}

func TestStripRowOpensOnTheChosenCell(t *testing.T) {
	f := InspectionField{Key: "face", Choices: []InspectionChoice{{Value: 0}, {Value: 5}, {Value: 9}}, Icons: map[int64]*image.RGBA{9: image.NewRGBA(image.Rect(0, 0, 2, 2))}}
	e := &MapEditor{}
	row := e.stripRow(popupRow{Kind: popupChoice, Choices: f.Choices}, f, "9")
	if row.Kind != popupStrip || row.Selected != 2 || row.First != 1 || row.Pictures[2] == nil || row.Pictures[1] != nil {
		t.Fatalf("strip row: %+v", row)
	}
	e.modStripTop = map[string]int{"face": 0}
	if e.stripRow(row, f, "9").First != 0 {
		t.Fatal("a scrolled strip keeps its place")
	}
}
