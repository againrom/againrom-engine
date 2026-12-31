package game

import (
	"fmt"
	"image"
	"image/color"

	"againrom/pkg/formats/spr16"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/render/terrain"
)

// LoadStatics decodes the object classes and their drawn frames out of the
// graphics container into the render tier's bundle.
//
// The bundle is keyed by the PLACEMENT BYTE, so the walk below runs 1..255
// through pkg/data's ByCode once and the b-1 offset between a byte and a
// class identity stays in the package that decoded it. No render-tier code
// learns the registry's identity convention, and a per-cell lookup
// downstream is an array read that cannot be out of bounds. Byte 0 is *no
// object* and is never asked: Classes[0] stays nil. A class whose ID is
// outside [0, 254] is consequently unreachable by any placement byte and is
// not loaded — there is no byte that could name it.
//
// ONLY AN UNREADABLE OR UNPARSEABLE REGISTRY IS AN ERROR. Everything the
// contract's "Class to sprite frame" rule excludes is a skip: those classes are
// loaded with their canvas geometry and a nil Frame, so the placement builder
// can count them apart from bytes that name nothing at all. The read error is
// returned unwrapped because the source's own read already yields an
// *fs.PathError naming the address, which is what lets a front-end's -check test
// it with errors.Is(err, fs.ErrNotExist) (AC-7).
//
// Each distinct sheet is read and decoded AT MOST ONCE per load, including the
// ones that fail: the shipped registry's 82 classes share far fewer sheets than
// that, and several select different frames of one sheet by Index
// (SPR256-FRAME-023). The cache is per call and is dropped with it, so nothing
// here holds an archive's bytes past the load.
func LoadStatics(src terrain.EntrySource) (*terrain.StaticSet, error) {
	classes, err := LoadObjectCatalog(src)
	if err != nil {
		return nil, err
	}
	return staticsOf(src, classes), nil
}

// staticsOf builds the bundle from an already loaded catalog.
func staticsOf(src terrain.EntrySource, classes *ObjectCatalog) *terrain.StaticSet {
	sheets := sheetCache{
		src:       src,
		decoded:   make(map[string]*spr256.Sprite),
		converted: make(map[string][]*terrain.StaticFrame),
	}
	set := new(terrain.StaticSet)
	for b := 1; b <= 0xff; b++ {
		c, ok := classes.ByCode(byte(b))
		if !ok {
			continue
		}
		// The canvas is carried across whatever it holds, negative included:
		// pkg/data's absent-everywhere default for these four keys is -1, and
		// StaticAnchor is defined at either sign. Deciding here that a class with
		// a negative canvas is undrawable would invent a fifth exclusion the
		// contract does not have.
		//
		// The WHOLE SHEET rides beside the one frame Index selects. A cycle names
		// its frames as Index + an offset, so every frame the timeline can reach
		// has to be drawable, and the memo behind frames() is per PATH — the
		// classes sharing a sheet share the converted slice rather than each
		// paying for a conversion of their own. Frame is left exactly as it was:
		// it is the drawability answer the census depends on, and this loader's
		// own arithmetic keeps the two in step.
		//
		// The timeline is pkg/data's expansion, carried across as plain ints.
		// Nothing in the render tier re-derives it, and nothing here reads Phases:
		// a class's phase count is set on classes carrying no arrays at all, so it
		// does not say whether a class has a cycle.
		path := c.SpritePath()
		frames := sheets.frames(path)
		sheets.boundaryFrames(frames, path, c.OverlayPath())
		set.Classes[b] = &terrain.StaticClass{
			Width:      int(c.Width),
			Height:     int(c.Height),
			CenterX:    int(c.CenterX),
			CenterY:    int(c.CenterY),
			FireObject: c.FireObject,
			Phases:     int(c.Phases),
			Frame:      sheets.frame(path, c.Index),
			Frames:     frames,
			Index:      int(c.Index),
			Timeline:   c.Timeline(),
		}
	}
	// DeadObject is a section subscript, while the bundle is keyed by the
	// placement byte (subscript+1). The entire dead class supplies geometry;
	// TERR-SPR-042 selects sheet frame0 and suppresses its animation.
	for b := 1; b <= 0xff; b++ {
		c, ok := classes.ByCode(byte(b))
		if !ok || c.DeadObject < 0 || c.DeadObject >= 255 {
			continue
		}
		dead := set.Classes[c.DeadObject+1]
		if dead == nil || len(dead.Frames) == 0 || dead.Frames[0] == nil {
			continue
		}
		variant := *dead
		variant.Frame, variant.Index, variant.Timeline, variant.Dead = dead.Frames[0], 0, nil, nil
		set.Classes[b].Dead = &variant
	}
	return set
}

