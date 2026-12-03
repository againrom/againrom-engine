package ui

import (
	"image"
	"image/draw"
	"unicode/utf8"

	"againrom/pkg/render/debugtext"
	"againrom/pkg/render/frame"
)

func (f *flow) composeTownList(msg string) *image.RGBA {
	town, list := f.town, f.townList
	pix := image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))
	draw.Draw(pix, pix.Bounds(), image.NewUniform(pickerBackground), image.Point{}, draw.Src)
	print := func(s string, x, y int) {
		if f.menuFont == nil {
			debugtext.Draw(pix, s, x, y)
			return
		}
		f.menuFont.Draw(pix, s, x, y, townShellText)
	}
	rowText := func(i int) string {
		s := list.RowText(i)
		if f.menuFont != nil && utf8.ValidString(s) {
			return f.menuText(s)
		}
		return s
	}
	button := func(r image.Rectangle, selected bool) {
		drawPushButton(pix, nil, pushButton{Rect: r, Style: &pushButtonRowList, Selected: selected})
	}
	print(clipRunes(town.Header(), pickerCols),
		pickerLeft, pickerHeaderY)

	top, n := list.Visible()
	y := pickerTop + (n+1)*pickerLine
	if atTownSquare(town) {
		for i := 0; i < n && i < 4; i++ {
			x, by, w, h := townSquareRect(i)
			button(image.Rect(x, by, x+w, by+h), list.Selection() == i)
			print(rowText(i), x+14, by+h/2-8)
		}
		y = townSquareTop + 2*(townSquareH+townSquareGap) + pickerLine
	} else {
		for k := 0; k < n; k++ {
			row := top + k
			by := pickerTop + k*pickerLine - 1
			if list.Rows()[row].Choosable {
				button(image.Rect(pickerLeft-6, by, pickerLeft-6+580, by+pickerLine-1),
					list.Selection() == row)
			}
			print(rowText(row), pickerLeft, pickerTop+k*pickerLine)
		}
	}

	// The footer starts one blank line under the last row drawn.
	for _, line := range town.Footer() {
		if y+pickerLine > pickerMessageY {
			break
		}
		print(clipRunes(line, pickerCols), pickerLeft, y)
		y += pickerLine
	}

	if msg != "" {
		print(clipRunes(msg, pickerCols), pickerLeft, pickerMessageY)
	}
	return pix
}
