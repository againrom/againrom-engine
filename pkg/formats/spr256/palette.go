package spr256

import (
	"image/color"
	"sort"

	"againrom/pkg/formats/pal"
)

// PaletteOrder selects the order of the entries in a built palette.
type PaletteOrder int

const (
	// FirstSeen puts each colour where the frames first show it.
	FirstSeen PaletteOrder = iota
	// Ascending puts the colours by red, then green, then blue.
	Ascending
)

// Palette is one palette built for a set of frames, with the facts of its
// construction. Entries are its colours in the requested order, each with the
// low bits of its channels already dropped; a table of 256 entries fills the
// rest with the zero colour. Colours is the exact number of distinct visible
// colours at drop 0, and Dropped is the number of low bits dropped from each
// channel to fit 256 entries.
type Palette struct {
	Entries []Color
	Colours int
	Dropped uint8

	mask uint8
	at   map[[3]uint8]uint8
}

// RGBA256 is the entries as a full table of opaque colours, the rest zero.
func (p Palette) RGBA256() [256]color.RGBA {
	var t [256]color.RGBA
	for i, c := range p.Entries {
		t[i] = color.RGBA{R: c.R, G: c.G, B: c.B, A: 0xff}
	}
	return t
}

// Index answers the entry of c in the palette: the colour's channels with its
// low Dropped bits dropped name the entry. A colour the palette does not hold
// answers 0.
func (p Palette) Index(c color.NRGBA) uint8 {
	return p.at[[3]uint8{c.R & p.mask, c.G & p.mask, c.B & p.mask}]
}

// BuildPalette makes one palette for frames: the distinct colours the visible
// pixels hold (A 0 is not drawn), dropping low bits of each channel, up to
// maxDrop (clamped to 0..8), until at most 256 entries hold them all. order
// puts the entries first-seen or ascending. When the colours still exceed 256
// at maxDrop it answers also the first colour that did not fit; the palette
// then holds the first 256 entries. Otherwise that colour is nil.
func BuildPalette(frames [][]color.NRGBA, maxDrop int, order PaletteOrder) (Palette, *Color) {
	maxDrop = min(max(maxDrop, 0), 8)
	var keys [][3]uint8
	var mask uint8
	colours := 0
	dropped := uint8(0)
	fits := false
	for drop := 0; drop <= maxDrop; drop++ {
		mask = uint8(0xff) << drop
		seen := map[[3]uint8]bool{}
		keys = keys[:0]
		for _, px := range frames {
			for _, p := range px {
				if p.A == 0 {
					continue
				}
				k := [3]uint8{p.R & mask, p.G & mask, p.B & mask}
				if !seen[k] {
					seen[k] = true
					keys = append(keys, k)
				}
			}
		}
		if drop == 0 {
			colours = len(keys)
		}
		dropped = uint8(drop)
		if len(keys) <= pal.EntryCount {
			fits = true
			break
		}
	}
	if order == Ascending {
		sort.Slice(keys, func(i, j int) bool {
			a, b := keys[i], keys[j]
			if a[0] != b[0] {
				return a[0] < b[0]
			}
			if a[1] != b[1] {
				return a[1] < b[1]
			}
			return a[2] < b[2]
		})
	}
	var overflow *Color
	if !fits {
		c := Color{R: keys[pal.EntryCount][0], G: keys[pal.EntryCount][1], B: keys[pal.EntryCount][2]}
		overflow = &c
		keys = keys[:pal.EntryCount]
	}
	var entries []Color
	at := make(map[[3]uint8]uint8, len(keys))
	for i, k := range keys {
		entries = append(entries, Color{R: k[0], G: k[1], B: k[2]})
		at[k] = uint8(i)
	}
	return Palette{Entries: entries, Colours: colours, Dropped: dropped, mask: mask, at: at}, overflow
}
