package game

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/witness"
	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/vfs"
)

func dollFixturePNG(t *testing.T, size image.Point, alpha uint8) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size.X, size.Y))
	for y := 40; y < 200; y++ {
		for x := 30; x < 130; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x / 16 * 16), G: uint8(y / 32 * 32), B: 90, A: alpha})
		}
	}
	return witness.Bytes(t, img)
}

// A mod doll is served as the base sheet of its figure folder and face, and the
// doll builder composes it like an install's: the picture's pixels come back.
// A picture of another size or with partly clear pixels is refused.
func TestModDollIsReadByTheDollBuilder(t *testing.T) {
	dir := t.TempDir()
	sheet := dollFixturePNG(t, dollPictureSize(), 255)
	for rel, b := range map[string][]byte{
		"data/dolls.toml":         []byte("[[doll]]\nfigure = \"mfighter\"\nface = 70\npicture = \"assets/dolls/knight.png\"\n"),
		"assets/dolls/knight.png": sheet,
	} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src, _ := os.ReadFile(filepath.Join(dir, "data/dolls.toml"))
	dolls, err := mod.ReadDolls("fixture", dir, mod.DollsFile, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	fs, err := vfs.Open(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &FrontEnd{}
	f.Archives = &Archives{Containers: fs}
	if err := f.setModDolls(dolls); err != nil {
		t.Fatal(err)
	}
	got, _ := composeUnitFigure(f.Archives.Containers, data.Equipment{}, figureID{Dir: data.FigureDirManFighter, Face: 70})
	if got == nil {
		t.Fatal("the doll of face 70 is not composed")
	}
	want, _ := witness.Decode(bytes.NewReader(sheet))
	if g := got.At(60, 100); g != color.RGBAModel.Convert(want.At(60, 100)) {
		t.Fatalf("pixel (60,100) = %v, want the picture's %v", g, want.At(60, 100))
	}
	if g := got.At(5, 5); g.(color.RGBA).A != 0 {
		t.Fatalf("pixel (5,5) = %v, want clear", g)
	}
	for name, b := range map[string][]byte{
		"size":  dollFixturePNG(t, image.Pt(10, 10), 255),
		"alpha": dollFixturePNG(t, dollPictureSize(), 100),
	} {
		if _, err := encodeDollSheet(b); err == nil || strings.Contains(err.Error(), "readable") {
			t.Fatalf("%s: err = %v, want a refusal of the picture rule", name, err)
		}
	}
}
