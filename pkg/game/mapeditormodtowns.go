package game

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func (s *mapInspectionEdits) townsBook() *townBook {
	x := s.inspector
	if x.archives == nil {
		return nil
	}
	book := townBookOf(x.archives.Base.Profile)
	if book == nil || book.catalog == nil {
		return nil
	}
	return book
}

// townShown is the name the Towns page lists a town by.
func (x *MapInspector) townShown(e town.Entry) string {
	if e.Name != "" {
		return e.Name
	}
	return fmt.Sprintf(x.word("editor.towns.town"), e.ID)
}

// townNamer answers the name of a town of the draft d, a text key read in the editor's language.
func (s *mapInspectionEdits) townNamer(d *editorModDocument) func(e town.Entry) string {
	held, _ := s.heldRows(d, nil, textFiles()...)
	return func(e town.Entry) string {
		if e.NameKey != "" {
			e.Name = cmp.Or(held.Strings[s.inspector.editorTextLanguage()][e.NameKey], e.Name)
		}
		return s.inspector.townShown(e)
	}
}

// townValues is town id as the game has it, as the draft d makes it, and
// the draft's record of it, nil for none.
func townValues(book *townBook, d *editorModDocument, id int) (base, merged town.Entry, rec *mod.TownRecord, inGame bool) {
	base, inGame = book.catalog.Town(id)
	if !inGame {
		base = town.Entry{ID: id}
	}
	merged = base
	if i := slices.IndexFunc(d.TownRecords, func(r mod.TownRecord) bool { return r.Entry.ID == id }); i >= 0 {
		rec = &d.TownRecords[i]
		rec.Apply(&merged)
	}
	return base, merged, rec, inGame
}

// townIDs are the game's towns and the mod's own, in order, in both games.
func townIDs(book *townBook, d *editorModDocument) []int {
	ids := book.catalog.IDs()
	for _, r := range d.TownRecords {
		if !slices.Contains(ids, r.Entry.ID) {
			ids = append(ids, r.Entry.ID)
		}
	}
	return ids
}

// campaignMissions are the missions a tavern talk may offer: the game's
// and the mod's, ascending.
func (s *mapInspectionEdits) campaignMissions(d *editorModDocument) (main, all []int) {
	if flow := s.inspector.installFlow(); flow != nil {
		main = flow.campaign.Main
		all = append(append(all, flow.campaign.Main...), flow.campaign.Side...)
	}
	for _, m := range d.Missions {
		if !m.Off && m.Number > 0 && !slices.Contains(all, m.Number) {
			all = append(all, m.Number)
		}
	}
	slices.Sort(all)
	return main, all
}

func (s *mapInspectionEdits) missionLabel(d *editorModDocument, n int) string {
	x := s.inspector
	if n == 0 {
		return x.word("editor.towns.offer.nothing")
	}
	var mapName string
	for _, m := range d.Missions {
		if m.Number == n && !m.Off {
			if m.Title != "" {
				return fmt.Sprintf("%s (%d)", m.Title, n)
			}
			mapName = m.Map
		}
	}
	if title, _ := x.graphMission(n); title != "" {
		return fmt.Sprintf("%s (%d)", title, n)
	}
	if mapName != "" {
		return fmt.Sprintf("%s (%d)", mapName, n)
	}
	return fmt.Sprintf(x.word("editor.towns.mission"), n)
}

// opensLabel is the mission a town opens after, "From the start" for none.
func (s *mapInspectionEdits) opensLabel(d *editorModDocument, n int) string {
	if n == 0 {
		return s.inspector.word("editor.towns.opens.start")
	}
	return s.missionLabel(d, n)
}

func (s *mapInspectionEdits) characterLabel(npc int) string {
	x := s.inspector
	if t := x.table; t != nil && t.NPCCatalog != nil {
		if e, ok := t.NPCCatalog.Entry(int32(npc)); ok {
			return fmt.Sprintf("%s (%d)", x.npcName(e, s.row().heroRoles), npc)
		}
	}
	for _, role := range s.row().heroRoles {
		if role.ID == int64(npc) && role.Source != roleCatalog {
			if name, ok := s.speakerLabel(role.ID); ok {
				return fmt.Sprintf("%s (%d)", name, npc)
			}
		}
	}
	return fmt.Sprintf(x.word("editor.towns.character"), npc)
}

// characterChoices are the characters a tavern talk may be said by, and
// cur when it is not one of them.
func (s *mapInspectionEdits) characterChoices(cur int) []ui.InspectionChoice {
	out := s.inspector.npcChoices(math.MaxInt32, s.row().heroRoles)
	if cur > 0 && !slices.ContainsFunc(out, func(c ui.InspectionChoice) bool { return c.Value == int64(cur) }) {
		out = append(out, s.inspector.textChoice(int64(cur), s.characterLabel(cur)))
	}
	return out
}

// firstTalkNPC is the first character of the catalog with a positive record
// number, the visitor a row changed to a tavern row is given until another
// is picked; 0 when the catalog holds none.
func (s *mapInspectionEdits) firstTalkNPC() int {
	for _, c := range s.characterChoices(0) {
		if c.Value > 0 {
			return int(c.Value)
		}
	}
	return 0
}

// talkPath is the install path of the text row r speaks.
func talkPath(r town.OfferRow) (string, bool) {
	return tavernTalkTextPath(r.NPC, r.Topic, r.Chapter())
}

func (s *mapInspectionEdits) talkAddress(r town.OfferRow) (path, section string, ok bool) {
	if b, held := offerBuildings[r.Place]; held {
		path, ok = TownBuildingTextPath(b, r.Topic)
		return path, "", ok
	}
	if r.Place != "" {
		return "", "", false
	}
	if offerRowOf(s.townsBook().offerTable()).Topics {
		return secondTownText, secondTalkKey(r.NPC, r.Topic), true
	}
	path, ok = talkPath(r)
	return path, "", ok
}

// talkSource returns the mod text to edit. A section edit needs the complete file in that language.
func (s *mapInspectionEdits) talkSource(d *editorModDocument, lang, path, section string) ([]byte, bool, error) {
	if rel, held := talkFile(d, lang, path); held {
		return d.Files[rel], true, nil
	}
	if section == "" {
		return nil, true, nil
	}
	if rel, held := talkFile(d, mod.CommonFiles, path); held {
		return d.Files[rel], true, nil
	}
	if lang != s.inspector.pageLanguage() {
		return nil, false, nil
	}
	b, err := s.inspector.installEventText(townTextSource.at())
	return b, true, err
}

func talkPart(source []byte, section string) []byte {
	if section == "" {
		return source
	}
	return []byte(installText(nil, heldSectionSource.holding(source), TextCode{}).section(section))
}

func talkGreeting(lang, body string) bool {
	return body == strings.TrimSpace(words.For(lang).Text("editor.towns.talk.default"))
}

func putTalkPart(d *editorModDocument, rel, section string, src, part []byte) error {
	if section != "" {
		full, err := withTextSection(string(src), section, string(part))
		if err != nil {
			return err
		}
		part = []byte(full)
	}
	d.Files[rel] = part
	return nil
}

func talkBodyAllowed(value string, section bool) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= 1000 && (!section || !strings.ContainsAny(value, "#\x00"))
}

func (s *mapInspectionEdits) writeTalk(d *editorModDocument, lang string, r town.OfferRow, value string) error {
	path, section, ok := s.talkAddress(r)
	refused := wordErr("editor.towns.err.talk")
	bad := func(_, value string) error {
		if !ok || !talkBodyAllowed(value, section != "") {
			return refused
		}
		return nil
	}
	store := func(lang, value string) error {
		src, available, err := s.talkSource(d, lang, path, section)
		if err != nil {
			return err
		}
		if !available {
			return refused
		}
		part := mod.EditTalkText(talkPart(src, section), offerFace(r), value)
		rel, _ := talkFile(d, lang, path)
		return putTalkPart(d, rel, section, src, part)
	}
	return langText{gone: refused, bad: bad, store: store}.set(lang, value)
}

// talkFile is the project's file of the talk text at path in language lang,
// under the spelling the project holds it by; rel is its path when it holds
// none.
func talkFile(d *editorModDocument, lang, path string) (rel string, held bool) {
	rel = mod.FilesDir + "/" + lang + "/" + path
	for name, b := range d.Files {
		if b != nil && namefold.ModTree(name) == namefold.ModTree(rel) {
			return name, true
		}
	}
	return rel, false
}

