package game

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"maps"
	"slices"

	"againrom/pkg/mod"
	terrain "againrom/pkg/render/terrain"
)

// firstFreeObjectByte is the placement byte after the install's highest
// object class.
func firstFreeObjectByte(set *terrain.StaticSet) int {
	for b := 0xff; b >= 1; b-- {
		if set.Classes[b] != nil {
			return b + 1
		}
	}
	return 1
}

// modObjectBytes are the n placement bytes a mod's rows take, in order: the
// free bytes from first up to 255.
func modObjectBytes(first, n int) ([]int, error) {
	free := 256 - first
	if free < 0 {
		free = 0
	}
	if n > free {
		return nil, fmt.Errorf("the mods declare %d objects and the install leaves room for %d", n, free)
	}
	ids := make([]int, n)
	for i := range ids {
		ids[i] = first + i
	}
	return ids, nil
}

// setModObjects adds the mods' object rows to the install's object set,
// each at its placement byte, so a map's object grid and the editor's
// objects list draw and place them as an install class.
func (f *FrontEnd) setModObjects(d mod.Data) ([]mod.Override, error) {
	if d.Objects.Empty() {
		return nil, nil
	}
	records, overrides, err := mod.MergeObjects(d.Objects)
	if err != nil {
		return nil, err
	}
	if f.Statics == nil {
		return nil, errors.New("the install has no object registry for the mods to add to")
	}
	ordinals := mod.ObjectIDs(d.Objects)
	ids, err := modObjectBytes(firstFreeObjectByte(f.Statics), len(ordinals))
	if err != nil {
		return nil, err
	}
	set := *f.Statics
	for _, o := range records {
		b := ids[ordinals[o.Key]]
		class, err := modObjectClass(o, objectName(d, f.Archives, o))
		if err != nil {
			return nil, err
		}
		set.Classes[b] = class
	}
	f.Statics = &set
	return overrides, nil
}

// objectName is the name the row's name key has in the mod's strings, else
// the row's own text.
func objectName(d mod.Data, a *Archives, o mod.Object) string {
	if a != nil {
		if t, ok := d.Strings[string(a.Base.Profile.Language)][o.Name]; ok {
			return t
		}
	}
	for _, l := range slices.Sorted(maps.Keys(d.Strings)) {
		if t, ok := d.Strings[l][o.Name]; ok {
			return t
		}
	}
	return o.Name
}

// modObjectClass is the class one object row declares: its PNG as the one
// frame, centred on the cell with its bottom edge on the cell's bottom.
func modObjectClass(o mod.Object, name string) (*terrain.StaticClass, error) {
	bad := func(field string, err error) error {
		return o.Errorf(field, "object %q: %v", o.Key, err)
	}
	img, err := png.Decode(bytes.NewReader(o.PictureBytes))
	if err != nil {
		return nil, bad("picture", fmt.Errorf("not a readable PNG: %v", err))
	}
	bounds := img.Bounds()
	pw, ph := bounds.Dx(), bounds.Dy()
	if pw < 1 || pw > mod.MaxObjectSide || ph < 1 || ph > mod.MaxObjectSide {
		return nil, bad("picture", fmt.Errorf("the picture is %dx%d; each side must be 1 to %d pixels", pw, ph, mod.MaxObjectSide))
	}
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
