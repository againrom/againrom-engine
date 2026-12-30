package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/bmp"
	"againrom/pkg/formats/pal"
	"againrom/pkg/formats/sav"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
)

func modFilesOver(t *testing.T, order mod.Precedence) *modFiles {
	t.Helper()
	fs, err := vfs.Open(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &modFiles{fs: fs, order: order, owners: map[string]modFileEntry{}}
}

func servedText(t *testing.T, b *modFiles, address string) string {
	t.Helper()
	got, err := b.fs.ReadFile(address)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// One path served by two mods goes to the mod that loads after the other,
// whichever is served first, and names the override; without an order the
// second is refused naming both mods. One mod serving a path twice keeps
// its later file, and a path folds as the archives fold it.
func TestModFilesDecideOnePathInModOrder(t *testing.T) {
	order := mod.Precedence{"later": {"earlier"}}
	for _, first := range []string{"earlier", "later"} {
		b := modFilesOver(t, order)
		second := map[string]string{"earlier": "later", "later": "earlier"}[first]
		if err := b.serveBytes(first, "files/common/main/text/a.txt", "main/text/a.txt", []byte(first)); err != nil {
			t.Fatal(err)
		}
		if err := b.serveBytes(second, "files/en/main/text/a.txt", "MAIN/Text/A.txt", []byte(second)); err != nil {
			t.Fatal(err)
		}
		if got := servedText(t, b, "main/text/a.txt"); got != "later" {
			t.Errorf("%s first: the path serves %q", first, got)
		}
		if len(b.overrides) != 1 || !strings.Contains(b.overrides[0], `mod "later"`) || !strings.Contains(b.overrides[0], `overrides mod "earlier"`) {
			t.Errorf("%s first: overrides %q", first, b.overrides)
		}
	}
	b := modFilesOver(t, nil)
	if err := b.serveBytes("a", "files/common/main/text/a.txt", "main/text/a.txt", []byte("a")); err != nil {
		t.Fatal(err)
	}
	err := b.serveBytes("b", "files/common/main/text/a.txt", "main/text/a.txt", []byte("b"))
	if err == nil || !strings.Contains(err.Error(), `mod "b": files/common/main/text/a.txt: install file main/text/a.txt is served by mod "a"`) ||
		!strings.Contains(err.Error(), "neither loads after the other") {
		t.Fatalf("unordered: %v", err)
	}
	if err := b.serveBytes("a", "data/missions.toml", "main/text/a.txt", []byte("a2")); err != nil || servedText(t, b, "main/text/a.txt") != "a2" {
		t.Fatalf("one mod twice: %v", err)
	}
	if err := b.serveBytes("", "", "main/text/a.txt", []byte("composed")); err != nil || servedText(t, b, "main/text/a.txt") != "composed" {
		t.Fatalf("a composed file: %v", err)
	}
}

func solidPicture(w, h int, c color.RGBA) *image.RGBA {
	pic := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(pic.Pix); i += 4 {
		pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2], pic.Pix[i+3] = c.R, c.G, c.B, 0xff
	}
	return pic
}

// A picture takes the place of the install's when the install's decoder for
// that file reads it and it has the install's size.
func TestModPictureMustDecodeAsTheInstallsAtItsSize(t *testing.T) {
	installed := synth.BMP24(solidPicture(4, 3, color.RGBA{1, 2, 3, 255}))
	mask := synth.BMP8(image.NewPaletted(image.Rect(0, 0, 4, 3), color.Palette{color.Black, color.White}))
	native := synth.BMP24TopDown(solidPicture(4, 3, color.RGBA{200, 0, 0, 255}))
	if got, err := checkModPicture(modFileCheck{installed: installed}, mod.InstallFile{File: "a.bmp", Bytes: native}); err != nil || !bytes.Equal(got, native) {
		t.Fatalf("native BMP changed: %v", err)
	}
	if _, err := checkModPicture(modFileCheck{installed: mask}, mod.InstallFile{File: "a.bmp", Bytes: synth.BMP8(image.NewPaletted(image.Rect(0, 0, 4, 3), color.Palette{color.White}))}); err != nil {
		t.Fatal(err)
	}
	pic := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	pic.SetNRGBA(1, 0, color.NRGBA{255, 0, 0, 128})
	pic.SetNRGBA(2, 1, color.NRGBA{10, 20, 30, 255})
	body, err := checkModPicture(modFileCheck{installed: synth.BMP24(pic)}, mod.InstallFile{File: "a.PNG", Bytes: encodePNG(t, pic)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := bmp.DecodeRGBA(body)
	if err != nil || got.RGBAAt(0, 0) != (color.RGBA{A: 255}) || got.RGBAAt(1, 0) != (color.RGBA{R: 128, A: 255}) || got.RGBAAt(2, 1) != (color.RGBA{10, 20, 30, 255}) {
		t.Fatalf("PNG on black: %v, %v", got, err)
	}
	header := encodePNG(t, pic)[:33]
	if _, err := checkModPicture(modFileCheck{installed: installed}, mod.InstallFile{File: "a.png", Bytes: header}); err == nil || !strings.Contains(err.Error(), "the picture is 3x2; the install's is 4x3") {
		t.Errorf("size before pixels: %v", err)
	}
	for _, c := range []struct {
		installed, modded []byte
		want              string
	}{
		{installed, synth.BMP24(solidPicture(5, 3, color.RGBA{})), "the picture is 5x3; the install's is 4x3"},
		{installed, mask, "cannot decode this picture as the install's 24-bit picture"},
		{mask, installed, "cannot decode this picture as the install's 8-bit picture"},
		{installed, []byte("PNG"), "cannot decode this picture"},
		{[]byte("not a picture"), installed, "the install's picture at this path is not one the game decodes"},
	} {
		if _, err := checkModPicture(modFileCheck{installed: c.installed}, mod.InstallFile{File: "a.bmp", Bytes: c.modded}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v, want %q", err, c.want)
		}
	}
}

func replacement16Sheet(coverage bool, widths ...uint32) []byte {
	var out []byte
	block := []byte{1, 17}
	if coverage {
		out = make([]byte, pal.TableSize)
		block = []byte{1, 0, 2, 0}
	}
	for _, width := range widths {
		out = binary.LittleEndian.AppendUint32(out, width)
		out = binary.LittleEndian.AppendUint32(out, 1)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(block)))
		out = append(out, block...)
	}
	return binary.LittleEndian.AppendUint32(out, uint32(len(widths)))
}

func TestInstallSheetsKeepFramesAndPalettes(t *testing.T) {
	sheet := func(own bool, heights ...int) []byte {
		t.Helper()
		s := &spr256.Sprite{HasPalette: own}
		for _, h := range heights {
			s.Frames = append(s.Frames, spr256.Frame{Width: 2, Height: h})
		}
		b, err := spr256.Encode(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	extra := func(b []byte) []byte {
		end := len(b) - 4
		return append(append(bytes.Clone(b[:end]), 7, 8), b[end:]...)
	}
	body, shared := sheet(true, 1, 3), sheet(false, 1, 3)
	atlas, font := replacement16Sheet(true, 2, 4), replacement16Sheet(false, 2, 4)
	table := make([]byte, pal.MinSize+1)
	copy(table, "BM")
	dyed := bytes.Clone(table)
	dyed[pal.TableOffset] = 77
	owners := make([]byte, pal.OwnerSize)
	longTable := bytes.Clone(owners)
	copy(longTable, table)
	const unit, spell, face, tier = "graphics/body.256", "graphics/spell.16A", "main/font.16", "graphics/tier.pal"
	for _, tt := range []struct {
		name, address string
		base, modded  []byte
		want          string
	}{
		{"body", unit, body, extra(body), ""},
		{"shared", unit, extra(shared), shared, ""},
		{"coverage", spell, atlas, extra(atlas), ""},
		{"glyphs", face, extra(font), font, ""},
		{"tier", tier, table, dyed, ""},
		{"owners", namefold.HostUpper(UnitOwnerPalette), owners, bytes.Repeat([]byte{7}, pal.OwnerSize), ""},
		{"hero owners", "graphics/units/heroes/human.pal", owners, bytes.Repeat([]byte{8}, pal.OwnerSize), ""},
		{"empty", unit, []byte{}, body, "the install's sheet holds no picture"},
		{"install unreadable", unit, []byte{1}, body, "cannot decode the install's sheet"},
		{"truncated", unit, body, []byte{1}, "cannot decode this sheet"},
		{"coverage without table", spell, atlas, font, "cannot decode this sheet"},
		{"glyph bytes", face, font, nil, "cannot decode this sheet"},
		{"count", unit, body, sheet(true, 1), "frame count is 1, expected 2"},
		{"height", unit, body, sheet(true, 1, 2), "frame 1 is 2x2, expected 2x3"},
		{"width", spell, atlas, replacement16Sheet(true, 2, 5), "frame 1 is 5x1, expected 4x1"},
		{"glyph size", face, font, replacement16Sheet(false, 3, 4), "frame 0 is 3x1, expected 2x1"},
		{"glyph count", face, font, replacement16Sheet(false, 2), "frame count is 1, expected 2"},
		{"own required", unit, body, shared, "needs its own palette"},
		{"own forbidden", unit, shared, body, "the install's sheet has none"},
		{"length", tier, table, table[:pal.MinSize], "1078 bytes, the install's holds 1079"},
		{"bad palette", tier, table, make([]byte, len(table)), "cannot decode this palette"},
		{"bad install palette", tier, make([]byte, len(table)), table, "cannot decode the install's palette"},
		{"owner length", UnitOwnerPalette, owners, table, "1079 bytes, the install's holds 16384"},
		{"owner format", tier, owners, table, "1079 bytes, the install's holds 16384"},
		{"ordinary format", tier, owners, owners, ""},
		{"ordinary table first", UnitOwnerPalette, longTable, owners, "cannot decode this palette"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := modFilesOver(t, nil)
			b.fs.Overlay(tt.address, func() ([]byte, error) { return tt.base, nil })
			name := "files/common/" + tt.address
			f, err := mod.DraftInstallFile("paint", 1, name, tt.modded)
			if err != nil || f.Kind != mod.FilePicture || f.Address != tt.address || f.Kind.ChangesState() {
				t.Fatalf("%s: kind %q address %q, error %v", name, f.Kind, f.Address, err)
			}
			err = b.serveInstallFiles(&Archives{Containers: b.fs, mods: b}, []mod.InstallFile{f})
			if tt.want != "" {
				var why *words.Refusal
				if !errors.As(err, &why) || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("got %v, want %s and %s", err, name, tt.want)
				}
				if ru := why.Worded(words.For("ru")); !strings.Contains(ru, name) || strings.Contains(ru, tt.want) || strings.Contains(ru, "%!") {
					t.Fatalf("Russian refusal: %s", ru)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := servedText(t, b, tt.address); got != string(tt.modded) {
				t.Fatalf("%s: served different bytes", name)
			}
		})
	}
}

func TestInstallPNGUsesMaskIndicesOrStripColours(t *testing.T) {
	red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	r := image.Rect(0, 0, 32, 32)
	mask := func(a, b uint8) []byte {
		m := image.NewPaletted(r, color.Palette{red, blue, blue})
		m.SetColorIndex(0, 0, a)
		m.SetColorIndex(1, 0, b)
		return synth.BMP8(m)
	}
	reordered := image.NewPaletted(r, color.Palette{blue, red})
	reordered.SetColorIndex(1, 0, 1)
	edge := func(c color.RGBA) image.Image {
		m := solidPicture(32, 32, red)
		m.SetRGBA(3, 4, c)
		return m
	}
	strip := image.NewPaletted(r, color.Palette{red, blue, blue})
	strip.SetColorIndex(0, 0, 2)
	many := solidPicture(32, 32, color.RGBA{A: 255})
	for i := range 257 {
		many.SetRGBA(i%32, i/32, color.RGBA{R: byte(i), G: byte(i >> 8), A: 255})
	}
	tile := terrain.TilePath(1, 0)
	added := terrain.GroupStripPath(mod.FirstModTerrainGroup, 0)
	const hit = "main/hit.bmp"
	for _, tt := range []struct {
		name, path    string
		base          []byte
		pic           image.Image
		first, second byte
		want          string
	}{
		{"reordered", hit, mask(1, 0), reordered, 1, 0, ""},
		{"only second used", terrain.DirtPath, mask(2, 0), reordered, 2, 0, ""},
		{"neither used", hit, mask(0, 0), reordered, 1, 0, ""},
		{"both used", hit, mask(1, 2), reordered, 0, 0, "pixel (0,0) colour #0000ffff is ambiguous"},
		{"smoothed", hit, mask(1, 0), edge(color.RGBA{128, 0, 127, 255}), 0, 0, "pixel (3,4) colour #80007fff is missing"},
		{"clear", hit, mask(1, 0), edge(color.RGBA{}), 0, 0, "pixel (3,4) colour #00000000 must be opaque"},
		{"own table", tile, mask(1, 0), reordered, 0, 1, ""},
		{"added indexed", added, nil, strip, 2, 0, ""},
		{"added RGB", added, nil, edge(blue), 0, 0, ""},
		{"clear strip", tile, mask(1, 0), edge(color.RGBA{}), 0, 0, "must be opaque"},
		{"257 colours", tile, mask(1, 0), many, 0, 0, "at most 256 colours"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := modFilesOver(t, mod.Precedence{"paint": {"earlier"}})
			var files []mod.InstallFile
			if tt.base != nil {
				b.fs.Overlay(tt.path, func() ([]byte, error) { return tt.base, nil })
				files = append(files, mod.InstallFile{Mod: "earlier", File: "files/common/" + tt.path, Address: tt.path, Kind: mod.FilePicture, Bytes: mask(2, 0)})
			}
			name := "files/common/" + strings.TrimSuffix(tt.path, ".bmp") + ".png"
			f, err := mod.DraftInstallFile("paint", 1, name, encodePNG(t, tt.pic))
			if err != nil {
				t.Fatal(err)
			}
			err = b.serveInstallFiles(&Archives{Containers: b.fs, mods: b}, append(files, f))
			if tt.want != "" {
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("got %v, want %s", err, tt.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			body, err := b.fs.ReadFile(tt.path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := bmp.DecodePaletted(body)
			if err != nil {
				t.Fatal(err)
			}
			if got.Pix[0] != tt.first || got.Pix[1] != tt.second {
				t.Fatalf("indices %v, want %d %d", got.Pix[:2], tt.first, tt.second)
			}
			for _, p := range []image.Point{{0, 0}, {1, 0}, {3, 4}} {
				x, y := p.X, p.Y
				if got.At(x, y) != color.RGBAModel.Convert(tt.pic.At(x, y)) {
					t.Errorf("wrong colour at %d,%d", x, y)
				}
			}
		})
	}
}

// A mod's text reaches a converting second-game install in the Windows code
// page its text files are written in, so the reader's conversion gives the
// font's bytes back; every other install takes the font's bytes.
func TestModTextFileBytesReadBackThroughTheInstallCode(t *testing.T) {
	font := EncodeInstallTextFile([]byte("Восток\r\n"), 1)
	if bytes.Equal(font, []byte("Восток\r\n")) || len(font) != 8 {
		t.Fatalf("font bytes % x", font)
	}
	converting := TextCode{From: 1251, To: 866}
	file := converting.FileBytes(font)
	if bytes.Equal(file, font) || !bytes.Equal(converting.Bytes(file), font) {
		t.Fatalf("file % x reads back % x, want % x", file, converting.Bytes(file), font)
	}
	plain := TextCode{From: 866, To: 866}
	if !bytes.Equal(plain.FileBytes(font), font) {
		t.Fatal("a plain install's file bytes differ from the font's")
	}
}

// A mod that changes no game state does not count against a save's mod
// mark: a save with no mark loads under it alone, a marked save loads under
// the marked mods with it beside them, and a marked save still refuses when
// only it is active.
func TestStateFreeModsDoNotCountAgainstTheModMark(t *testing.T) {
	plain := modTestSAV(t)
	picture := mod.SetEntry{ID: "picture", Version: "1", Digest: "p", StateFree: true}
	pictureOnly := mod.Set{Base: "rom1-en", Mods: []mod.SetEntry{picture}}
	got, err := applyModMark(plain, mapload.ModContext{Set: pictureOnly}, rules.Rules{})
	if err != nil || !bytes.Equal(got.saved, plain) {
		t.Fatalf("an unmarked save under a picture mod: %v", err)
	}
	doc, err := sav.DecodeDocumentData(plain)
	if err != nil {
		t.Fatal(err)
	}
	if err := markDocumentForMods(&doc, pictureOnly.Marked(), nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if after, err := sav.EncodeDocumentData(doc); err != nil || !bytes.Equal(after, plain) {
		t.Fatalf("a picture mod marked the save: %v", err)
	}
	if err := markDocumentForMods(&doc, modTestSet(150), nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	marked, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	both := modTestSet(150)
	both.Mods = append(both.Mods, picture)
	if _, err := applyModMark(marked, mapload.ModContext{Set: both}, rules.Rules{}); err != nil {
		t.Fatalf("a marked save under its mod and a picture mod: %v", err)
	}
	if _, err := applyModMark(marked, mapload.ModContext{Set: pictureOnly}, rules.Rules{}); err == nil || !strings.Contains(err.Error(), "skill-cap 1.0.0") {
		t.Fatalf("a marked save under a picture mod alone: %v", err)
	}
}

// A save marked under a mod that is state-free now still loads while that mod
// is active, and still refuses when it is not.
func TestMarkNamingAStateFreeModLoadsWhileItIsActive(t *testing.T) {
	plain := modTestSAV(t)
	doc, err := sav.DecodeDocumentData(plain)
	if err != nil {
		t.Fatal(err)
	}
	set := modTestSet(150)
	if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	marked, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	now := mod.Set{Base: set.Base}
	for _, m := range set.Mods {
		m.StateFree = true
		now.Mods = append(now.Mods, m)
	}
	if _, err := applyModMark(marked, mapload.ModContext{Set: now}, rules.Rules{}); err != nil {
		t.Fatalf("a save marked under a mod that is state-free now, with it active: %v", err)
	}
	other := mod.Set{Base: set.Base, Mods: []mod.SetEntry{{ID: "elsewhere", Version: "1", Digest: "e", StateFree: true}}}
	if _, err := applyModMark(marked, mapload.ModContext{Set: other}, rules.Rules{}); err == nil || !strings.Contains(err.Error(), "skill-cap 1.0.0") {
		t.Fatalf("a marked save with its mod not active: %v", err)
	}
	if _, err := applyModMark(marked, mapload.ModContext{Set: mod.Set{Base: set.Base}}, rules.Rules{}); err == nil {
		t.Fatal("a marked save with no mod active loaded")
	}
}