func townsOfferName(k town.OfferKey) string { return offerRowOf(k.Table).Name(k) }

// townsListed are the towns the Towns page lists: the game's and the mod's,
// then any town only an offer names.
func (s *mapInspectionEdits) townsListed(book *townBook, d *editorModDocument, shown, off []town.OfferRow) []int {
	ids := townIDs(book, d)
	for _, r := range append(slices.Clone(shown), off...) {
		if !slices.Contains(ids, r.Town) {
			ids = append(ids, r.Town)
		}
	}
	return ids
}

// headingLine is a heading across a town's view.
func (s *mapInspectionEdits) headingLine(key, text string) ui.InspectionField {
	return ui.InspectionField{Key: key, ReadOnly: true, Text: true, TextValue: text, Lines: []ui.InspectionLine{{Text: text, Role: "heading"}}}
}

// offerCells are offer r as a row of its town's table: its chapter, its
// character, what it gives and when it sounds, no town named. An offer left
// to the game's default town and an offer the mod switched off say so in the
// last cell.
func (s *mapInspectionEdits) offerCells(book *townBook, d *editorModDocument, r town.OfferRow, off bool) []string {
	x := s.inspector
	cells := offerRowOf(book.offerTable()).Cells(s, d, book, r, off)
	if off {
		cells[len(cells)-1] = fmt.Sprintf(x.word("editor.towns.offer.isoff"), cells[len(cells)-1])
	}
	return cells
}

// offerTitle is the heading of offer r's own view.
func (s *mapInspectionEdits) offerTitle(book *townBook, r town.OfferRow) string {
	who := strings.TrimSuffix(s.characterLabel(r.NPC), fmt.Sprintf(" (%d)", r.NPC))
	return offerRowOf(book.offerTable()).Title(s, who, r)
}

// showOfferSpeaker is the choice of a talk row's speaker: the row's NPC
// record, then each speaker record of the mod, in the picture strip of the
// figures the tavern draws.
func showOfferSpeaker(at *offerAt) shown {
	x := at.x
	out := at.choice(int64(at.r.Speaker), x.wordChoice(0, "editor.towns.offer.speaker.none"))
	f := &out[0]
	f.Strip, f.Icons = true, map[int64]*image.RGBA{}
	sheets := tavernSheets(ROM1TownDescription())
	pics := map[string]*image.RGBA{}
	for _, sp := range once(&at.fieldAt, "speakers", at.s.modSpeakerRecords) {
		f.Choices = append(f.Choices, x.textChoice(int64(sp.ID), speakerName(sp)))
		fig, ok := mod.ParseTavernFigure(sp.Figure)
		if !ok || !slices.Contains(sheets, fig) {
			continue
		}
		pic, tried := pics[fig.String()]
		if !tried {
			pic = x.tavernPicture(fig)
			pics[fig.String()] = pic
		}
		if pic != nil {
			f.Icons[int64(sp.ID)] = pic
		}
	}
	return at.holds(out, func() string { return fmt.Sprintf(x.word("editor.towns.offer.speaker.missing"), at.r.Speaker) })
}

// holds is the choice f with its value among its choices, by the text of
// missing when it is not one of them.
func (at *fieldAt) holds(f shown, missing func() string) shown {
	if !slices.ContainsFunc(f[0].Choices, func(c ui.InspectionChoice) bool { return c.Value == f[0].Value }) {
		f[0].Choices = append(f[0].Choices, at.x.textChoice(f[0].Value, missing()))
	}
	return f
}

// questMission is the place in d of the campaign mission that tavern row r
// offers: the one the row's MissionKey names, else the one of its number;
// -1 for none.
func questMission(d *editorModDocument, r town.OfferRow) int {
	return slices.IndexFunc(d.Missions, func(m mod.Mission) bool {
		return !m.Off && m.Campaign() && (r.MissionKey != "" && m.Key == r.MissionKey || r.MissionKey == "" && r.Topic > 0 && m.Number == r.Topic)
	})
}

// questPayment is the gold a tavern row's quest pays: its campaign mission
// row's Payment, 0 for a row that names none of the mod.
func (s *mapInspectionEdits) questPayment(d *editorModDocument, r town.OfferRow) int {
	if i := questMission(d, r); i >= 0 && d.Missions[i].Payment != nil {
		return *d.Missions[i].Payment
	}
	return 0
}

// modSpeakerRecords are the open mod's speaker records that are not off, as
// the Speakers page holds them.
func (s *mapInspectionEdits) modSpeakerRecords() []mod.Speaker {
	held, err := s.heldRows(s.workspace.Project, nil, mod.SpeakersFile)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(held.Speakers.Speakers, func(r mod.Speaker) bool { return r.Off })
}

// offerTowns is the one town choice of every offer table, over the game's
// towns and the mod's own, and the value of row r. A table whose rows may name
// no town (Quest) leads with the entry for that row, which stands in its
// default town (mod.TavernTownDefault).
func (s *mapInspectionEdits) offerTowns(table town.OfferTable, r town.OfferRow) (int64, []ui.InspectionChoice) {
	x := s.inspector
	book, d := s.townsBook(), s.workspace.Project
	value := int64(r.Town)
	var choices []ui.InspectionChoice
	if book != nil {
		nameOf := s.townNamer(d)
		if offerRowOf(table).Quest {
			_, dflt, _, _ := townValues(book, d, mod.TavernTownDefault)
			choices = append(choices, x.textChoice(0, fmt.Sprintf(x.word("editor.towns.offer.town.default"), nameOf(dflt))))
		}
		for _, id := range townIDs(book, d) {
			_, entry, _, _ := townValues(book, d, id)
			choices = append(choices, x.textChoice(int64(id), fmt.Sprintf("%s (%d)", nameOf(entry), id)))
		}
	}
	if offerRowOf(table).Quest && offerTownDefault(d, table, r) {
		value = 0
	}
	if !slices.ContainsFunc(choices, func(c ui.InspectionChoice) bool { return c.Value == value }) {
		choices = append(choices, x.textChoice(value, strconv.Itoa(r.Town)))
	}
	return value, choices
}

// offerTownRow is the town of the rows when tells (nil: all).
func offerTownRow(when func(o *townOffer) bool) fieldRow[townOffer] {
	return fieldRow[townOffer]{key: "town", word: "editor.towns.offer.town", when: when, show: func(at *offerAt) shown {
		value, choices := at.s.offerTowns(at.r.k.Table, at.r.OfferRow)
		return at.choice(value, choices...)
	}, set: func(at *offerAt) error {
		if offerIsQuest(at.r) && (at.value == "" || at.value == "0") {
			at.r.Town = mod.TavernTownDefault
			return nil
		}
		return offerNumber("town", func(o *townOffer, n int) { o.Town = n })(at)
	}}
}

// offerTownDefault reports that the row r names no town in the draft d and
// stands in the default town.
func offerTownDefault(d *editorModDocument, table town.OfferTable, r town.OfferRow) bool {
	k := table.Key(r)
	i := slices.IndexFunc(d.Towns, func(o mod.OfferRecord) bool { return o.Key() == k })
	return i >= 0 && d.Towns[i].TownDefault && r.Town == mod.TavernTownDefault
}

// conditionKindChoices are the kinds of a when condition by word, valued
// from 1 in mod.ConditionKinds' order.
func (s *mapInspectionEdits) conditionKindChoices() []ui.InspectionChoice {
	var out []ui.InspectionChoice
	for i, k := range mod.ConditionKinds() {
		out = append(out, s.inspector.wordChoice(int64(i+1), "editor.towns.when.kind."+k))
	}
	return out
}

// companionPlaces are the places a companion condition looks in, by the
// value of its field.
var companionPlaces = []string{town.CompanionInParty, town.CompanionMet}

type conditionAt = recordAt[town.OfferCondition]

