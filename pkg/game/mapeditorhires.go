package game

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// gameHireKeys are the keys a row of a hire of the game takes; the others say
// who a mod's own hire is and what he says.
var gameHireKeys = []string{"hire", "from", "price", "level", "full", "town", "open", mod.OffField}

// firstHireKeys are the keys only the first row of a mod's own hire takes.
var firstHireKeys = append([]string{"character", "unit", "figure", "recovery", "rest"}, mod.GearKeys[:]...)

// hireList is the head of the Hires list: the table of the mod's rows and the
// choice that adds one.
var hireList = &recordKind[mod.Data]{words: "editor.towns.hire.", gone: townsGone, find: pageData,
	head: func(at *pageAt) string { return at.x.word("editor.towns.hires") },
	rows: []fieldRow[mod.Data]{
		{key: "hirehelp", word: "help", show: func(at *pageAt) shown { return at.line(ui.NoteHint, at.label()) }},
		{key: "hiretable", word: "help", show: showHireTable},
		{key: "add.hire", word: "add", show: showAddHire, set: addHire},
	}}

// hireRows are the rows of the draft d that state a hire, by number and first
// chapter or stage.
func hireRows(d *editorModDocument) []mod.OfferRecord {
	var out []mod.OfferRecord
	for _, r := range d.Towns {
		if r.Table == town.HireTable {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b mod.OfferRecord) int {
		return cmp.Or(cmp.Compare(a.Row.Hire, b.Row.Hire), cmp.Compare(a.Row.From, b.Row.From))
	})
	return out
}

// hireLabel is hire n by name: a hire of the game by its record, one of the
// mod by the character or the creature his rows name.
func (s *mapInspectionEdits) hireLabel(d *editorModDocument, n int) string {
	if !mapload.OwnHire(n) {
		return s.characterLabel(n)
	}
	for _, r := range hireRows(d) {
		if who := cmp.Or(r.Row.Who.Character, r.Row.Who.Unit); r.Row.Hire == n && who != "" {
			return fmt.Sprintf("%s (%d)", who, n)
		}
	}
	return strconv.Itoa(n)
}

// showHireTable is the mod's hire rows as one read-only table, a press on whose
// row opens its fields.
func showHireTable(at *pageAt) shown {
	table := offerRowOf(town.HireTable)
	f := ui.InspectionField{Key: at.key, ReadOnly: true, Text: true, Table: &ui.InspectionTable{Shares: table.Shares}}
	for _, h := range table.Heads {
		f.Table.Heads = append(f.Table.Heads, at.x.word(h))
	}
	for _, r := range hireRows(at.project) {
		cells := table.Cells(at.s, at.project, at.s.townsBook(), r.Row, r.Off)
		if r.Off {
			last := len(cells) - 1
			cells[last] = fmt.Sprintf(at.x.word("editor.towns.offer.isoff"), cells[last])
		}
		f.Table.Rows = append(f.Table.Rows, ui.InspectionTableRow{Cells: cells, Key: ui.ModDetailKey + townsOfferName(r.Key())})
		f.Lines = append(f.Lines, ui.InspectionLine{Text: strings.Join(cells, ", ")})
	}
	return at.only(len(f.Lines) > 0, func() shown { return shown{f} })
}

// showAddHire is the choice of whose row to add: a new hire of the mod under a
// free number, one it has, or a hire of the game.
func showAddHire(at *pageAt) shown {
	book := at.s.townsBook()
	if book == nil {
		return nil
	}
	f := at.choice(0, at.x.wordChoice(0, "editor.towns.hire.add.choose"))
	if n := at.s.freeHireNumber(at.work()); n != 0 {
		f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(n), fmt.Sprintf(at.x.word("editor.towns.hire.add.new"), n)))
	}
	own := 0
	for _, r := range hireRows(at.project) {
		if n := r.Row.Hire; mapload.OwnHire(n) && n != own {
			own = n
			f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(n), at.s.hireLabel(at.project, n)))
		}
	}
	for _, r := range book.hireProfile().rows {
		if !r.ours() {
			f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(r.identity), at.s.hireLabel(at.project, r.identity)))
		}
	}
	return f
}

