package game

import (
	"againrom/pkg/installinfo"
	"fmt"
	"slices"

	"againrom/pkg/formats/spr16"
	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
)

// A font is two nodes, and this is where they are joined: the glyph atlas
// and its advance sidecar are separate archive entries with no reference to
// each other, so the only thing that can say they belong together is
// whatever holds both.

const (
	// DefaultFont is the base name of the font a caller takes when it has no
	// reason to want another: 224 records at a 16x15 cell, the only one of the
	// byte-control atlases that is byte-identical between the two shipped
	// releases. It is a DEFAULT and not a lock — LoadFont takes the base name,
	// and font2 (224 records, 8x10) and font3 (64 records, 8x6) load through the
	// same call.
	DefaultFont = "font1"

	// FontSpacing is the letter spacing the engine's own font construction
	// passes, added after every glyph. It lives here beside the addresses
	// because it comes from the same place they do: how a font object is built.
	FontSpacing = 2
)

// FontAtlasPath and FontAdvancePath are the two nodes of font base, addressed
// through the container filesystem — each carries graphics.res's identity
// segment, so the caller need not know which archive a font comes from.
func FontAtlasPath(base string) string   { return graphicsPrefix + base + "/" + base + ".16" }
func FontAdvancePath(base string) string { return graphicsPrefix + base + "/" + base + ".dat" }

// FontAtlasPathA is FontAtlasPath for a font whose atlas ships as `.16a`.
//
// FONT4 IS THE ONLY ONE (SPR16A-FONT-018: the construction site names
// font1/2/3 through the `.16` class and font4 through the `.16a` class), and
// both shipped roots carry `font4/font4.16a` and `font4/font4.dat` and no
// `font4/font4.16`. The sidecar's address is unchanged, which is why
// FontAdvancePath is reused rather than restated.
func FontAtlasPathA(base string) string { return graphicsPrefix + base + "/" + base + ".16a" }

// LanguagePath is the entry an install names its own language in.
var LanguagePath = installinfo.LanguagePath

// LanguageSelector forwards to the one language selector.
func LanguageSelector(src terrain.EntrySource) int { return installinfo.LanguageSelector(src) }

// FontSelector is the one text selector: font's selector, or with no font
// the reader's no-font answer (InstallResources 0, MapInspector the
// install's language).
func FontSelector(font *text.Font, fallback int) int {
	if font != nil {
		return font.Selector
	}
	return fallback
}

// textSelector is the install's text selector; with no readable font it is 0,
// LanguageSelector's "no language named" value.
func (in *InstallResources) textSelector() int {
	return FontSelector(in.Font.Value(), 0)
}

// FontAtlasClass is how a font's atlas ships: its extension and its decoder.
type FontAtlasClass int

const (
	FontShades   FontAtlasClass = iota // `.16` opaque shades
	FontCoverage                       // `.16a` alpha levels as coverage (DIV-303)
)

func (c FontAtlasClass) AtlasPath(base string) string {
	if c == FontCoverage {
		return FontAtlasPathA(base)
	}
	return FontAtlasPath(base)
}

// glyphs decodes an atlas without advances. A `.16a` stream declares its
// 1024-byte palette (SPR16A-FONT-018); its indices are dropped.
func (c FontAtlasClass) glyphs(atlas []byte) ([]text.Glyph, error) {
	var out []text.Glyph
	if c == FontCoverage {
		sprite, err := spr16.DecodeA(atlas, true)
		if err != nil {
			return nil, err
		}
		for _, f := range sprite.Frames {
			pixels := make([]text.Pixel, len(f.Pixels))
			for j, p := range f.Pixels {
				pixels[j] = text.Pixel{Level: p.Level, Painted: p.Painted}
			}
			out = append(out, text.Glyph{Width: f.Width, Height: f.Height, Pixels: pixels, CoverageLevels: true})
		}
		return out, nil
	}
	frames, err := spr16.DecodeG(atlas)
	if err != nil {
		return nil, err
	}
	for _, f := range frames {
		pixels := make([]text.Pixel, len(f.Pixels))
		for j, p := range f.Pixels {
			pixels[j] = text.Pixel{Level: p.Value, Painted: p.Painted}
		}
		out = append(out, text.Glyph{Width: f.Width, Height: f.Height, Pixels: pixels})
	}
	return out, nil
}

// narrowUnderscore makes the underscore of the editor's copy of a face as wide
// as a letter. The install's face draws it two letters wide, so a key such as
// skill_cap reads with a doubled underscore. The game's own text keeps the
// face as it ships.
func narrowUnderscore(f *text.Font) {
	u, o := int('_')-text.FirstChar, int('o')-text.FirstChar
	if f == nil || u >= len(f.Glyphs) || o >= len(f.Glyphs) {
		return
	}
	g, letter := &f.Glyphs[u], f.Glyphs[o]
	if g.Width <= 0 || letter.Advance <= 0 || g.Advance <= letter.Advance {
		return
	}
	pixels := slices.Clone(g.Pixels)
	for i := range pixels {
		if i%g.Width > letter.Advance {
			pixels[i] = text.Pixel{}
		}
	}
	g.Pixels, g.Advance = pixels, letter.Advance
}

// LoadFont is the one font loader: it joins font base's atlas, decoded as
// class, with its advance sidecar. It does not set the selector, which lives
// in another archive; the caller sets it. Every failure is an error, never a
// partial font: a read error comes back unwrapped, a decode error names its
// node, a count mismatch names both, and an atlas with no record is refused.
func LoadFont(src terrain.EntrySource, base string, class FontAtlasClass) (*text.Font, error) {
	atlasPath := class.AtlasPath(base)
	if src == nil {
		return nil, fmt.Errorf("%s: no graphics archive", atlasPath)
	}

	atlasBytes, err := src.ReadFile(atlasPath)
	if err != nil {
		return nil, err
	}
	glyphs, err := class.glyphs(atlasBytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", atlasPath, err)
	}
	if len(glyphs) == 0 {
		return nil, fmt.Errorf("%s: font atlas holds no glyph record", atlasPath)
	}

	advPath := FontAdvancePath(base)
	advBytes, err := src.ReadFile(advPath)
	if err != nil {
		return nil, err
	}
	advances, err := spr16.Advances(advBytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", advPath, err)
	}
	if len(advances) != len(glyphs) {
		return nil, fmt.Errorf("%s has %d advances for %s's %d glyph records",
			advPath, len(advances), atlasPath, len(glyphs))
	}
	for i := range glyphs {
		glyphs[i].Advance = advances[i]
	}
	return &text.Font{Spacing: FontSpacing, Glyphs: glyphs}, nil
}