// offerConditions are the conditions of a row's when list, by their number
// from 1.
var offerConditions = &recordKind[town.OfferCondition]{pageKind: pageKind{name: "when"}, words: "editor.towns.when.", gone: townsGone,
	rows: slices.Concat([]fieldRow[town.OfferCondition]{
		{key: "kind", show: func(at *conditionAt) shown {
			f := at.choice(int64(mod.ConditionKind(*at.r)+1), at.s.conditionKindChoices()...)
			f[0].Label = fmt.Sprintf(at.label(), at.i+1)
			return f
		}, set: func(at *conditionAt) error {
			if at.value == strconv.Itoa(mod.ConditionKind(*at.r)+1) {
				return nil
			}
			c, err := at.s.newCondition(at.k.w, at.owner.(*townOffer).OfferRow, at.value)
			if err == nil {
				*at.r = c
			}
			return err
		}},
		conditionMission("won", 0, func(c *town.OfferCondition) *int { return &c.Won }, func(main, all []int) []int { return all }),
	}, offerGlobalRows(conditionOf(1), false, func(c *town.OfferCondition) town.OfferGlobal { return c.Global }, func(at *conditionAt, g town.OfferGlobal) error {
		if !g.Set() {
			return wordErr("editor.handout.global.err")
		}
		at.r.Global = g
		return nil
	}), []fieldRow[town.OfferCondition]{
		conditionMission("chapter", 2, func(c *town.OfferCondition) *int { return &c.Chapter }, func(main, all []int) []int { return main }),
		conditionChoice("cmp", 2, scriptprofile.MaxCompare+1, func(at *conditionAt) shown { return at.choice(int64(at.r.Cmp), at.s.cmpChoices()...) },
			func(c *town.OfferCondition, n int) { c.Cmp = int32(n) }),
		{key: "companion", when: conditionOf(3), show: func(at *conditionAt) shown {
			choices, value := at.s.catalogChoices(at.r.Companion)
			return at.choice(value, choices...)
		}, set: func(at *conditionAt) error {
			if at.value == "" {
				return wordErr("editor.towns.when.err.companion")
			}
			key, err := at.s.catalogKey(at.value, false, func(string) bool { return false })
			if err == nil {
				at.r.Companion = key
			}
			return err
		}},
		conditionChoice("in", 3, len(companionPlaces), func(at *conditionAt) shown {
			return at.choice(int64(slices.Index(companionPlaces, at.r.In)), at.x.wordChoices("editor.towns.when.in.party", "editor.towns.when.in.met")...)
		}, func(c *town.OfferCondition, n int) { c.In = companionPlaces[n] }),
		conditionChoice("hero", 4, len(town.HeroWords), func(at *conditionAt) shown {
			f := at.choice(int64(slices.Index(town.HeroWords, at.r.Hero)))
			for i, w := range town.HeroWords {
				f[0].Choices = append(f[0].Choices, at.x.wordChoice(int64(i), "editor.towns.when.hero."+w))
			}
			return f
		}, func(c *town.OfferCondition, n int) { c.Hero = town.HeroWords[n] }),
		{key: "remove", show: func(at *conditionAt) shown {
			f := at.action()
			f[0].Label = fmt.Sprintf(at.label(), at.i+1)
			return f
		}, set: removeRecord[town.OfferCondition]},
	})}

// conditionOf tells the conditions of kind kind, by its place in
// mod.ConditionKinds.
func conditionOf(kind int) func(c *town.OfferCondition) bool {
	return func(c *town.OfferCondition) bool { return mod.ConditionKind(*c) == kind }
}

// conditionMission is a mission a condition of kind names at of, among those
// list gives of the campaign's.
func conditionMission(key string, kind int, of func(c *town.OfferCondition) *int, list func(main, all []int) []int) fieldRow[town.OfferCondition] {
	return fieldRow[town.OfferCondition]{key: key, when: conditionOf(kind), show: func(at *conditionAt) shown {
		f := at.choice(int64(*of(at.r)))
		for _, m := range list(at.s.campaignMissions(at.project)) {
			f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(m), at.s.missionLabel(at.project, m)))
		}
		return at.holds(f, func() string { return at.s.missionLabel(at.project, *of(at.r)) })
	}, set: func(at *conditionAt) error {
		n, err := at.s.number(key, at.value)
		switch {
		case err != nil:
			return err
		case n < 1:
			return wordErr("editor.towns.when.err.value", at.value)
		}
		*of(at.r) = n
		return nil
	}}
}

// conditionChoice is one of count choices of a condition of kind.
func conditionChoice(key string, kind, count int, show func(at *conditionAt) shown, set func(c *town.OfferCondition, n int)) fieldRow[town.OfferCondition] {
	return fieldRow[town.OfferCondition]{key: key, when: conditionOf(kind), show: show, set: func(at *conditionAt) error {
		n, err := at.whole(0, count-1, wordErr("editor.towns.when.err.value", at.value))
		if err == nil {
			set(at.r, n)
		}
		return err
	}}
}

// newCondition is a condition of the kind kind names, by its word or its
// choice from 1 (conditionKindChoices), for row r in the draft w:
// the first mission of the campaign won, the first global the mod declares
// at 0, r's chapter reached, the catalog's character of r's NPC (else its
// first) in the party, or the first hero word.
func (s *mapInspectionEdits) newCondition(w *editorWorkspaceState, r town.OfferRow, kind string) (town.OfferCondition, error) {
	x := s.inspector
	kinds := mod.ConditionKinds()
	k := slices.Index(kinds, kind)
	if n, err := strconv.Atoi(kind); err == nil {
		k = n - 1
	}
	var c town.OfferCondition
	switch k {
	case 0:
		_, all := s.campaignMissions(w.Project)
		i := slices.IndexFunc(all, func(m int) bool { return m != r.Topic })
		if i < 0 {
			return c, wordErr("editor.towns.when.err.nomission")
		}
		c.Won = all[i]
	case 1:
		declared := x.modGlobalList(w)
		if len(declared) == 0 || x.mod == nil {
			return c, wordErr("editor.towns.when.err.noglobal")
		}
		c.Global = town.OfferGlobal{Mod: x.mod.id, ID: declared[0].ID}
	case 2:
		c.Chapter = max(r.Chapter(), 1)
	case 3:
		cs := s.modCharacters()
		if len(cs) == 0 {
			return c, wordErr("editor.towns.when.err.nocharacter")
		}
		i := max(slices.IndexFunc(cs, func(ch mod.Character) bool { return int(ch.NPC) == r.NPC }), 0)
		c.Companion, c.In = cs[i].Key, town.CompanionInParty
	case 4:
		c.Hero = town.HeroWords[0]
	default:
		return c, wordErr("editor.towns.when.err.kind", kind)
	}
	return c, nil
}

// townsRows is the Towns page: the towns, and the offers of the game's one
// offer table among their town's rows. A step writes the project's own towns
// and leaves a draft the game's check passes.
var townsRows = pageRows{files: heldFiles(), arrange: townsArranged,
	after: func(k kindFiles, _ *mod.Data) error {
		_, err := k.s.missionDraft(k.w)
		// A refusal of the town layer in the page's own words reads so here.
		if r := (*words.Refusal)(nil); errors.As(err, &r) && strings.HasPrefix(r.ID, "editor.towns.err.") {
			return wordCause(err, r.ID, r.Args...)
		}
		return err
	},
	records: []pageRecords{&recordKind[mod.Data]{words: "editor.towns.", gone: townsGone, find: pageData, rows: []fieldRow[mod.Data]{
		{key: "add", word: "offer.add", show: showAddOffer, set: func(at *pageAt) error {
			if at.value == "0" || at.value == "" {
				return nil
			}
			npc, err := strconv.Atoi(at.value)
			if err != nil || npc <= 0 {
				return at.gone
			}
			return at.s.addOffer(at.k.w, npc, 0)
		}},
		{key: "addtown", show: func(at *pageAt) shown {
			return at.only(at.s.townsBook() != nil, func() shown { return at.typed("") })
		}, set: addTown},
	}}, townRecords}}

func init() {
	for _, r := range offerTableRows {
		if r.Hires {
			townsRows.records = append(townsRows.records, hireList, hireRecords(r))
			continue
		}
		townsRows.records = append(townsRows.records, townOfferRecords(r))
		townsRows.kinds = append(townsRows.kinds, offerConditionKind(r.Prefix, r.Table))
	}
}

func townsGone(string) error { return wordErr("editor.towns.err.gone") }

// work is the workspace the field's step changes, or the page's.
func (at *fieldAt) work() *editorWorkspaceState {
	if at.k.w != nil {
		return at.k.w
	}
	return at.s.workspace
}

// offers are the offers the page lists; err is why there are none.
func (at *fieldAt) offers() (townOffers, error) {
	type read struct {
		townOffers
		err error
	}
	r := once(at, "offers", func() read {
		o, err := at.s.townOffers(at.work())
		return read{o, err}
	})
	return r.townOffers, r.err
}

