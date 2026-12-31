package game

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The first game's party belongs to one chapter town at a time: the town it
// travelled to last, and the town it left for a mission until it travels
// again. Each chapter town of the campaign's catalog keeps its own state,
// built by newTownState, the party's in Town's own fields and the rest in
// others.

// townEntry is the catalog entry of the party's town.
func (t *Town) townEntry() town.Entry {
	if t == nil {
		return chapterTownEntry
	}
	id := t.townID()
	for _, e := range t.camp.Towns.chapterTowns() {
		if e.ID == id {
			return e
		}
	}
	return chapterTownEntry
}

// manyTowns reports whether the campaign has more than one chapter town;
// with one, every offer is the town's and no rule below filters any.
func (t *Town) manyTowns() bool { return t != nil && len(t.others) > 0 }

// townOpen reports whether entry e's town is open to travel: from the start,
// or once the mission it opens after is done.
func (t *Town) townOpen(e town.Entry) bool { return e.OpensAfter == 0 || t.Done(e.OpensAfter) }

// travelTowns are the open chapter towns the party can travel to, in catalog
// order: every one but its own.
func (t *Town) travelTowns() []town.Entry {
	if !t.manyTowns() || !t.Open() {
		return nil
	}
	var out []town.Entry
	for _, e := range t.camp.Towns.chapterTowns() {
		if e.ID != t.townID() && t.townOpen(e) {
			out = append(out, e)
		}
	}
	return out
}

// travelTo makes chapter town id the party's town: the party's town state
// goes to others and id's comes out. It refuses its own town, a town the
// campaign does not hold and a town not yet open.
func (t *Town) travelTo(id int) bool {
	if t == nil || id == t.townID() {
		return false
	}
	_, ok := t.others[id]
	if !ok || !slices.ContainsFunc(t.travelTowns(), func(e town.Entry) bool { return e.ID == id }) {
		return false
	}
	return t.selectTownState(id)
}

func (t *Town) selectTownState(id int) bool {
	next, ok := t.others[id]
	if !ok {
		return false
	}
	others := maps.Clone(t.others)
	delete(others, id)
	others[t.townID()] = t.townState
	t.townState, t.others = next, others
	return true
}

// takenAnywhere reports that a building of any town handed out element r: the
// campaign's lists, which a SAVE writes, are one for all its towns.
func (t *Town) takenAnywhere(r offerRef) bool {
	if t.taken[r] {
		return true
	}
	for _, s := range t.others {
		if s.taken[r] {
			return true
		}
	}
	return false
}

// checkTowns refuses a catalog the campaign cannot play through: a chapter
// town opening after a mission the campaign does not hold, towns open from
// the start that offer no mission, or a town that can never open. A town
// opens once a town already open offers the mission it opens after; a
// mission no building offers is the campaign's own and counts as open from
// the start. A town offers what offeredHere gives it. One town offers
// every mission, so only a catalog of several towns is walked.
func (c Campaign) checkTowns() error {
	towns := c.Towns.chapterTowns()
	for _, e := range towns {
		if _, ok := c.Chapters[e.OpensAfter]; e.OpensAfter != 0 && !ok {
			return town.EntryErrorf(e.ID, "town catalog: town %d opens after mission %d, which the campaign does not hold", e.ID, e.OpensAfter)
		}
	}
	if len(towns) < 2 || len(c.Offered) == 0 {
		return nil
	}
	reached := map[int]bool{}
	open := make([]bool, len(towns))
	var start []int
	enter := func(i int) {
		open[i] = true
		for _, m := range c.Offered {
			if townOffersMission(towns[i], towns, m) {
				reached[m] = true
			}
		}
	}
	for i, e := range towns {
		if e.OpensAfter == 0 {
			start = append(start, e.ID)
			enter(i)
		}
	}
	if len(start) == 0 {
		return townCheckErrorf(towns, nil, "town catalog: no chapter town is open from the start")
	}
	if len(reached) == 0 {
		return townCheckErrorf(towns, start, "town catalog: the towns open from the start (%s) offer no mission", joinInts(start))
	}
	for grown := true; grown; {
		grown = false
		for i, e := range towns {
			if _, offered := slices.BinarySearch(c.Offered, e.OpensAfter); !open[i] && (!offered || reached[e.OpensAfter]) {
				enter(i)
				grown = true
			}
		}
	}
	for i, e := range towns {
		if open[i] {
			continue
		}
		first := []int{e.ID}
		for _, o := range towns {
			if slices.Contains(o.Missions, e.OpensAfter) {
				first = append(first, o.ID)
			}
		}
		return townCheckErrorf(towns, append(first, start...), "town catalog: town %d can never open: no town that opens offers mission %d, which it opens after", e.ID, e.OpensAfter)
	}
	return nil
}

// townCheckError is a refusal of a catalog that bears on several towns, in
// the order they explain it; EntryError names the first. A layer blames the
// first of them its mod names.
type townCheckError struct {
	*town.EntryError
	towns []int
}

func (e *townCheckError) Unwrap() error { return e.EntryError }

