package ui

import (
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/terrain"
)

func mapTextureBytes[K comparable](cache map[K]*mapTexture) int64 {
	var total int64
	for _, tex := range cache {
		b := tex.img.Bounds()
		total += int64(b.Dx() * b.Dy() * 4)
	}
	return total
}

func TestMapTextureBudget(t *testing.T) {
	viewer := reflect.TypeOf(Viewer{})
	for i := range viewer.NumField() {
		f := viewer.Field(i)
		if f.Type.Kind() == reflect.Map && f.Type.Elem() == reflect.TypeOf((*ebiten.Image)(nil)) {
			t.Errorf("Viewer.%s stores images outside the shared budget", f.Name)
		}
	}

	g := grid(1, 1)
	g.Altitudes = []uint8{0}
	v, err := NewViewer("m", g, groundTintTileset())
	if err != nil {
		t.Fatal(err)
	}
	layoutViewport(v, terrain.CellSize, terrain.CellSize)
	v.cam.Zoom = 1
	v.graphics.Smoothing = true
	dst := ebiten.NewImage(terrain.CellSize, terrain.CellSize)
	v.textures.limit = 1
	missing := v.cellImage(slotWord(1), 0, 0)
	if missing != v.placeholder || len(v.cache) != 0 || v.textures.bytes != 0 {
		t.Fatal("absent ground must use the shared fill outside the budget")
	}
	f := spriteLightFrame(5, 3)
	effects := uiSheet(2, 4, 3, 0, 0).Frames
	effects[0].Own = effects[0].Pixels
	var first, mask, fixed, previous *ebiten.Image
	var original spriteTextureKey
	var perLight, shared int64
	const keep = 120
	for i := range 2*keep + 1 {
		v.sun.SkyTint = [3]uint8{uint8(i), uint8(i >> 8), 0}
		v.drawMap(dst)
		if v.textures.frame != uint64(i+1) {
			t.Fatalf("draw %d advanced to frame %d", i+1, v.textures.frame)
		}
		v.drawPlaneSprite(dst, staticScreenRect{Frame: f})
		v.drawPlaneSprite(dst, staticScreenRect{Frame: f, Stone: true})
		v.drawPlaneSprite(dst, staticScreenRect{Frame: f, Tint: spriteTint{On: true}})
		v.drawPlaneSprite(dst, staticScreenRect{Frame: f, SackOutline: true})
		current := v.shadowMask(f)
		dst.DrawImage(current, nil)
		own := v.effectImage(effects[0])
		plain := v.effectImage(effects[1])
		dst.DrawImage(own, nil)
		dst.DrawImage(plain, nil)
		if i == 0 {
			original = v.spriteKey(f)
			first, mask, fixed = v.staticImage(f), current, plain
		}
		if current != mask || plain != fixed || own == previous {
			t.Fatalf("frame %d lost a shared image or kept stale palette pixels", i+1)
		}
		previous = own

		want := min(i+1, keep)
		counts := [8]int{len(v.cache), len(v.staticImages), len(v.stoneImages), len(v.tintedImages),
			len(v.sackOutlineImages), len(v.shadowMasks), len(v.effectImages), len(v.denseCells)}
		if counts != [8]int{want, want, want, want, want, 1, 2, 0} {
			t.Fatalf("frame %d cache sizes %v, want %d lights, one mask and two effects", i+1, counts, want)
		}
		lit := mapTextureBytes(v.cache) + mapTextureBytes(v.staticImages) + mapTextureBytes(v.stoneImages) +
			mapTextureBytes(v.tintedImages) + mapTextureBytes(v.sackOutlineImages)
		other := mapTextureBytes(v.shadowMasks) + mapTextureBytes(v.effectImages)
		if i == 0 {
			perLight, shared = lit, other
		}
		if got, bound := v.textures.bytes, v.textures.limit+int64(want)*perLight+shared; got != lit+other || got > bound {
			t.Fatalf("frame %d counted %d bytes, images hold %d, bound %d", i+1, got, lit+other, bound)
		}
		if (v.staticImages[original] != nil) != (i < keep) {
			t.Fatalf("wrong lifetime for the first light at frame %d", i+1)
		}
	}

	v.sun.SkyTint = original.tint
	rebuilt := v.staticImage(f)
	if tex := v.staticImages[original]; tex == nil || tex.img != rebuilt || rebuilt == first {
		t.Fatal("the first sprite was not rebuilt under its original key")
	}
	for range keep {
		v.drawMap(dst)
	}
	if len(v.cache) != 1 || v.textures.bytes != mapTextureBytes(v.cache) ||
		len(v.staticImages)+len(v.stoneImages)+len(v.tintedImages)+len(v.sackOutlineImages)+
			len(v.shadowMasks)+len(v.effectImages) != 0 {
		t.Fatal("only the ground should remain after drawing it alone for the full retention window")
	}
	if v.cellImage(slotWord(1), 0, 0) != missing {
		t.Fatal("the shared fill changed after eviction")
	}
}
