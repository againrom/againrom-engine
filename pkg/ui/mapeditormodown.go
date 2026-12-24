package ui

import (
	"fmt"
	"slices"
	"strconv"
)

// OwnPlace is where the open mod holds a record: the page that shows it, by
// name, and its row's key there. ID is the record's own name, which a change
// of what it is called or of the rows before it leaves as it is.
type OwnPlace struct{ Page, Key, ID string }

// same reports that p and q are one record of the mod.
func (p OwnPlace) same(q OwnPlace) bool { return p.Page == q.Page && p.ID == q.ID }

// The palettes whose choices ModOwn knows beside the steps of a new record:
// the classes the terrain brush paints and the classes of map objects.
const (
	OwnTerrain = "terrain"
	OwnObject  = "object"
)

// InspectionModOwn is a host that says which choices of a palette are records
// of the open mod: by a new record's step key, OwnTerrain or OwnObject.
type InspectionModOwn interface {
	ModOwn(kind string) map[int64]OwnPlace
}

func (e *MapEditor) modOwn(kind string) map[int64]OwnPlace {
	if e.doc == nil {
		return nil
	}
	if host, ok := Seam[InspectionModOwn](e.doc.Edits); ok {
		return host.ModOwn(kind)
	}
	return nil
}

// ownGroups are the palette's groups over choices with the mod's own choices
// taken out of theirs into one group before them, in each block of the grid.
func (e *MapEditor) ownGroups(choices []InspectionChoice) []InspectionChoiceGroup {
	groups, own := e.place.groups, e.place.own
	if len(own) == 0 {
		return groups
	}
	if len(groups) == 0 {
		all := InspectionChoiceGroup{}
		for _, c := range choices {
			all.Values = append(all.Values, c.Value)
		}
		groups = []InspectionChoiceGroup{all}
	}
	// A grid of ticks shows its blocks as heads, one under another.
	ticks := recordKinds[e.place.kind].grid.ticks
	block := func(g InspectionChoiceGroup) string {
		if ticks {
			return ""
		}
		return g.Block
	}
	head := e.ownHead()
	var out []InspectionChoiceGroup
	first := map[string]int{}
	for _, g := range groups {
		if _, ok := first[block(g)]; !ok {
			mine := InspectionChoiceGroup{Block: g.Block, Head: head}
			if ticks {
				mine.Block, mine.Head = head, ""
			}
			first[block(g)] = len(out)
			out = append(out, mine)
		}
		mine := &out[first[block(g)]]
		var rest []int64
		for _, v := range g.Values {
			if _, ok := own[v]; !ok {
				rest = append(rest, v)
			} else if !slices.Contains(mine.Values, v) {
				mine.Values = append(mine.Values, v)
			}
		}
		g.Values = rest
		out = append(out, g)
	}
	return out
}

// ownHead heads the mod's own things in a palette.
func (e *MapEditor) ownHead() string {
	return fmt.Sprintf(e.word("editor.place.frommod"), e.homeMod())
}

// ownChoice is choice v as the palette offers it now: the value the mod's
// record was has by now where v stood for one. False when choices lacks it.
func ownChoice(own map[int64]OwnPlace, choices []InspectionChoice, v int64, was OwnPlace) (int64, bool) {
	if was != (OwnPlace{}) && !was.same(own[v]) {
		_, other := own[v]
		for now, p := range own {
			if p.same(was) {
				v, other = now, false
				break
			}
		}
		if other {
			return v, false
		}
	}
	return v, slices.ContainsFunc(choices, func(c InspectionChoice) bool { return c.Value == v })
}

// followOwn keeps what the palette of kind has armed or ticked on the same
// records of the mod after an edit gave them other values or took one out.
func (e *MapEditor) followOwn(kind RecordKind, key string) {
	was := e.place.ownOf[kind]
	if e.place.ownOf == nil {
		e.place.ownOf = map[RecordKind]map[int64]OwnPlace{}
	}
	e.place.ownOf[kind] = e.place.own
	if recordKinds[kind].grid.ticks {
		var sack []int64
		for _, v := range e.place.sack {
			if now, ok := ownChoice(e.place.own, e.place.choices, v, was[v]); ok || was[v] == (OwnPlace{}) {
				sack = append(sack, now)
			}
		}
		e.place.sack = sack
		return
	}
	r, v, ok := e.placing(key)
	if !ok || r.kind != kind || was[v] == (OwnPlace{}) {
		return
	}
	now, held := ownChoice(e.place.own, e.place.choices, v, was[v])
	if !held {
		e.leave(leavePick | leavePrompt)
		return
	}
	for i, st := range r.steps {
		if st.Key == key {
			r.texts[i] = strconv.FormatInt(now, 10)
		}
	}
}