// townCheckErrorf is a refusal bearing on towns first, then on the rest of
// towns in catalog order.
func townCheckErrorf(towns []town.Entry, first []int, format string, args ...any) error {
	order := slices.Clone(first)
	for _, e := range towns {
		order = append(order, e.ID)
	}
	var ids []int
	for _, id := range order {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return &townCheckError{EntryError: &town.EntryError{Town: ids[0], Err: fmt.Errorf(format, args...)}, towns: ids}
}

// joinInts is ns written "1, 2".
func joinInts(ns []int) string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = strconv.Itoa(n)
	}
	return strings.Join(out, ", ")
}

// offeredHere reports whether the party's town offers mission m: a town
// whose entry lists missions offers those, and a town that lists none offers
// every mission no town lists, the tavern's empty row among them.
func (t *Town) offeredHere(m int) bool {
	if !t.manyTowns() {
		return true
	}
	return townOffersMission(t.townEntry(), t.camp.Towns.chapterTowns(), m)
}

// townOffersMission reports whether town e of towns offers mission m: the
// missions e lists, or, when it lists none, every mission no town lists.
func townOffersMission(e town.Entry, towns []town.Entry, m int) bool {
	if len(e.Missions) > 0 {
		return slices.Contains(e.Missions, m)
	}
	return !slices.ContainsFunc(towns, func(o town.Entry) bool { return slices.Contains(o.Missions, m) })
}

// tavernHere reports whether the party's town's tavern shows NPC record
// npc's row offering mission m: a row a mod added shows in its own town,
// every other row in the town that offers its mission.
func (t *Town) tavernHere(npc, m int) bool { return t.handedHere(TownTavern, npc, m) }

// handedHere reports whether building b of the party's town holds the
// live chapter's element of NPC record npc and mission m: a row a mod added
// stands in its own town, every other in the town that offers its mission.
func (t *Town) handedHere(b TownBuilding, npc, m int) bool {
	return t.standsHere(t.addedHandoutTown(b, npc, m), m)
}

// standsHere is handedHere of a row that a mod added to town added, 0 for
// any other row.
func (t *Town) standsHere(added, m int) bool {
	if added != 0 && t.manyTowns() {
		return added == t.townID()
	}
	return t.offeredHere(m)
}

func (t *Town) addedHandoutTown(b TownBuilding, npc, m int) int {
	if t == nil || t.camp.Towns == nil || len(t.camp.Towns.addedOffers) == 0 {
		return 0
	}
	if r, ok := t.chapterRow(t.ChapterData().Mission, b, npc, m); ok {
		return t.addedTown(r)
	}
	return 0
}

// addedTown is the town of row r when a mod added it, else 0.
func (t *Town) addedTown(r town.OfferRow) int {
	if t.camp.Towns.addedOffers[town.TavernTable.Key(r)] {
		return r.Town
	}
	return 0
}

// currentTowns is the first game's town record in the SAV's session leaf:
// the party's town and the state of each other chapter town that differs
// from its fresh build, in catalog order. The original format holds one
// town (DIV-3853); the party's town's own state stays in the original
// campaign record and session fields.
type currentTowns struct {
	Town   int
	Others []currentTownState `json:",omitempty"`
	// moved is a LOAD whose own town is gone: Others holds the state of Town
	// where the save has one. lost are the towns gone.
	moved bool
	lost  []currentTownState
}

// currentTownState is one other town's state. A hired flag names the town
// that hired the squad the party carries; the campaign's mercenary unlocks
// are one list, in the original campaign record.
type currentTownState struct {
	ID       int
	Taken    []SnapshotOffer `json:",omitempty"`
	Pool     [15]int
	Capacity [15]int
	Hired    [15]bool
}

func (r *currentTowns) clone() *currentTowns {
	if r == nil {
		return nil
	}
	out := &currentTowns{Town: r.Town, moved: r.moved, lost: r.lost}
	for _, o := range r.Others {
		o.Taken = slices.Clone(o.Taken)
		out.Others = append(out.Others, o)
	}
	return out
}

// townsRecord is the town record a SAVE writes: nil while the party
// belongs to town 1 and every other town keeps its fresh state, so a game of
// one town writes none.
func (t *Town) townsRecord() *currentTowns {
	if t == nil || t.bankOffers != nil {
		return nil
	}
	r := &currentTowns{Town: t.townID()}
	for _, e := range t.camp.Towns.chapterTowns() {
		s, ok := t.others[e.ID]
		if !ok || sameTownState(s, newTownState(e, t.camp, nil)) {
			continue
		}
		o := currentTownState{ID: e.ID}
		for ref := range s.taken {
			o.Taken = append(o.Taken, SnapshotOffer{Chapter: ref.chapter, Building: int(ref.building), Index: ref.index})
		}
		sortOffers(o.Taken)
		for i := 1; i < 16; i++ {
			o.Pool[i-1], o.Capacity[i-1] = s.mercPool[i], s.mercCapacity[i]
			o.Hired[i-1] = s.mercHired[i]
		}
		r.Others = append(r.Others, o)
	}
	if r.Town == chapterTown && len(r.Others) == 0 {
		return nil
	}
	return r
}

