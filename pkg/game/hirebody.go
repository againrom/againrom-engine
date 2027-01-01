package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/town"
)

// hireOwn is who a mod's own hire is: what his first row says and what the
// definitions make of it, nil until all the mods' definitions are in.
type hireOwn struct {
	who  town.HireWho
	body *hireBody
	// src is where his first row stands, and closed what to say when no
	// script opens him, nil for one the rows open.
	src    mod.Source
	closed error
	// mod is the mod whose row says who he is.
	mod string
}

// hireBody is the person or the creature a mod's own hire is built as: the one
// row he has, or the rows of his family by level less one, 0 for a level it
// lacks; the face and the cells set over the row; what he wears and carries
// beside them; and the name the panels show, empty for that of his row.
type hireBody struct {
	unit  bool
	row   int
	rows  []int
	face  int32
	cells map[int]string
	worn  map[int]string
	pack  []string
	name  string
	// figure is the sheet of his seat: what his row states, else in the first
	// game, which has a sheet for each squad and none for a class, that of the
	// squad he is built like. The second has one for his class.
	figure mod.TavernFigure
}

// says is the dialogue of a mod's own hire that of names in his latest row at
// the chapter that states one.
func (r hireRow) says(s hireState, of func(town.OfferRow) town.TalkDialogue) town.TalkDialogue {
	at := s.chapter()
	for _, row := range r.said {
		if talk := of(row); r.ours() && row.From <= at && talk.Name != "" {
			return talk
		}
	}
	return town.TalkDialogue{}
}

// drawsFigure reports whether an inn of book has the sheet fig.
func (f *FrontEnd) drawsFigure(book *townBook, fig mod.TavernFigure) bool {
	if book.offerTable() != town.InnTable {
		return slices.Contains(tavernSheets(ROM1TownDescription()), fig)
	}
	if f.Archives == nil {
		return true
	}
	for _, e := range book.catalog.Towns {
		d := book.descriptions[e.Description]
		if d == nil {
			continue
		}
		art := newTownArtLoads(d, f.Archives.artSource())
		for _, r := range d.Rooms {
			if r.Seats != nil && len(art.figure(r.Name, fig)) > 0 {
				return true
			}
		}
	}
	return false
}

// firstSheet is the sheet of a hire of whose kind the tavern has no picture.
const firstSheet = 1

// squadSheet is the sheet of the squad m is built like: of whose row he is, else
// the first of his class.
func (p *hireProfile) squadSheet(m mapload.PartyMember, table *mapload.Table) int {
	if squad, _, named := mercenaryRowFromName(m.Name); named && !m.UnitMember() {
		return squad
	}
	for _, r := range p.rows {
		if r.ours() {
			continue
		}
		stage := 0
		if r.levels.last != 0 {
			stage = r.levels.stage(1)
		}
		if of, err := p.member(table, r, stage); err == nil && of.UnitMember() == m.UnitMember() && of.Class == m.Class {
			return r.identity
		}
	}
	return firstSheet
}

// at is the row of level n, 0 for none.
func (b *hireBody) at(n int) int {
	if b == nil || n < 1 || n > len(b.rows) {
		return 0
	}
	return b.rows[n-1]
}

// nearestLevel is level n of rows, else the next one below it, else the lowest
// there is; 0 where there is none.
func nearestLevel(rows []int, n int) int {
	for at := min(n, len(rows)); at > 0; at-- {
		if rows[at-1] != 0 {
			return at
		}
	}
	return 1 + slices.IndexFunc(rows, func(row int) bool { return row != 0 })
}

// takeBody gives r the rows of b. The game's ladder then ends at the levels the
// family has, and one without a family has none.
func (r *hireRow) takeBody(b *hireBody) {
	r.own.body = b
	if len(b.rows) == 0 {
		r.levels.last = 0
		return
	}
	game, levels := r.level, r.levels
	r.level = func(s hireState) int { return levels.stage(nearestLevel(b.rows, levels.of(game(s)))) }
}