// ownFirst are rows with those of the mod's own classes first, and how many
// those are.
func ownFirst[R any](own map[int64]OwnPlace, rows []R, value func(R) int) ([]R, int) {
	if len(own) == 0 {
		return rows, 0
	}
	var mine, rest []R
	for _, r := range rows {
		if _, ok := own[int64(value(r))]; ok {
			mine = append(mine, r)
		} else {
			rest = append(rest, r)
		}
	}
	return append(mine, rest...), len(mine)
}

// keptRow is what the selected row of a brush list stood for: the class value
// and, for one of the mod's, its record.
type keptRow struct {
	set        bool
	sel, value int
	own        OwnPlace
}

// ownRows are a brush list's rows with the mod's own first, after the lead
// rows that are no class. The mode's chosen class stays chosen when an edit
// of the mod moves its row.
func ownRows[R any](e *MapEditor, mode brushMode, kind string, lead int, rows []R, value func(R) int) []R {
	own := e.modOwn(kind)
	lead = min(lead, len(rows))
	classes, _ := ownFirst(own, rows[lead:], value)
	out := append(slices.Clone(rows[:lead]), classes...)
	sel, kept := &e.brush.sel[mode], &e.brush.kept[mode]
	if kept.set && kept.sel == *sel {
		if n := slices.IndexFunc(out, func(r R) bool {
			if kept.own != (OwnPlace{}) {
				return own[int64(value(r))].same(kept.own)
			}
			return value(r) == kept.value
		}); n >= 0 {
			*sel = n
		}
	}
	if *sel >= 0 && *sel < len(out) {
		v := value(out[*sel])
		*kept = keptRow{set: true, sel: *sel, value: v, own: own[int64(v)]}
	}
	return out
}

// brushTerrains are the terrain list's rows, the mod's own first.
func (e *MapEditor) brushTerrains() []BrushTerrain {
	h := e.brushHost()
	if h == nil {
		return nil
	}
	return ownRows(e, brushTerrain, OwnTerrain, 0, h.BrushTerrains(), func(t BrushTerrain) int { return t.Class })
}

// ownWord is a brush list's row text of class value, marked for a class of
// the mod.
func (e *MapEditor) ownWord(kind string, value int, text string) string {
	if _, ok := e.modOwn(kind)[int64(value)]; ok {
		return fmt.Sprintf(e.word("editor.place.ownrow"), text)
	}
	return text
}

// armedOwn is the mod's record behind the choice the shown palette places or
// paints, false for a choice of the game's.
func (e *MapEditor) armedOwn() (OwnPlace, bool) {
	place := func(own map[int64]OwnPlace, v int64) (OwnPlace, bool) {
		p, ok := own[v]
		return p, ok
	}
	if kind, key, _, ok := e.placeGridOf(); ok {
		if n := len(e.place.sack); recordKinds[kind].grid.ticks && n > 0 {
			return place(e.place.own, e.place.sack[n-1])
		}
		if r, v, placing := e.placing(key); placing && r.kind == kind {
			return place(e.place.own, v)
		}
	}
	if e.forestOn() {
		// The class ticked last, else the first of the mod's ticked.
		own := e.modOwn(OwnObject)
		for _, code := range append([]int{e.brush.forest.last}, e.forestTicked()...) {
			if p, ok := own[int64(code)]; ok && e.brush.forest.ticks[code] {
				return p, true
			}
		}
	}
	if !e.brushWindowOf().list {
		return OwnPlace{}, false
	}
	switch sel := e.brush.sel[e.brush.mode]; e.shownBrush().list {
	case brushListTerrain:
		if class, ok := e.brushTerrainClass(); ok {
			return place(e.modOwn(OwnTerrain), int64(class))
		}
	case brushListObjects:
		if rows := e.brushObjectRows(); sel >= 0 && sel < len(rows) {
			return place(e.modOwn(OwnObject), int64(rows[sel].Code))
		}
	}
	return OwnPlace{}, false
}

// openInMod shows the mod's record behind the armed choice on its page.
func (e *MapEditor) openInMod() {
	if p, ok := e.armedOwn(); ok {
		if err := e.showModThing(p.Page, ModThing{Key: p.Key}); err != nil {
			e.message = err.Error()
		}
	}
}
