package game

import (
	"cmp"
	"fmt"
	"slices"

	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// hirePrices are the mods' prices of a game's hires (DIV-8047), by hire, the
// row of the latest stage first.
type hirePrices []town.OfferRow

// at is the price of hire id at stage: the row with the highest from that is
// not above it; 0 when none states one, the game's own hire without a price.
func (p hirePrices) at(id, stage int) int {
	i := slices.IndexFunc(p, func(r town.OfferRow) bool { return r.Hire == id && r.From <= stage })
	if i < 0 {
		return 0
	}
	return p[i].Price
}

// layerHires takes the [[hire]] rows out of records and lays their prices on
// book: a hire the game's profile does not hold, a stage no inn is visited at
// and a game whose profile takes no prices are refused at the row's line; a
// price the player can never see is warned of.
func layerHires(book *townBook, d mod.TownData, in modTownInstall) ([]mod.OfferRecord, []mod.Override, error) {
	book.hires = nil
	offers := make([]mod.OfferRecord, 0, len(d.Offers))
	var patches []mod.Patch[town.OfferKey, town.OfferRow]
	p, stages := book.hireProfile(), []int(nil)
	for _, r := range d.Offers {
		if r.Table != town.HireTable {
			offers = append(offers, r)
			continue
		}
		if p.price != hireModPrice {
			return nil, nil, r.Errorf("this game takes no [[hire]] table: its mercenaries keep the game's own prices")
		}
		if _, ok := p.row(r.Row.Hire); !ok {
			return nil, nil, r.Errorf("[[hire]] %v: the game has no hire %d; its hires are 1 to %d", r.Key(), r.Row.Hire, len(p.rows))
		}
		if stages == nil {
			stages = visitedStages()
		}
		if from := r.Row.From; !r.Off && from != 0 && !slices.Contains(stages, from) && !in.customStages() {
			return nil, nil, r.Errorf("[[hire]] %v: no inn is visited at stage %d; use one of %v or leave from out", r.Key(), from, stages)
		}
		if !r.Off && !slices.ContainsFunc(r.Fields, func(f mod.PatchField) bool { return f.Name == "price" }) {
			return nil, nil, r.Errorf("[[hire]] %v states no price", r.Key())
		}
		patches = append(patches, mod.Patch[town.OfferKey, town.OfferRow]{Source: r.Source, Key: r.Key(), Fields: r.Fields, Off: r.Off, Apply: r.Apply})
	}
	if len(patches) == 0 {
		return offers, nil, nil
	}
	l, err := mod.Merge("price of", nil, town.HireTable.Key, patches, d.Order, nil)
	if err != nil {
		return nil, nil, err
	}
	book.hires = slices.Clone(l.Records)
	slices.SortFunc(book.hires, func(a, b town.OfferRow) int {
		return cmp.Or(cmp.Compare(a.Hire, b.Hire), cmp.Compare(b.From, a.From))
	})
	for i, r := range book.hires {
		if in.Warn == nil {
			break
		}
		row, _ := p.row(r.Hire)
		src := l.Named[town.HireTable.Key(r)]
		if row.campaign.since == 0 {
			err := src.Errorf("[[hire]] hire %d: the campaign offers nobody under this number, and the game holds no person for it; the price shows only when a script offers him", r.Hire)
			in.Warn(mod.Refuse("editor.mod.warn.hirenever", err, r.Hire))
			continue
		}
		until := 0
		if i > 0 && book.hires[i-1].Hire == r.Hire {
			until = book.hires[i-1].From
		}
		seen := slices.ContainsFunc(stages, func(s int) bool {
			return s >= max(r.From, row.campaign.since) && (until == 0 || s < until)
		})
		if !seen && !in.customStages() {
			err := src.Errorf("[[hire]] %v: the price never shows; the campaign offers hire %d from stage %d on, where a later row holds", town.HireTable.Key(r), r.Hire, row.campaign.since)
			in.Warn(mod.Refuse("editor.mod.warn.hireunseen", err, r.Hire, r.Price, row.campaign.since))
		}
	}
	return offers, l.Overrides, nil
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

// hireSums are the sums the party paid for its selected hires, ascending by
// hire; a hire it lacks was paid nothing (DIV-8048). They are replaced whole
// and never edited in place, so a copied Town keeps its own.
type hireSums []hireSum

// hireSum is what one hire was paid.
type hireSum struct {
	Hire int `json:"hire"`
	Paid int `json:"paid"`
}

// of is what hire id was paid.
func (s hireSums) of(id int) int {
	for _, h := range s {
		if h.Hire == id {
			return h.Paid
		}
	}
	return 0
}

// with is s with hire id paid paid; 0 takes him out.
func (s hireSums) with(id, paid int) hireSums {
	out := s.keep(func(h int) bool { return h != id })
	if paid == 0 {
		return out
	}
	out = append(out, hireSum{Hire: id, Paid: paid})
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

// heldSums are the sums of the hires the town's hire state holds selected: a
// selection that was cleared took its sum with it.
func (t *Town) heldSums() hireSums {
	c := t.bankCampaign()
	if c == nil {
		return nil
	}
	s := c.hireState()
	return t.hirePaid.keep(func(id int) bool {
		r, ok := c.hireProfile().row(id)
		return ok && r.selected(s)
	})
}

// carryHireSums captures the sums of the hires still selected.
func carryHireSums(c carrierTown) error {
	c.s.hirePaid = c.t.heldSums()
	return nil
}

// restoreHireSums puts a Snapshot's sums on the town, without those of hires
// its bank does not hold selected.
func restoreHireSums(c carrierTown) error {
	c.t.hirePaid = c.s.hirePaid
	c.t.hirePaid = c.t.heldSums()
	return nil
}

// markedHireSums reads the mod mark's sums: a hire out of ascending order or
// not positive, and a sum outside what a price can be, are refused.
func markedHireSums(m hireSums) (hireSums, error) {
	prior := 0
	for _, h := range m {
		if h.Hire <= prior || h.Paid <= 0 || h.Paid > mod.MaxHirePrice {
			return nil, fmt.Errorf("the mod mark's sum %d of hire %d is outside 1..%d or out of order", h.Paid, h.Hire, mod.MaxHirePrice)
		}
		prior = h.Hire
	}
	return m, nil
}