// embody puts the row of spec's stage and what the hire has over it in spec.
func (r hireRow) embody(spec *mapload.CampaignActorSpec) error {
	if r.own == nil || r.own.body == nil {
		return fmt.Errorf("the mod of hire %d is not there", r.identity)
	}
	b := r.own.body
	spec.Unit, spec.Row, spec.Face, spec.Cells = b.unit, b.row, b.face, b.cells
	if r.levels.last != 0 {
		spec.Row = b.at(r.levels.of(spec.Stage))
	}
	if spec.Row == 0 {
		return fmt.Errorf("hire %d has no row of this level", r.identity)
	}
	return nil
}

// equip gives m, built of r, the things a mod's own hire wears and carries.
func (r hireRow) equip(m *mapload.PartyMember, table *mapload.Table) error {
	if r.own == nil || r.own.body == nil || len(r.own.body.worn) == 0 && len(r.own.body.pack) == 0 {
		return nil
	}
	return mapload.WearPartyCells(m, r.own.body.worn, r.own.body.pack, table, materializeStartingWeapon)
}

// hireBody is the body of w, with at most last levels; selector is the font a
// name is encoded for.
func (in townInstall) hireBody(w town.HireWho, last, selector int) (*hireBody, error) {
	if in.table == nil {
		return nil, errors.New("the install has no definition rows")
	}
	if w.Unit != "" {
		return hireCreature(in.table, w.Unit, last)
	}
	t, gear := in.table, mod.RowGear(w.Gear)
	c, ok := catalogCharacter(t, w.Character)
	if !ok {
		return nil, mod.Refuse("editor.mod.why.character", fmt.Errorf(missingCharacter, w.Character), w.Character)
	}
	if _, direct := t.NPC.ServerID(c.NPC); c.NPC != 0 && !direct {
		return nil, fmt.Errorf("character %q has no definition row of his own; give a [[character]] with a row", w.Character)
	}
	b := &hireBody{}
	b.cells, b.worn, b.pack = rowGear(gear, t)
	if err := checkGear(t, b.cells, b.worn, b.pack); err != nil {
		return nil, err
	}
	resolve := func(level int) (mapload.CharacterSpec, int, error) {
		s, err := guestSpec(t, c, mod.GuestMember{Character: w.Character, Level: level}, b.cells, 0)
		if err != nil {
			return s, 0, err
		}
		row, _, ok := mapload.CharacterRow(t, s, []mapload.PartyMember{{StartingHero: true, PlayerCharacter: true}}, true)
		if !ok {
			return s, 0, fmt.Errorf("character %q has no definition row", w.Character)
		}
		if name := t.Humans.EntryName(row); heroRow(t, row) {
			return s, 0, fmt.Errorf("the row %q is a hero's; a hire needs another", name)
		}
		return s, row, nil
	}
	single := c.NPC != 0 || slices.ContainsFunc(characterRows(t.Humans, c.Row), func(i int) bool { return data.SameName(t.Humans.EntryName(i), c.Row) })
	var s mapload.CharacterSpec
	var err error
	if single {
		if s, b.row, err = resolve(0); err != nil {
			return nil, err
		}
	} else {
		b.rows = make([]int, last)
		for n := range b.rows {
			var fault error
			var at mapload.CharacterSpec
			if at, b.rows[n], fault = resolve(n + 1); fault != nil {
				err = fault
				continue
			}
			s = at
		}
		if nearestLevel(b.rows, 1) == 0 {
			return nil, err
		}
	}
	b.face = s.Face
	b.name, err = in.guestName(c, s, selector)
	return b, err
}

// heroRow reports a Humans row the game keeps for a hero or a companion.
func heroRow(t *mapload.Table, row int) bool {
	name := t.Humans.EntryName(row)
	if mapload.HeroTemplateRow(name) || slices.ContainsFunc(data.ChargenBaseNames(), func(base string) bool {
		return data.SameName(name, base) || len(name) > len(base) && data.SameName(name[:len(base)+1], base+"_")
	}) {
		return true
	}
	id, ok := data.HumanServerID(t.Humans.EntryParams(row))
	if !ok {
		return false
	}
	_, held := tableEdition(t).ServerIdentity(id)
	return held
}

