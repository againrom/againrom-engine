package game

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path"
	"slices"
	"sync"

	"againrom/pkg/formats/spr16"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/formats/sprpack"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/words"
)

// mapPictureBudget bounds the decoded dense strips of the whole program.
const mapPictureBudget = 64 << 20

// densePicture is a mod's picture of several pixels a side for one of the
// install's. It implements terrain.DensePicture out of the store.
type densePicture struct {
	mod, file string
	density   int
	read      func() ([]byte, error) // a strip's, held to rule each time
	rule      modPictureRule
	sheet     *denseSheet // stays open for good, nil for a strip
	failed    bool        // the store's, under its lock
}

// denseKind is one kind of picture a mod brings at a density: the folded
// paths it admits, and the check of a file against the install's own, which
// fills in how the picture is read.
type denseKind struct {
	admits func(folded string) bool
	check  func(modFileCheck, mod.InstallFile, *densePicture) error
}

// denseFile is an opened file.
type denseFile interface {
	// frame is the picture frame i stands in, in the colours of table where
	// it has indices, and its place there, a nil picture where the file holds
	// no such frame.
	frame(i, density int, table *[256]color.RGBA) (*image.RGBA, image.Rectangle, error)
}

// denseKinds are the pictures a mod may bring at a density.
var denseKinds = []denseKind{
	{admits: terrain.IsTileStrip, check: checkDenseStrip},
	{admits: isDenseSheet, check: checkDenseSheet},
}

// denseKindOf is the row that admits address, nil for none.
func denseKindOf(address string) *denseKind {
	folded := mod.FoldAddress(address)
	i := slices.IndexFunc(denseKinds, func(k denseKind) bool { return k.admits(folded) })
	if i < 0 {
		return nil
	}
	return &denseKinds[i]
}

// newDensePicture is f as the dense picture of the install's file c holds, or
// why the game cannot use it.
func newDensePicture(kind *denseKind, c modFileCheck, f mod.InstallFile) (*densePicture, error) {
	p := &densePicture{mod: f.Mod, file: f.File, density: f.Density}
	if err := kind.check(c, f, p); err != nil {
		return nil, err
	}
	return p, nil
}

// denseStrip is a ground strip, decoded whole.
type denseStrip struct{ pic *image.RGBA }

// checkDenseStrip decodes the whole strip once and keeps nothing of it.
func checkDenseStrip(c modFileCheck, f mod.InstallFile, p *densePicture) error {
	installed, _, err := installedPicture(c)
	if err != nil {
		return err
	}
	p.rule = replacementSize(installed.Bounds().Size(), f.Density)
	p.rule.format, p.read = pictureFormat(f.File), f.Read
	_, err = openDenseStrip(f.Bytes, p.rule)
	return err
}

func openDenseStrip(b []byte, rule modPictureRule) (*denseStrip, error) {
	pic, err := modPictureRGBA(b, rule)
	var size *wrongPictureSize
	switch {
	case errors.As(err, &size):
		return nil, words.Refuse("editor.files.err.densesize", size.got.X, size.got.Y, rule.w, rule.h)
	case err != nil:
		return nil, words.Refuse("editor.files.err.denseread", err)
	}
	for i := 3; i < len(pic.Pix); i += 4 {
		if pic.Pix[i] != 0xff {
			return nil, words.Refuse("editor.files.err.denseclear", i%pic.Stride/4, i/pic.Stride)
		}
	}
	return &denseStrip{pic}, nil
}

func (s *denseStrip) bytes() int { return len(s.pic.Pix) }

// frame is a square cell of the strip.
func (s *denseStrip) frame(i, density int, _ *[256]color.RGBA) (*image.RGBA, image.Rectangle, error) {
	side := terrain.CellSize * density
	if i < 0 || (i+1)*side > s.pic.Rect.Dy() {
		return nil, image.Rectangle{}, nil
	}
	return s.pic, image.Rect(0, i*side, side, (i+1)*side), nil
}

// denseSheet is a sheet whose frames stay in the file: it is opened by its
// headers, and read gives one frame, decoded alone when it is asked for.
type denseSheet struct {
	count int
	own   *[256]color.RGBA // the colours of a .256 sheet, nil for any other
	read  func(i int, table *[256]color.RGBA) (*image.RGBA, error)
}

// checkDenseSheet compares the headers of both sheets, and decodes every
// frame where the check is whole.
func checkDenseSheet(c modFileCheck, f mod.InstallFile, p *densePicture) error {
	address := mod.FoldAddress(f.Address)
	ext := path.Ext(address)
	installed, err := installedSheetLayout(address, ext, c.installed, openedLayout)
	if err != nil {
		return err
	}
	if f.Folder() {
		p.sheet, err = openFolder(f, ext, installed.sizes, c.whole)
		return err
	}
	defer f.KeepOpen()()
	sheet, shape, err := openSheet(ext, f.Sheet())
	if err != nil {
		return words.Refuse("editor.files.err.sheet", err)
	}
	if err := installed.takes(shape, f.Density); err != nil {
		return err
	}
	for i := 0; c.whole && i < sheet.count; i++ {
		if _, err := sheet.read(i, sheet.own); err != nil {
			return words.Refuse("editor.files.err.sheet", err)
		}
	}
	p.sheet = sheet
	return nil
}

