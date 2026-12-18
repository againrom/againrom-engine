package game

import (
	"image"
	"image/draw"

	terrain "againrom/pkg/render/terrain"
)

// composeCellSheets is cutCellSheets' inverse for one sheet: cols columns by
// rows rows of frames, row by row from frames, composed into one RGBA of
// cols*CellSize x rows*CellSize. A missing frame leaves its cell clear.
func composeCellSheets(frames []*terrain.StaticFrame, cols, rows int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, cols*terrain.CellSize, rows*terrain.CellSize))
	for i := 0; i < cols*rows && i < len(frames); i++ {
		if frames[i] == nil {
			continue
		}
		col, row := i%cols, i/cols
		cell := image.Rect(col*terrain.CellSize, row*terrain.CellSize, (col+1)*terrain.CellSize, (row+1)*terrain.CellSize)
		draw.Draw(out, cell, frames[i].RGBA(), image.Point{}, draw.Src)
	}
	return out
}
