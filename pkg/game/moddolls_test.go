package game

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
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
// A picture of another size is refused as wrong-sized; a many-colour one fits.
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
	var held mod.Data
	if k, ok := mod.WrittenKind(mod.DollsFile); !ok {
		t.Fatal("no kind writes the dolls file")
	} else if err := k.Read(mod.DataReader{Mod: "fixture", Dir: dir}, &held, mod.DollsFile, src); err != nil {
		t.Fatal(err)
	}
	fs, err := vfs.Open(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &FrontEnd{}
	f.Archives = &Archives{Containers: fs}
	if err := f.setModDolls(held.Dolls); err != nil {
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
	big := image.NewNRGBA(image.Rect(0, 0, 320, 480))
	for y := 0; y < 480; y++ {
		for x := 0; x < 320; x++ {
			big.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: uint8(100 + x%100)})
		}
	}
	bigPNG := witness.Bytes(t, big)
	_, err = encodeDollSheet(bigPNG)
	var wrong *wrongPictureSize
	if !errors.As(err, &wrong) || wrong.want != dollPictureSize() {
		t.Fatalf("a picture of another size: err = %v, want a wrongPictureSize", err)
	}
	soft := image.NewNRGBA(image.Rect(0, 0, 160, 240))
	for i := range soft.Pix {
		soft.Pix[i] = uint8(i * 7)
	}
	if _, err := encodeDollSheet(witness.Bytes(t, soft)); err != nil {
		t.Fatalf("a many-colour picture with soft edges: %v", err)
	}
}
