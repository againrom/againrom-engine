package game

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/pal"
	"againrom/pkg/formats/spr16"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/render/terrain"
)

// densityModFiles is the install files of a mod folder id that states density
// and holds files under files/common.
func densityModFiles(t *testing.T, id string, density int, files map[string][]byte) []mod.InstallFile {
	t.Helper()
	return entryFiles(t, mod.Load(densityModFolder(t, id, density, files)))
}

func densityModFolder(t *testing.T, id string, density int, files map[string][]byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), id)
	writeFileAll(t, filepath.Join(dir, mod.ManifestName), []byte(fmt.Sprintf("id = %q\ntitle = \"T\"\nversion = \"1\"\npicture-density = %d\n", id, density)))
	for rel, b := range files {
		writeFileAll(t, filepath.Join(dir, "files", "common", filepath.FromSlash(rel)), b)
	}
	return dir
}

func entryFiles(t *testing.T, e mod.Entry) []mod.InstallFile {
	t.Helper()
	res, err := modrt.Load([]mod.Entry{e}, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Set.Mods[0].StateFree {
		t.Errorf("the pictures of mod %q count against a save", res.Set.Mods[0].ID)
	}
	return res.Files.Files
}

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
		return densityModFiles(t, id, density, files)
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
		if p == nil || p.Density() != 2 || b.density() != 2 || ts.Admit(1).DenseSlot(0) != p || ts.DenseSlot(1) != nil {
			t.Fatalf("%s: dense strips %v", name, ts.Dense)
		}
		full, half := p.Frame(1, 2, nil), p.Frame(1, 1, nil)
		if full.Rect.Dx() != 64 || full.RGBAAt(3, 5) != pic.RGBAAt(3, 69) || p.Frame(2, 2, nil) != nil {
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
	if b, ts, err := serve(nil, res.Files.Files...); err != nil || b.density() != 2 || ts.DenseSlot(3) == nil || ts.DenseSlot(3).Frame(13, 2, nil) == nil {
		t.Errorf("the example sharp-ground: %v, density %d", err, b.density())
	}

	installed = stripBMP(terrain.CellSize, 2)
	b, ts, err := serve(nil, dense)
	if err != nil {
		t.Fatal(err)
	}
	b.dense[mod.FoldAddress(strip+".bmp")].dense.read = func() ([]byte, error) { return nil, fmt.Errorf("gone") }
	if p := ts.DenseSlot(0); p.Frame(0, 2, nil) != nil || p.Frame(0, 1, nil) != nil {
		t.Error("a file that is gone still gives a picture")
	}
}

// denseTestSheet is a .256 sheet of square frames with clear pixels, with a
// palette of its own where own says so.
func denseTestSheet(t *testing.T, seed, side, frames int, own bool) []byte {
	t.Helper()
	s := &spr256.Sprite{HasPalette: own}
	for i := 0; own && i < 256; i++ {
		s.Palette = append(s.Palette, spr256.Color{R: uint8(i * seed), G: uint8(i + seed), B: uint8(255 - i)})
	}
	for n := range frames {
		f := spr256.Frame{Width: side, Height: side, Pixels: make([]spr256.Pixel, side*side)}
		for i := range f.Pixels {
			if (i+i/side)%5 != 0 {
				f.Pixels[i] = spr256.Pixel{Index: uint8(i*7 + n*31 + seed), Opaque: true}
			}
		}
		s.Frames = append(s.Frames, f)
	}
	b, err := spr256.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// coverageTestSheet is a .16a sheet of two square frames of every coverage.
func coverageTestSheet(t *testing.T, seed, side int) []byte {
	t.Helper()
	s := &spr16.SpriteA{Palette: make([]spr16.Color, 256)}
	for i := range s.Palette {
		s.Palette[i] = spr16.Color{R: uint8(i * seed), G: uint8(i + seed), B: uint8(255 - i)}
	}
	for n := range 2 {
		f := spr16.FrameA{Width: side, Height: side, Pixels: make([]spr16.PixelA, side*side)}
		for i := range f.Pixels {
			f.Pixels[i] = spr16.PixelA{Index: uint8(i*7 + n), Level: uint8(i % 16), Painted: i%5 != 0}
		}
		s.Frames = append(s.Frames, f)
	}
	b, err := spr16.EncodeA(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// sheetFrame is frame 1 of the whole sheet raw in the colours of table, nil
// for the sheet's own.
func sheetFrame(t *testing.T, raw []byte, table *[256]color.RGBA) *image.RGBA {
	t.Helper()
	s, err := spr256.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if table == nil {
		var ok bool
		if table, ok = s.Table(); !ok {
			t.Fatal("the sheet has no palette")
		}
	}
	return s.Frames[1].RGBA(table)
}

// shownFrame is the picture of d at density 2, nil unless d is frame 1.
func shownFrame(d *terrain.DenseFrame) *image.RGBA {
	if d == nil || d.Index != 1 {
		return nil
	}
	return d.Picture.Frame(d.Index, 2, d.Table)
}

// The same mod brings the sheets of the install's buildings. Each frame
// carries the sharper one beside it and stays as it was; one frame read alone
// is the frame of the whole sheet decoded. An edge sheet is drawn in the
// colours of the same mod's base sheet, and of the install's when the mod
// brings none. Another frame size, count or palette, and the sheet of another
// kind, are refused by the file. A pair given as folders of PNG frames keeps
// every colour of its pixels. The launch reads the headers of the frames, so a
// frame broken past its header is found by the whole check and at its drawing.
func TestModBuildingSheetsStandBesideTheInstalls(t *testing.T) {
	const house, edge, cursor = "graphics/structures/house/hut.256", "graphics/structures/house/hutb.256", "graphics/cursors/default/sprites.256"
	sheet := func(seed, side, frames int, own bool) []byte { return denseTestSheet(t, seed, side, frames, own) }
	number := func(name string, n int32) synth.RegNode { return synth.RegNode{Name: name, Kind: 2, Int: n} }
	installed := map[string][]byte{
		house: sheet(3, 32, 2, true), edge: sheet(5, 32, 2, true), cursor: sheet(3, 32, 2, true),
		StructureRegistry: synth.StructuresReg([]synth.RegNode{number("ID", 1), {Name: "File", Str: `house\hut`},
			number("TileWidth", 1), number("TileHeight", 1), number("FullHeight", 2)}),
	}
	whole := false
	serve := func(files ...mod.InstallFile) (*modFiles, *terrain.StructureSet, error) {
		t.Helper()
		b := modFilesOver(t, nil)
		b.whole = whole
		for address, raw := range installed {
			b.fs.Overlay(address, func() ([]byte, error) { return raw, nil })
		}
		if err := b.serveInstallFiles(&Archives{Containers: b.fs, mods: b}, files); err != nil {
			return b, nil, err
		}
		set, err := LoadStructures(b.fs)
		if err != nil {
			t.Fatal(err)
		}
		return b, set, nil
	}
	// decoded is frame 1 of the whole sheet raw in the colours of the sheet of.
	decoded := func(raw, of []byte) *image.RGBA {
		t.Helper()
		colours, err := spr256.Decode(of)
		if err != nil {
			t.Fatal(err)
		}
		table, ok := colours.Table()
		if !ok {
			t.Fatal("the sheet of the colours has no palette")
		}
		return sheetFrame(t, raw, table)
	}

	if b, set, err := serve(); err != nil || b.density() != 1 || set.Classes[1].Frames[1].Dense != nil {
		t.Fatalf("without a mod: %v, density %d", err, b.density())
	}
	sharp, rim := sheet(11, 64, 2, true), sheet(13, 64, 2, true)
	sharpFile, rimFile := map[string][]byte{house: sharp}, map[string][]byte{edge: rim}
	for _, tt := range []struct {
		name    string
		files   []mod.InstallFile
		base    bool
		colours []byte // the sheet whose palette the edge takes
	}{
		{"one mod", densityModFiles(t, "sharp", 2, map[string][]byte{house: sharp, edge: rim}), true, sharp},
		{"the edge alone", densityModFiles(t, "rim", 2, rimFile), false, installed[house]},
		{"two mods", append(densityModFiles(t, "sharp", 2, sharpFile), densityModFiles(t, "rim", 2, rimFile)...), true, installed[house]},
	} {
		b, set, err := serve(tt.files...)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		c := set.Classes[1]
		if c == nil || len(c.Frames) != 2 || c.Frames[1].Boundary == nil || b.density() != 2 {
			t.Fatalf("%s: class %+v at density %d", tt.name, c, b.density())
		}
		f := c.Frames[1]
		if !reflect.DeepEqual(f.RGBA(), decoded(installed[house], installed[house])) || !reflect.DeepEqual(f.Boundary.RGBA(), decoded(installed[edge], installed[house])) {
			t.Errorf("%s: the install's own frame changed", tt.name)
		}
		for address, raw := range installed {
			if servedText(t, b, address) != string(raw) {
				t.Errorf("%s: %s is served changed", tt.name, address)
			}
		}
		if (f.Dense != nil) != tt.base {
			t.Fatalf("%s: a sharper building %v, want %v", tt.name, f.Dense != nil, tt.base)
		}
		if tt.base {
			got := shownFrame(f.Dense)
			if !reflect.DeepEqual(got, decoded(sharp, sharp)) || got.RGBAAt(0, 0) != (color.RGBA{}) || got.RGBAAt(1, 0).A != 255 {
				t.Errorf("%s: the building's frame is not the sheet's", tt.name)
			}
		}
		if !reflect.DeepEqual(shownFrame(f.Boundary.Dense), decoded(rim, tt.colours)) {
			t.Errorf("%s: the edge is not drawn in its base sheet's colours", tt.name)
		}
	}

	for _, tt := range []struct {
		name, path string
		sheet      []byte
		want       string
	}{
		{"size", house, sheet(3, 32, 2, true), "frame 0 is 32x32, expected 64x64"},
		{"frames", house, sheet(3, 64, 3, true), "frame count is 3, expected 2"},
		{"palette", house, sheet(3, 64, 2, false), "needs its own palette"},
		{"a cursor", cursor, sheet(3, 64, 2, true), "picture-density 2"},
		{"no such sheet", "graphics/structures/house/barn.256", sharp, "picture-density 2"},
	} {
		_, _, err := serve(densityModFiles(t, "sharp", 2, map[string][]byte{tt.path: tt.sheet})...)
		for _, want := range []string{tt.want, `mod "sharp"`, "files/common/" + tt.path} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want %s", tt.name, err, want)
			}
		}
	}

	frame := func(blue uint8) *image.RGBA {
		m := image.NewRGBA(image.Rect(0, 0, 128, 128))
		for i := range 128 * 128 {
			if (i+i/128)%5 != 0 {
				m.SetRGBA(i%128, i/128, color.RGBA{R: uint8(i), G: uint8(i >> 8), B: blue, A: 255})
			}
		}
		return m
	}
	const second = "/frame_001.png"
	pair := map[string][]byte{}
	for address, blue := range map[string]uint8{house: 7, edge: 9} {
		pair[address+"/frame_000.png"], pair[address+second] = encodePNG(t, frame(1)), encodePNG(t, frame(blue))
	}
	dir := densityModFolder(t, "sharp", 4, pair)
	_, raw, err := mod.Pack(dir)
	if err != nil {
		t.Fatal(err)
	}
	mods := t.TempDir()
	writeFileAll(t, filepath.Join(mods, mod.PackedName("sharp")), raw)
	packed, err := mod.Resolve(mods, []string{"sharp"})
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]mod.Entry{"folder": mod.Load(dir), "packed": packed[0]} {
		files := entryFiles(t, e)
		if len(files) != 2 || files[0].Frames != nil || len(files[0].FrameParts) != 2 {
			t.Fatalf("%s: files %+v", name, files)
		}
		whole = true
		b, set, err := serve(files...)
		if err != nil || b.density() != 4 {
			t.Fatalf("%s: %v, density %d", name, err, b.density())
		}
		f := set.Classes[1].Frames[1]
		for what, d := range map[uint8]*terrain.DenseFrame{7: f.Dense, 9: f.Boundary.Dense} {
			if d == nil || !reflect.DeepEqual(d.Picture.Frame(d.Index, 4, d.Table), frame(what)) {
				t.Errorf("%s: the frame of blue %d is not drawn in its own colours", name, what)
				continue
			}
			if got := shownFrame(d).RGBAAt(0, 0); got != (color.RGBA{R: 65, B: what, A: 255}) {
				t.Errorf("%s: at density 2 the frame of blue %d begins with %v", name, what, got)
			}
		}
	}

	half := frame(7)
	half.SetRGBA(1, 0, color.RGBA{R: 1, A: 128})
	cut := pair[house+second][:len(pair[house+second])/2]
	for _, tt := range []struct {
		name, drop string
		more       map[string][]byte
		launch     bool // the launch takes it, the whole check alone refuses
		want       []string
	}{
		{"missing", edge + second, nil, false, []string{"missing frame_001.png", edge}},
		{"spare", "none", map[string][]byte{house + "/frame_002.png": cut}, false, []string{"extra frame_002.png", house}},
		{"size", "none", map[string][]byte{house + second: encodePNG(t, solidPicture(64, 64, color.RGBA{A: 255}))}, false, []string{"frame_001.png", "64x64", "128x128"}},
		{"broken", "none", map[string][]byte{house + second: cut}, true, []string{"frame_001.png is not a readable PNG", house}},
		{"half clear", "none", map[string][]byte{house + second: encodePNG(t, half)}, true, []string{"frame_001.png pixel (1,0) has alpha 128", house}},
		{"one half alone", edge, nil, false, []string{"also supply the frame folder", edge}},
		{"a native half", edge, map[string][]byte{edge: sheet(13, 128, 2, true)}, false, []string{"in place of the native file", edge}},
	} {
		files := maps.Clone(pair)
		maps.DeleteFunc(files, func(name string, _ []byte) bool { return strings.HasPrefix(name, tt.drop) })
		maps.Copy(files, tt.more)
		read := densityModFiles(t, "sharp", 4, files)
		whole = false
		_, set, err := serve(read...)
		if tt.launch {
			if err != nil {
				t.Fatalf("%s: the launch reads past a header: %v", tt.name, err)
			}
			if d := set.Classes[1].Frames[1].Dense; d.Picture.Frame(1, 4, d.Table) != nil {
				t.Errorf("%s: the frame is drawn", tt.name)
			}
			whole = true
			_, _, err = serve(read...)
		}
		for _, want := range append(tt.want, `mod "sharp"`) {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want %s", tt.name, err, want)
			}
		}
	}
}

