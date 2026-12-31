package game

import "image"

// The first game's marker art is a sheet of the whole map whose opaque patch
// holds the marker painted on the map's own ground, a colour or two off where
// the sheet's palette rounds it. These separate the two (DIV-8043).
const (
	// markerGroundNear is the largest channel difference from the map at which
	// a patch pixel still counts as ground.
	markerGroundNear = 32
	// A connected piece is part of the marker when it has markerPieceSize
	// pixels, markerPieceStrong of them farther than markerGroundFar.
	markerGroundFar   = 56
	markerPieceSize   = 6
	markerPieceStrong = 2
	// markerHoleSize is the largest enclosed gap that stays with the marker:
	// its own paint that happens to match the ground under it.
	markerHoleSize = 60
)

// markerAlone is the marker of sheet without the ground of frame it was painted on.
// A sheet of another size than frame, or one whose patch edge is mostly unlike
// frame, holds no ground of it and is answered as it is.
func markerAlone(sheet *image.RGBA, frame image.Image) *image.RGBA {
	b := sheet.Bounds()
	ground, ok := frame.(*image.RGBA)
	if !ok || ground.Bounds() != b {
		return sheet
	}
	w, h := b.Dx(), b.Dy()
	opaque, far := make([]bool, w*h), make([]int, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p, g := sheet.RGBAAt(b.Min.X+x, b.Min.Y+y), ground.RGBAAt(b.Min.X+x, b.Min.Y+y)
			opaque[y*w+x] = p.A != 0
			far[y*w+x] = max(int(p.R)-int(g.R), int(g.R)-int(p.R), int(p.G)-int(g.G), int(g.G)-int(p.G),
				int(p.B)-int(g.B), int(g.B)-int(p.B))
		}
	}
	// pieces calls fn with each connected piece of the pixels in holds; edge
	// says that the piece reaches the picture's edge.
	pieces := func(in func(int) bool, diagonal bool, fn func(piece []int, edge bool)) {
		seen := make([]bool, w*h)
		for start := range seen {
			if seen[start] || !in(start) {
				continue
			}
			seen[start] = true
			piece, edge := []int{start}, false
			for i := 0; i < len(piece); i++ {
				x, y := piece[i]%w, piece[i]/w
				edge = edge || x == 0 || y == 0 || x == w-1 || y == h-1
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := x+dx, y+dy
						if !diagonal && dx != 0 && dy != 0 || nx < 0 || ny < 0 || nx >= w || ny >= h {
							continue
						}
						if n := ny*w + nx; !seen[n] && in(n) {
							seen[n] = true
							piece = append(piece, n)
						}
					}
				}
			}
			fn(piece, edge)
		}
	}
	rim, rimGround := 0, 0
	for i := range opaque {
		x, y := i%w, i/w
		if opaque[i] && (x == 0 || y == 0 || x == w-1 || y == h-1 || !opaque[i-1] || !opaque[i+1] || !opaque[i-w] || !opaque[i+w]) {
			rim++
			if far[i] <= markerGroundNear {
				rimGround++
			}
		}
	}
	if 2*rimGround <= rim {
		return sheet
	}
	marker := make([]bool, w*h)
	pieces(func(i int) bool { return opaque[i] && far[i] > markerGroundNear }, true, func(piece []int, _ bool) {
		strong := 0
		for _, i := range piece {
			if far[i] > markerGroundFar {
				strong++
			}
		}
		if len(piece) >= markerPieceSize && strong >= markerPieceStrong {
			for _, i := range piece {
				marker[i] = true
			}
		}
	})
	pieces(func(i int) bool { return !marker[i] }, false, func(piece []int, edge bool) {
		if !edge && len(piece) <= markerHoleSize {
			for _, i := range piece {
				marker[i] = opaque[i]
			}
		}
	})
	out := image.NewRGBA(b)
	for i, keep := range marker {
		if keep {
			out.SetRGBA(b.Min.X+i%w, b.Min.Y+i/w, sheet.RGBAAt(b.Min.X+i%w, b.Min.Y+i/w))
		}
	}
	return out
}
