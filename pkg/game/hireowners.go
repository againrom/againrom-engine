package game

import (
	"cmp"
	"fmt"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// modHire is one row of a town's hire owners: whose hire a number is. Away
// nil: the live state of the number is Mod's. Away set: what the campaign
// keeps of Mod's hire while the number is another mod's.
type modHire struct {
	Hire int       `json:"hire"`
	Mod  string    `json:"mod"`
	Away *hireAway `json:"away,omitempty"`
}

// hireAway is what the campaign keeps of a mod's hire while the number is
// another mod's, under the names of the same lists of the mod mark.
type hireAway struct {
	Paid  hireSums  `json:"hires,omitempty"`
	Marks hireMarks `json:"hire_marks,omitempty"`
	Cells hireFacts `json:"hire_cells,omitempty"`
}

// modHires are ascending by hire, then mod; replaced whole and never edited
// in place, so a copied Town keeps its own.
type modHires []modHire

// live is the mod of the live row of hire id, "" for none.
func (l modHires) live(id int) string {
	for _, r := range l {
		if r.Hire == id && r.Away == nil {
			return r.Mod
		}
	}
	return ""
}

// with is l with h in the place of its hire and mod, sorted by hire then mod.
func (l modHires) with(h modHire) modHires {
	var out modHires
	for _, r := range l {
		if r.Hire != h.Hire || r.Mod != h.Mod {
			out = append(out, r)
		}
	}
	out = append(out, h)
	slices.SortFunc(out, func(a, b modHire) int {
		return cmp.Or(cmp.Compare(a.Hire, b.Hire), cmp.Compare(a.Mod, b.Mod))
	})
	return out
}

// without is l without the row of hire id and mod, nil for none.
func (l modHires) without(id int, mod string) modHires {
	var out modHires
	for _, r := range l {
		if r.Hire != id || r.Mod != mod {
			out = append(out, r)
		}
	}
	return out
}

// keepsHire reports whether the live lists hold anything of hire id: a fact
// of any town or a mark.
func (t *Town) keepsHire(id int) bool {
	if t == nil {
		return false
	}
	if _, ok := t.hireMarks.of(id); ok {
		return true
	}
	return slices.ContainsFunc(t.hireFacts, func(f hireFact) bool { return f.Hire == id })
}

// strangeHire reports a row of a mod whose number the live lists hold for
// another mod: the row is hidden from the campaign until the state of his own
// mod comes back.
func (t *Town) strangeHire(r hireRow) bool {
	if t == nil || !r.ours() || r.own == nil || r.own.mod == "" {
		return false
	}
	live := t.hireMods.live(r.identity)
	return live != "" && live != r.own.mod && t.keepsHire(r.identity)
}

// activeHires is p with the rows of the strange hires left out, a copy with a
// new slice of rows; p itself when no row is strange.
func (t *Town) activeHires(p *hireProfile) *hireProfile {
	if p == nil || !slices.ContainsFunc(p.rows, t.strangeHire) {
		return p
	}
	out := *p
	out.rows = make([]hireRow, 0, len(p.rows))
	for _, r := range p.rows {
		if !t.strangeHire(r) {
			out.rows = append(out.rows, r)
		}
	}
	return &out
}

// everyHire is the hire of the game whose campaign t stands in, as its mods
// state it, before the rows of the strange hires are hidden.
func (t *Town) everyHire() *hireProfile {
	c := t.bankCampaign()
	if t == nil || c != nil {
		return c.everyHire()
	}
	return t.camp.Towns.hiresOver(c.everyHire())
}

// hireOwners is what a SAVE keeps of the town's hire owners: the live rows of
// the numbers the live lists still hold, and a live row for each own hire
// whose number they hold and that has no owner yet. Away rows stay.
func (t *Town) hireOwners() modHires {
	if t == nil {
		return nil
	}
	var out modHires
	for _, r := range t.hireMods {
		if r.Away == nil && !t.keepsHire(r.Hire) {
			continue
		}
		out = append(out, r)
	}
	for _, r := range t.everyHire().rows {
		if !r.ours() || r.own == nil || r.own.mod == "" || !t.keepsHire(r.identity) || out.live(r.identity) != "" {
			continue
		}
		out = append(out, modHire{Hire: r.identity, Mod: r.own.mod})
	}
	slices.SortFunc(out, func(a, b modHire) int {
		return cmp.Or(cmp.Compare(a.Hire, b.Hire), cmp.Compare(a.Mod, b.Mod))
	})
	return out
}

// seatHires gives each number whose active row is a mod's to the mod that has
// it now: the live state of another mod is put away, and the state kept away
// for the active mod comes back. It answers the rows whose state came back.
func (t *Town) seatHires() []hireRow {
	if t == nil {
		return nil
	}
	// The march spent the sum of a hire that ended.
	t.hirePaid = t.hirePaid.keep(func(id int) bool { return !mapload.OwnHire(id) || t.hireFacts.of(id, 0).Hired })
	var back []hireRow
	for _, r := range t.everyHire().rows {
		if !r.ours() || r.own == nil || r.own.mod == "" {
			continue
		}
		id, modID := r.identity, r.own.mod
		switch {
		case t.strangeHire(r):
			live := t.hireMods.live(id)
			var away hireAway
			var paid hireSums
			for _, s := range t.hirePaid {
				if s.Hire == id {
					away.Paid = append(away.Paid, s)
				} else {
					paid = append(paid, s)
				}
			}
			var marks hireMarks
			for _, mk := range t.hireMarks {
				if mk.Hire == id {
					away.Marks = append(away.Marks, mk)
				} else {
					marks = append(marks, mk)
				}
			}
			var cells hireFacts
			for _, f := range t.hireFacts {
				if f.Hire == id {
					away.Cells = append(away.Cells, f)
				} else {
					cells = append(cells, f)
				}
			}
			t.hirePaid, t.hireMarks, t.hireFacts = paid, marks, cells
			t.hireMods = t.hireMods.without(id, live).with(modHire{Hire: id, Mod: live, Away: &away})
		case t.keepsHire(id):
			continue
		default:
			if live := t.hireMods.live(id); live != "" {
				t.hireMods = t.hireMods.without(id, live)
			}
		}
		i := slices.IndexFunc(t.hireMods, func(h modHire) bool {
			return h.Hire == id && h.Mod == modID && h.Away != nil
		})
		if i < 0 {
			continue
		}
		away := t.hireMods[i].Away
		for _, s := range away.Paid {
			t.hirePaid = t.hirePaid.with(s.Hire, s.Paid)
		}
		for _, mk := range away.Marks {
			t.hireMarks = t.hireMarks.with(mk)
		}
		for _, f := range away.Cells {
			t.hireFacts = t.hireFacts.with(f)
		}
		t.hireMods = t.hireMods.with(modHire{Hire: id, Mod: modID})
		back = append(back, r)
	}
	return back
}

// namedHire is m, or when the live state of his number belongs to another mod
// a copy that keeps no name of a mod's hire: the name of the active mod's hire
// is not his. t may be nil.
func (t *Town) namedHire(m mapload.PartyMember) mapload.PartyMember {
	if t == nil {
		return m
	}
	who := m.Membership()
	if !who.Own() {
		return m
	}
	r, ok := t.everyHire().row(who.Identity)
	if !ok || !t.strangeHire(r) {
		return m
	}
	m.MercenaryType, m.CampaignHire, m.CampaignUnit = 0, 0, false
	return m
}

// ownHireMods names the mod of each own hire of rows: the mod of the last
// patch of its first row that says who he is. A later mod that only changes a
// price does not get him.
func ownHireMods(rows []town.OfferRow, patches []mod.Patch[town.OfferKey, town.OfferRow]) map[int]string {
	first := map[int]town.OfferRow{}
	for _, r := range rows {
		if !mapload.OwnHire(r.Hire) {
			continue
		}
		if f, ok := first[r.Hire]; !ok || r.From < f.From {
			first[r.Hire] = r
		}
	}
	out := map[int]string{}
	for id, r := range first {
		key := town.HireTable.Key(r)
		for _, p := range patches {
			if p.Key != key || p.Off || !slices.ContainsFunc(p.Fields, namedHireField) {
				continue
			}
			out[id] = p.Mod
		}
	}
	return out
}

// namedHireField reports the field that names who a hire is.
func namedHireField(f mod.PatchField) bool { return f.Name == "character" || f.Name == "unit" }

// markedHireMods reads the mod mark's hire owners: rows strictly ascending by
// hire then mod, of mod's own numbers, each mod named, one live row a number,
// and away lists of the row's own hire that their readers accept.
func markedHireMods(l modHires) (modHires, error) {
	var prior modHire
	live := map[int]bool{}
	for _, h := range l {
		if cmp.Or(cmp.Compare(h.Hire, prior.Hire), cmp.Compare(h.Mod, prior.Mod)) <= 0 {
			return nil, fmt.Errorf("the mod mark's hire %d of mod %q is out of order", h.Hire, h.Mod)
		}
		if !mapload.OwnHire(h.Hire) {
			return nil, fmt.Errorf("the mod mark's hire %d of mod %q is not a hire of a mod", h.Hire, h.Mod)
		}
		if h.Mod == "" {
			return nil, fmt.Errorf("the mod mark's hire %d of mod %q names no mod", h.Hire, h.Mod)
		}
		if h.Away == nil {
			if live[h.Hire] {
				return nil, fmt.Errorf("the mod mark's hire %d of mod %q has another live mod", h.Hire, h.Mod)
			}
			live[h.Hire] = true
		} else if err := markedHireAway(h); err != nil {
			return nil, err
		}
		prior = h
	}
	return l, nil
}

// markedHireAway reads the state a mod mark keeps of a hire while another mod
// has its number.
func markedHireAway(h modHire) error {
	a := h.Away
	if len(a.Paid) == 0 && len(a.Marks) == 0 && len(a.Cells) == 0 {
		return fmt.Errorf("the mod mark's hire %d of mod %q keeps nothing away", h.Hire, h.Mod)
	}
	for _, s := range a.Paid {
		if s.Hire != h.Hire {
			return fmt.Errorf("the mod mark's hire %d of mod %q keeps away the sum of hire %d", h.Hire, h.Mod, s.Hire)
		}
	}
	for _, mk := range a.Marks {
		if mk.Hire != h.Hire {
			return fmt.Errorf("the mod mark's hire %d of mod %q keeps away the mark of hire %d", h.Hire, h.Mod, mk.Hire)
		}
	}
	for _, f := range a.Cells {
		if f.Hire != h.Hire {
			return fmt.Errorf("the mod mark's hire %d of mod %q keeps away the fact of hire %d", h.Hire, h.Mod, f.Hire)
		}
	}
	if _, err := markedHireSums(a.Paid); err != nil {
		return err
	}
	if _, err := markedHires(a.Marks); err != nil {
		return err
	}
	_, err := markedHireFacts(a.Cells)
	return err
}
