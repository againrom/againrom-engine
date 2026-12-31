package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"path"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/bmp"
	"againrom/pkg/formats/pal"
	"againrom/pkg/formats/spr16"
	"againrom/pkg/mod"
	terrain "againrom/pkg/render/terrain"
	"againrom/pkg/words"
)

// modPictureFormat is the file format a kind of mod picture takes.
type modPictureFormat uint8

const (
	picturePNG modPictureFormat = iota
	pictureBMP
	pictureEither // a BMP when the bytes begin "BM", else a PNG
)

// modPictureSize is how a kind of mod picture limits its size.
type modPictureSize uint8

const (
	sizeFree  modPictureSize = iota
	sizeExact                // exactly w x h pixels
	sizeMax                  // 1 to w pixels wide and 1 to h pixels high
	sizeGrid                 // whole cells of w pixels, at most h cells a side (0 for no bound) and cells cells in all (0 for no bound)
)

// modPictureBacking is what a PNG is drawn over.
type modPictureBacking uint8

const (
	backingNone  modPictureBacking = iota // the decoded picture as it is
	backingBlack                          // a PNG drawn over black, into an RGBA
)

// modPictureRule is one kind of mod picture: its format, its size, what it
// is drawn over and the words of its refusals. A word or text that is empty
// leaves the refusal to the English default.
type modPictureRule struct {
	format   modPictureFormat
	bmpBits  int // the bits per pixel a BMP is read at; 0 reads the depth its own header states
	indices  *image.Paletted
	size     modPictureSize
	w, h     int
	cells    int
	backing  modPictureBacking
	crop     bool    // a size refusal keeps the picture so an import can offer a crop
	notPNG   wordRef // the refusal of bytes that are not a PNG
	sizeWord wordRef // the refusal of another size, given the size it is and the two limits
	sizeText string  // the same in English, a format over the same four numbers
}

// wrongPictureSize is the refusal of a picture of another size than the kind
// takes. It keeps the size it is and, for a kind that offers a crop, the
// picture and the size wanted, so an import can cut the wanted size out of it.
type wrongPictureSize struct {
	refusal error
	picture image.Image
	want    image.Point
	crop    bool
	got     image.Point
	aligned bool // a grid kind: the sides are whole cells
	count   int  // a grid kind: the cells in the picture
}

func (e *wrongPictureSize) Error() string { return e.refusal.Error() }
func (e *wrongPictureSize) Unwrap() error { return e.refusal }

