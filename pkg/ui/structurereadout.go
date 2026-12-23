package ui

import (
	"fmt"
	"image"
	"image/color"

	"againrom/pkg/render/text"
)

// Widget 8 centres three structure lines on the card face (MENU-071).
const (
	readoutRightInset = 0x58
	readoutNameY      = 0x1c
	readoutCaptionY   = 0x2c
	readoutRatioY     = 0x36
	readoutShadow     = 1
	// readoutHealthString is main.txt's global string 19, the word Health.
	readoutHealthString = 19
)

var (
	// readoutNameInk is entry 15 of the ramp the name and the caption share.
	readoutNameInk = color.RGBA{R: 185, G: 159, B: 73, A: 255}
	// readoutRatioInk is entry 15 of the ratio's own ramp.
	readoutRatioInk = color.RGBA{R: 107, G: 154, B: 120, A: 255}
)

type structureReadoutKey struct {
	lines [3]string
	font  *text.Font
}

// selectableStructure is whether a plain click selects the structure under it:
// its class is not Indestructible and the structure answers a hover hit
// (MISSION-065).
func (v *Viewer) selectableStructure(ref InspectionSubject) bool {
	if ref.Kind != InspectionStructure {
		return false
	}
	c := v.structureInfo[ref.ID]
	if c == nil || c.Indestructible {
		return false
	}
	_, exists := v.inspectionPanel(ref)
	return exists
}

// selectedStructure is the structure a plain click selected, while no unit is
// selected: the selection holds one object, so any selected unit replaces it.
func (v *Viewer) selectedStructure() (InspectionSubject, bool) {
	if v.selStructure.Kind != InspectionStructure || len(v.sel) != 0 {
		return InspectionSubject{}, false
	}
	if _, exists := v.inspectionPanel(v.selStructure); !exists {
		return InspectionSubject{}, false
	}
	return v.selStructure, true
}

// readoutStructure is the object widget 8 reads: the hovered object whenever
// one resolves, else the single selected structure. Only a structure draws a
// readout; any other hovered class draws nothing here (MENU-070).
func (v *Viewer) readoutStructure() (InspectionSubject, bool) {
	if ref, hover := v.hoveredObject(); hover {
		return ref, ref.Kind == InspectionStructure
	}
	return v.selectedStructure()
}

// structureReadoutLines are the three lines for a structure: the building.txt
// name of its class, the word Health and current/maximum health (MENU-071,
// MENU-072). A zero maximum reads 1000.
func (v *Viewer) structureReadoutLines(ref InspectionSubject) ([3]string, bool) {
	panel, ok := v.inspectionPanel(ref)
	if !ok {
		return [3]string{}, false
	}
	maxHP := panel.MaxHP
	if maxHP == 0 {
		maxHP = 1000
	}
	return [3]string{panel.Name, v.words.PanelCaptions[readoutHealthString], fmt.Sprintf("%d/%d", panel.HP, maxHP)}, true
}

// structureReadoutLayout is the three centred lines as a placed panel layout:
// one row per line at its relative height, its own centred x a value of the
// row, the shadow and the two inks the layout's. The name and the caption are
// the rows' labels and the ratio is the row's value. It is false when the font
// has no room for the lines.
func structureReadoutLayout(lines [3]string, f *text.Font) (PanelLayout, bool) {
	if f == nil || f.Height() <= 0 {
		return PanelLayout{}, false
	}
	width := 0
	for _, l := range lines {
		w, _ := f.Measure(l)
		width = max(width, w, f.Advance(l))
	}
	if width <= 0 {
		return PanelLayout{}, false
	}
	fields := [3]PanelField{PanelFieldName, PanelFieldHealthHeading, PanelFieldHealth}
	ys := [3]int{0, readoutCaptionY - readoutNameY, readoutRatioY - readoutNameY}
	rows := make([]PanelRow, len(lines))
	for i, l := range lines {
		w, _ := f.Measure(l)
		rows[i] = PanelRow{Field: fields[i], At: image.Pt(width/2-w/2, ys[i])}
		if fields[i] != PanelFieldHealth {
			rows[i].Label = l
		}
	}
	return PanelLayout{
		Size:       image.Pt(width+readoutShadow, ys[2]+f.Height()+readoutShadow),
		Background: &image.RGBA{},
		LabelColor: readoutNameInk,
		ValueColor: readoutRatioInk,
		Shadow:     &TextShadow{Ink: messageShadowColor, At: image.Pt(readoutShadow, readoutShadow)},
		Rows:       rows,
	}, true
}

// composeStructureReadout draws the three lines through the panel's own row
// resolver and painter.
func composeStructureReadout(lines [3]string, f *text.Font) *image.RGBA {
	l, ok := structureReadoutLayout(lines, f)
	if !ok {
		return nil
	}
	return composeRows(l, f, rowReader{text: func(field PanelField) (string, bool) {
		if field == PanelFieldHealth {
			return lines[2], true
		}
		return "", true
	}})
}

// structureReadoutShown is the readout's lines and the card box they stand in,
// or false without a card font, room for the card or a structure.
func (v *Viewer) structureReadoutShown() (lines [3]string, box image.Rectangle, ok bool) {
	if v.cardFont() == nil {
		return lines, box, false
	}
	if box, ok = missionCardBoxRect(image.Pt(v.frameW, v.frameH)); !ok {
		return lines, box, false
	}
	ref, ok := v.readoutStructure()
	if !ok {
		return lines, box, false
	}
	if lines, ok = v.structureReadoutLines(ref); ok {
		_, ok = structureReadoutLayout(lines, v.cardFont())
	}
	return lines, box, ok
}

// structureReadoutPresent anchors the centred lines to the card box, or
// returns false where structureReadoutShown does.
func (v *Viewer) structureReadoutPresent() (*image.RGBA, image.Point, bool) {
	lines, box, ok := v.structureReadoutShown()
	if !ok {
		return nil, image.Point{}, false
	}
	f := v.cardFont()
	pic := v.structHUD.present(structureReadoutKey{lines: lines, font: f}, recorded(func() *image.RGBA { return composeStructureReadout(lines, f) }))
	if pic == nil {
		return nil, image.Point{}, false
	}
	halfWidth := (pic.Bounds().Dx() - readoutShadow) / 2
	return pic, image.Pt(box.Max.X-readoutRightInset-halfWidth, box.Min.Y+readoutNameY), true
}
