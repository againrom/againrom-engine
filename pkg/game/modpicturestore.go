package game

import (
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"sync"

	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/words"
)

// mapPictureBudget bounds the decoded dense pictures of the whole program.
const mapPictureBudget = 64 << 20

// densePicture is a mod's picture of several pixels a side for one of the
// install's. It implements terrain.DensePicture out of the store.
type densePicture struct {
	mod, file string
	read      func() ([]byte, error)
	rule      modPictureRule
	density   int
	failed    bool // the store's, under its lock
}

// newDensePicture is f as the dense picture of the install's strip c holds,
// or why the game cannot use it. It decodes the whole file once and keeps
// nothing of it.
func newDensePicture(c modFileCheck, f mod.InstallFile) (*densePicture, error) {
	installed, _, err := installedPicture(c)
	if err != nil {
		return nil, err
	}
	p := &densePicture{mod: f.Mod, file: f.File, read: f.Read, density: f.Density, rule: replacementSize(installed.Bounds().Size(), f.Density)}
	p.rule.format = pictureFormat(f.File)
	_, err = p.decode(f.Bytes)
	return p, err
}

func (p *densePicture) decode(b []byte) (*image.RGBA, error) {
	pic, err := modPictureRGBA(b, p.rule)
	var size *wrongPictureSize
	switch {
	case errors.As(err, &size):
		return nil, words.Refuse("editor.files.err.densesize", size.got.X, size.got.Y, p.rule.w, p.rule.h)
	case err != nil:
		return nil, words.Refuse("editor.files.err.denseread", err)
	}
	for i := 3; i < len(pic.Pix); i += 4 {
		if pic.Pix[i] != 0xff {
			return nil, words.Refuse("editor.files.err.denseclear", i%pic.Stride/4, i/pic.Stride)
		}
	}
	return pic, nil
}

func (p *densePicture) Density() int { return p.density }

// Frame cuts frame i, a square cell, out of the strip.
func (p *densePicture) Frame(i, density int) *image.RGBA {
	if density < 1 || p.density%density != 0 {
		return nil
	}
	pic := densePictures.picture(p)
	side := terrain.CellSize * p.density
	if pic == nil || i < 0 || (i+1)*side > pic.Rect.Dy() {
		return nil
	}
	return meanPicture(pic, image.Rect(0, i*side, side, (i+1)*side), p.density/density)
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

// densePictureStore holds decoded pictures under one limit in bytes and lets
// the longest unused go first. Every front end of the program shares it.
type densePictureStore struct {
	mu          sync.Mutex
	limit, held int
	pictures    map[*densePicture]*image.RGBA
	order       []*densePicture // the longest unused first
}

var densePictures = &densePictureStore{limit: mapPictureBudget, pictures: map[*densePicture]*image.RGBA{}}

// picture is p decoded, nil once its file could not be read again; that is
// logged the first time. The caller only reads the answer.
func (s *densePictureStore) picture(p *densePicture) *image.RGBA {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.failed {
		return nil
	}
	pic := s.pictures[p]
	if pic == nil {
		b, err := p.read()
		if err == nil {
			pic, err = p.decode(b)
		}
		if err != nil {
			p.failed = true
			fmt.Fprintf(os.Stderr, "mod %q: %s cannot be read any more, the game's own picture is drawn: %v\n", p.mod, p.file, err)
			return nil
		}
		s.pictures[p] = pic
		s.held += len(pic.Pix)
	} else {
		s.order = slices.Delete(s.order, slices.Index(s.order, p), slices.Index(s.order, p)+1)
	}
	s.order = append(s.order, p)
	for s.held > s.limit {
		old := s.order[0]
		s.held -= len(s.pictures[old].Pix)
		delete(s.pictures, old)
		s.order = slices.Delete(s.order, 0, 1)
	}
	return pic
}

// loadTiles is the tileset of a's archives with its mods' dense ground
// pictures beside the strips.
func loadTiles(a *Archives) *terrain.Tileset {
	ts := terrain.LoadTileset(a.Containers)
	if a.mods == nil || len(a.mods.dense) == 0 {
		return ts
	}
	ts.Dense = make([]terrain.DensePicture, terrain.SlotCount)
	for i := range ts.Dense {
		if e, ok := a.mods.dense[terrain.TilePath(i>>4+1, i&15)]; ok {
			ts.Dense[i] = e.dense
		}
	}
	return ts
}