// sheetCheck refuses bytes the sheet cache cannot decode: a mod's unit sheet
// is read as the install's sheets are.
func sheetCheck(b []byte) error {
	_, err := spr256.Decode(b)
	return err
}

// sheetCache reads and decodes each .256 sheet once per load, remembering the
// failures as well as the successes: a nil entry is a sheet that is absent or
// will not decode, and a second class naming it must not re-read it to find that
// out again. Presence in the map, never the value, is what says a path has been
// tried.
type sheetCache struct {
	src       terrain.EntrySource
	decoded   map[string]*spr256.Sprite
	converted map[string][]*terrain.StaticFrame
}

// sheet answers the decoded sheet a registry File path names, or nil for the two
// exclusions that are about the STREAM: an absent entry and one spr256 refuses.
//
// The memo is keyed by the registry's own path; the graphics prefix is added
// at the read. An empty path is absent by the address grammar. Neither failure
// is reported: the caller's answer to both is the same nil frame.
func (c *sheetCache) sheet(path string) *spr256.Sprite {
	if s, tried := c.decoded[path]; tried {
		return s
	}
	var s *spr256.Sprite
	if sheet, err := readInstallSheet(c.src, graphicsPrefix+path, sheetKind256); err == nil {
		s = sheet.b
	}
	c.decoded[path] = s
	return s
}

// sheetKind names the two sprite sheet formats an install carries.
type sheetKind uint8

const (
	sheetKind16A sheetKind = iota
	sheetKind256
)

// installSheet is one decoded sprite sheet of either format. The two
// pictures a caller asks of it, an RGBA frame and a colour row, go through the
// one place that checks a frame has area.
type installSheet struct {
	addr string
	a    *spr16.SpriteA
	b    *spr256.Sprite
}

// decodeInstallSheet decodes raw as a sheet of the given kind, wrapping a
// decode error with the address. The .16a palette is declared present.
func decodeInstallSheet(addr string, raw []byte, kind sheetKind) (*installSheet, error) {
	switch kind {
	case sheetKind16A:
		sprite, err := spr16.DecodeA(raw, true)
		if err != nil || sprite == nil {
			return nil, fmt.Errorf("%s: %w", addr, err)
		}
		return &installSheet{addr: addr, a: sprite}, nil
	case sheetKind256:
		sprite, err := spr256.Decode(raw)
		if err != nil || sprite == nil {
			return nil, fmt.Errorf("%s: %w", addr, err)
		}
		return &installSheet{addr: addr, b: sprite}, nil
	}
	return nil, fmt.Errorf("%s: unhandled format", addr)
}

// readInstallSheet reads addr from src and decodes it. A read error comes back
// unwrapped, so the source's own path error still names the address.
func readInstallSheet(src entrySource, addr string, kind sheetKind) (*installSheet, error) {
	raw, err := src.ReadFile(addr)
	if err != nil {
		return nil, err
	}
	return decodeInstallSheet(addr, raw, kind)
}

func (s *installSheet) count() int {
	if s.a != nil {
		return len(s.a.Frames)
	}
	return len(s.b.Frames)
}

func (s *installSheet) size(i int) (int, int) {
	if s.a != nil {
		return s.a.Frames[i].Width, s.a.Frames[i].Height
	}
	return s.b.Frames[i].Width, s.b.Frames[i].Height
}

// ownTable is the sheet's own 256 colours; a .16a sheet and a .256 sheet
// without a palette have none.
func (s *installSheet) ownTable() *[256]color.RGBA {
	if s.b == nil {
		return nil
	}
	table, _ := s.b.Table()
	return table
}

// colors is frame i's colour row through the sheet's palette, or through table
// for a .256 sheet.
func (s *installSheet) colors(i int, table *[256]color.RGBA) []color.RGBA {
	if s.a != nil {
		return s.a.Frames[i].Colors(s.a.Palette)
	}
	return s.b.Frames[i].Colors(table)
}

