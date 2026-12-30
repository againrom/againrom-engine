package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// missionTable is one table of rows E of the Maps page. words are label,
// the word of a row's character field, which leader adds to on the first row
// ("" for none); add, of its Add button; full, last, none and field, of its
// refusals (no room, the last row, no such row, no such field). rows are its
// own field rows between the character and the gear; character and
// setCharacter use PartyHero for the hero; most, the rows Add stops at
// (0 none); least, the rows Remove keeps; adds, whether Add shows over n rows
// (nil: always); newRow, what Add does in place of naming a character; and
// campaign shows the table on campaign and replacing rows only.
type missionTable[E any] struct {
	name                    string
	list                    func(p *editorPackageSpec) *[]E
	character               func(e *E) string
	setCharacter            func(e *E, key string)
	gear                    func(e *E) *mod.RowGear
	mainClass, mainSex      func(*E) *string
	fullParty               func(*editorPackageSpec) bool
	most, least             int
	label, leader, add      string
	adds                    func(n int) bool
	full, last, none, field string
	rows                    []fieldRow[E]
	newRow                  func(p *editorPackageSpec)
	campaign                bool
}

type specAt = recordAt[editorPackageSpec]

// partyTable, adjustTable and linksTable are the tables of
// ui.ModMissionRowTables: the party's members, the adjust's entries and the
// AutoGetMission list's variants.
var (
	partyTable = missionTable[mod.GuestMember]{
		name: "party", list: func(p *editorPackageSpec) *[]mod.GuestMember { return &p.Party },
		character: (*mod.GuestMember).ID,
		setCharacter: func(g *mod.GuestMember, key string) {
			g.Hero = key == mod.PartyHero
			if g.Hero {
				g.Character, g.Level, g.RowGear = "", 0, mod.RowGear{}
			} else {
				g.Character = key
			}
		},
		gear: func(g *mod.GuestMember) *mod.RowGear { return &g.RowGear },
		most: mod.MaxGuestParty, least: 1,
		mainClass: func(g *mod.GuestMember) *string { return &g.MainClass }, mainSex: func(g *mod.GuestMember) *string { return &g.MainSex },
		fullParty: func(p *editorPackageSpec) bool {
			m := mod.Mission{Class: p.Class, Sex: p.Sex, Party: p.Party}
			for _, k := range herokind.PictureOrder {
				if m.Heroes().Holds(k) && len(m.ForHero(k).Party) < mod.MaxGuestParty {
					return false
				}
			}
			return true
		},
		label: "editor.mod.member", leader: "editor.mod.leader", add: "editor.mod.addmember",
		adds: func(n int) bool { return n > 0 },
		full: "editor.mod.err.partyfull", last: "editor.mod.err.lastmember", none: "editor.mod.err.nomember", field: "editor.mod.err.partykey",
		rows: []fieldRow[mod.GuestMember]{{key: "level", show: func(at *recordAt[mod.GuestMember]) shown {
			levels := []ui.InspectionChoice{at.x.wordChoice(0, "editor.mod.default")}
			for level := 1; level <= mod.MaxGuestLevel; level++ {
				levels = append(levels, at.x.textChoice(int64(level), strconv.Itoa(level)))
			}
			return at.cell(ui.InspectionField{Label: at.x.word("editor.mod.level"), Value: int64(at.r.Level), Choices: levels})
		}, set: func(at *recordAt[mod.GuestMember]) error {
			n, err := at.whole(0, mod.MaxGuestLevel, wordErr("editor.mod.err.level"))
			if err == nil {
				at.r.Level = n
			}
			return err
		}}},
	}
	adjustTable = missionTable[mod.Adjustment]{
		name: "adjust", list: func(p *editorPackageSpec) *[]mod.Adjustment { return &p.Adjust },
		character:    func(a *mod.Adjustment) string { return a.Character },
		setCharacter: func(a *mod.Adjustment, key string) { a.Character = key },
		gear:         func(a *mod.Adjustment) *mod.RowGear { return &a.RowGear },
		mainClass:    func(a *mod.Adjustment) *string { return &a.MainClass }, mainSex: func(a *mod.Adjustment) *string { return &a.MainSex },
		label: "editor.mod.adjust", add: "editor.mod.addadjust",
		none: "editor.mod.err.noadjust", field: "editor.mod.err.adjustfield", rows: adjustRows(),
	}
	linksTable = missionTable[mod.AutoLink]{
		name: "links", list: func(p *editorPackageSpec) *[]mod.AutoLink { return &p.Links },
		most: 4, label: "editor.mod.link", add: "editor.mod.addlink", campaign: true,
		full: "editor.mod.err.linksfull", none: "editor.mod.err.nolink", field: "editor.mod.err.linkfield",
		rows: []fieldRow[mod.AutoLink]{
			{key: "mission", show: func(at *recordAt[mod.AutoLink]) shown {
				f := at.s.successorField(at.s.CampaignGraph(), at.owner.(*editorPackageSpec).Number, &at.r.Mission)
				f.Key, f.Label, f.Column = at.key, fmt.Sprintf("%s %d", at.x.word("editor.mod.link"), at.i+1), 1
				f.Choices = slices.DeleteFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value <= 0 })
				return shown{f}
			}, set: func(at *recordAt[mod.AutoLink]) error {
				n, err := at.whole(1, 65535, wordErr("editor.graph.err.successor"))
				if err == nil {
					at.r.Mission = n
				}
				return err
			}},
			missionHeroRow("class", func(l *mod.AutoLink) *string { return &l.Class }),
			missionHeroRow("sex", func(l *mod.AutoLink) *string { return &l.Sex }),
		},
		// The first Add makes the number one variant for each class; a later
		// one adds a variant to the same mission for the modder to narrow.
		newRow: func(p *editorPackageSpec) {
			if len(p.Links) == 0 {
				n := 0
				if p.AutoGetMission != nil && *p.AutoGetMission > 0 {
					n = *p.AutoGetMission
				}
				p.AutoGetMission = nil
				p.Links = []mod.AutoLink{{Mission: n, Class: herokind.Fighter}, {Mission: n, Class: herokind.Mage}}
				return
			}
			p.Links = append(p.Links, mod.AutoLink{Mission: p.Links[len(p.Links)-1].Mission})
		},
	}
)

