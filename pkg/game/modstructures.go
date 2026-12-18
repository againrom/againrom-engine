package game

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	terrain "againrom/pkg/render/terrain"
	"againrom/pkg/sim"
)

// modStructureNoShadow is a shadow pivot the shadow pass reads as "cast
// none": a mod's class has no shadow shape to shear.
const modStructureNoShadow = 20000

// firstFreeStructureID is the class id after the last the install's
// structure set or Buildings table names.
func firstFreeStructureID(set *terrain.StructureSet, buildings data.Collection) int {
	last := 0
	if buildings != nil {
		last = buildings.Len() - 1
	}
	for id, c := range set.Classes {
		if c != nil && id > last {
			last = id
		}
	}
	return last + 1
}

// setModStructures adds the mods' structure rows to the install's structure
// set and to the Buildings table, each under its runtime class id, so the
// map's type-4 records resolve, draw, block and take damage as an install
// class does.
func (f *FrontEnd) setModStructures(d mod.Data) ([]mod.Override, error) {
	if d.Structures.Empty() {
		return nil, nil
	}
	records, overrides, err := mod.MergeStructures(d.Structures)
	if err != nil {
		return nil, err
	}
	if f.Structures == nil || f.Table == nil {
		return nil, errors.New("the install has no structure registry for the mods to add to")
	}
	ordinals := mod.StructureIDs(d.Structures)
	ids, err := modStructureClassIDs(firstFreeStructureID(f.Structures, f.Table.Buildings), len(ordinals))
	if err != nil {
		return nil, err
	}
	set := *f.Structures
	rows := map[int]data.OverlayRow{}
	for _, s := range records {
		id := ids[ordinals[s.Key]]
		class, err := modStructureClass(int32(id), s, structureName(d, f.Archives, s))
		if err != nil {
			return nil, err
		}
		set.Classes[id] = class
		rows[id] = data.OverlayRow{Name: class.Name, Params: modStructureEntry(s)}
	}
	f.Structures = &set
	f.Table.Buildings = data.NewRowOverlay(f.Table.Buildings, rows)
	kept := f.Table.KeepsOnZeroWord
	f.Table.KeepsOnZeroWord = func(kind uint32) bool {
		if slices.Contains(ids, int(uint8(kind))) {
			return true
		}
		if kept != nil {
			return kept(kind)
		}
		return mapload.DefaultKeepsOnZeroWord(kind)
	}
	return overrides, nil
}

// structureName is the name the row's name key has in the mod's strings,
// else the row's own text.
func structureName(d mod.Data, a *Archives, s mod.Structure) string {
	if a != nil {
		if t, ok := d.Strings[string(a.Base.Profile.Language)][s.Name]; ok {
			return t
		}
	}
	for _, l := range slices.Sorted(maps.Keys(d.Strings)) {
		if t, ok := d.Strings[l][s.Name]; ok {
			return t
		}
	}
	return s.Name
}

// modStructureEntry is the Buildings parameters of a row: its footprint, its
// maximum health and every cell of the footprint blocking and occupied.
func modStructureEntry(s mod.Structure) []int32 {
	cells := s.Width * s.Height
	all := ^uint32(0)
	if cells < 32 {
		all = 1<<cells - 1
	}
	return []int32{int32(s.Width), int32(s.Height), 0, int32(s.Health), int32(all), int32(all), 0, 0}
}

