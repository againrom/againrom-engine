package ui

import (
	"image"
	"testing"
)

func mapLabelEditor(t *testing.T) *MapEditor {
	t.Helper()
	e := newMapEditorFixture(t)
	e.Layout(1024, 768)
	e.selected, e.objectHidden = -1, true
	e.doc.Records = []InspectionRecord{
		{Kind: KindEnchantment, Spatial: true, Cell: image.Pt(20, 20), Marker: "Lightning marker"},
		{Kind: KindTrigger, Index: 0},
		{Kind: KindTrigger, Index: 1},
	}
	e.doc.Script = &InspectionScriptModel{
		Triggers: []InspectionTrigger{{Record: 1, Name: "First"}, {Record: 2, Name: "Second"}},
		Areas: []InspectionArea{
			{Trigger: 0, Rect: image.Rect(20, 20, 21, 21)},
			{Trigger: 1, Rect: image.Rect(20, 20, 22, 22)},
		},
	}
	e.doc.Viewer.grid.Altitudes = make([]uint8, 2500)
	e.doc.Viewer.cam.SetZoom(1)
	return e
}

func mapLabelAnchor(e *MapEditor, marker bool, at image.Point) {
	ox, oy := e.mapOrigin()
	var x, y float64
	if marker {
		wx, wy := e.cellCenter(e.doc.Records[0].Cell)
		x, y = e.doc.Viewer.cam.WorldToScreen(wx, wy)
		x += 7
	} else {
		sx, sy := e.corner(e.doc.Script.Areas[0].Rect.Min)
		x, y = float64(sx), float64(sy)
	}
	e.doc.Viewer.cam.X += x + ox - float64(at.X)
	e.doc.Viewer.cam.Y += y + oy - float64(at.Y)
}

func TestEditorMapLabelPlaces(t *testing.T) {
	cases := []string{
		"triggers", "markers", "collision", "selected", "popup-left", "popup-covered",
		"trigger-left", "trigger-right", "trigger-top", "trigger-bottom",
		"marker-left", "marker-right", "marker-top", "marker-bottom",
		"heights", "group", "height-occupancy", "height-gesture", "no-font",
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			e := mapLabelEditor(t)
			area := e.mapArea()
			at := area.Min.Add(image.Pt(180, 160))
			marker := false
			switch name {
			case "triggers":
				e.doc.Records[0].Marker = ""
			case "markers":
				e.view.hideAreas = true
			case "collision", "height-occupancy":
				e.doc.Viewer.cam.SetZoom(0.25)
			case "selected":
				e.selected = 1
			case "popup-left", "popup-covered":
				e.message = "Popup over a trigger label"
				p := e.popupRects()
				if len(p) == 0 {
					t.Fatal("missing popup")
				}
				at = p[0].Min.Add(image.Pt(-12, 18))
				if name == "popup-covered" {
					at.X = p[0].Min.X + 5
				}
			case "trigger-left", "marker-left":
				at.X = area.Min.X - 12
			case "trigger-right", "marker-right":
				at.X = area.Max.X - 12
				if name == "trigger-right" {
					at.X = area.Max.X + 3
				}
			case "trigger-top", "marker-top":
				at.Y = area.Min.Y + 3
			case "trigger-bottom", "marker-bottom":
				at.Y = area.Max.Y + 3
			case "height-gesture":
				e.brush.down = true
				ox, oy := e.mapOrigin()
				e.brush.set = &heightSet{target: 93, pointer: at.Sub(image.Pt(int(ox), int(oy)))}
			case "no-font":
				e.font, e.body = nil, nil
			}
			if len(name) >= 7 && name[:7] == "marker-" {
				marker, e.view.hideAreas = true, true
			}
			if len(name) >= 8 && name[:8] == "trigger-" {
				e.doc.Records[0].Marker = ""
			}
			if name == "heights" || name == "height-occupancy" {
				e.view.heights = true
			}
			if name == "group" || name == "height-occupancy" {
				e.groupSel = editorGroup{set: true, group: 17, members: []int{0}}
			}
			mapLabelAnchor(e, marker, at)
			if name == "popup-left" {
				labels := e.mapLabelsOf(labelTrigger)
				if len(labels) != 2 || labels[0].rect.Min.X >= at.X {
					t.Fatalf("popup did not move trigger labels left: %+v", labels)
				}
			}
			if name == "popup-covered" && len(e.mapLabelsOf(labelTrigger)) != 0 {
				t.Fatal("covered trigger was not omitted")
			}
			if name == "collision" {
				triggers, markers := e.mapLabelsOf(labelTrigger), e.mapLabelsOf(labelRecord)
				if len(triggers) != 2 || len(markers) != 1 || markers[0].rect.Min.Y < triggers[1].rect.Max.Y {
					t.Fatalf("collision not exercised: triggers=%+v markers=%+v", triggers, markers)
				}
			}
			if len(name) >= 8 && name[:8] == "trigger-" && len(e.mapLabelsOf(labelTrigger)) != 0 {
				t.Fatal("edge trigger was not omitted")
			}
			if marker {
				labels := e.mapLabelsOf(labelRecord)
				if len(labels) != 1 || labels[0].rect.In(area) {
					t.Fatalf("marker was not clipped: %+v", labels)
				}
			}
		})
	}
}