// hireCreature is the creature a script names unit, with its tiers as levels
// where it has more than one.
func hireCreature(t *mapload.Table, unit string, last int) (*hireBody, error) {
	b := &hireBody{unit: true, rows: make([]int, last)}
	tiers := 0
	for n := range b.rows {
		row, err := mapload.CreatureRow(t, rules.UnitName{Name: unit, Tier: int32(n + 1), Tiered: true})
		if err == nil {
			b.rows[n] = row
			tiers++
		}
	}
	if tiers > 1 {
		return b, nil
	}
	var err error
	b.rows = nil
	b.row, err = mapload.CreatureRow(t, rules.UnitName{Name: unit})
	return b, err
}

// stageFamily are the rows of a family of the second game by level less one:
// the family's name followed by the stage. None where no row is so named.
func stageFamily(c data.Collection, family string) []int {
	var rows []int
	for i := 1; i < c.Len(); i++ {
		name := c.EntryName(i)
		if len(name) <= len(family) || !data.SameName(name[:len(family)], family) || !allDigits(name[len(family):]) {
			continue
		}
		stage, err := strconv.Atoi(strings.TrimLeft(name[len(family):], "0"))
		n := stageLevels.of(stage)
		if err != nil || stage%bankActor.StageDivisor != 0 || n < 1 || n > stageLevels.last {
			continue
		}
		if rows == nil {
			rows = make([]int, stageLevels.last)
		}
		rows[n-1] = i
	}
	return rows
}

// ownHireLines are the lines of the mods' own hires, kept until every
// definition of the mods is in: where each row stands, the chapters or stages
// of the campaign and what the install holds.
type ownHireLines struct {
	from     map[town.OfferKey]mod.Source
	campaign Campaign
	stages   []int
	shut     func(id, stage int) bool
	in       modTownInstall
	// mods is the mod of each own hire, by number.
	mods map[int]string
}

// bindOwnHires makes the mods' own hires of the definitions the mods left, and
// refuses at its line a row that names nobody, things nobody can wear or a level
// he lacks.
func (f *FrontEnd) bindOwnHires() error {
	if f.Table == nil {
		return nil
	}
	f.Table.Mods.Hires = nil
	book := f.Campaign.Value().Towns
	if book == nil || book.ownHires == nil {
		return nil
	}
	lines, p := book.ownHires, *book.hires
	lines.in.Table = f.Table
	p.rows = slices.Clone(p.rows)
	for i := range p.rows {
		r := &p.rows[i]
		if !r.ours() {
			continue
		}
		first := town.HireTable.Key(r.said[len(r.said)-1])
		src := lines.from[first]
		body, err := f.townInstall().hireBody(r.own.who, r.levels.last, f.textSelector())
		if err != nil {
			return src.Errorf("[[hire]] %v: %v", first, err)
		}
		if book.offerTable() == town.InnTable && slices.ContainsFunc(book.offerRows(), func(o town.OfferRow) bool { return o.NPC == r.identity }) {
			return src.Errorf("[[hire]] %v: NPC %d talks in an inn; give the hire another number", first, r.identity)
		}
		if who := r.own.who.Figure; who != "" {
			body.figure, _ = mod.ParseTavernFigure(who)
			if !f.drawsFigure(book, body.figure) {
				return src.Errorf("[[hire]] %v: figure %s is not a sheet the inn draws", first, who)
			}
		}
		r.own = &hireOwn{who: r.own.who, src: src, mod: lines.mods[r.identity]}
		for _, said := range r.said {
			if v := said.Terms.Open; v.Form == town.HireFlag {
				if key := town.HireTable.Key(said); v.N == 0 {
					r.own.closed = lines.from[key].Errorf("[[hire]] %v: open = false, and no script names hire %d; nobody can hire him until set_hire(%d, open=True)", key, r.identity, r.identity)
				}
				break
			}
		}
		r.takeBody(body)
		stages := []int{0}
		if r.levels.last != 0 {
			stages = nil
			for n := 1; n <= r.levels.last; n++ {
				if r.tier(f.Table, n) {
					stages = append(stages, r.levels.stage(n))
				}
			}
		}
		for _, stage := range stages {
			m, err := p.member(f.Table, *r, stage)
			if err == nil && m.UnitMember() {
				_, err = mapload.SiegeHireActor(m, f.Table, 0)
			}
			if err != nil {
				return src.Errorf("[[hire]] %v: %v", first, err)
			}
			if body.figure == (mod.TavernFigure{}) {
				body.figure.Sheet = p.squadSheet(m, f.Table)
			}
		}
		if body.name != "" {
			if f.Table.Mods.Hires == nil {
				f.Table.Mods.Hires = map[int]string{}
			}
			f.Table.Mods.Hires[r.identity] = body.name
		}
		for _, said := range r.said {
			key := town.HireTable.Key(said)
			if err := p.takes(*r, said.Terms, book, f.Table); err != nil {
				return lines.from[key].Errorf("[[hire]] %v: %v", key, err)
			}
		}
	}
	book.hires, book.ownHires = &p, nil
	for _, r := range p.rows {
		if !r.ours() {
			continue
		}
		for _, said := range slices.Backward(r.said) {
			if err := p.seen(said, lines.campaign, lines.stages, lines.shut, lines.from[town.HireTable.Key(said)], lines.in); err != nil {
				return err
			}
		}
	}
	return nil
}

