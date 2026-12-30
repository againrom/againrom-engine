package game

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/render/terrain"
)

// A mod with the key picture-density brings the install's ground strips at
// two or four pixels for one. A strip stands beside the install's own, which
// stays as it was, and the mod changes no state. A picture of another size,
// kind or with a clear pixel is refused by its file. A later mod's strip of
// the install's size hides an earlier dense one, an earlier one stays under
// it, and two mods with no order are refused.
func TestModGroundPicturesStandBesideTheInstalls(t *testing.T) {
	const strip = "graphics/terrain/tile1-00"
	drawn := func(w, h int) *image.RGBA {
		m := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range w * h {
			m.SetRGBA(i%w, i/w, color.RGBA{R: uint8(i), G: uint8(i >> 8), B: uint8(i / w), A: 255})
		}
		return m
	}
	holed := drawn(64, 128)
	holed.SetRGBA(5, 70, color.RGBA{})
	load := func(id string, density int, files map[string][]byte) []mod.InstallFile {
		t.Helper()
		dir := filepath.Join(t.TempDir(), id)
		writeFileAll(t, filepath.Join(dir, mod.ManifestName), []byte(fmt.Sprintf("id = %q\ntitle = \"T\"\nversion = \"1\"\npicture-density = %d\n", id, density)))
		for rel, b := range files {
			writeFileAll(t, filepath.Join(dir, "files", "common", filepath.FromSlash(rel)), b)
		}
		res, err := modrt.Load([]mod.Entry{mod.Load(dir)}, "rom1-en", nil, modrt.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Set.Mods[0].StateFree {
			t.Errorf("mod %q with density %d counts against a save", id, density)
		}
		return res.Files.Files
	}
	installed := stripBMP(terrain.CellSize, 2)
	serve := func(order mod.Precedence, files ...mod.InstallFile) (*modFiles, *terrain.Tileset, error) {
		b := modFilesOver(t, order)
		b.fs.Overlay(strip+".bmp", func() ([]byte, error) { return installed, nil })
		b.fs.Overlay("graphics/terrain/tile1-03.bmp", func() ([]byte, error) { return installed, nil })
		b.fs.Overlay("main/hit.bmp", func() ([]byte, error) { return installed, nil })
		a := &Archives{Containers: b.fs, mods: b}
		err := b.serveInstallFiles(a, files)
		return b, loadTiles(a), err
	}

	pic := drawn(64, 128)
	for name, b := range map[string][]byte{".png": encodePNG(t, pic), ".bmp": synth.BMP24(pic)} {
		b, ts, err := serve(nil, load("sharp", 2, map[string][]byte{strip + name: b})...)
		if err != nil {
			t.Fatal(err)
		}
		if servedText(t, b, strip+".bmp") != string(installed) || len(b.overrides) != 0 {
			t.Fatalf("%s: the install's own strip changed", name)
		}
		p := ts.DenseSlot(0)
		if p == nil || p.Density() != 2 || ts.MaxDensity() != 2 || ts.Admit(1).DenseSlot(0) != p || ts.DenseSlot(1) != nil {
			t.Fatalf("%s: dense strips %v", name, ts.Dense)
		}
		full, half := p.Frame(1, 2), p.Frame(1, 1)
		if full.Rect.Dx() != 64 || full.RGBAAt(3, 5) != pic.RGBAAt(3, 69) || p.Frame(2, 2) != nil {
			t.Fatalf("%s: frame 1 is %v with %v at (3,5)", name, full.Rect, full.RGBAAt(3, 5))
		}
		sum := 0
		for _, at := range []image.Point{{2, 68}, {3, 68}, {2, 69}, {3, 69}} {
			sum += int(pic.RGBAAt(at.X, at.Y).R)
		}
		if got := half.RGBAAt(1, 2); half.Rect.Dx() != 32 || int(got.R) != (sum+2)/4 || got.A != 255 {
			t.Fatalf("%s: at density 1 frame 1 is %v with %v at (1,2), want red %d", name, half.Rect, got, (sum+2)/4)
		}
	}

	for _, tt := range []struct {
		name, path string
		density    int
		pic        image.Image
		want       []string
	}{
		{"size", strip, 4, pic, []string{"64x128", "128x256"}},
		{"clear", strip, 2, holed, []string{"pixel (5,70)"}},
		{"another kind", "main/hit", 2, pic, []string{"picture-density 2"}},
		{"no such strip", "graphics/terrain/tile1-01", 2, pic, []string{"picture-density 2"}},
	} {
		_, _, err := serve(nil, load("sharp", tt.density, map[string][]byte{tt.path + ".png": encodePNG(t, tt.pic)})...)
		for _, want := range append(tt.want, `mod "sharp"`, "files/common/"+tt.path+".png") {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want %s", tt.name, err, want)
			}
		}
	}

	dense := load("sharp", 2, map[string][]byte{strip + ".png": encodePNG(t, pic)})[0]
	other := stripBMP(terrain.CellSize, 2)
	other[len(other)-1] ^= 1
	small := load("plain", 1, map[string][]byte{strip + ".bmp": other})[0]
	for _, files := range [][]mod.InstallFile{{dense, small}, {small, dense}} {
		b, ts, err := serve(mod.Precedence{"plain": {"sharp"}}, files...)
		if err != nil || ts.Dense != nil || servedText(t, b, strip+".bmp") != string(small.Bytes) || len(b.overrides) != 1 {
			t.Errorf("a later strip of the install's size: %v, dense %v, overrides %q", err, ts.Dense, b.overrides)
		}
		b, ts, err = serve(mod.Precedence{"sharp": {"plain"}}, files...)
		if err != nil || ts.DenseSlot(0) == nil || servedText(t, b, strip+".bmp") != string(small.Bytes) || len(b.overrides) != 1 {
			t.Errorf("a later dense strip: %v, dense %v, overrides %q", err, ts.DenseSlot(0), b.overrides)
		}
		if _, _, err = serve(nil, files...); err == nil || !strings.Contains(err.Error(), "neither loads after the other") {
			t.Errorf("no order between two mods: %v", err)
		}
	}

	example, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"sharp-ground"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(example, "rom2-ru", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	installed = stripBMP(terrain.CellSize, terrain.MaxStripFrames)
	if _, ts, err := serve(nil, res.Files.Files...); err != nil || ts.MaxDensity() != 2 || ts.DenseSlot(3) == nil || ts.DenseSlot(3).Frame(13, 2) == nil {
		t.Errorf("the example sharp-ground: %v, density %d", err, ts.MaxDensity())
	}

	installed = stripBMP(terrain.CellSize, 2)
	b, ts, err := serve(nil, dense)
	if err != nil {
		t.Fatal(err)
	}
	b.dense[mod.FoldAddress(strip+".bmp")].dense.read = func() ([]byte, error) { return nil, fmt.Errorf("gone") }
	if p := ts.DenseSlot(0); p.Frame(0, 2) != nil || p.Frame(0, 1) != nil {
		t.Error("a file that is gone still gives a picture")
	}
}