// cell is f in a table's row, at the field's key.
func (at *fieldAt) cell(f ui.InspectionField) shown {
	f.Key, f.Column, f.Parent = at.key, 1, at.prefix
	return shown{f}
}

// Mission tables share the starting hero choices.
func missionHeroRow[E any](key string, of func(*E) *string) fieldRow[E] {
	axis := strings.TrimPrefix(key, "main_")
	return fieldRow[E]{key: key, show: func(at *recordAt[E]) shown {
		f := at.x.heroField(axis, *of(at.r))
		if axis != key {
			f.Label = at.x.modFieldLabel(key)
			f.Meaning = at.x.modFieldHelp(key)
		}
		f.Key, f.Parent = at.key, at.prefix
		return shown{f}
	}, set: func(at *recordAt[E]) error {
		word, ok := heroWord(axis, at.value)
		if !ok {
			return wordErr("editor.mod.err.linkfield", key)
		}
		*of(at.r) = word
		return nil
	}}
}

// adjustRows are an adjustment's numbers and its documents. A skill slot also
// takes its mage's word.
func adjustRows() []fieldRow[mod.Adjustment] {
	number := func(key, word string) fieldRow[mod.Adjustment] {
		help := "editor.mod.help.adjustvalue"
		if strings.HasSuffix(key, mod.AdjustExperienceSuffix) {
			help = "editor.mod.help.adjustexperience"
		}
		return fieldRow[mod.Adjustment]{key: key, show: func(at *recordAt[mod.Adjustment]) shown {
			v, _ := at.r.Number(key)
			return at.cell(ui.InspectionField{Label: at.x.word(word), Text: true, TextValue: v.String(), Meaning: at.x.word(help)})
		}, set: func(at *recordAt[mod.Adjustment]) error {
			n, err := mod.ParseAdjustValue(at.value, key)
			if err != nil {
				return fmt.Errorf("%s %w", key, err)
			}
			v, _ := at.r.Number(key)
			*v = n
			return nil
		}}
	}
	var out []fieldRow[mod.Adjustment]
	var a mod.Adjustment
	for _, key := range adjustNumberKeys() {
		_, other := a.Number(key)
		if other == "" {
			out = append(out, number(key, "editor.unit.override."+key))
			continue
		}
		mage := number(other, "")
		mage.show = nil
		out = append(out, number(key, "editor.unit.override.skill."+key), mage)
	}
	out = append(out, fieldRow[mod.Adjustment]{key: "another", show: func(at *recordAt[mod.Adjustment]) shown {
		return at.cell(ui.InspectionField{Label: at.x.word("editor.mod.another"), Meaning: at.x.modFieldHelp("adjust.add"), Action: true})
	}, set: func(at *recordAt[mod.Adjustment]) error {
		for _, sex := range modHeroChoices["sex"] {
			for _, class := range modHeroChoices["class"] {
				a := mod.Adjustment{Character: at.r.Character, MainClass: class[0], MainSex: sex[0]}
				if !slices.ContainsFunc(*at.list, func(old mod.Adjustment) bool { return old.Character == a.Character && old.Heroes() == a.Heroes() }) {
					*at.list = append(*at.list, a)
					return nil
				}
			}
		}
		return wordErr("editor.mod.err.named", at.r.Character)
	}})
	return append(out, fieldRow[mod.Adjustment]{key: "documents", show: showAdjustDocuments, set: addAdjustDocument},
		fieldRow[mod.Adjustment]{key: "documents#", set: setAdjustDocument})
}

