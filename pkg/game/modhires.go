package game

import (
	"cmp"
	"fmt"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// layerHires takes the [[hire]] rows out of records and lays them on book: a
// hire the game's profile does not hold, a value the game has no room for and
// a chapter or stage of campaign c nobody visits are refused at the row's line;
// a row the player can never see is warned of.
func layerHires(book *townBook, d mod.TownData, c Campaign, in modTownInstall) ([]mod.OfferRecord, []mod.Override, error) {
	book.hires = nil
	offers := make([]mod.OfferRecord, 0, len(d.Offers))
	var patches []mod.Patch[town.OfferKey, town.OfferRow]
	p, stages := book.hireProfile(), []int(nil)
	for _, r := range d.Offers {
		if r.Table != town.HireTable {
			offers = append(offers, r)
			continue
		}
		row, ok := p.row(r.Row.Hire)
		if !ok {
			return nil, nil, r.Errorf("[[hire]] %v: the game has no hire %d; its hires are 1 to %d", r.Key(), r.Row.Hire, len(p.rows))
		}
		if stages == nil {
			stages = p.visited(c)
		}
		if from := r.Row.From; !r.Off && from != 0 && len(stages) != 0 && !slices.Contains(stages, from) && !in.customStages() {
			if p.price == hireLadder {
				return nil, nil, r.Errorf("[[hire]] %v: the campaign has no chapter %d; use one of %v or leave from out", r.Key(), from, stages)
			}
			return nil, nil, r.Errorf("[[hire]] %v: no inn is visited at stage %d; use one of %v or leave from out", r.Key(), from, stages)
		}
		if !r.Off {
			if err := p.takes(row, r.Row.Terms, book, in.Table); err != nil {
				return nil, nil, r.Errorf("[[hire]] %v: %v", r.Key(), err)
			}
		}
		patches = append(patches, mod.Patch[town.OfferKey, town.OfferRow]{Source: r.Source, Key: r.Key(), Fields: r.Fields, Off: r.Off, Apply: r.Apply})
	}
	if len(patches) == 0 {
		return offers, nil, nil
	}
	l, err := mod.Merge("row of", nil, town.HireTable.Key, patches, d.Order, nil)
	if err != nil {
		return nil, nil, err
	}
	rows := slices.Clone(l.Records)
	slices.SortFunc(rows, func(a, b town.OfferRow) int {
		return cmp.Or(cmp.Compare(a.Hire, b.Hire), cmp.Compare(b.From, a.From))
	})
	book.hires = p.over(rows)
	for _, r := range rows {
		src := l.Named[town.HireTable.Key(r)]
		if err := book.hires.seen(r, c, stages, src, in); err != nil {
			return nil, nil, err
		}
	}
	return offers, l.Overrides, nil
}

// visited are the chapters of campaign c, or the stages the shipped campaign
// visits an inn at, ascending.
func (p *hireProfile) visited(c Campaign) []int {
	if p.price == hireLadder {
		return slices.Sorted(slices.Values(c.Main))
	}
	return visitedStages()
}

// takes is why the game has no room for what v states of the hire of r, nil
// for none. A nil table judges no level.
func (p *hireProfile) takes(r hireRow, v town.HireTerms, book *townBook, table *mapload.Table) error {
	id := r.identity
	switch {
	case r.single() && v.Full.Form != town.HireUnstated && v.Full.N != 1:
		return fmt.Errorf("full = %d: a hire of this game is one man; leave full out", v.Full.N)
	case p.price != hireLadder && v.Price.Form == town.HirePercent:
		return fmt.Errorf("price = %s: this game has no price of its own to take a part of; write the gold", v.Price.Text())
	case r.single() && v.Open.Form != town.HireUnstated && v.Open.N != 0:
		return fmt.Errorf("open = true would bring back a hire who fell; a script opens him with set_hire(%d, open=True)", id)
	case v.Town.Form != town.HireUnstated && !slices.ContainsFunc(book.catalog.Towns, func(e town.Entry) bool { return e.ID == v.Town.N }):
		return fmt.Errorf("town = %d is not a town of the catalog", v.Town.N)
	case v.Level.Form == town.HireUnstated:
		return nil
	case r.levels.last == 0 || table != nil && r.lastTier(table) == 0:
		return fmt.Errorf("level = %s: hire %d has one row and takes no level", v.Level.Text(), id)
	case v.Level.Form == town.HireIs && (v.Level.N > r.levels.last || table != nil && !r.tier(table, v.Level.N)):
		return fmt.Errorf("level = %d: the game has no row of this level for hire %d", v.Level.N, id)
	}
	return nil
}

// seen refuses merged row r where the squad would cost more than a seat shows,
// and warns where nobody can see it and where its step of the level ends at the
// last level there is.
func (p *hireProfile) seen(r town.OfferRow, c Campaign, stages []int, src mod.Source, in modTownInstall) error {
	row, _ := p.row(r.Hire)
	key := town.HireTable.Key(r)
	full := 1
	if !row.single() {
		full = 0
		if r.Hire <= len(c.MercenaryCount) {
			full = c.MercenaryCount[r.Hire-1]
		}
	}
	shows, stopped := false, 0
	for _, stage := range stages {
		if stage < r.From {
			continue
		}
		s := hireState{table: in.Table, stage: stage}
		v, men := row.terms(s), full
		if v.Full.Form == town.HireIs {
			men = v.Full.N
		}
		if v.Price.Form != town.HireUnstated || v.Full.Form != town.HireUnstated {
			if n, ok := p.asked(s, row, men); ok && n > mod.MaxHirePrice {
				return src.Errorf("[[hire]] %v: %d men cost %d at %d; a squad costs %d at most", key, men, n, stage, mod.MaxHirePrice)
			}
		}
		var over town.HireTerms
		for _, later := range row.said {
			if later.From > r.From && later.From <= stage {
				over = over.Or(later.Terms)
			}
		}
		shows = shows || stage >= row.campaign.since && !r.Terms.CoveredBy(over)
		if v.Level.Form == town.HireStep && v.Level == r.Terms.Level && in.Table != nil && stopped == 0 {
			if last := row.lastTier(in.Table); row.levels.of(row.level(s))+v.Level.N > last {
				stopped = stage
			}
		}
	}
	switch {
	case in.Warn == nil:
	case row.single() && row.campaign.since == 0:
		in.Warn(mod.Refuse("editor.mod.warn.hirenever", src.Errorf("[[hire]] hire %d: the campaign offers nobody under this number, and the game holds no person for it; the row shows only when a script offers him", r.Hire), r.Hire))
	case !shows && len(stages) != 0 && !in.customStages():
		in.Warn(mod.Refuse("editor.mod.warn.hireunseen", src.Errorf("[[hire]] %v: the row never shows; the campaign offers hire %d from %d on, where a later row holds", key, r.Hire, row.campaign.since), r.Hire, r.From, row.campaign.since))
	case stopped != 0:
		in.Warn(mod.Refuse("editor.mod.warn.hirelevel", src.Errorf("[[hire]] %v: from %d on the step ends at level %d, the last one of hire %d", key, stopped, row.lastTier(in.Table), r.Hire), r.Hire, stopped, row.lastTier(in.Table)))
	}
	return nil
}

// customStages reports whether a map of the mods moves the campaign's stage,
// so that stages of the shipped campaign bind no row.
func (in modTownInstall) customStages() bool {
	return in.CustomInnStages != nil && in.CustomInnStages()
}

// visitedStages are the stages the shipped campaign visits an inn at,
// ascending.
func visitedStages() []int {
	var out []int
	for _, v := range innVisits() {
		out = append(out, v.stage)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// hireSums are the sums the party paid for its hired, ascending by hire
// (DIV-8048). A hire it lacks was paid nothing in the second game and the game's
// own price in the first, where a sum of 0 is a squad a mod gave for nothing.
// They are replaced whole and never edited in place, so a copied Town keeps its
// own.
type hireSums []hireSum

// hireSum is what one hire was paid.
type hireSum struct {
	Hire int `json:"hire"`
	Paid int `json:"paid"`
}

// of is what hire id was paid, and whether s keeps it.
func (s hireSums) of(id int) (int, bool) {
	for _, h := range s {
		if h.Hire == id {
			return h.Paid, true
		}
	}
	return 0, false
}

// without is s without hire id.
func (s hireSums) without(id int) hireSums {
	return s.keep(func(h int) bool { return h != id })
}

// with is s with hire id paid paid.
func (s hireSums) with(id, paid int) hireSums {
	out := append(s.without(id), hireSum{Hire: id, Paid: paid})
	slices.SortFunc(out, func(a, b hireSum) int { return cmp.Compare(a.Hire, b.Hire) })
	return out
}

// keep is a copy of s with the hires holds names, nil for none.
func (s hireSums) keep(holds func(id int) bool) hireSums {
	var out hireSums
	for _, h := range s {
		if holds(h.Hire) {
			out = append(out, h)
		}
	}
	return out
}

// hireMark is what a script made of a hire: closed until a script opens him,
// or removed for good. The game's own cells of him stay as the game writes
// them (hireRow.stand).
type hireMark struct {
	Hire    int  `json:"hire"`
	Removed bool `json:"removed,omitempty"`
}

// hireMarks are ascending by hire. They are replaced whole and never edited in
// place, so a copied Town keeps its own.
type hireMarks []hireMark

func (m hireMarks) of(id int) (hireMark, bool) {
	i := slices.IndexFunc(m, func(h hireMark) bool { return h.Hire == id })
	if i < 0 {
		return hireMark{}, false
	}
	return m[i], true
}

func (m hireMarks) without(id int) hireMarks {
	var out hireMarks
	for _, h := range m {
		if h.Hire != id {
			out = append(out, h)
		}
	}
	return out
}

func (m hireMarks) with(mark hireMark) hireMarks {
	out := append(m.without(mark.Hire), mark)
	slices.SortFunc(out, func(a, b hireMark) int { return cmp.Compare(a.Hire, b.Hire) })
	return out
}

// markedHires reads the mod mark's closed and removed hires; numbers out of
// ascending order are refused.
func markedHires(m hireMarks) (hireMarks, error) {
	prior := 0
	for _, h := range m {
		if h.Hire <= prior {
			return nil, fmt.Errorf("the mod mark's hire %d is below 1 or out of order", h.Hire)
		}
		prior = h.Hire
	}
	return m, nil
}

// hireFact is what the campaign keeps of a hire beside the game's own cells:
// the level a script gave him and that a script opened him over a mod's row,
// both with the first town's entry, and the men of his squad in town Town, 0
// for the first, where its pool does not count them (hireRow.squadIn). Whole
// says that the men are those of a hired squad that was whole at its hire, so
// that their count ends with it.
type hireFact struct {
	Hire   int  `json:"hire"`
	Town   int  `json:"town,omitempty"`
	Level  int  `json:"level,omitempty"`
	Opened bool `json:"opened,omitempty"`
	Men    *int `json:"men,omitempty"`
	Whole  bool `json:"whole,omitempty"`
}

func (f hireFact) empty() bool { return f.Level == 0 && !f.Opened && f.Men == nil }

func (f hireFact) compare(o hireFact) int {
	return cmp.Or(cmp.Compare(f.Hire, o.Hire), cmp.Compare(f.Town, o.Town))
}

// hireFacts are ascending by hire and town. They are replaced whole and never
// edited in place, so a copied Town keeps its own.
type hireFacts []hireFact

// factTown is the Town of a fact of town id.
func factTown(id int) int {
	if id == chapterTown {
		return 0
	}
	return id
}

func (l hireFacts) of(id, at int) hireFact {
	for _, f := range l {
		if f.Hire == id && f.Town == at {
			return f
		}
	}
	return hireFact{}
}

// with is l with f in the place of the fact of its hire and town; an empty
// fact takes that one out.
func (l hireFacts) with(f hireFact) hireFacts {
	var out hireFacts
	for _, o := range l {
		if o.compare(f) != 0 {
			out = append(out, o)
		}
	}
	if !f.empty() {
		out = append(out, f)
		slices.SortFunc(out, hireFact.compare)
	}
	return out
}

// maxHireFactMen bounds the men of a fact, the most a party takes.
const maxHireFactMen = 255

// markedHireFacts reads the mod mark's facts: one out of order, out of range or
// that states nothing is refused.
func markedHireFacts(l hireFacts) (hireFacts, error) {
	var prior hireFact
	for _, f := range l {
		switch {
		case f.Hire < 1 || f.Hire > lastHire || f.Town < 0 || f.Town == chapterTown || f.Town > 1<<20 || f.compare(prior) <= 0:
			return nil, fmt.Errorf("the mod mark's hire %d of town %d is out of range or out of order", f.Hire, f.Town)
		case f.Level < 0 || f.Level > mod.MaxHireLevel || f.Town != 0 && (f.Level != 0 || f.Opened) || f.Whole && f.Men == nil || f.empty():
			return nil, fmt.Errorf("the mod mark's hire %d has the level %d or states nothing", f.Hire, f.Level)
		case f.Men != nil && (*f.Men < 0 || *f.Men > maxHireFactMen):
			return nil, fmt.Errorf("the mod mark's hire %d has %d men, outside 0..%d", f.Hire, *f.Men, maxHireFactMen)
		}
		prior = f
	}
	return l, nil
}

// heldSums are the sums of the hires the town's hire state holds selected: a
// selection that was cleared took its sum with it.
func (t *Town) heldSums() hireSums {
	if t == nil || len(t.hirePaid) == 0 {
		return nil
	}
	p, s := t.hires(), (*campaignService)(nil).hires(t, nil)
	return t.hirePaid.keep(func(id int) bool {
		r, ok := p.row(id)
		return ok && (r.selected(s) || t.mercenaryHiredElsewhere(id))
	})
}

// carryHireSums captures the sums of the hires still selected.
func carryHireSums(c carrierTown) error {
	c.s.hirePaid = c.t.heldSums()
	return nil
}

// restoreHireSums puts a Snapshot's sums on the town, without those of hires
// its bank does not hold selected. The flags of a town's squads may be restored
// after them, and each later reader asks heldSums.
func restoreHireSums(c carrierTown) error {
	c.t.hirePaid = c.s.hirePaid
	if c.t.bankCampaign() != nil {
		c.t.hirePaid = c.t.heldSums()
	}
	return nil
}

// markedHireSums reads the mod mark's sums: a hire out of ascending order or
// not positive, a negative sum and a sum outside what a price can be, are refused.
func markedHireSums(m hireSums) (hireSums, error) {
	prior := 0
	for _, h := range m {
		if h.Hire <= prior || h.Paid < 0 || h.Paid > mod.MaxHirePrice {
			return nil, fmt.Errorf("the mod mark's sum %d of hire %d is outside 0..%d or out of order", h.Paid, h.Hire, mod.MaxHirePrice)
		}
		prior = h.Hire
	}
	return m, nil
}