// showAddOffer is the field that adds the offer of a chosen character, which
// the window leaves out: its Add talk button chooses the character after.
func showAddOffer(at *pageAt) shown {
	book := at.s.townsBook()
	if book == nil {
		return nil
	}
	characters := at.s.characterChoices(0)
	f := at.choice(0, append([]ui.InspectionChoice{at.x.wordChoice(0, "editor.towns.offer.add")}, characters...)...)
	if offerRowOf(book.offerTable()).Topics && len(characters) == 0 {
		f = at.typed("")
		f[0].Meaning = at.x.word("editor.handout.npc")
	}
	f[0].Detail = "add"
	return f
}

// townsArranged puts each town's offers among its rows: the town's fields, the
// offers switched off, the button that adds one, then the others.
func townsArranged(page *fieldAt, out shown) shown {
	if page.s.townsBook() == nil {
		return nil
	}
	offers, err := page.offers()
	table := page.s.townsBook().offerTable()
	towns, off := map[string]int{"": 0}, map[string]bool{}
	for _, r := range offers.off {
		off[townsOfferName(table.Key(r))] = true
	}
	for _, f := range out {
		if _, seen := towns[f.Group]; !seen {
			towns[f.Group] = len(towns)
		}
	}
	place := func(f ui.InspectionField) int {
		switch at := towns[f.Group] * 4; {
		case off[f.Detail]:
			return at + 1
		case strings.HasSuffix(f.Key, ".addoffer"):
			return at + 2
		case f.Detail != "" && f.Group != "":
			return at + 3
		default:
			return at
		}
	}
	slices.SortStableFunc(out, func(a, b ui.InspectionField) int { return place(a) - place(b) })
	if err != nil {
		out = append(out, page.x.pageLine(ui.NoteWarning, "error", "", err.Error()))
	}
	return out
}

// townRow is a town on the Towns page: as the game has it, as the draft makes
// it, the mod's record of it, new while the mod has none, at place i (-1:
// none), whether the game has the town, and whether its catalog takes a mod's
// layer, true for the first game only.
type townRow struct {
	id          int
	base, now   town.Entry
	rec         mod.TownRecord
	i           int
	game, layer bool
}

// held reports that the town is in the game or the mod's file.
func (r *townRow) held() bool { return r.game || r.i >= 0 }

// bank reports that the town is a town of the second game.
func (r *townRow) bank() bool { return !r.layer && r.held() }

type townAt = recordAt[townRow]

// states gives or takes the record's statement of the key name.
func (r *townRow) states(name string, differs bool) {
	at := slices.IndexFunc(r.rec.Fields, func(f mod.PatchField) bool { return f.Name == name })
	switch {
	case differs && at < 0:
		r.rec.Fields = append(r.rec.Fields, mod.PatchField{Name: name})
	case !differs && at >= 0:
		r.rec.Fields = slices.Delete(r.rec.Fields, at, at+1)
	}
}

// put writes the town's record into the project d; one that states nothing
// leaves it.
func (r *townRow) put(d *editorModDocument) error {
	if !r.rec.Off {
		r.states(mod.OffField, false)
	}
	r.rec.Entry.ID = r.id
	switch {
	case len(r.rec.Fields) == 0 && r.i >= 0:
		d.TownRecords = slices.Delete(d.TownRecords, r.i, r.i+1)
	case len(r.rec.Fields) == 0:
	case r.i >= 0:
		d.TownRecords[r.i] = r.rec
	default:
		d.TownRecords = append(d.TownRecords, r.rec)
	}
	return nil
}

// townRecords are the towns: the game's and the mod's, then any town only an
// offer names, which shows its row alone where the catalog takes no layer.
var townRecords = &recordKind[townRow]{words: "editor.towns.", gone: townsGone, pageKind: pageKind{name: "town", ids: func(s *mapInspectionEdits, _ mod.Data) []string {
	book := s.townsBook()
	if book == nil || s.workspace.Project == nil {
		return nil
	}
	return numberKeys(townIDs(book, s.workspace.Project))
}},
	shows: func(at *fieldAt) []string {
		book := at.s.townsBook()
		if book == nil {
			return nil
		}
		offers, _ := at.offers()
		return numberKeys(at.s.townsListed(book, at.project, offers.shown, offers.off))
	},
	find: func(at *fieldAt) *townRow {
		id, err := strconv.Atoi(at.id)
		book := at.s.townsBook()
		if err != nil || book == nil || at.project == nil {
			return nil
		}
		base, now, rec, game := townValues(book, at.project, id)
		r := &townRow{id: id, base: base, now: now, game: game, layer: townCatalogTakesLayer(book.catalog),
			i: slices.IndexFunc(at.project.TownRecords, func(r mod.TownRecord) bool { return r.Entry.ID == id })}
		if rec != nil {
			r.rec = *rec
		} else {
			r.rec = mod.TownRecord{Source: mod.Source{Mod: at.work().Package.ID, File: mod.TownsFile}, Entry: town.Entry{ID: id}}
		}
		return r
	},
	head: func(at *townAt) string { return at.townLabel(at.r.id) },
	own:  ownTown,
	rows: townFieldRows()}

func numberKeys(ids []int) []string {
	return rowKeys(ids, func(id int) string { return strconv.Itoa(id) })
}

// townTexts are the texts the mod's strings files hold, by language.
func (at *fieldAt) townTexts() map[string]mod.Strings {
	return once(at, "texts", func() map[string]mod.Strings {
		held, _ := at.s.heldRows(at.project, nil, textFiles()...)
		return held.Strings
	})
}

// townLabel is the row of town id in the list: its number and name, marked
// while the mod changes or switches it off.
func (at *fieldAt) townLabel(id int) string {
	x := at.x
	book := at.s.townsBook()
	_, now, rec, _ := townValues(book, at.project, id)
	if now.NameKey != "" {
		now.Name = cmp.Or(at.townTexts()[x.editorTextLanguage()][now.NameKey], now.Name)
	}
	label := x.townShown(now)
	if now.Name != "" {
		label = fmt.Sprintf(x.word("editor.towns.group"), now.ID, now.Name)
	}
	switch {
	case rec != nil && rec.Off:
		key := "editor.towns.isclosed"
		if townCatalogTakesLayer(book.catalog) {
			key = "editor.towns.isoff"
		}
		label = fmt.Sprintf(x.word(key), label)
	case rec != nil:
		label = fmt.Sprintf(x.word("editor.towns.changed"), label)
	}
	return label
}

