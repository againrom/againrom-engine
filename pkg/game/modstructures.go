package game

import (
	"fmt"
	"image"
	"image/color"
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

// modClassKind is one sort of mod class row: the ids its classes take, the
// install registry they join and how a class is built from a row. Every
// field is set by every kind.
type modClassKind[R, C any] struct {
	noun      string // the rows, as a refusal names them
	registry  string // the install registry the rows join, as a refusal names it
	behaviour bool   // the ids skip those the world reads as behaviour
	declared  func(mod.Data) []R
	rows      func(mod.Data) (rows []R, overrides []mod.Override, ordinals map[string]int, err error)
	key       func(R) string
	nameKey   func(R) string
	build     func(id int, r R, name string) (C, error)
	// open answers the first free id of the install's registry and the join
	// of the built classes to it; ok is false for an install with no registry.
	open func(f *FrontEnd) (first int, join func(placed []int, rows []R, classes []C, ids []int) error, ok bool)
}

// structureClassKind is the Structures kind: its classes join the structure
// set and the Buildings table.
var structureClassKind = modClassKind[mod.Structure, *terrain.StructureClass]{
	noun: "structures", registry: "structure", behaviour: true,
	declared: func(d mod.Data) []mod.Structure { return d.Structures.Structures },
	rows: func(d mod.Data) ([]mod.Structure, []mod.Override, map[string]int, error) {
		records, overrides, err := mod.MergeStructures(d.Structures)
		return records, overrides, mod.StructureIDs(d.Structures), err
	},
	key:     func(s mod.Structure) string { return s.Key },
	nameKey: func(s mod.Structure) string { return s.Name },
	build: func(id int, s mod.Structure, name string) (*terrain.StructureClass, error) {
		return modStructureClass(int32(id), s, name)
	},
	open: func(f *FrontEnd) (int, func([]int, []mod.Structure, []*terrain.StructureClass, []int) error, bool) {
		if f.Structures == nil || f.Table == nil {
			return 0, nil, false
		}
		return firstFreeStructureID(f.Structures, f.Table.Buildings), func(placed []int, records []mod.Structure, classes []*terrain.StructureClass, ids []int) error {
			set := *f.Structures
			rows := map[int]data.OverlayRow{}
			for i, s := range records {
				set.Classes[placed[i]] = classes[i]
				rows[placed[i]] = data.OverlayRow{Name: classes[i].Name, Params: modStructureEntry(s)}
				f.showModBuildingName(placed[i], s.Word)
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
			return nil
		}, true
	},
}

// firstFreeStructureID is the class id after the last the install's structure
// set or Buildings table names.
func firstFreeStructureID(set *terrain.StructureSet, buildings data.Collection) int {
	last := 0
	if buildings != nil {
		last = buildings.Len() - 1
	}
	return firstFreeClassID(len(set.Classes), func(id int) bool { return set.Classes[id] != nil }, last)
}

// firstFreeClassID is the id after the highest id below n that present names,
// or after floor when that is higher.
func firstFreeClassID(n int, present func(id int) bool, floor int) int {
	last := floor
	for id := 0; id < n; id++ {
		if id > last && present(id) {
			last = id
		}
	}
	return last + 1
}

// modClassIDs are the count class ids a mod's rows take, in order: the free
// ids from first up to 255, leaving out every id the world reads as behaviour
// where the kind says so.
func modClassIDs(first, count int, noun string, behaviour bool) ([]int, error) {
	ids := make([]int, 0, count)
	for id := first; id < 256 && len(ids) < count; id++ {
		if !behaviour || !sim.BehaviourStructureKind(uint16(id)) {
			ids = append(ids, id)
		}
	}
	if len(ids) < count {
		return ids, fmt.Errorf("the mods declare %d %s and the install leaves room for %d", count, noun, len(ids))
	}
	return ids, nil
}

type modClassRow interface {
	Errorf(field, format string, args ...any) error
}

// setModClasses adds the mods' rows of kind to the install's registry, each
// under its runtime class id, so the map's records resolve, draw, block and
// take damage as an install class does.
func setModClasses[R modClassRow, C any](f *FrontEnd, d mod.Data, kind modClassKind[R, C], record ...func(string, int)) ([]mod.Override, error) {
	records, overrides, ordinals, err := kind.rows(d)
	if err != nil {
		return nil, err
	}
	first, join, ok := kind.open(f)
	if !ok {
		err := fmt.Errorf("the install has no %s registry for the mods to add to", kind.registry)
		if rows := kind.declared(d); len(rows) != 0 {
			return nil, rows[0].Errorf("key", "%v", err)
		}
		return nil, err
	}
	ids, err := modClassIDs(first, len(ordinals), kind.noun, kind.behaviour)
	if err != nil {
		for _, row := range kind.declared(d) {
			if key := kind.key(row); ordinals[key] == len(ids) {
				return nil, row.Errorf("key", "%s %q: %v", kind.registry, key, err)
			}
		}
		return nil, err
	}
	placed := make([]int, len(records))
	classes := make([]C, len(records))
	for i, r := range records {
		placed[i] = ids[ordinals[kind.key(r)]]
		if classes[i], err = kind.build(placed[i], r, kind.nameKey(r)); err != nil {
			return nil, err
		}
	}
	if err := join(placed, records, classes, ids); err != nil {
		return nil, err
	}
	if len(record) > 0 {
		for key, ord := range ordinals {
			record[0](key, ids[ord])
		}
	}
	return overrides, nil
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
	decode := func(field string, raw []byte) (image.Image, error) {
		img, err := decodeModPicture(raw, structureClassRule(s))
		if err != nil {
			return nil, bad(field, err)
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
		rgba, err := modPictureRGBA(s.InfoPicBytes, structureInfoRule)
		if err != nil {
			return nil, bad("info_picture", err)
		}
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
	palette, index, _, _ := bodyPalette(cells)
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

// showModBuildingName gives structure class id the mod's word in the building
// names every card reads, in place of the install's line of that number.
func (f *FrontEnd) showModBuildingName(id int, word string) {
	if word != "" && id < len(f.Words.BuildingNames) {
		f.Words.BuildingNames[id] = EncodeModText(word, f.textSelector())
		words := maps.Clone(f.Table.Mods.BuildingWords)
		if words == nil {
			words = map[int]string{}
		}
		words[id] = word
		f.Table.Mods.BuildingWords = words
	}
}