// records are the fields of the table's rows, the character headed label.
func (t *missionTable[E]) records(label string) *recordKind[E] {
	named := func(at *recordAt[E]) func(key string) bool {
		return func(key string) bool {
			for i := range *at.list {
				e := &(*at.list)[i]
				if i != at.i && t.character(e) == key {
					if t.name == "adjust" {
						if *t.mainClass(e) == *t.mainClass(at.r) && *t.mainSex(e) == *t.mainSex(at.r) {
							return true
						}
					} else {
						both := herokind.Named(*t.mainClass(e), *t.mainSex(e)) & herokind.Named(*t.mainClass(at.r), *t.mainSex(at.r))
						if p, ok := at.owner.(*editorPackageSpec); ok {
							both &= herokind.Named(p.Class, p.Sex)
						}
						if both != 0 {
							return true
						}
					}
				}
			}
			return false
		}
	}
	move := func(by int) func(at *recordAt[E]) error {
		return func(at *recordAt[E]) error {
			if j := at.i + by; j >= 0 && j < len(*at.list) {
				(*at.list)[at.i], (*at.list)[j] = (*at.list)[j], (*at.list)[at.i]
			}
			return nil
		}
	}
	button := func(key string, set func(at *recordAt[E]) error) fieldRow[E] {
		return fieldRow[E]{key: key, set: set, show: func(at *recordAt[E]) shown {
			return at.cell(ui.InspectionField{Label: at.x.modFieldLabel(key), Action: true})
		}}
	}
	var rows []fieldRow[E]
	if t.character != nil {
		rows = append(rows, fieldRow[E]{key: "character", show: func(at *recordAt[E]) shown {
			key := t.character(at.r)
			choices, value := at.s.catalogChoices(key)
			if key == mod.PartyHero {
				value = -1
			}
			choices = append([]ui.InspectionChoice{at.x.wordChoice(-1, "editor.testparty.hero")}, choices...)
			text := fmt.Sprintf("%s %d", at.x.word(label), at.i+1)
			text += at.x.mainHeroSuffix(*t.mainClass(at.r), *t.mainSex(at.r))
			if t.leader != "" && !slices.ContainsFunc((*at.list)[:at.i], func(e E) bool {
				return herokind.Named(*t.mainClass(&e), *t.mainSex(&e))&herokind.Named(*t.mainClass(at.r), *t.mainSex(at.r)) != 0
			}) {
				text += " / " + at.x.word(t.leader)
			}
			return shown{{Key: at.key, Label: text, Value: value, Choices: choices, Column: 1}}
		}, set: func(at *recordAt[E]) error {
			key, err := at.s.catalogKey(at.value, true, named(at))
			if err == nil {
				t.setCharacter(at.r, key)
			}
			return err
		}})
	}
	conditions := len(rows)
	if t.mainClass != nil {
		rows = append(rows, missionHeroRow("main_class", t.mainClass), missionHeroRow("main_sex", t.mainSex))
	}
	details := len(rows)
	rows = append(rows, t.rows...)
	if t.gear != nil {
		rows = append(rows, lift(t.gear, slices.Concat(gearRows(), gearListRows("wear", "editor.mod.adjustwear", func(g *mod.RowGear) *[]string { return &g.Wear }),
			gearListRows("pack", "editor.mod.adjustpack", func(g *mod.RowGear) *[]string { return &g.Pack })))...)
	}
	if t.name == "party" {
		for i := conditions; i < details; i++ {
			set := rows[i].set
			rows[i].set = func(at *recordAt[E]) error {
				if err := set(at); err != nil {
					return err
				}
				if key := t.character(at.r); named(at)(key) {
					return wordErr("editor.mod.err.named", key)
				}
				return nil
			}
		}
		for i := details; i < len(rows); i++ {
			rows[i].when = func(e *E) bool { return t.character(e) != mod.PartyHero }
		}
	}
	return &recordKind[E]{pageKind: pageKind{name: t.name}, none: t.none, lacks: t.field, rows: append(rows,
		button("up", move(-1)), button("down", move(1)), button("remove", func(at *recordAt[E]) error {
			if len(*at.list) <= t.least {
				return wordErr(t.last)
			}
			err := removeRecord(at)
			if len(*at.list) == 0 {
				*at.list = nil
			}
			return err
		}))}
}