// townFieldRows are a town's fields in both games, as each game has them, and
// its table of talks.
func townFieldRows() []fieldRow[townRow] {
	layer := func(r *townRow) bool { return r.layer }
	heading := func(at *townAt) shown { return shown{at.s.headingLine(at.key, at.label())} }
	closeTown := func(at *townAt) error {
		if m, ok := at.s.townNeededBy(at.k.w, at.s.townsBook(), at.r.id); ok {
			return at.s.neededError(at.x.word("editor.towns.err.townneeded"), m)
		}
		at.r.rec.Off, at.r.rec.Entry, at.r.rec.Fields = true, town.Entry{ID: at.r.id}, []mod.PatchField{{Name: mod.OffField}}
		return at.r.put(at.project)
	}
	openShow := func(at *townAt) shown { return at.only(at.r.rec.Off, at.action) }
	openTown := func(at *townAt) error {
		d := at.project
		if !at.r.rec.Off {
			return nil
		}
		// The table the file held keeps every key its writer wrote; only a
		// record the file did not hold leaves.
		if j := slices.IndexFunc(d.TownRecordsOriginal, func(r mod.TownRecord) bool { return r.Entry.ID == at.r.id && !r.Off }); j >= 0 {
			d.TownRecords[at.r.i] = cloneTownRecords(d.TownRecordsOriginal[j : j+1])[0]
		} else {
			d.TownRecords = slices.Delete(d.TownRecords, at.r.i, at.r.i+1)
		}
		return nil
	}
	part := []fieldRow[townRow]{
		{key: "game", show: func(at *townAt) shown {
			return at.only(at.r.i >= 0 && at.r.game, func() shown {
				return at.line(ui.NoteInfo, fmt.Sprintf(at.label(), at.x.townShown(at.r.base), at.s.opensLabel(at.project, at.r.base.OpensAfter)))
			})
		}},
		{key: "key", show: func(at *townAt) shown {
			if at.r.game {
				return at.line(ui.NoteInfo, at.label()+" "+at.r.now.Key)
			}
			return at.typed(at.r.now.Key)
		}, set: func(at *townAt) error {
			if at.r.game || at.value != "" && (!mod.ValidTownKey(at.value) || shippedTownKey(at.value) ||
				slices.ContainsFunc(at.project.TownRecords, func(r mod.TownRecord) bool { return r.Entry.ID != at.r.id && r.Entry.Key == at.value })) {
				return wordErr("editor.towns.err.key")
			}
			at.r.rec.Entry.Key = at.value
			at.r.states("key", at.value != "")
			return at.r.put(at.project)
		}},
		townText("name", "name-key", 40, func(e *town.Entry) (key, plain *string) { return &e.NameKey, &e.Name }),
		{key: "name", set: func(at *townAt) error {
			if utf8.RuneCountInString(at.value) > 40 || !utf8.ValidString(at.value) {
				return wordErr("editor.towns.err.name")
			}
			at.r.rec.Entry.Name = at.value
			at.r.states("name", at.value != "" && at.value != at.r.base.Name)
			return at.r.put(at.project)
		}},
		townText("brief", "brief-key", maxTownBrief, func(e *town.Entry) (key, plain *string) { return &e.BriefKey, &e.Brief }),
		{key: "picture", show: func(at *townAt) shown { return at.typed(at.r.now.Picture, "png") }, set: func(*townAt) error { return nil }, file: func(at *townAt) (pageImport, error) {
			rel, data, err := at.s.modAssetDraft("towns", at.value, modAssetName(at.value), noSlot)
			return at.brings([]modDraftFile{{rel, data}}, false, func(at *townAt, rels []string) error {
				at.r.rec.Entry.Picture = rels[0]
				at.r.states("picture", rels[0] != at.r.base.Picture)
				return at.r.put(at.project)
			}), err
		}},
		{key: "description", show: func(at *townAt) shown {
			return at.typed(at.r.now.Description)
		}, set: func(at *townAt) error {
			at.r.rec.Entry.Description = at.value
			at.r.states("description", at.value != "" && at.value != at.r.base.Description)
			return at.r.put(at.project)
		}},
		{key: "opens", show: func(at *townAt) shown {
			f := at.choice(int64(at.r.now.OpensAfter), at.x.wordChoice(0, "editor.towns.opens.start"))
			f[0].Choices = append(f[0].Choices, at.missionChoices()...)
			return at.holds(f, func() string { return at.s.opensLabel(at.project, at.r.now.OpensAfter) })
		}, set: func(at *townAt) error {
			n, err := at.whole(0, math.MaxInt, at.gone)
			if err != nil {
				return err
			}
			at.r.rec.Entry.OpensAfter = n
			at.r.states("opens-after", n != at.r.base.OpensAfter)
			return at.r.put(at.project)
		}},
		{key: "closes", show: func(at *townAt) shown {
			f := at.choice(int64(at.r.now.ClosesAfter), at.x.wordChoice(0, "editor.towns.closes.never"))
			f[0].Choices = append(f[0].Choices, at.missionChoices()...)
			return at.holds(f, func() string { return at.s.missionLabel(at.project, at.r.now.ClosesAfter) })
		}, set: func(at *townAt) error {
			n, err := at.whole(0, math.MaxInt, at.gone)
			if err != nil {
				return err
			}
			at.r.rec.Entry.ClosesAfter = n
			at.r.states("closes-after", n != at.r.base.ClosesAfter)
			return at.r.put(at.project)
		}},
		{key: "stock", show: func(at *townAt) shown {
			f := at.choice(int64(at.r.now.StockTown()), at.x.wordChoice(0, "editor.towns.stock.none"))
			for _, e := range at.s.townsBook().catalog.Towns {
				f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(e.ID), at.x.townShown(e)))
			}
			return f
		}, set: func(at *townAt) error {
			towns := at.s.townsBook().catalog.Towns
			n, err := at.whole(0, towns[len(towns)-1].ID, at.gone)
			if err != nil {
				return err
			}
			at.r.rec.Entry.Stock = &n
			at.r.states("stock", true)
			return at.r.put(at.project)
		}},
		townPoint("x", func(p *image.Point) *int { return &p.X }), townPoint("y", func(p *image.Point) *int { return &p.Y }),
		{key: "kept", show: func(at *townAt) shown {
			var kept []string
			for _, f := range at.r.rec.Fields {
				if !slices.Contains([]string{"key", "name", "name-key", "brief", "brief-key", "picture", "opens-after", "map-point", mod.OffField}, f.Name) {
					kept = append(kept, f.Name)
				}
			}
			return at.x.keptLines(at.prefix, kept...)
		}},
		{key: "off", word: "switchoff", show: (*townAt).action, set: closeTown},
		{key: "close", word: "close", show: (*townAt).action, set: closeTown},
	}
	for i := range part {
		if show := part[i].show; show != nil {
			part[i].show = func(at *townAt) shown { return at.only(!at.r.rec.Off, func() shown { return show(at) }) }
		}
	}
	part = slices.Concat([]fieldRow[townRow]{
		{key: "part", word: "part.town", show: heading},
		{key: "on", word: "switchon", show: openShow, set: openTown},
		{key: "open", word: "open", show: openShow, set: openTown},
	}, part, []fieldRow[townRow]{{key: "reset", show: func(at *townAt) shown { return at.only(at.r.i >= 0, at.action) }, set: func(at *townAt) error {
		if at.r.i >= 0 {
			at.project.TownRecords = slices.Delete(at.project.TownRecords, at.r.i, at.r.i+1)
		}
		return nil
	}}})
	for i := range part {
		part[i].when = layer
		switch part[i].key {
		case "key", "name", "name.", "brief.", "picture", "x", "y", "reset", "part":
			part[i].when = func(r *townRow) bool { return r.layer || r.held() }
		case "description":
			part[i].when = func(r *townRow) bool { return r.bank() }
		case "opens":
			part[i].when = func(r *townRow) bool { return r.layer || r.bank() && !r.game }
		case "closes", "open":
			part[i].when = func(r *townRow) bool { return r.bank() && r.id != chapterTown }
		case "close":
			part[i].when = func(r *townRow) bool { return r.bank() && r.id != chapterTown && r.game }
		case "stock":
			part[i].when = func(r *townRow) bool { return r.bank() && !r.game }
		}
		if set := part[i].set; set != nil {
			part[i].set = func(at *townAt) error {
				// A town only an offer names has no field to set.
				if !at.r.game && at.r.i < 0 {
					return at.gone
				}
				return set(at)
			}
		}
		if file := part[i].file; file != nil {
			part[i].file = func(at *townAt) (pageImport, error) {
				if !at.r.game && at.r.i < 0 {
					return pageImport{}, at.gone
				}
				return file(at)
			}
		}
	}
	return append(part,
		fieldRow[townRow]{key: "talks", word: "part.talks", show: heading},
		fieldRow[townRow]{key: "talkshelp", word: "talks.help", show: func(at *townAt) shown { return at.line(ui.NoteHint, at.label()) }},
		fieldRow[townRow]{key: "talkstable", show: showTownTalks},
		fieldRow[townRow]{key: "addoffer", word: "offer.add", show: func(at *townAt) shown {
			f := at.action()
			f[0].Inline = true
			return f
		}, set: func(at *townAt) error { return at.s.addTownOffer(at.k.w, at.r.id) }})
}

// missionChoices are the missions of the game and the mod by name.
func (at *fieldAt) missionChoices() []ui.InspectionChoice {
	return once(at, "missions", func() []ui.InspectionChoice {
		var out []ui.InspectionChoice
		_, all := at.s.campaignMissions(at.project)
		for _, n := range all {
			out = append(out, at.x.textChoice(int64(n), at.s.missionLabel(at.project, n)))
		}
		return out
	})
}