// closedHires warns of each own hire his rows keep closed and no script opens.
func (f *FrontEnd) closedHires(named func(id int) bool) (warnings []string) {
	book := f.Campaign.Value().Towns
	if book == nil || book.hires == nil {
		return nil
	}
	for _, r := range book.hires.rows {
		if r.own != nil && r.own.closed != nil && !named(r.identity) {
			warnings = append(warnings, r.own.closed.Error())
		}
	}
	return warnings
}

// mayStand reports whether r can sit in town id at stage of c, whatever the
// player did before.
func (r hireRow) mayStand(c Campaign, id, stage int, ladder bool) bool {
	at, since := r.campaign.town, r.campaign.since
	if v := r.terms(hireState{stage: stage}).Town; v.Form != town.HireUnstated {
		at = v.N
	}
	if at != 0 && at != id {
		return false
	}
	if r.ours() {
		return stage >= since
	}
	if ladder {
		for n, ch := range c.Chapters {
			if n == stage && slices.Contains(ch.Mercenaries, r.identity) || n < stage && slices.Contains(ch.EnableMercenary, r.identity) {
				return true
			}
		}
		return false
	}
	return since != 0 && stage >= since
}

// crowdedRooms warns once of each town whose inn has more people at a stage than
// seats, where the mods' own hires stay away. It counts everybody who may sit
// there, a talk with conditions too.
func (f *FrontEnd) crowdedRooms() (warnings mod.Warnings) {
	c := f.Campaign.Value()
	book := c.Towns
	if book == nil || book.hires == nil || book.catalog == nil || !slices.ContainsFunc(book.hires.rows, hireRow.ours) {
		return nil
	}
	p, offers := book.hires, book.baseOffers(c)
	for _, e := range book.catalog.Towns {
		room := innRoom(book.descriptions[e.Description])
		if room == 0 {
			continue
		}
		for _, stage := range p.visited(c, book, f.missionBefore) {
			at := book.innAt(e.ID, stage)
			at.deferLive = true
			seated := map[int]bool{}
			for _, o := range offers {
				if o.Place == "" && o.NPC != 0 && at.standsHere(o) {
					seated[o.NPC] = true
				}
			}
			count, last, own := len(seated), 0, (*hireOwn)(nil)
			for _, r := range p.rows {
				if r.mayStand(c, e.ID, stage, p.price == hireLadder) {
					count++
					if r.ours() && r.identity > last {
						last, own = r.identity, r.own
					}
				}
			}
			if count <= room || own == nil {
				continue
			}
			log := own.src.Errorf("[[hire]] hire %d: the inn of town %d has %d seats, and up to %d people may sit there at %d; who is not hired yet stays away, the highest number first", last, e.ID, room, count, stage)
			warnings = append(warnings, mod.Refuse("editor.mod.warn.hireroom", log, e.ID, stage, count, room, last))
			break
		}
	}
	return warnings
}