// freeHireNumber is the number of a new hire of the mod, 0 for none: the first
// from a stable hash of the mod's id on that no hire holds and nobody who talks
// in town, so two mods made apart start at different numbers.
func (s *mapInspectionEdits) freeHireNumber(w *editorWorkspaceState) int {
	held := map[int]bool{}
	for _, r := range w.Project.Towns {
		held[r.Row.Hire] = true
	}
	if flow, err := s.draftOf(w); err == nil {
		for _, r := range flow.campaign.Towns.hireProfile().rows {
			held[r.identity] = true
		}
		for _, r := range flow.campaign.Towns.offerRows() {
			held[r.NPC] = true
		}
	}
	span := mapload.LastOwnHire - mapload.FirstOwnHire + 1
	offset := modNumberStart(w.Package.ID, mapload.FirstOwnHire, mapload.LastOwnHire) - mapload.FirstOwnHire
	for i := range span {
		if n := mapload.FirstOwnHire + (offset+i)%span; !held[n] {
			return n
		}
	}
	return 0
}

// firstHireCharacter is the first character of the catalog the game can build a
// hire of and no row names.
func (s *mapInspectionEdits) firstHireCharacter(d *editorModDocument) (string, error) {
	in := newTownInstall(s.inspector.table, data.BodyList{}, Campaign{}, nil)
	for _, c := range s.modCharacters() {
		if slices.ContainsFunc(d.Towns, func(r mod.OfferRecord) bool { return r.Row.Who.Character == c.Key }) {
			continue
		}
		if _, err := in.hireBody(town.HireWho{Character: c.Key}, 1, 0); err == nil {
			return c.Key, nil
		}
	}
	return "", wordErr("editor.mod.err.nocharacter")
}

// addHire adds a row of the hire the value numbers: a new hire's first, or a
// later one at the next chapter or stage the party visits a town at. It states
// the price that held, or what changes nothing for a hire of the game.
func addHire(at *pageAt) error {
	if at.value == "" || at.value == "0" {
		return nil
	}
	n, err := strconv.Atoi(at.value)
	if err != nil || n <= 0 {
		return wordErr("editor.towns.hire.err.number", at.value)
	}
	row, d := town.HireOffer(n), at.project
	held := slices.DeleteFunc(hireRows(d), func(r mod.OfferRecord) bool { return r.Row.Hire != n || r.Off })
	for _, r := range held {
		if r.Row.Terms.Price.Form != town.HireUnstated {
			row.Terms.Price = r.Row.Terms.Price
		}
	}
	if len(held) != 0 {
		flow, err := at.s.draftOf(at.k.w)
		if err != nil {
			return err
		}
		stages := flow.campaign.Towns.hireProfile().visited(flow.campaign, flow.campaign.Towns, nil)
		i := slices.IndexFunc(stages, func(stage int) bool { return stage > held[len(held)-1].Row.From })
		if i < 0 {
			return wordErr("editor.towns.hire.err.last")
		}
		row.From = stages[i]
	}
	switch {
	case row.Terms.Price.Form != town.HireUnstated:
	case mapload.OwnHire(n):
		row.Terms.Price.Form = town.HireIs
	case at.s.townsBook().hireProfile().price == hireLadder:
		row.Terms.Price = town.HireValue{Form: town.HirePercent, N: 100}
	default:
		row.Terms.Full = town.HireValue{Form: town.HireIs, N: 1}
	}
	if mapload.OwnHire(n) && len(held) == 0 {
		if row.Who.Character, err = at.s.firstHireCharacter(d); err != nil {
			return err
		}
	}
	rec := mod.OfferRecordOf(town.HireTable, row, false)
	rec.Mod, rec.File = at.k.w.Package.ID, mod.TownsFile
	if slices.ContainsFunc(d.Towns, func(r mod.OfferRecord) bool { return r.Key() == rec.Key() }) {
		return wordErr("editor.towns.hire.err.taken", n, row.From)
	}
	d.Towns = append(d.Towns, rec)
	return nil
}

// hireRecords are the mod's hire rows on the Towns page, each row's fields its
// own view, as an offer's are.
func hireRecords(t offerTableRow) *recordKind[townOffer] {
	id := func(r mod.OfferRecord) string {
		return strings.TrimPrefix(strings.TrimSuffix(townsOfferName(r.Key()), "."), t.Prefix+".")
	}
	return &recordKind[townOffer]{words: "editor.towns.hire.", gone: townsGone,
		pageKind: pageKind{name: t.Prefix, of: t.Of, parts: t.Parts, remove: "drop", ids: func(s *mapInspectionEdits, _ mod.Data) []string {
			if s.workspace.Project == nil || s.townsBook() == nil {
				return nil
			}
			var ids []string
			for _, r := range hireRows(s.workspace.Project) {
				ids = append(ids, id(r))
			}
			return ids
		}},
		find: func(at *fieldAt) *townOffer {
			rows := hireRows(at.project)
			i := slices.IndexFunc(rows, func(r mod.OfferRecord) bool { return id(r) == at.id })
			if i < 0 {
				return nil
			}
			o := newTownOffer(cloneOffers(rows[i : i+1])[0].Row, rows[i].Key(), nil)
			o.off = rows[i].Off
			for _, r := range rows {
				if r.Row.Hire == o.Hire {
					o.all = append(o.all, r.Row)
				}
			}
			return o
		},
		isOff: func(o *townOffer) bool { return o.off },
		head:  func(at *offerAt) string { return at.x.word("editor.towns.hires") },
		// The list of the mod's things names the hires once.
		own: func(at *offerAt) (any, bool) {
			rows := hireRows(at.project)
			return rows, len(rows) != 0 && id(rows[0]) == at.id
		},
		rows: hireFieldRows()}
}

