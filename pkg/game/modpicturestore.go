package game

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path"
	"slices"
	"sync"

	"againrom/pkg/formats/spr256"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/words"
)

// mapPictureBudget bounds the opened dense pictures of the whole program.
const mapPictureBudget = 64 << 20

// densePicture is a mod's picture of several pixels a side for one of the
// install's. It implements terrain.DensePicture out of the store.
type densePicture struct {
	mod, file string
	read      func() ([]byte, error)
	kind      *denseKind
	denseForm
	failed bool // the store's, under its lock
}

// denseForm is what a dense file is held to each time it is read, and the
// colours its frames are drawn in when it has indices.
type denseForm struct {
	density int
	rule    modPictureRule   // a strip's
	shape   sheetShape       // the install's sheet's
	table   *[256]color.RGBA // a sheet's
}

// denseKind is one kind of picture a mod brings at a density: the folded
// paths it admits, the check of a file against the install's own, and how a
// file is opened for its frames.
type denseKind struct {
	admits func(folded string) bool
	check  func(modFileCheck, mod.InstallFile) (denseForm, error)
	open   func([]byte, denseForm) (denseFile, error)
}

// denseFile is an opened file as the store holds it.
type denseFile interface {
	// bytes is the memory it takes.
	bytes() int
	// frame is the picture frame i stands in and its place there, a nil
	// picture where the file holds no such frame.
	frame(i int, form denseForm) (*image.RGBA, image.Rectangle, error)
}