// modStructureClass is the class a row declares: its picture cut into the
// sheet grid, the destroyed picture as the grid's last block, the info
// window's figure and the flags its health and hover give.
func modStructureClass(id int32, s mod.Structure, name string) (*terrain.StructureClass, error) {
	bad := func(field string, err error) error {
		return s.Errorf(field, "structure %q: %v", s.Key, err)
	}
	size := image.Pt(s.Width*terrain.CellSize, s.FullHeight*terrain.CellSize)
	decode := func(field string, raw []byte) (image.Image, error) {
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, bad(field, fmt.Errorf("not a readable PNG: %v", err))
		}
		if got := img.Bounds().Size(); got != size {
			return nil, bad(field, fmt.Errorf("the picture is %dx%d; width %d and full_height %d make it %dx%d", got.X, got.Y, s.Width, s.FullHeight, size.X, size.Y))
		}
		return img, nil
	}
	images := []image.Image{}
	img, err := decode("picture", s.PictureBytes)
	if err != nil {
		return nil, err
	}
	images = append(images, img)
	if len(s.DestroyedBytes) != 0 {
		ruin, err := decode("destroyed", s.DestroyedBytes)
		if err != nil {
			return nil, err
		}
		images = append(images, ruin)
	}
	c := &terrain.StructureClass{
		ID: id, Name: name,
		TileWidth: s.Width, TileHeight: s.Height, FullHeight: s.FullHeight,
		Frames:         cutCellSheets(images, s.Width, s.FullHeight),
		Indestructible: s.Health == 0,
		ShadowY:        modStructureNoShadow,
		SelectionSet:   false,
		NoHover:        s.NoHover,
		Inspectable:    !s.NoHover,
	}
	if len(s.InfoPicBytes) != 0 {
		info, err := png.Decode(bytes.NewReader(s.InfoPicBytes))
		if err != nil {
			return nil, bad("info_picture", fmt.Errorf("not a readable PNG: %v", err))
		}
		if b := info.Bounds(); b.Dx() > mod.MaxInfoWidth || b.Dy() > mod.MaxInfoHeight {
			return nil, bad("info_picture", fmt.Errorf("the picture is %dx%d; the info window holds at most %dx%d", b.Dx(), b.Dy(), mod.MaxInfoWidth, mod.MaxInfoHeight))
		}
		rgba := image.NewRGBA(image.Rect(0, 0, info.Bounds().Dx(), info.Bounds().Dy()))
		draw.Draw(rgba, rgba.Bounds(), info, info.Bounds().Min, draw.Src)
		c.Portrait = rgba
	} else {
		c.Portrait = modStructureOwnPortrait(images[0])
		c.SpritePortrait = true
	}
	return c, nil
}

// modStructureOwnPortrait is the info window picture of a class that states no
// info_picture: its own map picture, scaled to fit the 160x240 figure pane by
// nearest pixel and centred on a see-through canvas, so the pane shows the
// building and not its fallback.
func modStructureOwnPortrait(img image.Image) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, mod.MaxInfoWidth, mod.MaxInfoHeight))
	b := img.Bounds()
	if b.Empty() {
		return out
	}
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if k := min(mod.MaxInfoWidth/w, mod.MaxInfoHeight/h); k >= 1 {
		dw, dh = w*k, h*k
	} else {
		f := min(float64(mod.MaxInfoWidth)/float64(w), float64(mod.MaxInfoHeight)/float64(h))
		dw, dh = max(1, int(float64(w)*f)), max(1, int(float64(h)*f))
	}
	x0, y0 := (mod.MaxInfoWidth-dw)/2, (mod.MaxInfoHeight-dh)/2
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			out.Set(x0+x, y0+y, img.At(b.Min.X+x*w/dw, b.Min.Y+y*h/dh))
		}
	}
	return out
}

// cutCellSheets cuts each image into cols x rows frames of one cell, row by
// row, the images' frames one after the other under one palette.
func cutCellSheets(images []image.Image, cols, rows int) []*terrain.StaticFrame {
	var cells [][]color.NRGBA
	for _, img := range images {
		min := img.Bounds().Min
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				px := make([]color.NRGBA, 0, terrain.CellSize*terrain.CellSize)
				for y := 0; y < terrain.CellSize; y++ {
					for x := 0; x < terrain.CellSize; x++ {
						px = append(px, color.NRGBAModel.Convert(img.At(min.X+c*terrain.CellSize+x, min.Y+r*terrain.CellSize+y)).(color.NRGBA))
					}
				}
				cells = append(cells, px)
			}
		}
	}
	return cellFrames(cells, terrain.CellSize, terrain.CellSize)
}

// cellFrames converts each width x height grid of pixels to one frame under
// one palette: an alpha-0 pixel is a hole and every other pixel is opaque.
func cellFrames(cells [][]color.NRGBA, width, height int) []*terrain.StaticFrame {
	palette, index := bodyPalette(cells)
	out := make([]*terrain.StaticFrame, len(cells))
	for i, px := range cells {
		f := &terrain.StaticFrame{Width: width, Height: height, Palette: palette,
			Pixels: make([]terrain.StaticPixel, len(px))}
		for k, p := range px {
			if p.A != 0 {
				f.Pixels[k] = terrain.StaticPixel{Index: index(p), Opaque: true}
			}
		}
		out[i] = f
	}
	return out
}

// modStructureClassIDs are the n class ids a mod's rows take, in order: the
// free ids from first on, leaving out every id the world reads as behaviour.
func modStructureClassIDs(first, n int) ([]int, error) {
	ids := make([]int, 0, n)
	for id := first; id < 256 && len(ids) < n; id++ {
		if !sim.BehaviourStructureKind(uint16(id)) {
			ids = append(ids, id)
		}
	}
	if len(ids) < n {
		return nil, fmt.Errorf("the mods declare %d structures and the install leaves room for %d", n, len(ids))
	}
	return ids, nil
}