// hireFieldRows are the fields of a hire's row, one for each key of its table
// in the towns file: a key without a field of its own here is typed as the file
// writes it.
func hireFieldRows() []fieldRow[townOffer] {
	gear := func(o *townOffer) *mod.RowGear { return (*mod.RowGear)(&o.Who.Gear) }
	worn := lift(gear, slices.Concat(gearRows(), gearListRows("wear", "editor.mod.adjustwear", func(g *mod.RowGear) *[]string { return &g.Wear }),
		gearListRows("pack", "editor.mod.adjustpack", func(g *mod.RowGear) *[]string { return &g.Pack })))
	rows := []fieldRow[townOffer]{{key: "title", off: true, show: func(at *offerAt) shown {
		return shown{{Key: ui.ModDetailKey, Label: at.x.word("editor.towns.hire.back"), Action: true, Column: 1},
			at.s.headingLine(at.key, offerRowOf(town.HireTable).Title(at.s, at.s.hireLabel(at.project, at.r.Hire), at.r.OfferRow))}
	}}}
	for _, key := range mod.OfferKeys(town.HireTable) {
		if key == mod.OffField {
			continue
		}
		own := []fieldRow[townOffer]{hireText(key)}
		switch {
		case slices.Contains(mod.GearKeys[:], key):
			own = slices.DeleteFunc(slices.Clone(worn), func(f fieldRow[townOffer]) bool { return strings.TrimSuffix(f.key, "#") != key })
		case hireFields[key] != nil:
			own = hireFields[key]()
		}
		for _, f := range own {
			f.when = func(o *townOffer) bool {
				return slices.Contains(gameHireKeys, key) || mapload.OwnHire(o.Hire) && (!slices.Contains(firstHireKeys, key) || o.firstHire())
			}
			rows = append(rows, f)
		}
	}
	for i := range rows {
		if set := rows[i].set; set != nil {
			rows[i].set = func(at *offerAt) error {
				if err := set(at); err != nil {
					return err
				}
				return putHire(at)
			}
		}
	}
	rows = append(rows, fieldRow[townOffer]{key: "drop", off: true, show: (*offerAt).action, set: dropHire})
	for i := range rows {
		if show := rows[i].show; show != nil {
			rows[i].show = func(at *offerAt) shown {
				out := show(at)
				for j := range out {
					out[j].Detail = at.prefix
				}
				return out
			}
		}
	}
	return rows
}

// firstHire reports that o is the earliest row of its hire, which says who he
// is.
func (o *townOffer) firstHire() bool {
	return !slices.ContainsFunc(o.all, func(r town.OfferRow) bool { return r.From < o.From })
}