// Add prefers the hero for adjustments and a catalog character for the party.
func (t *missionTable[E]) fields() []fieldRow[editorPackageSpec] {
	rows := under(0, t.list, t.records(t.label))
	full := func(p *editorPackageSpec) bool {
		if t.fullParty != nil {
			return t.fullParty(p)
		}
		return t.most > 0 && len(*t.list(p)) >= t.most
	}
	add := fieldRow[editorPackageSpec]{key: t.name + ".0.add", show: func(at *specAt) shown {
		n := len(*t.list(at.r))
		return at.only((t.adds == nil || t.adds(n)) && !full(at.r), func() shown {
			return shown{{Key: at.key, Label: at.x.word(t.add), Column: 1, Action: true}}
		})
	}, set: func(at *specAt) error {
		list := t.list(at.r)
		if full(at.r) {
			return wordErr(t.full, t.most)
		}
		if t.newRow != nil {
			t.newRow(at.r)
			return nil
		}
		key, err := at.s.firstFreeKey(t.name == "adjust", func(key string) bool {
			return slices.ContainsFunc(*list, func(e E) bool { return t.character(&e) == key })
		})
		if err == nil {
			var e E
			t.setCharacter(&e, key)
			*list = append(*list, e)
		}
		return err
	}}
	if t.campaign {
		for _, f := range []*fieldRow[editorPackageSpec]{&rows, &add} {
			show := f.show
			f.show = func(at *specAt) shown {
				return at.only(at.r.inCampaign(), func() shown { return show(at) })
			}
		}
	}
	return []fieldRow[editorPackageSpec]{rows, add}
}