// Bodies, objects and the sack take a mod's sharper sheets the same way, out
// of a mod folder and out of its packed file: a class, a hero and his fallen
// body, an object and the sack, with their edges. A colour tier and an owner's
// colours go through their own table. So do shots and spells: in the shared
// colours, in their own, with coverage, and the smoke of a trail. The sheets
// are not read whole at the launch: a frame that cannot be decoded passes there, a whole check refuses
// it by its number, and the game draws its own picture from the first failure
// on, as it does when the file is gone.
func TestModSheetsStandBesideBodiesObjectsAndSacks(t *testing.T) {
	const (
		orc, orcEdge = "graphics/units/monsters/orc/orc.256", "graphics/units/monsters/orc/orcb.256"
		oak          = "graphics/objects/trees/oak.256"
		sack         = graphicsPrefix + sackSheetPath
		sackEdge     = graphicsPrefix + sackBoundaryPath

		arrow, bolt, boltEdge = "graphics/projectiles/archer/arrow.256", "graphics/projectiles/goblin/bolt.256", "graphics/projectiles/goblin/boltb.256"
		fire, smoke           = "graphics/projectiles/fire/sprites.16a", "graphics/projectiles/smoke0/sprites.16a"
	)
	hero := graphicsPrefix + data.HeroSheetPath(data.HeroDirHeroes, data.BodyClubman)
	fallen := graphicsPrefix + data.HeroSheetPath(data.HeroDirHeroes, data.BodyUnarmed)
	number := func(name string, n int32) synth.RegNode { return synth.RegNode{Name: name, Kind: 2, Int: n} }
	class := func(id int32, more ...synth.RegNode) []synth.RegNode {
		return append([]synth.RegNode{number("ID", id), number("File", 0), number("Index", 0), number("Width", 8), number("Height", 8)}, more...)
	}
	tier := make([]byte, pal.TableOffset+pal.TableSize)
	tier[0], tier[1] = 'B', 'M'
	for i := range pal.TableSize {
		tier[pal.TableOffset+i] = uint8(i * 5)
	}
	installed := map[string][]byte{
		UnitRegistry:   synth.UnitsReg([]string{`monsters\orc\orc`}, class(1, number("Dying", 1)), class(10, number("Palette", 1))),
		ObjectRegistry: synth.ObjectsReg([]string{`trees\oak`}, class(0)),
		"graphics/units/monsters/orc/palette.pal": tier,
		projectileTableEntry:                      tier,
		ProjectileRegistry: synth.ProjectilesReg(3, []synth.RegNode{number("ID", 1), {Name: "File", Str: `archer\arrow`}},
			[]synth.RegNode{number("ID", 4), {Name: "File", Str: `goblin\bolt`}, number("Palette", 1)},
			[]synth.RegNode{number("ID", 10), {Name: "File", Str: `fire\sprites`}, number("Palette", 1), number("A16", 1)}),
	}
	sharp := map[string][]byte{}
	for i, address := range []string{orc, orcEdge, hero, fallen, oak, sack, sackEdge, bolt, boltEdge, arrow} {
		installed[address] = denseTestSheet(t, 3+2*i, 8, 2, address != arrow)
		sharp[address] = denseTestSheet(t, 23+2*i, 16, 2, address != arrow)
	}
	for i, address := range []string{fire, smoke} {
		installed[address], sharp[address] = coverageTestSheet(t, 3+2*i, 8), coverageTestSheet(t, 23+2*i, 16)
	}
	serve := func(whole bool, files ...mod.InstallFile) (*modFiles, error) {
		b := modFilesOver(t, nil)
		b.whole = whole
		for address, raw := range installed {
			b.fs.Overlay(address, func() ([]byte, error) { return raw, nil })
		}
		return b, b.serveInstallFiles(&Archives{Containers: b.fs, mods: b}, files)
	}

	dir := densityModFolder(t, "sharp", 2, sharp)
	_, raw, err := mod.Pack(dir)
	if err != nil {
		t.Fatal(err)
	}
	mods := t.TempDir()
	writeFileAll(t, filepath.Join(mods, mod.PackedName("sharp")), raw)
	packed, err := mod.Resolve(mods, []string{"sharp"})
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]mod.Entry{"folder": mod.Load(dir), "packed": packed[0]} {
		files := entryFiles(t, e)
		for _, f := range files {
			if f.Bytes != nil || f.Parts == nil || f.Parts.Size() != int64(len(sharp[f.Address])) {
				t.Fatalf("%s: %s comes with %d bytes, parts %v", name, f.File, len(f.Bytes), f.Parts)
			}
		}
		b, err := serve(true, files...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		units, err := LoadUnits(b.fs)
		if err != nil {
			t.Fatal(err)
		}
		statics, err := LoadStatics(b.fs)
		if err != nil {
			t.Fatal(err)
		}
		c, body := units.Classes[10], LoadHeroBody(b.fs, units, data.HeroDirHeroes, data.BodyClubman)
		if c == nil || body == nil || body.Corpse == nil || len(c.Tiers) != 1 || statics.Classes[1] == nil {
			t.Fatalf("%s: class %+v, hero %+v, objects %v", name, c, body, statics.Classes[1])
		}
		theirs := repalette(c.Frames, [256]color.RGBA{1: {R: 9, A: 255}, 200: {B: 77, A: 255}})
		colours := func(address string) *[256]color.RGBA {
			s, err := spr256.Decode(sharp[address])
			if err != nil {
				t.Fatal(err)
			}
			table, _ := s.Table()
			return table
		}
		tiered := c.TierFrames(1)[1]
		for _, tt := range []struct {
			what  string
			frame *terrain.StaticFrame
			sheet string
			table *[256]color.RGBA
		}{
			{"class", c.Frames[1], orc, nil},
			{"its edge", c.Frames[1].Boundary, orcEdge, colours(orc)},
			{"tier", tiered, orc, &tiered.Palette},
			{"its edge", tiered.Boundary, orcEdge, &tiered.Palette},
			{"owner", theirs[1], orc, &theirs[1].Palette},
			{"its edge", theirs[1].Boundary, orcEdge, &theirs[1].Palette},
			{"hero", body.Frames[1], hero, nil},
			{"fallen hero", body.Corpse.Frames[1], fallen, nil},
			{"object", statics.Classes[1].Frames[1], oak, nil},
			{"sack", LoadSackFrames(b.fs)[1], sack, nil},
			{"its edge", LoadSackBoundaries(b.fs)[1], sackEdge, colours(sack)},
		} {
			if tt.frame == nil || tt.frame.Width != 8 || !reflect.DeepEqual(shownFrame(tt.frame.Dense), sheetFrame(t, sharp[tt.sheet], tt.table)) {
				t.Errorf("%s: %s does not draw %s of the mod", name, tt.what, tt.sheet)
			}
		}
		shots, err := LoadProjectiles(b.fs)
		if err != nil || shots.Sheet(1) == nil || shots.Sheet(4) == nil || shots.Sheet(10) == nil || shots.Smoke[0] == nil {
			t.Fatalf("%s: shots %+v: %v", name, shots, err)
		}
		glow := func(address string) *image.RGBA {
			s, err := spr16.DecodeA(sharp[address], true)
			if err != nil {
				t.Fatal(err)
			}
			return s.Frames[1].RGBA(s.Palette)
		}
		theirOwn := shots.Sheet(4).Frames[1]
		spell := shots.Sheet(10).Frames[1].Dense
		for _, tt := range []struct {
			what  string
			dense *terrain.DenseFrame
			want  *image.RGBA
		}{
			{"a shot", theirOwn.Dense, sheetFrame(t, sharp[bolt], nil)},
			{"its edge", theirOwn.Boundary.Dense, sheetFrame(t, sharp[boltEdge], colours(bolt))},
			{"a shot in the shared colours", shots.Sheet(1).Frames[1].Dense, sheetFrame(t, sharp[arrow], sharedProjectileTable(b.fs))},
			{"a spell", spell, glow(fire)},
			{"smoke", shots.Smoke[0].Frames[1].Dense, glow(smoke)},
		} {
			if !reflect.DeepEqual(shownFrame(tt.dense), tt.want) {
				t.Errorf("%s: %s does not draw the picture of the mod", name, tt.what)
			}
		}
		full, sum := glow(fire), [4]int{}
		for _, p := range []image.Point{{2, 4}, {3, 4}, {2, 5}, {3, 5}} {
			c := full.RGBAAt(p.X, p.Y)
			sum[0], sum[1], sum[2], sum[3] = sum[0]+int(c.R), sum[1]+int(c.G), sum[2]+int(c.B), sum[3]+int(c.A)
		}
		want := color.RGBA{R: uint8((sum[0] + 2) / 4), G: uint8((sum[1] + 2) / 4), B: uint8((sum[2] + 2) / 4), A: uint8((sum[3] + 2) / 4)}
		if got := spell.Picture.Frame(1, 1, nil).RGBAAt(1, 2); got != want {
			t.Errorf("%s: at density 1 a spell's pixel is %v, want %v", name, got, want)
		}
	}

	oaks := func(files []mod.InstallFile) []*terrain.StaticFrame {
		t.Helper()
		b, err := serve(false, files...)
		if err != nil {
			t.Fatal(err)
		}
		statics, err := LoadStatics(b.fs)
		if err != nil {
			t.Fatal(err)
		}
		return statics.Classes[1].Frames
	}
	broken := slices.Clone(sharp[oak])
	at := pal.TableSize
	at += 12 + int(binary.LittleEndian.Uint32(broken[at+8:])) // past frame 0
	clear(broken[at+12 : len(broken)-4])
	files := densityModFiles(t, "sharp", 2, map[string][]byte{oak: broken})
	frames := oaks(files)
	first := frames[0].Dense
	if first.Picture.Frame(0, 2, nil) == nil || shownFrame(frames[1].Dense) != nil || first.Picture.Frame(0, 2, nil) != nil {
		t.Error("a frame that cannot be decoded does not leave the game's own pictures")
	}
	if _, err := serve(true, files...); err == nil || !strings.Contains(err.Error(), "frame 1") || !strings.Contains(err.Error(), "files/common/"+oak) || !strings.Contains(err.Error(), `mod "sharp"`) {
		t.Errorf("the whole check of a broken frame: %v", err)
	}

	dir = densityModFolder(t, "sharp", 2, map[string][]byte{oak: sharp[oak]})
	frames = oaks(entryFiles(t, mod.Load(dir)))
	writeFileAll(t, filepath.Join(dir, "files", "common", filepath.FromSlash(oak)), nil)
	if shownFrame(frames[1].Dense) != nil {
		t.Error("a file that is gone still gives a picture")
	}
}
