package ui

import "image"

type WornCell struct {
	Slot int
	Icon *image.RGBA
	Info []string
	Box  image.Rectangle
}

func wornCells(icons [PanelWornSlots]*image.RGBA, info [PanelWornSlots][]string, extra []WornCell, area image.Rectangle, compact bool) []WornCell {
	var cells []WornCell
	for i, pic := range icons {
		if compact && pic == nil && len(info[i]) == 0 {
			continue
		}
		cells = append(cells, WornCell{Slot: i + 1, Icon: pic, Info: info[i]})
	}
	cells = append(cells, extra...)
	size := invCellSize
	if compact {
		size = 26
	}
	for size > 4 && max(1, area.Dx()/size)*(area.Dy()/size) < len(cells) {
		size--
	}
	cols := max(1, area.Dx()/size)
	for i := range cells {
		x := area.Min.X + i%cols*size
		y := area.Min.Y + i/cols*size
		cells[i].Box = image.Rect(x, y, x+size, y+size)
	}
	return cells
}

// WornGoods are what the small cells over a town figure show: the pictures and
// texts of the twelve slots and the items of added places. With none of those
// there are no cells.
type WornGoods struct {
	Icon  [PanelWornSlots]*image.RGBA
	Info  [PanelWornSlots][]string
	Extra []WornCell
}

func (g WornGoods) cells(figure image.Rectangle) []WornCell {
	if len(g.Extra) == 0 {
		return nil
	}
	figure.Min.Y = max(figure.Min.Y, figure.Max.Y-78)
	return wornCells(g.Icon, g.Info, g.Extra, figure, true)
}

func drawWornCells(dst *image.RGBA, cells []WornCell) {
	for _, c := range cells {
		pic := c.Icon
		if pic != nil {
			b := pic.Bounds()
			side := min(c.Box.Dx(), c.Box.Dy()) - 2
			if max(b.Dx(), b.Dy()) > side {
				x, y := max(1, b.Dx()*side/max(b.Dx(), b.Dy())), max(1, b.Dy()*side/max(b.Dx(), b.Dy()))
				small := image.NewRGBA(image.Rect(0, 0, x, y))
				for j := range y {
					for i := range x {
						small.SetRGBA(i, j, pic.RGBAAt(b.Min.X+i*b.Dx()/x, b.Min.Y+j*b.Dy()/y))
					}
				}
				pic = small
			}
		}
		drawInventoryCell(dst, c.Box, pic, invCellBorder)
	}
}

func wornIcon(extra []WornCell, index int) *image.RGBA {
	for _, c := range extra {
		if c.Slot == index+1 {
			return c.Icon
		}
	}
	return nil
}