// hireFields are the keys of a hire's row whose fields choose their value.
var hireFields = map[string]func() []fieldRow[townOffer]{
	"hire": func() []fieldRow[townOffer] {
		return []fieldRow[townOffer]{{key: "hire", word: "number", show: func(at *offerAt) shown { return at.number(int64(at.r.Hire)) }, set: renumberHire}}
	},
	"character": func() []fieldRow[townOffer] {
		return []fieldRow[townOffer]{{key: "character", show: func(at *offerAt) shown {
			choices, value := at.s.catalogChoices(at.r.Who.Character)
			if at.r.Who.Character == "" {
				value = -1
			}
			return at.choice(value, slices.Concat([]ui.InspectionChoice{at.x.wordChoice(-1, "editor.towns.hire.nobody")}, choices)...)
		}, set: func(at *offerAt) error {
			if at.value == "" || at.value == "-1" {
				at.r.Who.Character = ""
				return nil
			}
			key, err := at.s.catalogKey(at.value, false, func(string) bool { return false })
			if err == nil {
				at.r.Who.Character, at.r.Who.Unit = key, ""
			}
			return err
		}}}
	},
	"unit": func() []fieldRow[townOffer] {
		return []fieldRow[townOffer]{{key: "unit", show: showHireUnit, set: setHireUnit}}
	},
	"figure": func() []fieldRow[townOffer] {
		return []fieldRow[townOffer]{{key: "figure", show: showHireFigure, set: setHireFigure}}
	},
	"town": func() []fieldRow[townOffer] {
		return []fieldRow[townOffer]{{key: "town", show: func(at *offerAt) shown {
			f := at.choice(int64(at.r.Terms.Town.N), at.x.wordChoice(0, "editor.towns.hire.town.unstated"))
			for _, id := range townIDs(at.s.townsBook(), at.project) {
				f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(id), at.townLabel(id)))
			}
			return at.holds(f, func() string { return strconv.Itoa(at.r.Terms.Town.N) })
		}, set: func(at *offerAt) error { return setHireText(at, "town", strings.TrimPrefix(at.value, "0")) }}}
	},
	"open": func() []fieldRow[townOffer] {
		values := []string{"", "true", "false"}
		return []fieldRow[townOffer]{{key: "open", show: func(at *offerAt) shown {
			now, _ := mod.OfferValue(town.HireTable, "open", at.r.OfferRow)
			return at.choice(int64(slices.Index(values, now)), at.x.wordChoices("editor.towns.hire.open.unstated", "editor.towns.hire.open.yes", "editor.towns.hire.open.no")...)
		}, set: func(at *offerAt) error {
			if n, err := strconv.Atoi(at.value); err == nil && n >= 0 && n < len(values) {
				at.value = values[n]
			}
			return setHireText(at, "open", at.value)
		}}}
	},
	"talk": func() []fieldRow[townOffer] {
		return hireDialogue("talk", "talkopen", func(r *town.OfferRow) *town.TalkDialogue { return &r.Talk })
	},
	"accept": func() []fieldRow[townOffer] {
		return hireAnswer("accept", "acceptopen", func(r *town.OfferRow) *town.TalkDialogue { return &r.Accept })
	},
	"reject": func() []fieldRow[townOffer] {
		return hireAnswer("reject", "rejectopen", func(r *town.OfferRow) *town.TalkDialogue { return &r.Reject })
	},
}

// hireDialogue are the choice of a dialogue of the mod a hire's row names under
// key and the button that opens it.
func hireDialogue(key, open string, of func(r *town.OfferRow) *town.TalkDialogue) []fieldRow[townOffer] {
	return []fieldRow[townOffer]{offerDialogueChoice(key, "", "editor.towns.hire.silent", of), offerDialogueOpen(open, key, of)}
}

// hireAnswer is hireDialogue of an answer to Hire, which only a game of inns
// has.
func hireAnswer(key, open string, of func(r *town.OfferRow) *town.TalkDialogue) []fieldRow[townOffer] {
	rows := hireDialogue(key, open, of)
	for i := range rows {
		show := rows[i].show
		rows[i].show = func(at *offerAt) shown {
			return at.only(at.s.hiresInInns(), func() shown { return show(at) })
		}
	}
	return rows
}

func (s *mapInspectionEdits) hiresInInns() bool {
	book := s.townsBook()
	return book != nil && offerRowOf(book.offerTable()).Topics
}

// hireText is the field of key typed as the towns file writes it, without its
// quotes.
func hireText(key string) fieldRow[townOffer] {
	return fieldRow[townOffer]{key: key, show: func(at *offerAt) shown {
		now, _ := mod.OfferValue(town.HireTable, key, at.r.OfferRow)
		return at.typed(strings.Trim(now, `"`))
	}, set: func(at *offerAt) error { return setHireText(at, key, at.value) }}
}

// setHireText gives the row the value text of key, none for "".
func setHireText(at *offerAt, key, text string) error {
	if _, err := strconv.ParseUint(text, 10, 32); text != "" && text != "true" && text != "false" && err != nil {
		text = strconv.Quote(text)
	}
	return mod.SetOfferValue(town.HireTable, key, text, &at.r.OfferRow)
}