// gearRows are a row's weapon and shield cells and its armour choice (the
// character's own, or all eight cells set) with the eight cells when set. A
// cell takes an item code of the item catalogue or an item name, 0 or "" to
// empty it, and weapon and shield -1 to keep the character's own.
func gearRows() []fieldRow[mod.RowGear] {
	cell := func(kind string, cell int, of func(g *mod.RowGear) **string) fieldRow[mod.RowGear] {
		return fieldRow[mod.RowGear]{key: kind, show: func(at *gearAt) shown {
			return at.gear(at.s.partyItemField(at.prefix, kind, kind, *of(at.r)))
		}, set: func(at *gearAt) error {
			if at.value == "-1" {
				*of(at.r) = nil
				return nil
			}
			name, err := at.s.gearItem(kind, cell, at.value)
			if err == nil {
				*of(at.r) = &name
			}
			return err
		}}
	}
	return []fieldRow[mod.RowGear]{
		cell("weapon", data.HumanCellWeapon, func(g *mod.RowGear) **string { return &g.Weapon }),
		cell("shield", data.HumanCellShield, func(g *mod.RowGear) **string { return &g.Shield }),
		{key: "armour", show: func(at *gearAt) shown {
			f := ui.InspectionField{Key: at.key, Label: at.x.word("editor.mod.armour"), Column: 1, Parent: at.prefix, Choices: at.x.wordChoices("editor.mod.template", "editor.mod.override")}
			if at.r.Armour != nil {
				f.Value = 1
			}
			return at.gear(f)
		}, set: func(at *gearAt) error {
			n, err := at.whole(0, 1, wordErr("editor.mod.err.armour"))
			switch {
			case err != nil:
				return err
			case n == 0:
				at.r.Armour = nil
			case at.r.Armour == nil:
				at.r.Armour = []string{}
			}
			return nil
		}},
		{key: "armour#", show: func(at *gearAt) shown {
			var out shown
			for cell := range data.HumanCellCount - data.HumanCellArmour {
				if at.r.Armour == nil {
					break
				}
				name := ""
				if cell < len(at.r.Armour) {
					name = at.r.Armour[cell]
				}
				out = append(out, at.s.partyItemField(at.prefix, "armour"+strconv.Itoa(cell), "armour", &name))
			}
			return at.gear(out...)
		}, set: func(at *gearAt) error {
			n, err := strconv.Atoi(at.rest)
			if err != nil || n < 0 || n >= data.HumanCellCount-data.HumanCellArmour {
				return wordErr("editor.mod.err.armourcell")
			}
			name, err := at.s.gearItem("armour", data.HumanCellArmour+n, at.value)
			if err != nil {
				return err
			}
			for len(at.r.Armour) <= n {
				at.r.Armour = append(at.r.Armour, "")
			}
			at.r.Armour[n] = name
			return nil
		}},
	}
}

type gearAt = recordAt[mod.RowGear]

// gear is fields of a row's gear with their help.
func (at *fieldAt) gear(fields ...ui.InspectionField) shown {
	for i := range fields {
		fields[i].Meaning = at.x.modFieldHelp("gear." + strings.TrimPrefix(fields[i].Key, at.prefix))
	}
	return fields
}

// gearItem is the item name value gives cell of kind, an item code or a
// name.
func (s *mapInspectionEdits) gearItem(kind string, cell int, value string) (string, error) {
	name := value
	if n, err := strconv.ParseInt(value, 10, 64); err == nil {
		name = ""
		if n != 0 {
			var ok bool
			if name, ok = s.partyItemName(kind, n); !ok {
				return "", wordErr("editor.mod.err.item", kind)
			}
		}
	}
	if s.inspector.table != nil {
		if err := mapload.CheckCharacterCells(s.inspector.table, map[int]string{cell: name}); err != nil {
			return "", err
		}
	}
	return name, nil
}

// A document gift choice and an adjust item choice take numeric values that
// no id or item code shares; these bounds keep them apart.
const (
	documentGiftStep = 100
	adjustGearMost   = 16
)

