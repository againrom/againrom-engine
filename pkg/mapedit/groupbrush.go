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
// (GroupBlend) is a strip of the install's land layout over that class, or
// of its water layout for a water group's shore or joint with other water,
// and the one corner rule paints, reads and draws it as an install strip.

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

// GroupBlend is a mod tile group that holds one strip: its words sit in the
// install's land layout (edges, corners, tips and full cells), or in its
// water layout when Water, as the install's water does over Land. The
// strip's primary class is the group's own (GroupClass) and its secondary
// Underlay, a land class other than Water. A water group's joint with other
// water is a group of its own: Of names the water group whose class is the
// primary, and Underlay is Water or another water group's class.
type GroupBlend struct {
	Group    int
	Underlay uint8
	Water    bool
	Of       int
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
// group outside the mod groups, a second blend of one group, a shore or land
// blend whose underlay is not a land class other than Water, and a joint
// that is not of a water group's shore to Water or to another one, or that
// repeats the two classes of another joint.
func ruleOf(blends []GroupBlend) (*cornerRule, error) {
	if len(blends) == 0 {
		return installRule, nil
	}
	var key blendKey
	mod := func(g int) bool { return g >= firstModGroup && g < modGroupEnd }
	for _, b := range blends {
		switch {
		case !mod(b.Group):
			return nil, fmt.Errorf("mapedit: tile group %d is not a mod group", b.Group)
		case key[b.Group-firstModGroup].underlay != 0:
			return nil, fmt.Errorf("mapedit: tile group %d blends twice", b.Group)
		case b.Of == 0 && (b.Underlay < ClassLand || int(b.Underlay) >= ClassCount || b.Underlay == ClassWater):
			return nil, fmt.Errorf("mapedit: tile group %d blends over class %d, not a land class", b.Group, b.Underlay)
		case b.Of != 0 && (!b.Water || !mod(b.Of) || b.Of == b.Group || b.Underlay == 0):
			return nil, fmt.Errorf("mapedit: tile group %d holds a joint of group %d, not of a water group", b.Group, b.Of)
		}
		key[b.Group-firstModGroup] = blendSpec{underlay: b.Underlay, water: b.Water, of: b.Of}
	}
	shore := func(c uint8) bool {
		g, ok := classGroup(c)
		if !ok {
			return false
		}
		s := key[int(g)-firstModGroup]
		return s.water && s.of == 0 && s.underlay != 0
	}
	joints := map[[2]uint8]bool{}
	for _, b := range blends {
		if b.Of == 0 {
			continue
		}
		own, other := GroupClass(b.Of), b.Underlay
		pair := [2]uint8{min(own, other), max(own, other)}
		switch {
		case !shore(own) || other != ClassWater && (other == own || !shore(other)):
			return nil, fmt.Errorf("mapedit: tile group %d joins group %d to class %d; a joint joins a water group's shore to Water or to another", b.Group, b.Of, other)
		case joints[pair]:
			return nil, fmt.Errorf("mapedit: tile group %d joins classes %d and %d a second time", b.Group, own, other)
		}
		joints[pair] = true
	}
	rules.Lock()
	defer rules.Unlock()
	if r, ok := rules.of[key]; ok {
		return r, nil
	}
	var sorted []GroupBlend
	for i, s := range key {
		if s.underlay != 0 {
			sorted = append(sorted, GroupBlend{Group: firstModGroup + i, Underlay: s.underlay, Water: s.water, Of: s.of})
		}
	}
	r := newCornerRule(sorted)
	rules.of[key] = r
	return r, nil
}

// blendKey is the strip of each mod group, an underlay of 0 for none.
type blendKey [modGroups]blendSpec

// blendSpec is one mod group's strip as a GroupBlend names it.
type blendSpec struct {
	underlay uint8
	water    bool
	of       int
}

// rules are the corner rules built, by their mod groups' underlays: a rule
// is a function of them alone and is never written after it is built.
var rules = struct {
	sync.Mutex
	of map[blendKey]*cornerRule
}{of: map[blendKey]*cornerRule{}}

// BlendFrames is the frames each of a blending group's four strips must hold:
// one past the last frame of that column the land layout reads, or the water
// layout for a group of water.
func BlendFrames(water bool) [4]int {
	var need [4]int
	add := func(ws []word) {
		for _, w := range ws {
			need[w.b] = max(need[w.b], int(w.s)+1)
		}
	}
	l := landLayout
	if water {
		l = waterLayout
	}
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

// blends reports whether the rule holds a strip of mod group g whose primary
// is g's own class: a group a brush paints. A joint's group is not one.
func (r *cornerRule) blends(g int) bool {
	f, ok := r.groupFamily(uint16(g))
	return ok && g >= firstModGroup && f.primary == GroupClass(g)
}

// groupStroke is a tile stroke of a mod group: every covered cell takes one
// of b.Words, chosen by the fill (the position pattern, a draw or a variant),
// without bit 13, unless b.Replace keeps it. b.Value names the group, and
// every word must be of it.
func (e *Editor) groupStroke(f frame, b Brush, at []Cell, w, h int, class func(uint16) uint8) (edit, error) {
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
			if painted[i] || !b.replaces(old[i], class) {
				return
			}
			painted[i] = true
			next[i], _ = b.FillWord(x, y)
		})
	}
	return e.tileEdit(f, w, old, next, painted), nil
}
