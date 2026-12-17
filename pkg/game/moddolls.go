package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"

	"againrom/pkg/data"
	"againrom/pkg/mod"
)

// dollPictureSize is the size of a mod doll's picture: the figure sheets the
// worn layers are drawn over.
func dollPictureSize() image.Point { return image.Pt(data.PortraitW, data.PortraitH) }

// encodeDollSheet is a mod doll's PNG as the figure sheet the game reads: a
// 160x240 PNG whose pixels are fully clear or fully opaque and which holds at
// most 256 colours. The error says why the picture is refused.
func encodeDollSheet(b []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("not a readable PNG: %v", err)
	}
	want := dollPictureSize()
	if got := img.Bounds().Size(); got != want {
		return nil, fmt.Errorf("the picture is %dx%d; a doll's picture is %dx%d", got.X, got.Y, want.X, want.Y)
	}
	var palette [256][3]uint8
	index := map[[3]uint8]uint8{}
	pixels := make([]int, want.X*want.Y)
	for y := 0; y < want.Y; y++ {
		for x := 0; x < want.X; x++ {
			r, g, bl, a := img.At(img.Bounds().Min.X+x, img.Bounds().Min.Y+y).RGBA()
			switch a {
			case 0:
				pixels[y*want.X+x] = -1
				continue
			case 0xffff:
			default:
				return nil, fmt.Errorf("pixel %d,%d is partly clear; a doll's pixels are clear or opaque", x, y)
			}
			c := [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8)}
			i, ok := index[c]
			if !ok {
				if len(index) == len(palette) {
					return nil, fmt.Errorf("the picture holds more than %d colours", len(palette))
				}
				i = uint8(len(index))
				index[c] = i
				palette[i] = c
			}
			pixels[y*want.X+x] = int(i)
		}
	}
	var block []byte
	for at := 0; at < len(pixels); {
		clear := pixels[at] < 0
		end := at
		for end < len(pixels) && end-at < 63 && (pixels[end] < 0) == clear {
			end++
		}
		if clear {
			block = append(block, 0x80|byte(end-at))
		} else {
			block = append(block, byte(end-at))
			for _, p := range pixels[at:end] {
				block = append(block, byte(p))
			}
		}
		at = end
	}
	out := make([]byte, 0, 1024+12+len(block)+4)
	for _, c := range palette {
		out = append(out, c[2], c[1], c[0], 0)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(want.X))
	out = binary.LittleEndian.AppendUint32(out, uint32(want.Y))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(block)))
	out = append(out, block...)
	return binary.LittleEndian.AppendUint32(out, 1|0x80000000), nil
}

// setModDolls serves each mod doll as the base figure sheet of its figure
// folder and face, so every reader of a doll (play, a loaded game, the
// editor) reads it through the archives like an install's sheet. A face the
// install already carries is refused.
func (f *FrontEnd) setModDolls(d mod.DollData) error {
	if d.Empty() {
		return nil
	}
	if f.Archives == nil || f.Archives.Containers == nil {
		return fmt.Errorf("the install has no figure folders for the mods' dolls")
	}
	files := f.modFileLayer(mod.Precedence{}, nil)
	for _, r := range d.Dolls {
		address := graphicsPrefix + data.ItemFigureBasePath(data.FigureDir(r.Figure), int(r.Face))
		if installHas(files.fs, address) && files.owners[mod.FoldAddress(address)].mod == "" {
			return r.Errorf("the install already has the doll of %s face %d", r.Figure, r.Face)
		}
		sheet, err := encodeDollSheet(r.PictureBytes)
		if err != nil {
			return r.Errorf("picture %q: %v", r.Picture, err)
		}
		if err := files.serveBytes(r.Mod, r.File, address, sheet); err != nil {
			return err
		}
	}
	return nil
}

// decodeDollPreview is the picture a Dolls page shows for a doll's PNG,
// refused unless it is a PNG of the doll's size.
func decodeDollPreview(b []byte) (*image.RGBA, error) {
	return decodeFixedPicture(b, dollPictureSize(), wordRef("editor.doll.err.size"))
}