// showHireUnit is the choice of the creature a hire is, in the picture grid of
// the creatures a map places.
func showHireUnit(at *offerAt) shown {
	x := at.x
	out := at.choice(0, x.wordChoice(0, "editor.towns.hire.nobody"))
	f := &out[0]
	choices, _ := x.identityChoices(at.s.mission())
	for _, c := range choices {
		name, ok := at.s.creatureName(c.Value)
		if !ok {
			continue
		}
		f.Choices = append(f.Choices, c)
		if at.r.Who.Unit != "" && f.Value == 0 && data.SameName(name, at.r.Who.Unit) {
			f.Value = c.Value
		}
	}
	f.Groups, f.Pictures, f.IconTip = x.identityGroups(f.Choices[1:]), at.s.identityPictures, true
	if at.r.Who.Unit != "" && f.Value == 0 {
		// A creature named by its kind is no one row of the choice.
		f.Value = -1
		f.Choices = append(f.Choices, x.textChoice(-1, at.r.Who.Unit))
	}
	return out
}

// creatureName is the name of the creature the identity choice v is, as a
// script names it.
func (s *mapInspectionEdits) creatureName(v int64) (string, bool) {
	id, ok := s.inspector.identityOf(v)
	if !ok || id.Kind != mapload.UnitCreature || id.Row <= 0 {
		return "", false
	}
	return s.inspector.table.Units.EntryName(id.Row), true
}

func setHireUnit(at *offerAt) error {
	if at.value == "-1" {
		return nil
	}
	name := at.value
	if n, err := strconv.ParseInt(name, 10, 64); err == nil {
		name = ""
		if n != 0 {
			at.s.inspector.identityChoices(at.s.mission())
			var ok bool
			if name, ok = at.s.creatureName(n); !ok {
				return wordErr("editor.towns.hire.err.unit", at.value)
			}
		}
	}
	if at.r.Who.Unit = name; name != "" {
		at.r.Who.Character = ""
	}
	return nil
}

// showHireFigure is the sheet of the hire's seat: a choice of the sheets the
// first game's tavern draws, and a figure typed in a game of inns, whose rooms
// have sheets of their own.
func showHireFigure(at *offerAt) shown {
	if at.s.hiresInInns() {
		return at.typed(at.r.Who.Figure)
	}
	return at.figures(at.r.Who.Figure, "editor.towns.hire.figure.none")
}

func setHireFigure(at *offerAt) error {
	text := at.value
	if text != "" && !at.s.hiresInInns() {
		fig, ok := speakerFigure(text)
		if !ok {
			return wordErr("editor.speakers.err.figure", text)
		}
		text = fig
	}
	return setHireText(at, "figure", text)
}

// renumberHire gives every row of the hire another number.
func renumberHire(at *offerAt) error {
	n, err := at.whole(1, mapload.LastOwnHire, wordErr("editor.towns.hire.err.number", at.value))
	if err != nil || n == at.r.Hire {
		return err
	}
	d, old := at.project, at.r.Hire
	if slices.ContainsFunc(d.Towns, func(r mod.OfferRecord) bool { return r.Table == town.HireTable && r.Row.Hire == n }) {
		return wordErr("editor.towns.hire.err.held", n)
	}
	renumber := func(r *town.OfferRow) error {
		return mod.SetOfferValue(town.HireTable, "hire", strconv.Itoa(n), r)
	}
	for i := range d.Towns {
		if r := &d.Towns[i]; r.Table == town.HireTable && r.Row.Hire == old {
			if err := renumber(&r.Row); err != nil {
				return err
			}
		}
	}
	if err := renumber(&at.r.OfferRow); err != nil {
		return err
	}
	at.r.k = town.HireTable.Key(at.r.OfferRow)
	return nil
}

// putHire writes the row the field changed back into the draft.
func putHire(at *offerAt) error {
	d, key := at.project, town.HireTable.Key(at.r.OfferRow)
	place := func(k town.OfferKey) int {
		return slices.IndexFunc(d.Towns, func(r mod.OfferRecord) bool { return r.Key() == k })
	}
	i := place(at.r.k)
	if i < 0 {
		return at.gone
	}
	if key != at.r.k && place(key) >= 0 {
		return wordErr("editor.towns.hire.err.taken", at.r.Hire, at.r.From)
	}
	for _, talk := range at.r.Talks() {
		talk.Mod = at.k.w.Package.ID
	}
	rec := mod.OfferRecordOf(town.HireTable, at.r.OfferRow, false)
	rec.Source = d.Towns[i].Source
	d.Towns[i] = rec
	return nil
}

// dropHire takes the row out of the draft with the dialogues only it names.
func dropHire(at *offerAt) error {
	d := at.project
	d.Towns = slices.DeleteFunc(d.Towns, func(r mod.OfferRecord) bool { return r.Key() == at.r.k })
	return at.s.dropTalkDialogue(at.k.w, at.r.OfferRow)
}
