package main

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/internal/witness"
	"againrom/pkg/formats/spr16"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/formats/sprpack"
)

func TestSheetExportColoursAndCoverage(t *testing.T) {
	indexed := func(red uint8) []byte {
		frame := spr256.Frame{Width: 1, Height: 1, Pixels: []spr256.Pixel{spr256.OpaquePixel(0)}}
		b, err := spr256.Encode(&spr256.Sprite{HasPalette: true, Palette: []spr256.Color{{R: red}}, Frames: []spr256.Frame{frame}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	frame := spr16.FrameA{Width: 17, Height: 1, Pixels: make([]spr16.PixelA, 17)}
	for i := range 16 {
		frame.Pixels[i] = spr16.PixelA{Painted: true, Index: uint8(i % 2), Level: uint8(i)}
	}
	src := &spr16.SpriteA{Palette: []spr16.Color{{R: 17, G: 63, B: 241}, {R: 23, G: 8, B: 197}}, Frames: []spr16.FrameA{frame}}
	coverage, err := spr16.EncodeA(src)
	if err != nil {
		t.Fatal(err)
	}
	raw := synth.Archive([]synth.File{{Path: "x.256", Data: indexed(27)}, {Path: "xb.256", Data: indexed(93)}, {Path: "fx.16a", Data: coverage}})
	archive := filepath.Join(t.TempDir(), "frames.res")
	if err := os.WriteFile(archive, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	read := func(dir string) image.Image {
		b, err := os.ReadFile(filepath.Join(dir, "frame_000.png"))
		if err != nil {
			t.Fatal(err)
		}
		img, err := witness.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	dir := t.TempDir()
	var log bytes.Buffer
	if err := doPNG(archive, "XB.256", dir, &log); err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(read(dir).At(0, 0)).(color.NRGBA); got.R != 27 || !strings.Contains(log.String(), "palette of x.256") {
		t.Fatalf("edge %v, %s", got, log.String())
	}
	dir = t.TempDir()
	if err := doPNG16A(archive, "fx.16a", dir); err != nil {
		t.Fatal(err)
	}
	sheet, err := sprpack.Coverage([]image.Image{read(dir)})
	if err != nil {
		t.Fatal(err)
	}
	data, err := spr16.EncodeA(sheet)
	if err != nil {
		t.Fatal(err)
	}
	got, err := spr16.DecodeA(data, true)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range frame.Pixels {
		p := got.Frames[0].Pixels[i]
		if p.Painted != want.Painted || p.Level != want.Level || p.Painted && got.Palette[p.Index] != src.Palette[want.Index] {
			t.Fatalf("pixel %d: %+v, want %+v and original colour", i, p, want)
		}
	}
}