// decodeModPicture is the picture b holds under rule, or the refusal of it.
// A PNG's size is read from its header before its pixels are decoded, except
// where the refusal keeps the picture.
func decodeModPicture(b []byte, rule modPictureRule) (image.Image, error) {
	if rule.format == pictureBMP || rule.format == pictureEither && bytes.HasPrefix(b, []byte("BM")) {
		bits := rule.bmpBits
		if bits == 0 {
			bits = bmpDepth(b)
		}
		img, err := decodeBMPPicture(b, bits)
		if err != nil {
			return nil, err
		}
		if err := rule.checkSize(img.Bounds().Size(), img); err != nil {
			return nil, err
		}
		return img, nil
	}
	if !rule.crop {
		if err := rule.takesHeader(bytes.NewReader(b)); err != nil {
			return nil, err
		}
	}
	img, err := mod.DecodePNG(b)
	if large := (*mod.WordRefusal)(nil); errors.As(err, &large) {
		return nil, err
	}
	if err != nil {
		return nil, rule.notPNGError(err)
	}
	if rule.crop {
		if err := rule.checkSize(img.Bounds().Size(), img); err != nil {
			return nil, err
		}
	}
	if rule.bmpBits == bmp.IndexedBitsPerPixel {
		return indexedModPicture(img, rule.indices)
	}
	if rule.backing == backingBlack {
		out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		draw.Draw(out, out.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
		return out, nil
	}
	return img, nil
}

// takesHeader is the refusal of the PNG b by its header alone, which it reads
// up to the pixels.
func (r modPictureRule) takesHeader(b io.Reader) error {
	cfg, err := png.DecodeConfig(b)
	if err != nil {
		return r.notPNGError(err)
	}
	return r.checkSize(image.Pt(cfg.Width, cfg.Height), nil)
}

// takes is the refusal of b under the rule, nil for a picture it takes.
func (r modPictureRule) takes(b []byte) error {
	_, err := decodeModPicture(b, r)
	return err
}

// modPictureRGBA is decodeModPicture's picture copied into an RGBA at the
// origin.
func modPictureRGBA(b []byte, rule modPictureRule) (*image.RGBA, error) {
	img, err := decodeModPicture(b, rule)
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out, nil
}

func (r modPictureRule) notPNGError(err error) error {
	if r.notPNG != "" {
		return wordErr(string(r.notPNG))
	}
	return fmt.Errorf("not a readable PNG: %v", err)
}

// checkSize is the refusal of a picture of size got, nil when the rule takes
// it. picture is the decoded picture when there is one.
func (r modPictureRule) checkSize(got image.Point, picture image.Image) error {
	var ok, aligned bool
	count := 0
	a, b := r.w, r.h
	switch r.size {
	case sizeFree:
		return nil
	case sizeExact:
		ok = got == image.Pt(r.w, r.h)
	case sizeMax:
		ok = got.X >= 1 && got.X <= r.w && got.Y >= 1 && got.Y <= r.h
	case sizeGrid:
		aligned = got.X%r.w == 0 && got.Y%r.w == 0
		if aligned {
			count = (got.X / r.w) * (got.Y / r.w)
		}
		ok = aligned && count >= 1 && (r.h == 0 || got.X/r.w <= r.h && got.Y/r.w <= r.h) && (r.cells == 0 || count <= r.cells)
		b = r.w * r.h
	}
	if ok {
		return nil
	}
	refusal := fmt.Errorf("the picture is %dx%d, which this kind of picture does not take", got.X, got.Y)
	switch {
	case r.sizeWord != "":
		refusal = wordErr(string(r.sizeWord), got.X, got.Y, a, b)
	case r.sizeText != "":
		refusal = fmt.Errorf(r.sizeText, got.X, got.Y, a, b)
	case r.size == sizeExact:
		refusal = words.Refuse("editor.files.err.size", got.X, got.Y, a, b)
	}
	return &wrongPictureSize{refusal: refusal, picture: picture, want: image.Pt(r.w, r.h), crop: r.crop, got: got, aligned: aligned, count: count}
}

// decodeBMPPicture decodes a BMP as the game's decoder for bits per pixel
// reads it.
func decodeBMPPicture(b []byte, bits int) (image.Image, error) {
	switch bits {
	case bmp.BitsPerPixel:
		pic, err := bmp.DecodeRGBA(b)
		if err != nil {
			return nil, err
		}
		return pic, nil
	case bmp.IndexedBitsPerPixel:
		pic, err := bmp.DecodePaletted(b)
		if err != nil {
			return nil, err
		}
		return pic, nil
	}
	return nil, fmt.Errorf("bmp: %d bits per pixel; the game reads %d or %d", bits, bmp.IndexedBitsPerPixel, bmp.BitsPerPixel)
}

// bmpDepth is the bits per pixel a BMP's header states, 0 for bytes too
// short to hold one.
func bmpDepth(b []byte) int {
	if len(b) < 30 {
		return 0
	}
	return int(binary.LittleEndian.Uint16(b[28:]))
}

// The rows: every kind of mod picture the engine decodes.

// plainPictureRule is a PNG of any size: a body sheet, a town or document
// picture, and the structure and object files an import takes before the
// class reads them.
var plainPictureRule = modPictureRule{}

// bmpPictureRule is a BMP of any size, at the depth its header states.
var bmpPictureRule = modPictureRule{format: pictureBMP}

// itemPictureRule is an item picture: at most 80 pixels each way.
var itemPictureRule = modPictureRule{size: sizeMax, w: maxModIconSide, h: maxModIconSide,
	sizeText: "the picture is %[1]dx%[2]d; an item picture is 1 to %[3]d pixels on each side"}

// groundPictureRule is a ground picture, a PNG or a BMP of whole cells, from
// one to groundSquares of them; a PNG is drawn over black.
var groundPictureRule = modPictureRule{format: pictureEither, size: sizeGrid, w: terrain.CellSize, cells: groundSquares, backing: backingBlack}

// objectPictureRule is an object picture: at most mod.MaxObjectSide each way.
var objectPictureRule = modPictureRule{size: sizeMax, w: mod.MaxObjectSide, h: mod.MaxObjectSide,
	sizeText: "the picture is %[1]dx%[2]d; each side must be 1 to %[3]d pixels"}

// objectEditorPictureRule is the same picture as the Objects page words it.
var objectEditorPictureRule = modPictureRule{size: sizeMax, w: mod.MaxObjectSide, h: mod.MaxObjectSide,
	notPNG: wordRef("editor.structures.err.notpng"), sizeWord: wordRef("editor.objects.err.size")}

// structureInfoRule is a structure's info window picture: at most the
// window's figure pane.
var structureInfoRule = modPictureRule{size: sizeMax, w: mod.MaxInfoWidth, h: mod.MaxInfoHeight,
	sizeText: "the picture is %[1]dx%[2]d; the info window holds at most %[3]dx%[4]d"}

// structureEditorInfoRule is the same picture as the Structures page words it.
var structureEditorInfoRule = modPictureRule{size: sizeMax, w: mod.MaxInfoWidth, h: mod.MaxInfoHeight,
	notPNG: wordRef("editor.structures.err.notpng"), sizeWord: wordRef("editor.structures.err.infosize")}

// structureGridRule is a structure's picture as the Structures page takes it:
// whole cells, at most mod.MaxStructureSide a side.
var structureGridRule = modPictureRule{size: sizeGrid, w: terrain.CellSize, h: mod.MaxStructureSide,
	notPNG: wordRef("editor.structures.err.notpng"), sizeWord: wordRef("editor.structures.err.size")}

// structureClassRule is the picture of a structure row of s: its width and
// full height in cells, exactly.
func structureClassRule(s mod.Structure) modPictureRule {
	size := image.Pt(s.Width*terrain.CellSize, s.FullHeight*terrain.CellSize)
	return modPictureRule{size: sizeExact, w: size.X, h: size.Y,
		sizeText: fmt.Sprintf("the picture is %%[1]dx%%[2]d; width %d and full_height %d make it %%[3]dx%%[4]d", s.Width, s.FullHeight)}
}

// speakerPictureRule is a speaker's face: the pane's size, with a crop on offer.
func speakerPictureRule() modPictureRule {
	size := speakerPictureSize()
	return modPictureRule{size: sizeExact, w: size.X, h: size.Y, crop: true,
		notPNG: wordRef("editor.speaker.err.notpng"), sizeWord: wordRef("editor.speaker.err.size")}
}

// spellIconRule is a spell's book icon: one book cell.
func spellIconRule() modPictureRule {
	return modPictureRule{size: sizeExact, w: data.SpellIconSide, h: data.SpellIconSide, crop: true,
		notPNG: wordRef("editor.speaker.err.notpng"), sizeWord: wordRef("editor.spells.err.iconsize")}
}

// dollPictureRule is a doll's picture: the portrait's size.
func dollPictureRule() modPictureRule {
	size := dollPictureSize()
	return modPictureRule{size: sizeExact, w: size.X, h: size.Y, crop: true,
		notPNG: wordRef("editor.speaker.err.notpng"), sizeWord: wordRef("editor.doll.err.size")}
}

var stripPictureRule = modPictureRule{bmpBits: bmp.IndexedBitsPerPixel, size: sizeMax,
	w: terrain.CellSize, h: terrain.CellSize * terrain.MaxStripFrames}

const (
	indexedSheetExt  = ".256"
	coverageSheetExt = ".16a"
)

// checkModPicture serves the replacement at the install's size and depth.
func checkModPicture(c modFileCheck, f mod.InstallFile) ([]byte, error) {
	address := mod.FoldAddress(f.Address)
	switch ext := path.Ext(address); ext {
	case ".pal":
		return f.Bytes, checkReplacementPalette(c.installed, f.Bytes)
	case indexedSheetExt, coverageSheetExt, ".16":
		return f.Bytes, checkReplacementSheet(address, ext, c.installed, f.Bytes)
	default:
		return checkModBitmap(c, f)
	}
}

func checkReplacementPalette(installed, replacement []byte) error {
	_, tableErr := pal.Decode(installed)
	if tableErr != nil {
		if _, err := pal.DecodeOwnerTables(installed); err != nil {
			return words.Refuse("editor.files.err.installpalette", tableErr)
		}
	}
	if len(replacement) != len(installed) {
		return words.Refuse("editor.files.err.palettelength", len(replacement), len(installed))
	}
	var err error
	if tableErr == nil {
		_, err = pal.Decode(replacement)
	} else {
		_, err = pal.DecodeOwnerTables(replacement)
	}
	if err != nil {
		return words.Refuse("editor.files.err.palette", err)
	}
	return nil
}

// denseSheets are the sheets of the graphics archive a mod may bring at a
// density: whole folders, and single sheets.
var denseSheets = []string{"structures/", "objects/", "units/", data.ProjectilePrefix, sackSheetPath, sackBoundaryPath}

// isDenseSheet reports a .256 sheet of denseSheets, an edge sheet among them,
// and a .16a sheet of a shot or a spell.
func isDenseSheet(folded string) bool {
	rest, ok := strings.CutPrefix(folded, graphicsPrefix)
	ext := path.Ext(rest)
	ok = ok && (ext == indexedSheetExt || ext == coverageSheetExt && strings.HasPrefix(rest, data.ProjectilePrefix))
	return ok && slices.ContainsFunc(denseSheets, func(s string) bool {
		return rest == s || strings.HasSuffix(s, "/") && strings.HasPrefix(rest, s)
	})
}

// sheetShape is what a replacement sheet keeps of the install's: the size of
// each frame and whether the sheet has its own palette.
type sheetShape struct {
	sizes []image.Point
	own   bool
}

// takes is the refusal of a sheet of shape got at density pixels a side for
// one of s, nil for one the game can use.
func (s sheetShape) takes(got sheetShape, density int) error {
	switch {
	case len(got.sizes) != len(s.sizes):
		return words.Refuse("editor.files.err.frames", len(got.sizes), len(s.sizes))
	case s.own && !got.own:
		return words.Refuse("editor.files.err.missingpalette")
	case !s.own && got.own:
		return words.Refuse("editor.files.err.extrapalette")
	}
	for i, size := range s.sizes {
		rule := replacementSize(size, density)
		if err := rule.checkSize(got.sizes[i], nil); err != nil {
			return words.Refuse("editor.files.err.frame", i, got.sizes[i].X, got.sizes[i].Y, rule.w, rule.h)
		}
	}
	return nil
}

// sheetReader gives the shape of the sheet raw at address, of the extension ext.
type sheetReader func(address, ext string, raw []byte) (sheetShape, error)

// sheetLayout decodes every frame of the sheet.
func sheetLayout(address, ext string, raw []byte) (sheetShape, error) {
	if ext == ".16" {
		frames, err := spr16.DecodeG(raw)
		if err != nil {
			return sheetShape{}, err
		}
		sizes := make([]image.Point, len(frames))
		for i, frame := range frames {
			sizes[i] = image.Pt(frame.Width, frame.Height)
		}
		return sheetShape{sizes: sizes}, nil
	}
	kind := sheetKind256
	if ext == coverageSheetExt {
		kind = sheetKind16A
	}
	sheet, err := decodeInstallSheet(address, raw, kind)
	if err != nil {
		return sheetShape{}, err
	}
	sizes := make([]image.Point, sheet.count())
	for i := range sizes {
		sizes[i] = image.Pt(sheet.size(i))
	}
	return sheetShape{sizes: sizes, own: sheet.b != nil && sheet.b.HasPalette}, nil
}

func installedSheetLayout(address, ext string, installed []byte, layout sheetReader) (sheetShape, error) {
	if len(installed) == 0 {
		return sheetShape{}, words.Refuse("editor.files.err.emptysheet")
	}
	want, err := layout(address, ext, installed)
	if err != nil {
		return want, words.Refuse("editor.files.err.installsheet", err)
	}
	return want, nil
}

// checkReplacementSheet decodes every frame of both sheets once.
func checkReplacementSheet(address, ext string, installed, replacement []byte) error {
	want, err := installedSheetLayout(address, ext, installed, sheetLayout)
	if err != nil {
		return err
	}
	got, err := sheetLayout(address, ext, replacement)
	if err != nil {
		return words.Refuse("editor.files.err.sheet", err)
	}
	return want.takes(got, 1)
}

// replacementSize is the size of a picture of density pixels a side for one of
// the install's, whose picture is size.
func replacementSize(size image.Point, density int) modPictureRule {
	return modPictureRule{size: sizeExact, w: size.X * density, h: size.Y * density}
}

func replacementPictureRule(installed image.Image, bits int, address string) modPictureRule {
	r := replacementSize(installed.Bounds().Size(), 1)
	r.bmpBits = bits
	if bits == bmp.BitsPerPixel {
		r.backing = backingBlack
	} else if !terrain.IsTileStrip(mod.FoldAddress(address)) {
		r.indices = installed.(*image.Paletted)
	}
	return r
}

// pictureFormat is the format of the mod file name that stands for an
// install's BMP: a PNG by its name, else a BMP.
func pictureFormat(name string) modPictureFormat {
	if mod.InstallAddress(name) != name {
		return picturePNG
	}
	return pictureBMP
}

func (r modPictureRule) installBytes(f mod.InstallFile) ([]byte, error) {
	if pictureFormat(f.File) == pictureBMP {
		if r.size == sizeExact {
			r.format = pictureBMP
			return f.Bytes, r.takes(f.Bytes)
		}
		return f.Bytes, nil
	}
	img, err := decodeModPicture(f.Bytes, r)
	if err != nil {
		return nil, err
	}
	return bmp.Encode(img)
}

// Only tile strips carry their own colours. Elsewhere the reader uses indices.
func indexedModPicture(img image.Image, installed *image.Paletted) (*image.Paletted, error) {
	byColour := make(map[color.NRGBA64]int)
	var table color.Palette
	if installed != nil {
		table = installed.Palette
		var used [pal.EntryCount]bool
		for _, k := range installed.Pix {
			used[k] = true
		}
		for i, entry := range table {
			c := color.NRGBA64Model.Convert(entry).(color.NRGBA64)
			old, seen := byColour[c]
			switch {
			case !seen:
				byColour[c] = i
			case used[i] && (old < 0 || used[old]):
				byColour[c] = -1
			case used[i]:
				byColour[c] = i
			}
		}
	}
	src, indexed := img.(*image.Paletted)
	keep := installed == nil && indexed
	out := src
	if !keep {
		out = image.NewPaletted(img.Bounds(), table)
	}
	r := img.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			pixel := img.At(x, y)
			c := color.NRGBA64Model.Convert(pixel).(color.NRGBA64)
			bad := func(reason string) (*image.Paletted, error) {
				if c.R%257 != 0 || c.G%257 != 0 || c.B%257 != 0 || c.A%257 != 0 {
					return nil, fmt.Errorf("pixel (%d,%d) colour #%04x%04x%04x%04x %s", x, y, c.R, c.G, c.B, c.A, reason)
				}
				v := color.NRGBAModel.Convert(pixel).(color.NRGBA)
				return nil, fmt.Errorf("pixel (%d,%d) colour #%02x%02x%02x%02x %s", x, y, v.R, v.G, v.B, v.A, reason)
			}
			if c.A != 0xffff {
				return bad("must be opaque")
			}
			if keep {
				continue
			}
			i, found := byColour[c]
			switch {
			case !found && installed != nil:
				return bad("is missing from the install's colour table")
			case !found:
				i = len(out.Palette)
				if i == pal.EntryCount {
					return nil, fmt.Errorf("a terrain strip takes at most %d colours", pal.EntryCount)
				}
				byColour[c] = i
				out.Palette = append(out.Palette, c)
			case i < 0:
				return bad("is ambiguous: the install uses several indices for it")
			}
			out.SetColorIndex(x, y, uint8(i))
		}
	}
	return out, nil
}