// denseKinds are the pictures a mod may bring at a density.
var denseKinds = []denseKind{
	{admits: terrain.IsTileStrip, check: checkDenseStrip, open: openDenseStrip},
	{admits: isStructureSheet, check: checkDenseSheet, open: openDenseSheet},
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
// why the game cannot use it. The check decodes the whole file once and keeps
// nothing of it.
func newDensePicture(kind *denseKind, c modFileCheck, f mod.InstallFile) (*densePicture, error) {
	form, err := kind.check(c, f)
	if err != nil {
		return nil, err
	}
	return &densePicture{mod: f.Mod, file: f.File, read: f.Read, kind: kind, denseForm: form}, nil
}

// denseStrip is a ground strip, decoded whole.
type denseStrip struct{ pic *image.RGBA }

func checkDenseStrip(c modFileCheck, f mod.InstallFile) (denseForm, error) {
	installed, _, err := installedPicture(c)
	if err != nil {
		return denseForm{}, err
	}
	form := denseForm{density: f.Density, rule: replacementSize(installed.Bounds().Size(), f.Density)}
	form.rule.format = pictureFormat(f.File)
	_, err = openDenseStrip(f.Bytes, form)
	return form, err
}

func openDenseStrip(b []byte, form denseForm) (denseFile, error) {
	pic, err := modPictureRGBA(b, form.rule)
	var size *wrongPictureSize
	switch {
	case errors.As(err, &size):
		return nil, words.Refuse("editor.files.err.densesize", size.got.X, size.got.Y, form.rule.w, form.rule.h)
	case err != nil:
		return nil, words.Refuse("editor.files.err.denseread", err)
	}
	for i := 3; i < len(pic.Pix); i += 4 {
		if pic.Pix[i] != 0xff {
			return nil, words.Refuse("editor.files.err.denseclear", i%pic.Stride/4, i/pic.Stride)
		}
	}
	return denseStrip{pic}, nil
}

func (s denseStrip) bytes() int { return len(s.pic.Pix) }

// frame is a square cell of the strip.
func (s denseStrip) frame(i int, form denseForm) (*image.RGBA, image.Rectangle, error) {
	side := terrain.CellSize * form.density
	if i < 0 || (i+1)*side > s.pic.Rect.Dy() {
		return nil, image.Rectangle{}, nil
	}
	return s.pic, image.Rect(0, i*side, side, (i+1)*side), nil
}

// denseSheet is a building's sheet, its frames still packed.
type denseSheet struct{ *spr256.Sheet }

func checkDenseSheet(c modFileCheck, f mod.InstallFile) (denseForm, error) {
	address := mod.FoldAddress(f.Address)
	shape, err := checkReplacementSheet(address, path.Ext(address), c.installed, f.Bytes, f.Density)
	if err != nil {
		return denseForm{}, err
	}
	form := denseForm{density: f.Density, shape: shape}
	sheet, err := spr256.Open(f.Bytes)
	if err == nil {
		form.table, _ = sheet.Table()
	}
	return form, err
}

func openDenseSheet(b []byte, form denseForm) (denseFile, error) {
	sheet, err := spr256.Open(b)
	if err != nil {
		return nil, words.Refuse("editor.files.err.sheet", err)
	}
	got := sheetShape{sizes: make([]image.Point, sheet.Len()), own: sheet.HasPalette}
	for i := range got.sizes {
		got.sizes[i] = image.Pt(sheet.Size(i))
	}
	return denseSheet{sheet}, form.shape.takes(got, form.density)
}

func (s denseSheet) bytes() int { return s.Bytes() }

// frame decodes frame i alone.
func (s denseSheet) frame(i int, form denseForm) (*image.RGBA, image.Rectangle, error) {
	if form.table == nil || i < 0 || i >= s.Len() {
		return nil, image.Rectangle{}, nil
	}
	f, err := s.Frame(i)
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	pic := f.RGBA(form.table)
	return pic, pic.Rect, nil
}

func (p *densePicture) Density() int { return p.density }

// Frame reads frame i out of the store's file.
func (p *densePicture) Frame(i, density int) *image.RGBA {
	if density < 1 || p.density%density != 0 {
		return nil
	}
	file := densePictures.file(p)
	if file == nil {
		return nil
	}
	pic, at, err := file.frame(i, p.denseForm)
	if err != nil {
		densePictures.fail(p, err)
	}
	if err != nil || pic == nil {
		return nil
	}
	return meanPicture(pic, at, p.density/density)
}

// beside puts each frame of p on the frame of the install's sheet it stands
// for; a nil p leaves them.
func (p *densePicture) beside(frames []*terrain.StaticFrame) {
	if p == nil {
		return
	}
	for i, f := range frames {
		f.Dense = &terrain.DenseFrame{Picture: p, Index: i}
	}
}

// edgeOf is p, an edge sheet, in the colours of its base sheet: the dense
// base of the same mod, else the base the game draws at size 1, whose
// colours are table.
func (p *densePicture) edgeOf(base *densePicture, table *[256]color.RGBA) *densePicture {
	edge := *p
	edge.table = table
	if base != nil && base.mod == p.mod {
		edge.table = base.table
	}
	return &edge
}

// meanPicture is the part r of src with each block of k by k pixels as one:
// the mean colour of its opaque pixels, opaque when at least half are.
func meanPicture(src *image.RGBA, r image.Rectangle, k int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx()/k, r.Dy()/k))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			var sum [3]int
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
			if n == 0 || 2*n < k*k {
				continue
			}
			to := out.Pix[out.PixOffset(x, y):]
			for c := range sum {
				to[c] = uint8((sum[c] + n/2) / n)
			}
			to[3] = 0xff
		}
	}
	return out
}

// densePictureStore holds opened files under one limit in bytes and lets the
// longest unused go first. Every front end of the program shares it.
type densePictureStore struct {
	mu          sync.Mutex
	limit, held int
	files       map[*densePicture]denseFile
	order       []*densePicture // the longest unused first
}

var densePictures = &densePictureStore{limit: mapPictureBudget, files: map[*densePicture]denseFile{}}

// file is p's file opened, nil once it could not be read again. The caller
// only reads the answer.
func (s *densePictureStore) file(p *densePicture) denseFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.failed {
		return nil
	}
	file := s.files[p]
	if file == nil {
		b, err := p.read()
		if err == nil {
			file, err = p.kind.open(b, p.denseForm)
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