// documentGiftCode is the choice value of a register's folder (entry 0) or
// one of its entries.
func documentGiftCode(register, entry int32) int64 {
	return int64(register)*documentGiftStep + int64(entry)
}

// documentGift is the gift string a choice value names.
func documentGift(code int64) (string, bool) {
	if code < documentGiftStep {
		return "", false
	}
	register, entry := int32(code/documentGiftStep), int32(code%documentGiftStep)
	gift := strconv.Itoa(int(register))
	if entry > 0 {
		gift += "." + strconv.Itoa(int(entry))
	}
	if _, _, ok := mod.DocumentGift(gift); !ok {
		return "", false
	}
	return gift, true
}

// choiceSnippet cuts text to at most n runes on its first line.
func choiceSnippet(text string, n int) string {
	text = strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	r := []rune(text)
	if len(r) > n {
		return string(r[:n-1]) + "..."
	}
	return text
}

// documentGiftChoices are the open mod's document registers and their
// entries as choices for an adjust documents picker.
func (s *mapInspectionEdits) documentGiftChoices() []ui.InspectionChoice {
	x := s.inspector
	project, err := s.projectOrOpen()
	if err != nil {
		return nil
	}
	held, err := s.heldRows(project, s.screenStructure, documentFiles()...)
	if err != nil {
		return nil
	}
	lang := x.pageLanguage()
	text := func(k string) string { return held.Strings[lang][k] }
	var out []ui.InspectionChoice
	for _, r := range held.Documents.Registers {
		name := text(r.NameKey)
		if name == "" {
			name = fmt.Sprintf(x.word("editor.documents.newname"), r.ID)
		}
		out = append(out, x.textChoice(documentGiftCode(r.ID, 0), fmt.Sprintf("%s (%d)", name, r.ID)))
		for _, e := range r.Entries {
			label := text(e.TextKey)
			if label == "" && e.Picture != "" {
				label = e.Picture
			}
			label = choiceSnippet(label, 40)
			entry := fmt.Sprintf("%s %d", name, e.ID)
			if label != "" {
				entry += ": " + label
			}
			out = append(out, x.textChoice(documentGiftCode(r.ID, e.ID), entry))
		}
	}
	return out
}

// showAdjustDocuments is the Documents picker of an adjustment: an add choice
// of the mod's registers and entries, then each current gift with the choice
// that removes or replaces it.
func showAdjustDocuments(at *recordAt[mod.Adjustment]) shown {
	x := at.x
	choices := once(&at.fieldAt, "gifts", at.s.documentGiftChoices)
	add := append([]ui.InspectionChoice{x.wordChoice(0, "editor.mod.adjustdocuments.choose")}, choices...)
	help := x.word("editor.mod.help.adjustdocuments")
	out := at.cell(ui.InspectionField{Label: x.word("editor.mod.adjustdocuments"), TextValue: strings.Join(at.r.Documents, ", "), Choices: add, Meaning: help})
	for j, gift := range at.r.Documents {
		value := int64(-1)
		itemChoices := append([]ui.InspectionChoice{x.wordChoice(0, "editor.mod.adjustdocuments.remove")}, choices...)
		if register, entry, ok := mod.DocumentGift(gift); ok {
			value = documentGiftCode(register, entry)
		}
		if value < 0 || !hasChoice(ui.InspectionField{Choices: choices}, value) {
			itemChoices = append(itemChoices, x.textChoice(value, gift))
		}
		out = append(out, ui.InspectionField{Key: at.key + strconv.Itoa(j+1), Label: fmt.Sprintf(x.word("editor.mod.adjustdocuments.gift"), j+1),
			Value: value, Column: 1, Parent: at.prefix, Choices: itemChoices, Meaning: help})
	}
	return out
}