// townText is a town's name or description text, one mod text key, stated as
// stated, that holds the text of every language, each of at most limit
// characters; of are the key and the plain text it stands for.
func townText(what, stated string, limit int, of func(e *town.Entry) (key, plain *string)) fieldRow[townRow] {
	return fieldRow[townRow]{key: what + ".", show: func(at *townAt) shown {
		key, plain := of(&at.r.now)
		return at.langs(func(l string) string {
			if *key != "" {
				return at.townTexts()[l][*key]
			}
			return *plain
		})
	}, set: func(at *townAt) error {
		d, id := at.project, at.r.id
		key, plain := of(&at.r.rec.Entry)
		store := func(lang, v string) error {
			return at.k.editRows(nil, textFiles(), func(t *mod.Data) error {
				return keyText{sets: t.Strings, key: key, base: "town." + at.id + "." + what,
					shared: func(k string) bool {
						return slices.ContainsFunc(d.TownRecords, func(r mod.TownRecord) bool {
							other, _ := of(&r.Entry)
							return r.Entry.ID != id && *other == k
						}) || at.s.keyCitedElsewhere(d, k, mod.TownsFile)
					},
					seed: func(string) string { return *plain },
					emptied: func(k string) {
						for _, l := range textLanguages() {
							delete(t.Strings[l], k)
						}
						*key = ""
					}}.set(lang, v)
			})
		}
		err := langText{gone: at.gone, store: store, bad: func(_, v string) error {
			if utf8.RuneCountInString(v) > limit || !utf8.ValidString(v) {
				return wordErr("editor.towns.err." + what)
			}
			return nil
		}}.set(at.rest, at.value)
		if err != nil {
			return err
		}
		base, _ := of(&at.r.base)
		at.r.states(stated, *key != "" && *key != *base)
		return at.r.put(d)
	}}
}

// townPoint is a side of the town's point on the world map.
func townPoint(key string, of func(p *image.Point) *int) fieldRow[townRow] {
	return fieldRow[townRow]{key: key, word: "map" + key, help: "map.hint", show: func(at *townAt) shown {
		if p, _, ok := at.r.now.MapPoint.Stated(); ok {
			return withBounds(at.number(int64(*of(&p))), 0, math.MaxInt)
		}
		return withBounds(at.typed(""), 0, math.MaxInt)
	}, set: func(at *townAt) error {
		if at.value == "" {
			// One emptied number never takes the point the record states
			// away: it stays as written, and the page says why.
			if _, _, stated := at.r.rec.Entry.MapPoint.Stated(); stated && at.r.i >= 0 {
				return wordErr("editor.towns.err.halfpoint")
			}
			return nil
		}
		n, err := at.whole(0, math.MaxInt, wordErr("editor.towns.err.point"))
		if err != nil {
			return err
		}
		p, _, _ := at.r.now.MapPoint.Stated()
		*of(&p) = n
		at.r.rec.Entry.MapPoint = at.r.now.MapPoint.MovedTo(p, typedPointSize)
		at.r.states("map-point", true)
		return at.r.put(at.project)
	}}
}

// showTownTalks is a town's talks table as one read-only field, a press on
// whose row opens the offer's view. Its lines read as one row each, for a host
// that shows no table.
func showTownTalks(at *townAt) shown {
	book := at.s.townsBook()
	offers, _ := at.offers()
	table := offerRowOf(book.offerTable())
	f := ui.InspectionField{Key: at.key, ReadOnly: true, Text: true, Table: &ui.InspectionTable{Shares: table.Shares}}
	for _, h := range table.Heads {
		f.Table.Heads = append(f.Table.Heads, at.x.word(h))
	}
	for i, r := range append(slices.Clone(offers.shown), offers.off...) {
		if r.Town != at.r.id {
			continue
		}
		cells := at.s.offerCells(book, at.project, r, i >= len(offers.shown))
		f.Table.Rows = append(f.Table.Rows, ui.InspectionTableRow{Cells: cells, Key: ui.ModDetailKey + townsOfferName(book.offerTable().Key(r))})
		f.Lines = append(f.Lines, ui.InspectionLine{Text: strings.Join(cells, ", ")})
	}
	return at.only(len(f.Lines) > 0, func() shown { return shown{f} })
}

// townOfferRecords are the offers of the table row t on the Towns page, under
// the kind of row t.Of: an offer's fields are the offer's view (Detail).
func townOfferRecords(t offerTableRow) *recordKind[townOffer] {
	ids := func(o townOffers) []string {
		var ids []string
		for _, r := range append(slices.Clone(o.off), o.shown...) {
			_, id, _ := strings.Cut(strings.TrimSuffix(t.Name(t.Table.Key(r)), "."), ".")
			ids = append(ids, id)
		}
		return ids
	}
	serves := func(s *mapInspectionEdits) bool { b := s.townsBook(); return b != nil && b.offerTable() == t.Table }
	return &recordKind[townOffer]{words: "editor.towns.", gone: townsGone, pageKind: pageKind{name: t.Prefix, of: t.Of, parts: t.Parts, remove: "drop", ids: func(s *mapInspectionEdits, _ mod.Data) []string {
		if !serves(s) || s.workspace.Project == nil {
			return nil
		}
		o, _ := s.townOffers(s.workspace)
		return ids(o)
	}},
		shows: func(at *fieldAt) []string {
			if !serves(at.s) {
				return nil
			}
			o, _ := at.offers()
			return ids(o)
		},
		find: func(at *fieldAt) *townOffer {
			k := town.OfferKey{Table: t.Table}
			if !serves(at.s) || !offerID(t, &k, at.id) {
				return nil
			}
			offers, err := at.offers()
			if err != nil {
				at.gone = err
				return nil
			}
			r, held := keyed(offers.rows, k)
			if !held {
				var game bool
				if r, game = keyed(offers.base, k); !game {
					return nil
				}
			}
			o := newTownOffer(r, k, offers.base)
			o.off, o.all = !held, offers.rows
			return o
		},
		isOff: func(o *townOffer) bool { return o.off },
		head:  func(at *offerAt) string { return at.townLabel(at.r.Town) },
		own:   notListed[townOffer],
		rows:  townOfferRows()}
}

// offerID reads id as the key k of table row t; false for no key.
func offerID(t offerTableRow, k *town.OfferKey, id string) bool {
	ids, numbers := t.ID(k), strings.Split(id, ".")
	if len(numbers) != len(ids) {
		return false
	}
	if npc, order, ordered := strings.Cut(numbers[len(numbers)-1], "+"); ordered && t.Ordered {
		n, err := strconv.Atoi(order)
		if err != nil || n == 0 {
			return false
		}
		numbers[len(numbers)-1], k.Order = npc, n
	}
	for i, p := range ids {
		n, err := strconv.Atoi(numbers[i])
		if err != nil {
			return false
		}
		*p = n
	}
	return true
}