// openSheet finds the frames of a native sheet of the extension ext.
func openSheet(ext string, parts mod.FileParts) (*denseSheet, sheetShape, error) {
	if ext == coverageSheetExt {
		s, err := spr16.OpenAt(parts, parts.Size(), true)
		if err != nil {
			return nil, sheetShape{}, err
		}
		return &denseSheet{count: s.Len(), read: func(i int, _ *[256]color.RGBA) (*image.RGBA, error) {
			f, err := s.Frame(i)
			return f.RGBA(s.Palette), err
		}}, openedShape(s, false), nil
	}
	s, err := spr256.OpenAt(parts, parts.Size())
	if err != nil {
		return nil, sheetShape{}, err
	}
	own, _ := s.Table()
	return &denseSheet{count: s.Len(), own: own, read: func(i int, table *[256]color.RGBA) (*image.RGBA, error) {
		f, err := s.Frame(i)
		if err != nil || table == nil {
			return nil, err
		}
		return f.RGBA(table), nil
	}}, openedShape(s, s.HasPalette), nil
}

// openFolder is a folder of frames as a sheet, each in the colours of its own
// pixels. It holds the PNG headers to sizes, or every frame when whole.
func openFolder(f mod.InstallFile, ext string, sizes []image.Point, whole bool) (*denseSheet, error) {
	if err := checkFrameNames(f, len(sizes)); err != nil {
		return nil, err
	}
	parts, density := f.FrameParts, f.Density
	read := func(i int, _ *[256]color.RGBA) (*image.RGBA, error) {
		b, err := mod.ReadParts(parts[i])
		if err != nil {
			return nil, err
		}
		pic, err := modPictureRGBA(b, replacementSize(sizes[i], density))
		if err != nil {
			return nil, frameRefusal(i, err)
		}
		if at, partly := partlyClear(pic, pic.Rect); partly && ext == indexedSheetExt {
			return nil, words.Refuse("editor.files.err.framealpha", sprpack.FrameName(i), at.X, at.Y, pic.RGBAAt(at.X, at.Y).A, 0xff)
		}
		return pic, nil
	}
	for i, size := range sizes {
		if whole {
			if _, err := read(i, nil); err != nil {
				return nil, err
			}
		} else if err := replacementSize(size, density).takesHeader(mod.Head(parts[i])); err != nil {
			return nil, frameRefusal(i, err)
		}
	}
	return &denseSheet{count: len(sizes), read: read}, nil
}

// openedLayout is sheetLayout by the headers alone.
func openedLayout(_, ext string, raw []byte) (sheetShape, error) {
	_, shape, err := openSheet(ext, bytes.NewReader(raw))
	return shape, err
}

// openedShape is the shape of a sheet out of its headers.
func openedShape(sheet interface {
	Len() int
	Size(i int) (width, height int)
}, own bool) sheetShape {
	s := sheetShape{sizes: make([]image.Point, sheet.Len()), own: own}
	for i := range s.sizes {
		s.sizes[i] = image.Pt(sheet.Size(i))
	}
	return s
}

func (s *denseSheet) frame(i, _ int, table *[256]color.RGBA) (*image.RGBA, image.Rectangle, error) {
	if i < 0 || i >= s.count {
		return nil, image.Rectangle{}, nil
	}
	if table == nil {
		table = s.own
	}
	pic, err := s.read(i, table)
	if err != nil || pic == nil {
		return nil, image.Rectangle{}, err
	}
	return pic, pic.Rect, nil
}

func (p *densePicture) Density() int { return p.density }

// Frame reads frame i out of the opened file.
func (p *densePicture) Frame(i, density int, table *[256]color.RGBA) *image.RGBA {
	if density < 1 || p.density%density != 0 {
		return nil
	}
	file := densePictures.file(p)
	if file == nil {
		return nil
	}
	pic, at, err := file.frame(i, p.density, table)
	if err != nil {
		densePictures.fail(p, err)
	}
	if err != nil || pic == nil {
		return nil
	}
	return meanPicture(pic, at, p.density/density)
}

// at is frame i of p in the colours of table, nil for a nil p.
func (p *densePicture) at(i int, table *[256]color.RGBA) *terrain.DenseFrame {
	if p == nil {
		return nil
	}
	return &terrain.DenseFrame{Picture: p, Index: i, Table: table}
}

// beside puts each frame of p, in the colours of table, on the frame of the
// install's sheet it stands for; a nil p leaves them.
func (p *densePicture) beside(frames []*terrain.StaticFrame, table *[256]color.RGBA) {
	if p == nil {
		return
	}
	for i, f := range frames {
		f.Dense = p.at(i, table)
	}
}