// heldTowns is r without the towns the campaign of a changed mod set lost, and
// names each. A party whose own town is gone stands in the first one open to it.
func (t *Town) heldTowns(r *currentTowns, won []int) (*currentTowns, []ui.ModMismatchRow) {
	if r == nil {
		return nil, nil
	}
	entries := t.camp.Towns.chapterTowns()
	held := func(id int) bool {
		return slices.ContainsFunc(entries, func(e town.Entry) bool { return e.ID == id })
	}
	out := r.clone()
	var rows []ui.ModMismatchRow
	out.Others = slices.DeleteFunc(out.Others, func(o currentTownState) bool {
		if held(o.ID) {
			return false
		}
		out.lost = append(out.lost, o)
		rows = append(rows, ui.ModMismatchRow{Kind: ui.ModMismatchTown, What: strconv.Itoa(o.ID)})
		return true
	})
	if held(r.Town) {
		return out, rows
	}
	i := slices.IndexFunc(entries, func(e town.Entry) bool { return e.OpensAfter == 0 || slices.Contains(won, e.OpensAfter) })
	if i < 0 {
		return out, rows
	}
	out.Town, out.moved = entries[i].ID, true
	return out, append(rows, ui.ModMismatchRow{Kind: ui.ModMismatchTownMoved, What: strconv.Itoa(r.Town), Current: cmp.Or(entries[i].Name, strconv.Itoa(out.Town))})
}

func sameTownState(a, b townState) bool {
	return a.id == b.id && maps.Equal(a.taken, b.taken) && a.mercPool == b.mercPool &&
		a.mercCapacity == b.mercCapacity && a.mercHired == b.mercHired
}

// restoreTowns applies a LOAD's town record: the party's town state, which
// the original record and session fields filled, becomes town r.Town's, and
// each other town takes its recorded state or a fresh one. No record is
// town 1 with every other town fresh. A town the campaign does not hold, a
// record that names one town twice, a pool below zero or above its capacity,
// a hire of a type the town holds no squad of, and one type hired in two
// towns are refused. A squad hired in a town that is gone marches on as the
// party's own town's.
func (t *Town) restoreTowns(r *currentTowns) error {
	if r == nil {
		return nil
	}
	entries := t.camp.Towns.chapterTowns()
	entry := func(id int) (town.Entry, bool) {
		i := slices.IndexFunc(entries, func(e town.Entry) bool { return e.ID == id })
		if i < 0 {
			return town.Entry{}, false
		}
		return entries[i], true
	}
	home, ok := entry(r.Town)
	if !ok {
		return fmt.Errorf("save names town %d, which the campaign does not hold", r.Town)
	}
	others := map[int]townState{}
	for _, e := range entries {
		if e.ID != r.Town {
			others[e.ID] = newTownState(e, t.camp, nil)
		}
	}
	own := t.townState
	if r.moved {
		own = newTownState(home, t.camp, nil)
	}
	seen := map[int]bool{}
	var hiredBy [16]int
	for _, o := range r.Others {
		e, ok := entry(o.ID)
		if !ok || o.ID == r.Town && !r.moved || seen[o.ID] {
			return fmt.Errorf("save holds a state of town %d it cannot restore", o.ID)
		}
		seen[o.ID] = true
		s := newTownState(e, t.camp, nil)
		for _, ref := range o.Taken {
			s.taken[offerRef{chapter: ref.Chapter, building: TownBuilding(ref.Building), index: ref.Index}] = true
		}
		for i := 1; i < 16; i++ {
			pool, capacity, hired := o.Pool[i-1], o.Capacity[i-1], o.Hired[i-1]
			switch {
			case pool < 0 || pool > capacity:
				return fmt.Errorf("save holds town %d's mercenary type %d at %d of %d", o.ID, i, pool, capacity)
			case hired && capacity == 0:
				return fmt.Errorf("save holds town %d's hire of mercenary type %d, which it has no squad of", o.ID, i)
			case hired && (t.mercHired[i] || hiredBy[i] != 0):
				return fmt.Errorf("save holds mercenary type %d hired in two towns", i)
			}
			if hired {
				hiredBy[i] = o.ID
			}
			s.mercPool[i], s.mercCapacity[i], s.mercHired[i] = pool, capacity, hired
		}
		if o.ID == r.Town {
			own = s
			continue
		}
		others[o.ID] = s
	}
	march := func(i, pool, capacity int, hired bool) {
		if hired && hiredBy[i] == 0 && !own.mercHired[i] && pool >= 0 && pool <= capacity && capacity > 0 {
			own.mercPool[i], own.mercCapacity[i], own.mercHired[i] = pool, max(capacity, own.mercCapacity[i]), true
		}
	}
	for i := 1; i < 16; i++ {
		if r.moved {
			march(i, t.mercPool[i], t.mercCapacity[i], t.mercHired[i])
		}
		for _, o := range r.lost {
			march(i, o.Pool[i-1], o.Capacity[i-1], o.Hired[i-1])
		}
	}
	t.townState, t.townState.id = own, r.Town
	if len(others) == 0 {
		others = nil
	}
	t.others = others
	return nil
}