// picture is frame i as a premultiplied picture. A sheet without frames and a
// frame without area are errors: either would draw nothing, which a caller
// could not tell from a missing mode.
func (s *installSheet) picture(i int, table *[256]color.RGBA) (*image.RGBA, error) {
	if s.count() == 0 {
		return nil, fmt.Errorf("%s holds no frames", s.addr)
	}
	if w, h := s.size(i); w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%s frame %d is %dx%d and would draw nothing", s.addr, i, w, h)
	}
	if s.a != nil {
		return s.a.Frames[i].RGBA(s.a.Palette), nil
	}
	return s.b.Frames[i].RGBA(table), nil
}

// pictures is every frame as a picture.
func (s *installSheet) pictures(table *[256]color.RGBA) ([]*image.RGBA, error) {
	out := make([]*image.RGBA, s.count())
	for i := range out {
		p, err := s.picture(i, table)
		if err != nil {
			return nil, err
		}
		out[i] = p
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s holds no frames", s.addr)
	}
	return out, nil
}

// effectFrames is every frame as an effect frame, or nil for a sheet without
// frames or without a table.
func (s *installSheet) effectFrames(table *[256]color.RGBA) []*terrain.EffectFrame {
	if s.a != nil && len(s.a.Palette) == 0 || s.b != nil && table == nil {
		return nil
	}
	out := make([]*terrain.EffectFrame, 0, s.count())
	for i := 0; i < s.count(); i++ {
		w, h := s.size(i)
		out = append(out, &terrain.EffectFrame{Width: w, Height: h, Pixels: s.colors(i, table)})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// frame converts the one frame a class's Index selects into the render tier's
// own frame type, or answers nil for any of the four exclusions.
//
// A non-nil frame is the whole drawability rule: only no sheet, no palette or
// an Index outside the sheet is refused. A frame of no area is returned, so the
// census records a cell that resolved. Index is range-checked at both ends: the
// registry's default for an omitted Index is -1.
//
// The palette is the SHEET'S own and rides on the frame. Its entries are
// written at full opacity: the format's fourth palette byte is reserved and
// not an alpha channel, transparency here is structural, and StaticFrame's
// contract is that nothing may read an entry's alpha as one.
func (c *sheetCache) frame(path string, index int32) *terrain.StaticFrame {
	if frames, converted := c.converted[path]; converted {
		if index < 0 || int(index) >= len(frames) {
			return nil
		}
		return frames[index]
	}
	s := c.sheet(path)
	if s == nil || index < 0 || int(index) >= len(s.Frames) {
		return nil
	}
	src := s.Frames[index]
	out := &terrain.StaticFrame{Width: src.Width, Height: src.Height}

	// The palette-less exclusion. The bound is the DESTINATION's own length, so
	// a sheet whose palette is short of the array this fills cannot leave part of
	// it at the zero colour while the rest is the sheet's.
	table, ok := s.Table()
	if !ok {
		return nil
	}
	out.Palette = *table

	// Copied, never aliased: spr256's grid is the decoder's own memory, and the
	// cache hands one sheet to every class that names it.
	out.Pixels = make([]terrain.StaticPixel, len(src.Pixels))
	for i, p := range src.Pixels {
		out.Pixels[i] = terrain.StaticPixel{Index: p.Index, Opaque: p.Opaque}
	}
	return out
}

func (c *sheetCache) frames(path string) []*terrain.StaticFrame {
	if out, tried := c.converted[path]; tried {
		return out
	}
	var out []*terrain.StaticFrame
	if s := c.sheet(path); s != nil {
		for i := range s.Frames {
			f := c.frame(path, int32(i))
			if f == nil {
				out = nil
				break
			}
			out = append(out, f)
		}
	}
	c.dense(path).beside(out, nil)
	c.converted[path] = out
	return out
}

func (c *sheetCache) dense(path string) *densePicture { return denseBeside(c.src, graphicsPrefix+path) }

// denseBeside is the mod's dense sheet that hangs beside address in src, nil
// for none and for a source that holds a mod's own data.
func denseBeside(src entrySource, address string) *densePicture {
	s, ok := src.(interface{ Beside(string) any })
	if !ok {
		return nil
	}
	p, _ := s.Beside(address).(*densePicture)
	return p
}
