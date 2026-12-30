package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	mapTextureBudget     = 256 << 20
	mapTextureKeepFrames = 120
)

type mapTexture struct {
	img          *ebiten.Image
	bytes        int64
	frame        uint64
	older, newer *mapTexture
	remove       func()
}

type mapTextures struct {
	frame          uint64
	bytes, limit   int64
	oldest, newest *mapTexture
}

func (m *mapTextures) unlink(t *mapTexture) {
	if t.older != nil {
		t.older.newer = t.newer
	} else {
		m.oldest = t.newer
	}
	if t.newer != nil {
		t.newer.older = t.older
	} else {
		m.newest = t.older
	}
	t.older, t.newer = nil, nil
}

func (m *mapTextures) appendNewest(t *mapTexture) {
	t.frame = m.frame
	t.older = m.newest
	if m.newest != nil {
		m.newest.newer = t
	} else {
		m.oldest = t
	}
	m.newest = t
}

func (m *mapTextures) use(t *mapTexture) *ebiten.Image {
	if t.frame != m.frame {
		m.unlink(t)
		m.appendNewest(t)
	}
	return t.img
}

func (m *mapTextures) drop(t *mapTexture) {
	t.remove()
	m.unlink(t)
	m.bytes -= t.bytes
	t.img.Deallocate()
}

// trim drops the textures no recent frame used while the ledger is above its
// limit, and reports that those left are still above it.
func (m *mapTextures) trim() (pressed bool) {
	limit := m.limit
	if limit == 0 {
		limit = mapTextureBudget
	}
	for m.bytes > limit && m.oldest != nil && m.frame-m.oldest.frame >= mapTextureKeepFrames {
		m.drop(m.oldest)
	}
	return m.bytes > limit
}

func uploadMapTexture[K comparable](m *mapTextures, cache *map[K]*mapTexture, key K, pixels *image.RGBA) *ebiten.Image {
	if *cache == nil {
		*cache = make(map[K]*mapTexture)
	}
	entries := *cache
	b := pixels.Bounds()
	t := &mapTexture{
		img:    ebiten.NewImageFromImage(pixels),
		bytes:  int64(b.Dx()) * int64(b.Dy()) * 4,
		remove: func() { delete(entries, key) },
	}
	entries[key] = t
	m.appendNewest(t)
	m.bytes += t.bytes
	m.trim()
	return t.img
}
