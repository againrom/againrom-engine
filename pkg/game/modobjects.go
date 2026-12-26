package game

import (
	"image"
	"image/color"

	"againrom/pkg/mod"
	terrain "againrom/pkg/render/terrain"
)

// objectClassKind is the Objects kind: its classes join the install's object
// set at placement bytes.
var objectClassKind = modClassKind[mod.Object, *terrain.StaticClass]{
	noun: "objects", registry: "object", behaviour: false,
	declared: func(d mod.Data) []mod.Object { return d.Objects.Objects },
	rows: func(d mod.Data) ([]mod.Object, []mod.Override, map[string]int, error) {
		records, overrides, err := mod.MergeObjects(d.Objects)
		return records, overrides, mod.ObjectIDs(d.Objects), err
	},
	key:     func(o mod.Object) string { return o.Key },
	nameKey: func(o mod.Object) string { return o.Name },
	build:   func(_ int, o mod.Object, name string) (*terrain.StaticClass, error) { return modObjectClass(o, name) },
	open: func(f *FrontEnd) (int, func([]int, []mod.Object, []*terrain.StaticClass, []int) error, bool) {
		if f.Statics == nil {
			return 0, nil, false
		}
		return firstFreeObjectID(f.Statics), func(placed []int, _ []mod.Object, classes []*terrain.StaticClass, _ []int) error {
			set := *f.Statics
			for i, class := range classes {
				set.Classes[placed[i]] = class
			}
			f.Statics = &set
			return nil
		}, true
	},
}

// firstFreeObjectID is the placement byte after set's highest class.
func firstFreeObjectID(set *terrain.StaticSet) int {
	return firstFreeClassID(len(set.Classes), func(id int) bool { return set.Classes[id] != nil }, 0)
}

// modObjectClass is the class one object row declares: its PNG as the one
// frame, centred on the cell with its bottom edge on the cell's bottom.
func modObjectClass(o mod.Object, name string) (*terrain.StaticClass, error) {
	bad := func(field string, err error) error {
		return o.Errorf(field, "object %q: %v", o.Key, err)
	}
	img, err := decodeModPicture(o.PictureBytes, objectPictureRule)
	if err != nil {
		return nil, bad("picture", err)
	}
	bounds := img.Bounds()
	pw, ph := bounds.Dx(), bounds.Dy()
	frame := objectFrame(img)
	return &terrain.StaticClass{
		Name:       name,
		Tree:       o.Tree,
		Width:      pw,
		Height:     ph,
		CenterX:    pw / 2,
		CenterY:    ph - terrain.CellSize/2,
		FireObject: -1,
		Frame:      frame,
		Frames:     []*terrain.StaticFrame{frame},
		Index:      0,
	}, nil
}

// objectFrame is the one frame an object picture draws: its pixels in
// row-major order under one palette.
func objectFrame(img image.Image) *terrain.StaticFrame {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	px := make([]color.NRGBA, 0, w*h)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			px = append(px, color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
		}
	}
	return cellFrames([][]color.NRGBA{px}, w, h)[0]
}
