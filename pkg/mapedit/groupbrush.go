package mapedit

import (
	"fmt"
	"sync"

	"againrom/pkg/formats/alm"
)

// A mod's tile group names a group past the install's
// (alm.InstallTileGroups). A group that names no underlay is painted in whole
// cells: a stroke writes each covered cell one of the group's words and no
// corner rule reads or rewrites a cell of it. A group that names one
// (GroupBlend) is a strip of the install's land layout over that class, and
// the one corner rule paints, reads and draws it as an install strip.

// The mod groups are firstModGroup to modGroupEnd-1, modGroups of them.
const (
	firstModGroup = alm.InstallTileGroups
	modGroupEnd   = alm.TileGroupCount
	modGroups     = modGroupEnd - firstModGroup
)

// groupBrushBase is added to a mod group's number to make its brush value,
// so the value never equals a terrain class.
const groupBrushBase = 0x100

// GroupBrush is the brush value that paints tile group g.
func GroupBrush(g int) int { return groupBrushBase + g }

// BrushGroup is the tile group a brush value paints; false for a terrain
// class or a value no mod group can have.
func BrushGroup(v int) (int, bool) {
	g := v - groupBrushBase
	return g, g >= alm.InstallTileGroups && g < alm.TileGroupCount
}

// GroupBlend is a mod tile group that blends over an install class: its
// words sit in the install's land layout (edges, corners, tips and full
// cells), whose primary class is the group's own (GroupClass) and whose
// secondary is Underlay, a land class other than Water.
type GroupBlend struct {
	Group    int
	Underlay uint8
}

// GroupClass is the class the corner rule gives mod group g's own corners;
// it follows the install's classes and never equals one.
func GroupClass(g int) uint8 { return uint8(ClassCount + g - firstModGroup) }

// classGroup is the mod group whose class is c; false for an install class.
func classGroup(c uint8) (uint16, bool) {
	g := int(c) - ClassCount + firstModGroup
	return uint16(g), int(c) >= ClassCount && g < modGroupEnd
}

// ruleOf is the corner rule of the install's strips and blends, refusing a
// group outside the mod groups, a second blend of one group and an underlay
// that is not a land class other than Water.
func ruleOf(blends []GroupBlend) (*cornerRule, error) {
	if len(blends) == 0 {
		return installRule, nil
	}
	var key blendKey
	for _, b := range blends {
		switch {
		case b.Group < firstModGroup || b.Group >= modGroupEnd:
			return nil, fmt.Errorf("mapedit: tile group %d is not a mod group", b.Group)
		case key[b.Group-firstModGroup] != 0:
			return nil, fmt.Errorf("mapedit: tile group %d blends twice", b.Group)
		case b.Underlay < ClassLand || int(b.Underlay) >= ClassCount || b.Underlay == ClassWater:
			return nil, fmt.Errorf("mapedit: tile group %d blends over class %d, not a land class", b.Group, b.Underlay)
		}
		key[b.Group-firstModGroup] = b.Underlay
	}
	rules.Lock()
	defer rules.Unlock()
	if r, ok := rules.of[key]; ok {
		return r, nil
	}
	var sorted []GroupBlend
	for i, u := range key {
		if u != 0 {
			sorted = append(sorted, GroupBlend{Group: firstModGroup + i, Underlay: u})
		}
	}
	r := newCornerRule(sorted)
	rules.of[key] = r
	return r, nil
}

// blendKey is the underlay of each mod group, 0 for none.
type blendKey [modGroups]uint8

// rules are the corner rules built, by their mod groups' underlays: a rule
// is a function of them alone and is never written after it is built.
var rules = struct {
	sync.Mutex
	of map[blendKey]*cornerRule
}{of: map[blendKey]*cornerRule{}}

// BlendFrames is the frames each of a blending group's four strips must hold:
// one past the last frame of that column the land layout reads.
func BlendFrames() [4]int {
	var need [4]int
	add := func(ws []word) {
		for _, w := range ws {
			need[w.b] = max(need[w.b], int(w.s)+1)
		}
	}
	l := landLayout
	add(l.pureP)
	add(l.pureS)
	for d := range 4 {
		add(l.edge[d])
		add(l.inner[d])
		add(l.outer[d])
		add(l.tip[d])
	}
	return need
}

// blends reports whether the rule holds a strip of mod group g.
func (r *cornerRule) blends(g int) bool {
	_, ok := r.groupFamily(uint16(g))
	return ok && g >= firstModGroup
}

// groupStroke is a tile stroke of a mod group: every covered cell takes one
// of b.Words, chosen by the fill (the position pattern, a draw or a variant),
// without bit 13. b.Value names the group, and every word must be of it.
func (e *Editor) groupStroke(f frame, b Brush, at []Cell, w, h int) (edit, error) {
	g, ok := BrushGroup(b.Value)
	if !ok {
		return nil, fmt.Errorf("mapedit: %d is not a mod tile group's brush", b.Value)
	}
	for _, word := range b.Words {
		if alm.TileGroup(word) != g || word&alm.TileImpassable != 0 {
			return nil, fmt.Errorf("mapedit: word %#04x is not a word of tile group %d", word, g)
		}
	}
	span := f.required(alm.TypeTiles)
	old := e.tileWords(span, w*h)
	next := append([]uint16(nil), old...)
	painted := make([]bool, len(old))
	for _, cell := range at {
		b.walk(cell, w, h, func(x, y, _ int) {
			i := y*w + x
			if painted[i] {
				return
			}
			painted[i] = true
			next[i], _ = b.FillWord(x, y)
		})
	}
	return e.tileEdit(f, w, old, next, painted), nil
}