// townOfferRows are the fields of an offer's own view; an offer the mod
// switched off has the switch on alone.
func townOfferRows() []fieldRow[townOffer] {
	chapters := func(o *townOffer) bool { return !o.table.Topics }
	rows := slices.Concat([]fieldRow[townOffer]{
		{key: "title", off: true, show: func(at *offerAt) shown {
			return shown{{Key: ui.ModDetailKey, Label: at.x.word("editor.towns.back"), Action: true, Column: 1},
				at.s.headingLine(at.key, at.s.offerTitle(at.s.townsBook(), at.r.OfferRow))}
		}},
		{key: "npc", word: "offer.who", show: func(at *offerAt) shown { return at.choice(int64(at.r.NPC), at.s.characterChoices(at.r.NPC)...) }, set: setOfferNPC},
	}, offerOrderRows(nil), showFor(offerHasTopics, offerTopicRows()...), []fieldRow[townOffer]{offerTownRow(offerHasTopics)},
		showFor(chapters, fieldRow[townOffer]{key: "mission", word: "offer.mission", show: func(at *offerAt) shown {
			f := at.choice(int64(at.r.Topic), at.x.wordChoice(0, "editor.towns.offer.nothing"))
			f[0].Choices = append(f[0].Choices, at.missionChoices()...)
			return at.holds(f, func() string { return at.s.missionLabel(at.project, at.r.Topic) })
		}, set: setOfferMission}),
		offerStageRows(func(at *offerAt) shown {
			if at.r.table.Topics {
				return showOfferChapter(at)
			}
			at.word = "editor.towns.offer.chapter"
			f := at.choice(int64(at.r.Chapter()))
			main, _ := at.s.campaignMissions(at.project)
			for _, n := range main {
				f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(n), fmt.Sprintf(at.x.word("editor.towns.chapter"), n)))
			}
			return at.holds(f, func() string { return fmt.Sprintf(at.x.word("editor.towns.chapter"), at.r.Chapter()) })
		}), showFor(offerHasTopics, offerFromRow()), offerConditionRows(), offerQuestRows(), []fieldRow[townOffer]{offerTownRow(chapters)})
	for i := range rows {
		if set := rows[i].set; set != nil {
			rows[i].set = func(at *offerAt) error {
				before := at.r.OfferRow
				if err := set(at); err != nil {
					return err
				}
				return putOffer(at, before)
			}
		}
	}
	// These act on the project on their own.
	rows = append(rows, fieldRow[townOffer]{key: "talk.", spaces: true, show: showOfferTalk, set: func(at *offerAt) error {
		return at.s.writeTalk(at.project, at.rest, at.r.OfferRow, at.value)
	}}, fieldRow[townOffer]{key: "drop", off: true, show: func(at *offerAt) shown {
		switch {
		case at.r.off:
			at.word = "editor.towns.offer.on"
		case at.r.game:
			at.word = "editor.towns.offer.off"
		default:
			at.word = "editor.towns.offer.remove"
		}
		return at.action()
	}, set: dropOffer})
	for i := range rows {
		if rows[i].key == "more" {
			rows[i].set = moreOffer
		}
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

// showOfferTalk is the text the offer's character says, in each language; none
// for a text the page cannot read whole.
func showOfferTalk(at *offerAt) shown {
	path, section, ok := at.s.talkAddress(at.r.OfferRow)
	if !ok {
		return nil
	}
	type source struct {
		data      []byte
		available bool
		err       error
	}
	// The town's one text file is read once for all its sections.
	read := func(lang string) source {
		make := func() source {
			b, available, err := at.s.talkSource(at.project, lang, path, section)
			return source{b, available, err}
		}
		if section == "" {
			return make()
		}
		return once(&at.fieldAt, "talk "+lang, make)
	}
	l := at.x.editorTextLanguage()
	switch own := read(l); {
	case !own.available:
		return nil
	case own.err != nil:
		return shown{at.x.pageLine(ui.NoteWarning, at.key+l, "", own.err.Error())}
	}
	fields := at.langs(func(lang string) string {
		t := read(lang)
		if !t.available || t.err != nil {
			return ""
		}
		return mod.TalkBody(talkPart(t.data, section))
	})
	if at.r.Talk.Name != "" {
		return fields
	}
	for _, lang := range textLanguages() {
		if lang == l {
			continue
		}
		body := fields[0].Langs[lang]
		word := "editor.towns.talk.greeting"
		if !talkGreeting(lang, body) {
			if section == "" || body != "" {
				continue
			}
			other := read(lang)
			if len(talkPart(other.data, section)) != 0 || !other.available && (at.r.game || at.x.hasTalk(path, section)) {
				continue
			}
			word = "editor.towns.talk.missing"
		}
		rel, _ := talkFile(at.project, lang, path)
		if section != "" {
			rel += " #" + section
		}
		msg := fmt.Sprintf(at.x.word(word), languageLabel(lang), rel)
		fields = append(fields, at.x.pageLine(ui.NoteWarning, at.key+"warning", "", msg))
	}
	return fields
}

// moreOffer adds the next row of the offer's character.
func moreOffer(at *offerAt) error {
	next, err := at.s.moreHandout(at.r.all, at.r.OfferRow, at.value)
	if err != nil {
		return err
	}
	if _, err := at.s.putHandout(at.k.w, at.r.all, at.r.k.Table.Key(next), false, false, next, "add"); err != nil {
		return err
	}
	return at.s.ensureTalk(at.k.w, next)
}

// dropOffer takes an offer of the mod out with its talk, switches a game offer
// off, and one switched off on again.
func dropOffer(at *offerAt) error {
	s, w, o := at.s, at.k.w, at.r
	if o.off {
		_, err := s.putHandout(w, o.all, o.k, true, true, town.OfferRow{}, "remove")
		return err
	}
	if err := s.offerNeeded(o.all, o.OfferRow, w); err != nil {
		return err
	}
	op := "remove"
	if o.game {
		op = "off"
	}
	if _, err := s.putHandout(w, o.all, o.k, true, o.game, o.OfferRow, op); err != nil {
		return err
	}
	if err := s.dropTalk(w, o.OfferRow); err != nil || o.game {
		return err
	}
	return s.dropTalkDialogue(w, o.OfferRow)
}

// putOffer writes the offer, which was before until a field was set, into the
// project, with its talk.
func putOffer(at *offerAt, before town.OfferRow) error {
	s, w, k, next, field := at.s, at.k.w, at.r.k, at.r.OfferRow, strings.TrimPrefix(at.key, at.prefix)
	if field == "order" {
		if key := k.Table.Key(next); key != k {
			if _, used := keyed(at.r.all, key); used {
				return wordErr("editor.handout.order.taken", next.NPC, next.Order)
			}
		}
		_, err := s.putHandout(w, at.r.all, k, true, at.r.game, next, field)
		return err
	}
	if before.Kind == town.OfferMission && (next.Topic != before.Topic || next.Kind != before.Kind) {
		if err := s.offerNeeded(at.r.all, before, w); err != nil {
			return err
		}
	}
	if _, err := s.putHandout(w, at.r.all, k, true, at.r.game, next, field); err != nil {
		return err
	}
	if field == "town" && at.r.table.Quest {
		// A row given no town names none in the file and stands in Plagat.
		key := k.Table.Key(next)
		if i := slices.IndexFunc(w.Project.Towns, func(o mod.OfferRecord) bool { return o.Key() == key && !o.Off }); i >= 0 {
			w.Project.Towns[i].TownDefault = next.Town == mod.TavernTownDefault && (at.value == "" || at.value == "0")
		}
	}
	if err := s.moveOfferTalk(w, before, next); err != nil {
		return err
	}
	return s.ensureTalk(w, next)
}

// offerConditionKind is the kind of row of the when list of an offer of
// kind in, of table: each condition under its offer by its number from 1;
// removing one moves the later ones down.
func offerConditionKind(in string, table town.OfferTable) pageKind {
	return pageKind{name: "when", in: in, placed: true, ids: func(s *mapInspectionEdits, _ mod.Data) []string { return s.offerConditionIDs(table) }}
}

// offerConditionIDs are the ids of the when rows of the offers of table
// the Towns page shows: each offer's id and the condition's number.
func (s *mapInspectionEdits) offerConditionIDs(table town.OfferTable) []string {
	book := s.townsBook()
	if book == nil || s.workspace.Project == nil || book.offerTable() != table {
		return nil
	}
	offers, err := s.townOffers(s.workspace)
	if err != nil {
		return nil
	}
	var ids []string
	for _, r := range offers.shown {
		_, id, _ := strings.Cut(strings.TrimSuffix(townsOfferName(book.offerTable().Key(r)), "."), ".")
		for i := range r.Stated(town.FormWhen) {
			ids = append(ids, id+"."+strconv.Itoa(i+1))
		}
	}
	return ids
}

// townOffers are the offers of a draft on the Towns page: every offer and the
// game's, the offers it shows, a table keyed by chapter in the chapters'
// order, and the game's offers the mod switches off, which stay listed to
// switch on.
type townOffers struct{ rows, base, shown, off []town.OfferRow }

func (s *mapInspectionEdits) townOffers(w *editorWorkspaceState) (o townOffers, err error) {
	if o.rows, o.base, err = s.handoutRows(w); err != nil {
		return townOffers{}, err
	}
	table := s.townsBook().offerTable()
	listed := map[town.OfferKey]bool{}
	for _, r := range o.rows {
		if r.Place == "" {
			o.shown = append(o.shown, r)
			listed[table.Key(r)] = true
		}
	}
	for _, r := range o.base {
		if r.Place == "" && !listed[table.Key(r)] {
			o.off = append(o.off, r)
		}
	}
	if !offerRowOf(table).Topics {
		slices.SortStableFunc(o.shown, func(a, b town.OfferRow) int { return cmp.Compare(a.Chapter(), b.Chapter()) })
	}
	return o, nil
}

// townNeededBy is the mission of the mod that the town id's offers need: a
// mission the town lists, or one a tavern talk of the town offers.
func (s *mapInspectionEdits) townNeededBy(w *editorWorkspaceState, book *townBook, id int) (mod.Mission, bool) {
	d := w.Project
	_, now, _, _ := townValues(book, d, id)
	rows, _, _ := s.handoutRows(w)
	for _, m := range d.Missions {
		if m.Off || m.Number <= 0 {
			continue
		}
		if slices.Contains(now.Missions, m.Number) ||
			slices.ContainsFunc(rows, func(r town.OfferRow) bool { return r.Town == id && r.Topic == m.Number && r.Place == "" }) {
			return m, true
		}
	}
	return mod.Mission{}, false
}

func (s *mapInspectionEdits) neededError(format string, m mod.Mission) error {
	name := m.Title
	if name == "" {
		name = m.Key
	}
	return fmt.Errorf(format, name, m.Number)
}

// maxTownBrief is the most characters a town's description text holds.
const maxTownBrief = 400

// The town the editor adds in the second game opens after mission
// secondTownOpensAfter and stands secondTownPointShift map pixels left of
// Kaarg's point.
const (
	secondTownOpensAfter = 20
	secondTownPointShift = 30
)

// addTown adds a town of the mod's own: the first game's takes the first
// town's description, hooks, offers and map point; the second game's takes
// town 2's description and stands left of Kaarg, after mission 20. The name
// typed is set in the editor's language, and the town is edited after as any
// town's.
func addTown(at *pageAt) error {
	name, book := at.value, at.s.townsBook()
	if book == nil {
		return at.gone
	}
	if name == "" {
		return nil
	}
	d := at.project
	id := 0
	for _, n := range townIDs(book, d) {
		id = max(id, n)
	}
	id++
	var rec mod.TownRecord
	if townCatalogTakesLayer(book.catalog) {
		first, ok := book.catalog.Town(chapterTown)
		if !ok {
			return wordErr("editor.towns.err.gone")
		}
		rec = mod.TownRecord{
			Source: mod.Source{Mod: at.k.w.Package.ID, File: mod.TownsFile},
			Entry:  town.Entry{ID: id, Description: first.Description, Hooks: first.Hooks, Offers: first.Offers, MapPoint: first.MapPoint},
			Fields: []mod.PatchField{{Name: "description"}, {Name: "hooks"}, {Name: "offers"}, {Name: "map-point"}},
		}
	} else {
		rec = secondTownRecord(at, book, d, id, name)
	}
	d.TownRecords = append(d.TownRecords, rec)
	added := townRecords.at(at.fieldAt, strconv.Itoa(id))
	return added.sets("name." + at.x.editorTextLanguage())
}

// secondTownRecord is the record of a town the editor adds in the second game:
// town 2's description, after mission 20, left of Kaarg's point.
func secondTownRecord(at *pageAt, book *townBook, d *editorModDocument, id int, name string) mod.TownRecord {
	stem := name
	if !strings.ContainsFunc(name, func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }) {
		stem = "town"
	}
	key := mod.RecordKey(stem, func(key string) bool {
		return shippedTownKey(key) || slices.ContainsFunc(d.TownRecords, func(r mod.TownRecord) bool { return r.Entry.Key == key })
	})
	_, now, _, _ := townValues(book, d, 2)
	b := worldMapEntryBuilder{assets: at.x.worldMapArt(), in: &InstallResources{Archives: at.x.archives, Table: at.x.table}}
	m := b.record(worldMapEntry{place: partyPlace{placeTown, 2}, town: now})
	pt := image.Pt(320, 240)
	if m.Enabled {
		pt = m.Anchor
	}
	low := typedPointSize.Div(2)
	start := image.Pt(max(pt.X-secondTownPointShift, low.X), pt.Y)
	pt = start
	for slices.ContainsFunc(d.TownRecords, func(r mod.TownRecord) bool {
		p, _, ok := r.Entry.MapPoint.Stated()
		return ok && p == pt
	}) {
		if pt.X -= secondTownPointShift; pt.X < low.X {
			pt = image.Pt(start.X, pt.Y+secondTownPointShift)
		}
	}
	return mod.TownRecord{
		Source: mod.Source{Mod: at.k.w.Package.ID, File: mod.TownsFile},
		Entry: town.Entry{
			ID:          id,
			Key:         key,
			Description: "rom2-town2",
			OpensAfter:  secondTownOpensAfter,
			MapPoint:    town.MapPoint{}.MovedTo(pt, typedPointSize),
		},
		Fields: []mod.PatchField{{Name: "key"}, {Name: "description"}, {Name: "opens-after"}, {Name: "map-point"}},
	}
}