// edgeTable is the colours of p, an edge sheet: those of the dense base of the
// same mod, else table, those of the base the game draws at size 1.
func (p *densePicture) edgeTable(base *densePicture, table *[256]color.RGBA) *[256]color.RGBA {
	if base != nil && base.mod == p.mod && base.sheet.own != nil {
		return base.sheet.own
	}
	return table
}

// meanPicture is the part r of src with each block of k by k pixels as one:
// the mean colour of its opaque pixels, opaque when at least half are. Where
// src has a partly clear pixel it is the mean of the premultiplied channels
// and of the alpha.
func meanPicture(src *image.RGBA, r image.Rectangle, k int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx()/k, r.Dy()/k))
	_, coverage := partlyClear(src, r)
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			var sum [4]int
			n := 0
			for dy := range k {
				at := src.PixOffset(r.Min.X+x*k, r.Min.Y+y*k+dy)
				for px := src.Pix[at : at+4*k]; len(px) > 0; px = px[4:] {
					if px[3] == 0 {
						continue
					}
					n++
					for c := range sum {
						sum[c] += int(px[c])
					}
				}
			}
			if coverage {
				n = k * k
			}
			if n == 0 || 2*n < k*k {
				continue
			}
			to := out.Pix[out.PixOffset(x, y):]
			for c := range sum {
				to[c] = uint8((sum[c] + n/2) / n)
			}
		}
	}
	return out
}

// partlyClear is the first pixel of the part r of src neither clear nor
// opaque, and whether there is one.
func partlyClear(src *image.RGBA, r image.Rectangle) (image.Point, bool) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		at := src.PixOffset(r.Min.X, y)
		for x, px := r.Min.X, src.Pix[at:at+4*r.Dx()]; len(px) > 0; x, px = x+1, px[4:] {
			if px[3] != 0 && px[3] != 0xff {
				return image.Pt(x, y), true
			}
		}
	}
	return image.Point{}, false
}

// densePictureStore holds decoded strips under one limit in bytes and lets the
// longest unused go first. Every front end of the program shares it.
type densePictureStore struct {
	mu          sync.Mutex
	limit, held int
	files       map[*densePicture]*denseStrip
	order       []*densePicture // the longest unused first
}

var densePictures = &densePictureStore{limit: mapPictureBudget, files: map[*densePicture]*denseStrip{}}

// file is p's file opened, nil once it could not be read again. The caller
// only reads the answer.
func (s *densePictureStore) file(p *densePicture) denseFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.failed {
		return nil
	}
	if p.sheet != nil {
		return p.sheet
	}
	file := s.files[p]
	if file == nil {
		b, err := p.read()
		if err == nil {
			file, err = openDenseStrip(b, p.rule)
		}
		if err != nil {
			s.failed(p, err)
			return nil
		}
		s.files[p] = file
		s.held += file.bytes()
	} else {
		s.order = slices.Delete(s.order, slices.Index(s.order, p), slices.Index(s.order, p)+1)
	}
	s.order = append(s.order, p)
	for s.held > s.limit {
		s.drop(s.order[0])
	}
	return file
}

func (s *densePictureStore) drop(p *densePicture) {
	s.held -= s.files[p].bytes()
	delete(s.files, p)
	s.order = slices.Delete(s.order, slices.Index(s.order, p), slices.Index(s.order, p)+1)
}

// fail lets p go for good: the game's own picture is drawn from now on.
func (s *densePictureStore) fail(p *densePicture, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.failed {
		return
	}
	if s.files[p] != nil {
		s.drop(p)
	}
	s.failed(p, err)
}

// failed marks p and logs it once, under the lock.
func (s *densePictureStore) failed(p *densePicture, err error) {
	p.failed = true
	fmt.Fprintf(os.Stderr, "mod %q: %s cannot be read any more, the game's own picture is drawn: %v\n", p.mod, p.file, err)
}

func (b *modFiles) hasDense() bool { return b != nil && len(b.dense) != 0 }

// densePicture is the dense picture that stands beside address, nil for none.
func (b *modFiles) densePicture(address string) *densePicture {
	if !b.hasDense() {
		return nil
	}
	return b.dense[mod.FoldAddress(address)].dense
}

// density is the highest density of the pictures b serves, 1 with none.
func (b *modFiles) density() int {
	d := 1
	if b != nil {
		for _, e := range b.dense {
			d = max(d, e.dense.density)
		}
	}
	return d
}

// loadTiles is the tileset of a's archives with its mods' dense ground
// pictures beside the strips.
func loadTiles(a *Archives) *terrain.Tileset {
	ts := terrain.LoadTileset(a.Containers)
	if !a.mods.hasDense() {
		return ts
	}
	ts.Dense = make([]terrain.DensePicture, terrain.SlotCount)
	for i := range ts.Dense {
		if p := a.mods.densePicture(terrain.TilePath(i>>4+1, i&15)); p != nil {
			ts.Dense[i] = p
		}
	}
	return ts
}