// parseDocumentGifts reads the comma-separated gift list the old documents
// field wrote.
func (s *mapInspectionEdits) parseDocumentGifts(value string) ([]string, error) {
	var gifts []string
	for _, g := range strings.Split(value, ",") {
		if g = strings.TrimSpace(g); g == "" {
			continue
		}
		if _, _, ok := mod.DocumentGift(g); !ok {
			return nil, wordErr("editor.mod.err.adjustdocuments")
		}
		gifts = append(gifts, g)
	}
	return gifts, nil
}

// addAdjustDocument gives the document the picker names; a comma-separated
// list replaces the gifts and an empty value clears them.
func addAdjustDocument(at *recordAt[mod.Adjustment]) error {
	if at.value == "0" {
		return nil
	}
	if n, err := strconv.ParseInt(at.value, 10, 64); err == nil {
		if gift, ok := documentGift(n); ok {
			at.r.Documents = append(at.r.Documents, gift)
			return nil
		}
		if n >= documentGiftStep {
			return wordErr("editor.mod.err.adjustdocuments")
		}
	}
	gifts, err := at.s.parseDocumentGifts(at.value)
	if err == nil {
		at.r.Documents = gifts
	}
	return err
}

// setAdjustDocument replaces one gift, or removes it with 0.
func setAdjustDocument(at *recordAt[mod.Adjustment]) error {
	docs := &at.r.Documents
	n, err := strconv.Atoi(at.rest)
	if err != nil || n < 1 || n > len(*docs) {
		return wordErr("editor.mod.err.adjustfield", "documents"+at.rest)
	}
	if at.value == "0" {
		*docs = slices.Delete(*docs, n-1, n)
		return nil
	}
	gift := at.value
	if code, err := strconv.ParseInt(gift, 10, 64); err == nil {
		if named, ok := documentGift(code); ok {
			gift = named
		}
	}
	if _, _, ok := mod.DocumentGift(gift); !ok {
		return wordErr("editor.mod.err.adjustdocuments")
	}
	(*docs)[n-1] = gift
	return nil
}

// gearItemChoices are the item catalog as the sack picker offers it, labelled
// with the display name in engine text, with the stored item-table name of
// each code.
func (s *mapInspectionEdits) gearItemChoices() ([]ui.InspectionChoice, map[string]int64) {
	x := s.inspector
	catalog := x.recordCatalog("item")
	byName := map[string]int64{}
	choices := make([]ui.InspectionChoice, 0, len(catalog))
	for _, c := range catalog {
		if name, ok := s.itemGearName(c.Value); ok {
			if _, held := byName[name]; !held {
				byName[name] = c.Value
			}
		}
		label := c.Label
		if shown, ok := s.itemGearDisplay(c.Value); ok {
			label = fmt.Sprintf("%d: %s", c.Value, shown)
		}
		choices = append(choices, encodedChoice(c.Value, label))
	}
	return choices, byName
}

// itemGearName is the item-table name a code is stored as in a mod's adjust
// gear: the name the weapon and shield cells store, so the game sorts a worn
// item into its cell.
func (s *mapInspectionEdits) itemGearName(code int64) (string, bool) {
	x := s.inspector
	if x.table == nil || !x.itemCodeBound(code) {
		return "", false
	}
	for _, kind := range []string{"weapon", "shield", "armour"} {
		if name, ok := s.partyItemName(kind, code); ok && name != "" {
			return name, true
		}
	}
	c := data.ItemCode(code)
	if c.Family() == data.ItemCarried && x.table.MagicItems != nil {
		if row := int(uint8(c)); row > 0 && row < x.table.MagicItems.Len() {
			if name := x.fontUTF8(mapload.ItemDisplayName(x.table, mapload.ItemSubject{Code: c, Keyless: true,
				Rows: &mapload.ItemRows{Table: mapload.ItemRowMagic, Row: row}})); name != "" {
				return name, true
			}
		}
	}
	return "", false
}