// addTownOffer adds an offer to town id, said by the first character of the
// catalog that has a chapter free; the offer's fields choose the character.
func (s *mapInspectionEdits) addTownOffer(w *editorWorkspaceState, id int) error {
	full := s.inspector.word("editor.towns.err.nochapter")
	for _, c := range s.characterChoices(0) {
		if c.Value <= 0 {
			continue
		}
		err := s.addOffer(w, int(c.Value), id)
		if err == nil || err.Error() != full {
			return err
		}
	}
	return errors.New(full)
}

// addOffer adds a tavern offer of character npc in the first chapter the
// character has none, with a talk text in each language: in town id, or in
// the town of the chapter for 0.
func (s *mapInspectionEdits) addOffer(w *editorWorkspaceState, npc, townID int) error {
	rows, base, err := s.handoutRows(w)
	if err != nil {
		return err
	}
	main, _ := s.campaignMissions(w.Project)
	book := s.townsBook()
	table := book.offerTable()
	if offerRowOf(table).Topics {
		main = book.catalog.IDs()
		if townID > 0 {
			main = []int{townID}
		}
	}
	for _, n := range main {
		next, err := s.newHandout(rows, n, "add."+string(table), fmt.Sprintf("%d 0", npc))
		if err != nil {
			return err
		}
		if townID > 0 && !offerRowOf(table).Topics {
			next.Town = townID
		}
		if offerRowOf(table).Topics {
			for {
				_, used := keyed(rows, table.Key(next))
				_, installed := keyed(base, table.Key(next))
				if !used && !installed {
					break
				}
				next.Topic++
			}
		} else if slices.ContainsFunc(rows, func(r town.OfferRow) bool {
			return r.Place == "" && r.NPC == npc && r.Chapter() == n && (townID == 0 || r.Town == townID)
		}) {
			continue
		}
		key := table.Key(next)
		_, held := keyed(base, key)
		if _, err := s.putHandout(w, rows, key, false, held, next, "add"); err != nil {
			return err
		}
		return s.ensureTalk(w, next)
	}
	return wordErr("editor.towns.err.nochapter")
}

// offerNeeded refuses to take away the offer r while it is the one that
// gives a mission of the mod.
func (s *mapInspectionEdits) offerNeeded(rows []town.OfferRow, r town.OfferRow, w *editorWorkspaceState) error {
	for _, m := range w.Project.Missions {
		if m.Off || m.Number <= 0 || r.Kind != town.OfferMission || r.Topic != m.Number {
			continue
		}
		others := slices.ContainsFunc(rows, func(o town.OfferRow) bool {
			table := s.townsBook().offerTable()
			return o.Kind == town.OfferMission && o.Topic == m.Number && table.Key(o) != table.Key(r)
		})
		if !others {
			return s.neededError(s.inspector.word("editor.towns.err.offerneeded"), m)
		}
	}
	return nil
}

func (x *MapInspector) hasTalk(path, section string) bool {
	if x.archives == nil || x.archives.Containers == nil {
		return false
	}
	if section != "" {
		return installText(x.archives.Containers, townTextSource.at(), TextCode{}).section(section) != ""
	}
	return installText(x.archives.Containers, townDialogueSource.named(path), TextCode{}).present()
}

// An installed talk file stands at the same path in every language.
func (s *mapInspectionEdits) ensureTalk(w *editorWorkspaceState, r town.OfferRow) error {
	x := s.inspector
	path, section, ok := s.talkAddress(r)
	if !ok {
		return nil
	}
	_, common := talkFile(w.Project, mod.CommonFiles, path)
	if section == "" && (common || x.hasTalk(path, section)) {
		return nil
	}
	for _, l := range textLanguages() {
		rel, held := talkFile(w.Project, l, path)
		if section == "" && held {
			continue
		}
		installed := section != "" && l == x.pageLanguage() && x.hasTalk(path, section)
		if installed && !held && !common {
			continue
		}
		src, available, err := s.talkSource(w.Project, l, path, section)
		if err != nil {
			return err
		}
		if !available || len(talkPart(src, section)) > 0 {
			continue
		}
		if installed {
			base, err := x.installEventText(townTextSource.at())
			if err != nil {
				return err
			}
			if err := putTalkPart(w.Project, rel, section, src, talkPart(base, section)); err != nil {
				return err
			}
			continue
		}
		if err := s.writeTalk(w.Project, l, r, words.For(l).Text("editor.towns.talk.default")); err != nil {
			return err
		}
	}
	return nil
}