// itemGearDisplay is the item's display name decoded to engine text: the
// install's shipped name in its own code page becomes UTF-8.
func (s *mapInspectionEdits) itemGearDisplay(code int64) (string, bool) {
	x := s.inspector
	if x.table == nil || !x.itemCodeBound(code) {
		return "", false
	}
	raw := x.fontUTF8(mapload.ItemDisplayName(x.table, mapload.ItemSubject{Code: data.ItemCode(code), Form: mapload.ItemNameEditorList}))
	if raw == "" {
		return "", false
	}
	return raw, true
}

// gearListRows are the wear or pack list of a row, key's: an add choice of the item
// catalog, then each chosen item with the choice that removes or replaces it.
// The add field takes an item code to add, or a comma-separated list of item
// names, which replaces the list; an item's field takes a code or a name, or
// 0 to remove it.
func gearListRows(key, label string, of func(g *mod.RowGear) *[]string) []fieldRow[mod.RowGear] {
	item := func(at *gearAt) (string, error) {
		code, err := strconv.ParseInt(at.value, 10, 64)
		name, ok := at.value, at.value != ""
		if err == nil {
			name, ok = at.s.itemGearName(code)
		}
		if !ok {
			return "", wordErr("editor.mod.err.adjustitem", key, at.value)
		}
		return name, nil
	}
	return []fieldRow[mod.RowGear]{{key: key, show: func(at *gearAt) shown {
		x, items := at.x, *of(at.r)
		type catalog struct {
			choices []ui.InspectionChoice
			byName  map[string]int64
		}
		c := once(&at.fieldAt, "gear", func() catalog {
			choices, byName := at.s.gearItemChoices()
			return catalog{choices, byName}
		})
		field := func(key, label, first string, value int64, more ...ui.InspectionChoice) ui.InspectionField {
			return ui.InspectionField{Key: key, Label: label, Value: value, Column: 1, Parent: at.prefix, Groups: x.itemGroups, Pictures: at.s.itemPictures,
				Choices: slices.Concat([]ui.InspectionChoice{x.wordChoice(0, first)}, c.choices, more)}
		}
		out := shown{field(at.key, x.word(label), "editor.inventory.choose", 0)}
		out[0].TextValue = strings.Join(items, ", ")
		for j, name := range items {
			value, ok := c.byName[name]
			var own []ui.InspectionChoice
			if !ok {
				if value = -1; name != "" {
					own = []ui.InspectionChoice{x.textChoice(value, name)}
				}
			}
			out = append(out, field(at.key+strconv.Itoa(j+1), fmt.Sprintf("%s %d", x.word(label), j+1), "editor.inventory.remove", value, own...))
		}
		return at.gear(out...)
	}, set: func(at *gearAt) error {
		list := of(at.r)
		if at.value == "0" {
			return nil
		}
		var items []string
		if _, err := strconv.ParseInt(at.value, 10, 64); err == nil {
			name, err := item(at)
			if err != nil {
				return err
			}
			items = append(slices.Clone(*list), name)
		} else {
			for _, name := range strings.Split(at.value, ",") {
				if name = strings.TrimSpace(name); name != "" {
					items = append(items, name)
				}
			}
		}
		if len(items) > adjustGearMost {
			return wordErr("editor.mod.err.adjustitems", adjustGearMost)
		}
		*list = items
		return nil
	}}, {key: key + "#", set: func(at *gearAt) error {
		list := of(at.r)
		n, err := strconv.Atoi(at.rest)
		if err != nil || n < 1 || n > len(*list) {
			return wordErr("editor.mod.err.adjustfield", key+at.rest)
		}
		if at.value == "0" {
			*list = slices.Delete(*list, n-1, n)
			return nil
		}
		name, err := item(at)
		if err == nil {
			(*list)[n-1] = name
		}
		return err
	}}}
}

func (x *MapInspector) mainHeroSuffix(class, sex string) string {
	var labels []string
	if class != "" {
		labels = append(labels, fieldLabel(x.heroField("class", class)))
	}
	if sex != "" {
		labels = append(labels, fieldLabel(x.heroField("sex", sex)))
	}
	if len(labels) == 0 {
		return ""
	}
	return " (" + strings.Join(labels, ", ") + ")"
}
