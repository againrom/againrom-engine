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

// townIDs are the game's towns and the mod's own, in order.
func townIDs(book *townBook, d *editorModDocument) []int {
	if !townCatalogTakesLayer(book.catalog) {
		return nil
	}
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

// talkPath is the install path of the text row r speaks.
func talkPath(r town.OfferRow) (string, bool) {
	return tavernTalkTextPath(r.NPC, r.Topic, r.Chapter())
}

func (s *mapInspectionEdits) talkAddress(r town.OfferRow) (path, section string, ok bool) {
	if r.Place != "" {
		for building, place := range offerPlaces {
			if r.Place == place {
				path, ok = TownBuildingTextPath(building, r.Topic)
				return path, "", ok
			}
		}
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

func (s *mapInspectionEdits) writeTalk(d *editorModDocument, lang string, r town.OfferRow, value string) error {
	path, section, ok := s.talkAddress(r)
	if !ok || !slices.Contains(textLanguages(), lang) || strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 1000 ||
		section != "" && strings.ContainsAny(value, "#\x00") {
		return errors.New(s.inspector.word("editor.towns.err.talk"))
	}
	src, available, err := s.talkSource(d, lang, path, section)
	if err != nil {
		return err
	}
	if !available {
		return errors.New(s.inspector.word("editor.towns.err.talk"))
	}
	part := mod.EditTalkText(talkPart(src, section), r.NPC, value)
	if section != "" {
		full, err := withTextSection(string(src), section, string(part))
		if err != nil {
			return err
		}
		part = []byte(full)
	}
	rel, _ := talkFile(d, lang, path)
	d.Files[rel] = part
	return nil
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

// townsFields is W's Towns page: a list of towns, each with its own fields
// and the table of its tavern offers; an offer's fields are the offer's
// view (Detail). A change shows its mark and the game's value beside it.
func (s *mapInspectionEdits) townsFields() (out []ui.InspectionField) {
	x := s.inspector
	if !s.modPageHolds() || s.workspace.Project == nil {
		return nil
	}
	book := s.townsBook()
	if book == nil {
		return nil
	}
	d := s.workspace.Project
	var sets map[string]mod.Strings
	if textRead, err := s.heldRows(d, nil, textFiles()...); err == nil {
		sets = textRead.Strings
	}
	shown, off, base, err := s.townOffers(s.workspace)
	if err != nil {
		shown, off = nil, nil
		defer func() { out = append(out, x.pageLine(ui.NoteWarning, "error", "", err.Error())) }()
	}
	main, _ := s.campaignMissions(d)
	cur := func(n int) []ui.InspectionChoice { return s.characterChoices(n) }
	// The offer of a chosen character is added by this field, which the
	// window leaves out (no view opens it); the window's Add talk button
	// chooses the character after.
	add := ui.InspectionField{Key: "add", Label: x.word("editor.towns.offer.add"), Meaning: x.word("editor.towns.offer.add.hint"), Detail: "add",
		Choices: append([]ui.InspectionChoice{x.wordChoice(0, "editor.towns.offer.add")}, cur(0)...)}
	if offerRowOf(book.offerTable()).Topics && len(add.Choices) == 1 {
		add = workspaceText("add", add.Label, "")
		add.Meaning, add.Detail = x.word("editor.handout.npc"), "add"
	}
	out = append(out, add)
	addTown := workspaceText("addtown", x.word("editor.towns.addtown"), "")
	addTown.Meaning = x.word("editor.towns.addtown.hint")
	out = append(out, addTown)
	chapters := make([]ui.InspectionChoice, 0, len(main))
	_, allMissions := s.campaignMissions(d)
	missions := []ui.InspectionChoice{x.wordChoice(0, "editor.towns.offer.nothing")}
	for _, n := range allMissions {
		missions = append(missions, x.textChoice(int64(n), s.missionLabel(d, n)))
	}
	for _, n := range main {
		chapters = append(chapters, x.textChoice(int64(n), fmt.Sprintf(x.word("editor.towns.chapter"), n)))
	}
	type sourceText struct {
		data      []byte
		available bool
		err       error
	}
	sections := map[string]sourceText{}
	readTalk := func(lang, path, section string) ([]byte, bool, error) {
		if section == "" {
			return s.talkSource(d, lang, path, section)
		}
		t, held := sections[lang]
		if !held {
			t.data, t.available, t.err = s.talkSource(d, lang, path, section)
			sections[lang] = t
		}
		return t.data, t.available, t.err
	}
	if !offerRowOf(book.offerTable()).Topics {
		// The rows come in the table's order; a town's table reads by chapter.
		shown = slices.Clone(shown)
		slices.SortStableFunc(shown, func(a, b town.OfferRow) int { return cmp.Compare(a.Chapter(), b.Chapter()) })
	}
	// offerView is the fields of offer r's own view: the button back to its
	// town, its title, its fields and its removal.
	offerView := func(r town.OfferRow) (out []ui.InspectionField) {
		k := book.offerTable().Key(r)
		prefix := townsOfferName(k)
		_, game := keyed(base, k)
		out = append(out, ui.InspectionField{Key: ui.ModDetailKey, Label: x.word("editor.towns.back"), Action: true, Column: 1},
			s.headingLine(prefix+"title", s.offerTitle(book, r)))
		who := ui.InspectionField{Key: prefix + "npc", Label: x.word("editor.towns.offer.who"), Meaning: x.word("editor.towns.offer.who.hint"), Value: int64(r.NPC), Choices: cur(r.NPC)}
		mission := ui.InspectionField{Key: prefix + "mission", Label: x.word("editor.towns.offer.mission"), Meaning: x.word("editor.towns.offer.mission.hint"), Value: int64(r.Topic), Choices: slices.Clone(missions)}
		if !slices.ContainsFunc(mission.Choices, func(c ui.InspectionChoice) bool { return c.Value == mission.Value }) {
			mission.Choices = append(mission.Choices, x.textChoice(mission.Value, s.missionLabel(d, r.Topic)))
		}
		chapter := ui.InspectionField{Key: prefix + "chapter", Label: x.word("editor.towns.offer.chapter"), Meaning: x.word("editor.towns.offer.chapter.hint"), Value: int64(r.Chapter()), Choices: slices.Clone(chapters)}
		if !slices.ContainsFunc(chapter.Choices, func(c ui.InspectionChoice) bool { return c.Value == chapter.Value }) {
			chapter.Choices = append(chapter.Choices, x.textChoice(chapter.Value, fmt.Sprintf(x.word("editor.towns.chapter"), r.Chapter())))
		}
		out = append(out, who)
		if offerRowOf(k.Table).Ordered {
			out = append(out, s.offerOrderFields(prefix, r)...)
		}
		if offerRowOf(k.Table).Topics {
			out = append(out, s.offerTopicFields(prefix, k.Table, r)...)
			out = append(out, s.offerTownField(prefix, k.Table, r))
		} else {
			out = append(out, mission)
		}
		if offerRowOf(k.Table).Topics {
			chapter = s.offerStageField(prefix, k.Table, r)
		}
		out = append(out, chapter)
		if offerRowOf(k.Table).Topics {
			out = append(out, s.offerFromField(prefix, k.Table, r))
		}
		out = append(out, s.offerConditions(prefix, k.Table, r)...)
		if !offerRowOf(k.Table).Topics {
			out = append(out, s.tavernQuestFields(prefix, k.Table, r)...)
		}
		if path, section, ok := s.talkAddress(r); ok {
			l := x.editorTextLanguage()
			source, available, err := readTalk(l, path, section)
			switch {
			case !available:
			case err != nil:
				out = append(out, x.pageLine(ui.NoteWarning, prefix+"talk."+l, "", err.Error()))
			default:
				out = append(out, langTextPair(l, prefix+"talk", x.word("editor.towns.talk"), x.word("editor.towns.talk.hint"), func(lang string) string {
					text, available, err := source, true, error(nil)
					if lang != l {
						text, available, err = readTalk(lang, path, section)
					}
					if !available || err != nil {
						return ""
					}
					return mod.TalkBody(talkPart(text, section))
				}, 0)...)
			}
		}
		label, hint := x.word("editor.towns.offer.remove"), x.word("editor.towns.offer.remove.hint")
		if game {
			label, hint = x.word("editor.towns.offer.off"), x.word("editor.towns.offer.off.hint")
		}
		out = append(out, ui.InspectionField{Key: prefix + "drop", Label: label, Meaning: hint, Action: true, Column: 1})
		for j := range out {
			out[j].Detail = prefix
		}
		return out
	}
	// offerLine is offer r's row of its town's table; a press on it opens
	// the offer's view.
	offerLine := func(r town.OfferRow, isOff bool) ui.InspectionTableRow {
		return ui.InspectionTableRow{Cells: s.offerCells(book, d, r, isOff), Key: ui.ModDetailKey + townsOfferName(book.offerTable().Key(r))}
	}
	// offOfferView is the view of an offer the mod switched off: the switch
	// on alone.
	offOfferView := func(r town.OfferRow) []ui.InspectionField {
		prefix := townsOfferName(book.offerTable().Key(r))
		view := append([]ui.InspectionField{{Key: ui.ModDetailKey, Label: x.word("editor.towns.back"), Action: true, Column: 1}, s.headingLine(prefix+"title", s.offerTitle(book, r))}, s.offerOffFields(r)...)
		for i := range view {
			view[i].Detail = prefix
		}
		return view
	}
	opens := []ui.InspectionChoice{x.wordChoice(0, "editor.towns.opens.start")}
	for _, n := range allMissions {
		opens = append(opens, x.textChoice(int64(n), s.missionLabel(d, n)))
	}
	for _, id := range s.townsListed(book, d, shown, off) {
		part, label := s.townPartFields(book, d, id, opens, sets)
		start := len(out)
		out = append(out, part...)
		out = append(out, s.headingLine("town."+strconv.Itoa(id)+".talks", x.word("editor.towns.part.talks")), x.pageLine(ui.NoteHint, "town."+strconv.Itoa(id)+".talkshelp", "", x.word("editor.towns.talks.help")))
		var rows []town.OfferRow
		for _, r := range shown {
			if r.Town == id {
				rows = append(rows, r)
			}
		}
		var offs []town.OfferRow
		for _, r := range off {
			if r.Town == id {
				offs = append(offs, r)
			}
		}
		if len(rows)+len(offs) > 0 {
			var lines []ui.InspectionTableRow
			for _, r := range rows {
				lines = append(lines, offerLine(r, false))
			}
			for _, r := range offs {
				lines = append(lines, offerLine(r, true))
			}
			out = append(out, s.talksTable("town."+strconv.Itoa(id)+".talkstable", book, lines))
			for _, r := range offs {
				out = append(out, offOfferView(r)...)
			}
		}
		out = append(out, ui.InspectionField{Key: "town." + strconv.Itoa(id) + ".addoffer", Label: x.word("editor.towns.offer.add"), Meaning: x.word("editor.towns.offer.add.hint"), Action: true, Inline: true, Column: 1})
		for _, r := range rows {
			out = append(out, offerView(r)...)
		}
		for j := start; j < len(out); j++ {
			out[j].Group = label
		}
	}
	return out
}

// townsListed are the towns the Towns page lists: the game's and the mod's,
// then any town only an offer names.
func (s *mapInspectionEdits) townsListed(book *townBook, d *editorModDocument, shown, off []town.OfferRow) []int {
	ids := book.catalog.IDs()
	if townCatalogTakesLayer(book.catalog) {
		ids = townIDs(book, d)
	}
	for _, r := range append(slices.Clone(shown), off...) {
		if !slices.Contains(ids, r.Town) {
			ids = append(ids, r.Town)
		}
	}
	return ids
}

// headingLine is a heading across a town's view.
func (s *mapInspectionEdits) headingLine(key, text string) ui.InspectionField {
	return ui.InspectionField{Key: key, ReadOnly: true, Text: true, TextValue: text, Lines: []ui.InspectionLine{{Text: s.inspector.inspectionUTF8(text), Role: "heading"}}}
}

// tableShares are the columns of a town's talks table in percent: chapter,
// character, what it gives, when it sounds; an inn table has two.
func tableShares(book *townBook) []int { return offerRowOf(book.offerTable()).Shares }

// talksTable is a town's talks table as one read-only field: the heads and
// shares of its columns and its rows. Its lines read as one row each, for a
// host that shows no table.
func (s *mapInspectionEdits) talksTable(key string, book *townBook, rows []ui.InspectionTableRow) ui.InspectionField {
	x := s.inspector
	var heads []string
	for _, h := range offerRowOf(book.offerTable()).Heads {
		heads = append(heads, x.word(h))
	}
	f := ui.InspectionField{Key: key, ReadOnly: true, Text: true, Table: &ui.InspectionTable{Heads: heads, Shares: tableShares(book), Rows: rows}}
	for _, r := range rows {
		f.Lines = append(f.Lines, ui.InspectionLine{Text: x.inspectionUTF8(strings.Join(r.Cells, ", "))})
	}
	return f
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

// tavernQuestFields are a tavern row's fields beside its key and its
// conditions (offerConditions): the mission row it names its mission by,
// its talk of the mod's dialogue folder with the button that opens it in
// the dialogue window, its lifetime as the towns file writes it and its
// town.
func (s *mapInspectionEdits) tavernQuestFields(prefix string, table town.OfferTable, r town.OfferRow) []ui.InspectionField {
	x := s.inspector
	w := s.workspace
	key := ui.InspectionField{Key: prefix + "missionkey", Label: x.word("editor.towns.offer.key"), Meaning: x.word("editor.towns.offer.key.hint"),
		Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.towns.offer.key.none")}}
	for _, m := range w.Project.Missions {
		if m.Key != "" && !m.Off && m.Number > 0 {
			key.Choices = append(key.Choices, x.textChoice(int64(m.Number), m.Key))
		}
	}
	if r.MissionKey != "" {
		key.Value = int64(r.Topic)
	}
	talk := ui.InspectionField{Key: prefix + "talk", Label: x.word("editor.towns.offer.dialogue"), Meaning: x.word("editor.towns.offer.dialogue.hint"),
		Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.towns.offer.dialogue.none")}}
	names := s.talkNames(w)
	for i, name := range names {
		talk.Choices = append(talk.Choices, x.textChoice(int64(i+1), name))
	}
	if r.Talk.Name != "" {
		if talk.Value = int64(slices.Index(names, r.Talk.Name) + 1); talk.Value == 0 {
			talk.Value = int64(len(names) + 1)
			talk.Choices = append(talk.Choices, x.textChoice(talk.Value, fmt.Sprintf(x.word("editor.towns.offer.dialogue.missing"), r.Talk.Name)))
		}
	}
	out := []ui.InspectionField{key, talk}
	payment := workspaceText(prefix+"payment", x.word("editor.towns.offer.payment"), strconv.Itoa(s.questPayment(w.Project, r)))
	payment.Meaning = x.word("editor.towns.offer.payment.hint")
	out = append(out, payment)
	if r.Talk.Name != "" {
		out = append(out, ui.InspectionField{Key: prefix + "talkopen", Of: prefix + "talk", Label: x.word("editor.towns.offer.dialogue.open"),
			Meaning: x.word("editor.towns.offer.dialogue.open.hint"), Action: true, Column: 1, Dialogue: ui.DialogueRef{Folder: mod.ModDialogs, Name: r.Talk.Name}})
	}
	out = append(out, s.offerSpeakerField(prefix, r))
	lasts, _ := mod.OfferValue(table, "lasts", r)
	f := workspaceText(prefix+"lasts", x.word("editor.towns.offer.lasts"), lasts)
	f.Meaning = x.word("editor.towns.offer.lasts.hint")
	once := ui.InspectionField{Key: prefix + "once", Label: x.word("editor.towns.offer.once"), Meaning: x.word("editor.towns.offer.once.hint"),
		Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.towns.offer.once.every"), x.wordChoice(1, "editor.towns.offer.once.on")}}
	if r.Once {
		once.Value = 1
	}
	return append(out, f, once, s.offerTownField(prefix, table, r))
}

// offerSpeakerField is the choice of a tavern row's speaker: None, the row's
// NPC record, then each speaker record of the mod, valued by its number, in
// the picture strip of the figures the tavern draws.
func (s *mapInspectionEdits) offerSpeakerField(prefix string, r town.OfferRow) ui.InspectionField {
	x := s.inspector
	f := ui.InspectionField{Key: prefix + "speaker", Label: x.word("editor.towns.offer.speaker"), Meaning: x.word("editor.towns.offer.speaker.hint"),
		Value: int64(r.Speaker), Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.towns.offer.speaker.none")}, Strip: true, Icons: map[int64]*image.RGBA{}}
	sheets := tavernSheets(ROM1TownDescription())
	pics := map[string]*image.RGBA{}
	for _, sp := range s.modSpeakerRecords() {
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
	if !slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == f.Value }) {
		f.Choices = append(f.Choices, x.textChoice(f.Value, fmt.Sprintf(x.word("editor.towns.offer.speaker.missing"), r.Speaker)))
	}
	return f
}

// questMission is the campaign mission row of the mod d that tavern row r
// offers: the row the row's MissionKey names, else a campaign row of its
// number; nil for none.
func questMission(d *editorModDocument, r town.OfferRow) *mod.Mission {
	for i := range d.Missions {
		m := &d.Missions[i]
		if m.Off || !m.Campaign() {
			continue
		}
		if r.MissionKey != "" && m.Key == r.MissionKey || r.MissionKey == "" && r.Topic > 0 && m.Number == r.Topic {
			return m
		}
	}
	return nil
}

// questPayment is the gold a tavern row's quest pays: its campaign mission
// row's Payment, 0 for a row that names none of the mod.
func (s *mapInspectionEdits) questPayment(d *editorModDocument, r town.OfferRow) int {
	if m := questMission(d, r); m != nil && m.Payment != nil {
		return *m.Payment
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

// offerTownField is the one town field of every offer table, on the Towns
// page and the Hand-out page alike: a choice over the game's towns and the
// mod's own. A table whose rows may name no town (Quest) leads with the
// entry for the row that names none, which stands in its default town
// (mod.TavernTownDefault).
func (s *mapInspectionEdits) offerTownField(prefix string, table town.OfferTable, r town.OfferRow) ui.InspectionField {
	x := s.inspector
	book, d := s.townsBook(), s.workspace.Project
	f := ui.InspectionField{Key: prefix + "town", Label: x.word("editor.towns.offer.town"), Meaning: x.word("editor.towns.offer.town.hint"), Value: int64(r.Town)}
	if book != nil {
		if offerRowOf(table).Quest {
			_, dflt, _, _ := townValues(book, d, mod.TavernTownDefault)
			f.Choices = append(f.Choices, x.textChoice(0, fmt.Sprintf(x.word("editor.towns.offer.town.default"), x.townShown(dflt))))
		}
		ids := townIDs(book, d)
		if ids == nil {
			// A catalog that takes no layer (the second game's) still lists its towns.
			ids = book.catalog.IDs()
			for _, rec := range d.TownRecords {
				if !slices.Contains(ids, rec.Entry.ID) {
					ids = append(ids, rec.Entry.ID)
				}
			}
		}
		for _, id := range ids {
			_, entry, _, _ := townValues(book, d, id)
			f.Choices = append(f.Choices, x.textChoice(int64(id), fmt.Sprintf("%s (%d)", x.townShown(entry), id)))
		}
	}
	if offerRowOf(table).Quest && offerTownDefault(d, table, r) {
		f.Value = 0
	}
	if !slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == f.Value }) {
		f.Choices = append(f.Choices, x.textChoice(f.Value, strconv.Itoa(r.Town)))
	}
	return f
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

// conditionFields are condition c, number n of row r's when list,
// as the row of the fields of its kind under r: its kind, then a won
// mission, a global's comparison (offerGlobalFields), a chapter and its
// comparison, a companion's key and where it stands, or a hero word; and
// its removal.
func (s *mapInspectionEdits) conditionFields(prefix string, n int, r town.OfferRow, c town.OfferCondition) []ui.InspectionField {
	x := s.inspector
	kind := mod.ConditionKind(c)
	out := []ui.InspectionField{{Key: prefix + "kind", Label: fmt.Sprintf(x.word("editor.towns.when.kind"), n), Meaning: x.word("editor.towns.when.kind.hint"),
		Value: int64(kind + 1), Choices: s.conditionKindChoices()}}
	missionChoice := func(key, label string, value int, list []int) ui.InspectionField {
		f := ui.InspectionField{Key: prefix + key, Label: label, Value: int64(value)}
		for _, m := range list {
			f.Choices = append(f.Choices, x.textChoice(int64(m), s.missionLabel(s.workspace.Project, m)))
		}
		if !slices.ContainsFunc(f.Choices, func(ch ui.InspectionChoice) bool { return ch.Value == f.Value }) {
			f.Choices = append(f.Choices, x.textChoice(f.Value, s.missionLabel(s.workspace.Project, value)))
		}
		return f
	}
	main, all := s.campaignMissions(s.workspace.Project)
	switch kind {
	case 0:
		out = append(out, missionChoice("won", x.word("editor.towns.when.won"), c.Won, all))
	case 1:
		out = append(out, s.offerGlobalFields(prefix, c.Global, false)...)
	case 2:
		out = append(out, missionChoice("chapter", x.word("editor.towns.when.chapter"), c.Chapter, main),
			ui.InspectionField{Key: prefix + "cmp", Label: x.word("editor.towns.when.cmp"), Value: int64(c.Cmp), Choices: s.cmpChoices()})
	case 3:
		key := ui.InspectionField{Key: prefix + "companion", Label: x.word("editor.towns.when.companion"), Meaning: x.word("editor.towns.when.companion.hint")}
		key.Choices, key.Value = s.catalogChoices(c.Companion)
		out = append(out, key, ui.InspectionField{Key: prefix + "in", Label: x.word("editor.towns.when.in"), Value: int64(slices.Index(companionPlaces, c.In)),
			Choices: x.wordChoices("editor.towns.when.in.party", "editor.towns.when.in.met")})
	case 4:
		hero := ui.InspectionField{Key: prefix + "hero", Label: x.word("editor.towns.when.hero"), Value: int64(slices.Index(town.HeroWords, c.Hero))}
		for i, w := range town.HeroWords {
			hero.Choices = append(hero.Choices, x.wordChoice(int64(i), "editor.towns.when.hero."+w))
		}
		out = append(out, hero)
	}
	return append(out, ui.InspectionField{Key: prefix + "remove", Label: fmt.Sprintf(x.word("editor.towns.when.remove"), n),
		Meaning: x.word("editor.towns.when.remove.hint"), Action: true, Column: 1})
}

// companionPlaces are the places a companion condition looks in, by the
// value of its field.
var companionPlaces = []string{town.CompanionInParty, town.CompanionMet}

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
			return c, errors.New(x.word("editor.towns.when.err.nomission"))
		}
		c.Won = all[i]
	case 1:
		declared := x.modGlobalList(w)
		if len(declared) == 0 || x.mod == nil {
			return c, errors.New(x.word("editor.towns.when.err.noglobal"))
		}
		c.Global = town.OfferGlobal{Mod: x.mod.id, ID: declared[0].ID}
	case 2:
		c.Chapter = max(r.Chapter(), 1)
	case 3:
		cs := s.modCharacters()
		if len(cs) == 0 {
			return c, errors.New(x.word("editor.towns.when.err.nocharacter"))
		}
		i := max(slices.IndexFunc(cs, func(ch mod.Character) bool { return int(ch.NPC) == r.NPC }), 0)
		c.Companion, c.In = cs[i].Key, town.CompanionInParty
	case 4:
		c.Hero = town.HeroWords[0]
	default:
		return c, fmt.Errorf(x.word("editor.towns.when.err.kind"), kind)
	}
	return c, nil
}

// editCondition is row r with field of its condition of number n,
// cond being "<n>.<field>", set to value: its kind, which makes it the new
// condition of that kind, a field of its kind, or remove, which takes it
// out. The list then reads as the towns file reads it.
func (s *mapInspectionEdits) editCondition(w *editorWorkspaceState, r town.OfferRow, cond, value string) (town.OfferRow, error) {
	x := s.inspector
	at, field, _ := strings.Cut(cond, ".")
	n, err := strconv.Atoi(at)
	list := r.Stated(town.FormWhen)
	if err != nil || n < 1 || n > len(list) {
		return r, x.modGone("editor.towns.err.gone")
	}
	c := &list[n-1]
	choice := func(count int) (int, error) {
		v, err := strconv.Atoi(value)
		if err != nil || v < 0 || v >= count {
			return 0, fmt.Errorf(x.word("editor.towns.when.err.value"), value)
		}
		return v, nil
	}
	switch field {
	case "remove":
		list = slices.Delete(list, n-1, n)
	case "kind":
		if value == strconv.Itoa(mod.ConditionKind(*c)+1) {
			return r, nil
		}
		if *c, err = s.newCondition(w, r, value); err != nil {
			return r, err
		}
	case "won", "chapter":
		v, err := s.number(field, value)
		if err != nil {
			return r, err
		}
		if v < 1 {
			return r, fmt.Errorf(x.word("editor.towns.when.err.value"), value)
		}
		if field == "won" {
			c.Won = v
		} else {
			c.Chapter = v
		}
	case "global", "globalcmp", "globalvalue":
		if c.Global, err = s.editOfferGlobal(w, c.Global, field, value); err != nil {
			return r, err
		}
		if !c.Global.Set() {
			return r, errors.New(x.word("editor.handout.global.err"))
		}
	case "cmp":
		v, err := choice(scriptprofile.MaxCompare + 1)
		if err != nil {
			return r, err
		}
		c.Cmp = int32(v)
	case "companion":
		if value == "" {
			return r, errors.New(x.word("editor.towns.when.err.companion"))
		}
		if c.Companion, err = s.catalogKey(value, false, func(string) bool { return false }); err != nil {
			return r, err
		}
	case "in":
		v, err := choice(len(companionPlaces))
		if err != nil {
			return r, err
		}
		c.In = companionPlaces[v]
	case "hero":
		v, err := choice(len(town.HeroWords))
		if err != nil {
			return r, err
		}
		c.Hero = town.HeroWords[v]
	default:
		return r, x.modGone("editor.towns.err.gone")
	}
	r.State(town.FormWhen, list...)
	return s.conditionsRead(w, r)
}

// conditionsRead is row r with its when list read back as the towns file
// reads it, so a condition the file refuses is refused in its words.
func (s *mapInspectionEdits) conditionsRead(w *editorWorkspaceState, r town.OfferRow) (town.OfferRow, error) {
	text, _ := mod.OfferValue(s.townsBook().offerTable().Of(r), "when", r)
	return s.editHandout(w, r, "when", text)
}

// townGroupLabel is the town's row in the list: its number and name, marked
// while the mod changes or switches it off.
func (s *mapInspectionEdits) townGroupLabel(now town.Entry, rec *mod.TownRecord) string {
	x := s.inspector
	label := x.townShown(now)
	if now.Name != "" {
		label = fmt.Sprintf(x.word("editor.towns.group"), now.ID, now.Name)
	}
	switch {
	case rec != nil && rec.Off:
		label = fmt.Sprintf(x.word("editor.towns.isoff"), label)
	case rec != nil:
		label = fmt.Sprintf(x.word("editor.towns.changed"), label)
	}
	return label
}

// townPartFields are the fields of the Town part of town id's view and the
// town's row in the list; a town only an offer names has the row alone.
func (s *mapInspectionEdits) townPartFields(book *townBook, d *editorModDocument, id int, opens []ui.InspectionChoice, sets map[string]mod.Strings) ([]ui.InspectionField, string) {
	x := s.inspector
	base, now, rec, inGame := townValues(book, d, id)
	if now.NameKey != "" {
		if v := sets[x.editorTextLanguage()][now.NameKey]; v != "" {
			now.Name = v
		}
	}
	label := s.townGroupLabel(now, rec)
	if !townCatalogTakesLayer(book.catalog) {
		return nil, label
	}
	prefix := "town." + strconv.Itoa(id) + "."
	out := []ui.InspectionField{s.headingLine(prefix+"part", x.word("editor.towns.part.town"))}
	switch {
	case rec != nil && rec.Off:
		out = append(out, ui.InspectionField{Key: prefix + "on", Label: x.word("editor.towns.switchon"), Meaning: x.word("editor.towns.switchon.hint"), Action: true, Column: 1})
	default:
		if rec != nil && inGame {
			out = append(out, x.pageLine(ui.NoteInfo, prefix+"game", "", fmt.Sprintf(x.word("editor.towns.game"), x.townShown(base), s.opensLabel(d, base.OpensAfter))))
		}
		out = append(out, langTextPair(x.editorTextLanguage(), prefix+"name", x.word("editor.towns.name"), x.word("editor.towns.name.hint"), func(l string) string {
			if now.NameKey != "" {
				return sets[l][now.NameKey]
			}
			return now.Name
		}, 0)...)
		out = append(out, langTextPair(x.editorTextLanguage(), prefix+"brief", x.word("editor.towns.brief"), x.word("editor.towns.brief.hint"), func(l string) string {
			if now.BriefKey != "" {
				return sets[l][now.BriefKey]
			}
			return now.Brief
		}, 0)...)
		pic := workspaceText(prefix+"picture", x.word("editor.towns.picture"), now.Picture)
		pic.Meaning, pic.Pick = x.word("editor.towns.picture.hint"), []string{"png"}
		out = append(out, pic)
		o := ui.InspectionField{Key: prefix + "opens", Label: x.word("editor.towns.opens"), Meaning: x.word("editor.towns.opens.hint"), Value: int64(now.OpensAfter), Choices: slices.Clone(opens)}
		if !slices.ContainsFunc(o.Choices, func(c ui.InspectionChoice) bool { return c.Value == o.Value }) {
			o.Choices = append(o.Choices, x.textChoice(o.Value, s.opensLabel(d, now.OpensAfter)))
		}
		out = append(out, o)
		px, py := "", ""
		if p, _, ok := now.MapPoint.Stated(); ok {
			px, py = strconv.Itoa(p.X), strconv.Itoa(p.Y)
		}
		fx, fy := workspaceText(prefix+"x", x.word("editor.towns.mapx"), px), workspaceText(prefix+"y", x.word("editor.towns.mapy"), py)
		fx.Meaning, fy.Meaning = x.word("editor.towns.map.hint"), x.word("editor.towns.map.hint")
		out = append(out, fx, fy)
		if rec != nil {
			var kept []string
			for _, f := range rec.Fields {
				if !slices.Contains([]string{"name", "name-key", "brief", "brief-key", "picture", "opens-after", "map-point", mod.OffField}, f.Name) {
					kept = append(kept, f.Name)
				}
			}
			out = append(out, x.keptLines(prefix, kept...)...)
		}
		out = append(out, ui.InspectionField{Key: prefix + "off", Label: x.word("editor.towns.switchoff"), Meaning: x.word("editor.towns.switchoff.hint"), Action: true, Column: 1})
	}
	if rec != nil {
		out = append(out, ui.InspectionField{Key: prefix + "reset", Label: x.word("editor.towns.reset"), Meaning: x.word("editor.towns.reset.hint"), Action: true, Column: 1})
	}
	return out, label
}

// offerOffFields is the switch on of a game offer the mod has switched off.
func (s *mapInspectionEdits) offerOffFields(r town.OfferRow) []ui.InspectionField {
	x := s.inspector
	return []ui.InspectionField{{Key: townsOfferName(s.townsBook().offerTable().Key(r)) + "drop", Label: x.word("editor.towns.offer.on"), Meaning: x.word("editor.towns.offer.on.hint"), Action: true, Column: 1}}
}

// setTownsField makes one edit of the Towns page one draft step, the value
// untrimmed (a talk text keeps its spaces); the draft
// passes the game's check or is refused with its words.
func (s *mapInspectionEdits) setTownsField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, func(k, _ string) (*ui.InspectionDocument, error) { return s.townsEdit(k, value) })
}

func (s *mapInspectionEdits) townsEdit(key, value string) (*ui.InspectionDocument, error) {
	return s.changeWorkspace(func(w *editorWorkspaceState) error { return s.townsPageDraft(kindFiles{s: s, w: w}, key, value) })
}

// townsPageDraft is the Towns page's edit of key to value in the draft step
// k; a town's or an offer's edit leaves a draft the game's check passes.
func (s *mapInspectionEdits) townsPageDraft(k kindFiles, key, value string) error {
	x := s.inspector
	w := k.w
	book := s.townsBook()
	if book == nil || w.Project == nil {
		return x.modGone("editor.towns.err.gone")
	}
	gone := x.modGone("editor.towns.err.gone")
	switch {
	case key == "add":
		if value == "0" || value == "" {
			return nil
		}
		npc, err := strconv.Atoi(value)
		if err != nil || npc <= 0 {
			return gone
		}
		return s.addOffer(w, npc, 0)
	case key == "addtown":
		if strings.TrimSpace(value) == "" {
			return nil
		}
		if err := s.addTown(w, book, value); err != nil {
			return err
		}
		_, err := s.missionDraft(w)
		return err
	case strings.HasPrefix(key, "town."):
		_, id, field, ok := modRowKey(key)
		if !ok || field == "" {
			return gone
		}
		if field == "addoffer" {
			return s.addTownOffer(w, id)
		}
		if field == "picture" {
			if strings.TrimSpace(value) == "" {
				return nil
			}
			rel, data, err := s.modAssetDraft("towns", value, modAssetName(value))
			if err != nil {
				return err
			}
			if err := k.importFiles(pageImport{files: []modDraftFile{{rel, data}}, edit: func(w *editorWorkspaceState, rels []string) error {
				return s.editTown(w, book, id, "picture", rels[0])
			}}); err != nil {
				return err
			}
			_, err = s.missionDraft(w)
			return err
		}
		if !townCatalogTakesLayer(book.catalog) {
			return gone
		}
		if err := s.editTown(w, book, id, field, value); err != nil {
			return err
		}
		_, err := s.missionDraft(w)
		return err
	case offerRowNamed(key):
		k := town.OfferKey{Table: book.offerTable()}
		row := offerRowOf(k.Table)
		ids, prefix := row.ID(&k), row.Prefix
		kind, id, field, ok := modRowIDs(key, len(ids))
		numbers := strings.Split(id, ".")
		if !ok || field == "" || kind != prefix || len(numbers) != len(ids) {
			return gone
		}
		if npc, order, ordered := strings.Cut(numbers[len(numbers)-1], "+"); ordered && row.Ordered {
			n, err := strconv.Atoi(order)
			if err != nil || n == 0 {
				return gone
			}
			numbers[len(numbers)-1], k.Order = npc, n
		}
		for i, p := range ids {
			n, err := strconv.Atoi(numbers[i])
			if err != nil {
				return gone
			}
			*p = n
		}
		if err := s.editOffer(w, k, field, value, gone); err != nil {
			return err
		}
		_, err := s.missionDraft(w)
		return err
	}
	return gone
}

// townsRows is the Towns page as rows: each town by its id, each tavern
// offer by its town, chapter and character, among its town's rows, and in
// a game of inns each inn offer by its topic and character; an offer's
// removal is its drop button, which switches a game offer off.
var townsRows = pageRows{spaces: true, files: heldFiles(), draft: (*mapInspectionEdits).townsPageDraft,
	kinds: []pageKind{{name: "town", ids: func(s *mapInspectionEdits, _ mod.Data) []string {
		book := s.townsBook()
		if book == nil || s.workspace.Project == nil {
			return nil
		}
		var ids []string
		for _, id := range townIDs(book, s.workspace.Project) {
			ids = append(ids, strconv.Itoa(id))
		}
		return ids
	}}}}

func init() {
	for _, r := range offerTableRows {
		townsRows.kinds = append(townsRows.kinds, townOfferKind(r.Prefix, r.Of, r.Parts), offerConditionKind(r.Prefix, r.Table))
	}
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
	shown, _, _, err := s.townOffers(s.workspace)
	if err != nil {
		return nil
	}
	var ids []string
	for _, r := range shown {
		_, id, _ := strings.Cut(strings.TrimSuffix(townsOfferName(book.offerTable().Key(r)), "."), ".")
		for i := range r.Stated(town.FormWhen) {
			ids = append(ids, id+"."+strconv.Itoa(i+1))
		}
	}
	return ids
}

// townOfferKind is the kind of row of the offers the Towns page keys by
// name, under the kind of row of, with an id of parts parts.
func townOfferKind(name, of string, parts int) pageKind {
	return pageKind{name: name, of: of, parts: parts, remove: "drop", ids: func(s *mapInspectionEdits, _ mod.Data) []string {
		if s.townsBook() == nil || s.workspace.Project == nil {
			return nil
		}
		shown, off, _, err := s.townOffers(s.workspace)
		if err != nil {
			return nil
		}
		var ids []string
		for _, r := range append(off, shown...) {
			if kind, id, _ := strings.Cut(strings.TrimSuffix(townsOfferName(s.townsBook().offerTable().Key(r)), "."), "."); kind == name {
				ids = append(ids, id)
			}
		}
		return ids
	}}
}

// townOffers are the offers of the Towns page in the draft w: the offers it
// shows, the game's offers the mod switches off, which stay listed to switch
// on, and the game's offers.
func (s *mapInspectionEdits) townOffers(w *editorWorkspaceState) (shown, off, base []town.OfferRow, err error) {
	rows, base, err := s.handoutRows(w)
	if err != nil {
		return nil, nil, nil, err
	}
	table := s.townsBook().offerTable()
	listed := map[town.OfferKey]bool{}
	for _, r := range rows {
		if r.Place == "" {
			shown = append(shown, r)
			listed[table.Key(r)] = true
		}
	}
	for _, r := range base {
		if r.Place == "" && !listed[table.Key(r)] {
			off = append(off, r)
		}
	}
	return shown, off, base, nil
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

// editTown applies the page's edit of field to town id in w's records.
func (s *mapInspectionEdits) editTown(w *editorWorkspaceState, book *townBook, id int, field, value string) error {
	x := s.inspector
	d := w.Project
	base, now, found, inGame := townValues(book, d, id)
	if !inGame && found == nil {
		return x.modGone("editor.towns.err.gone")
	}
	i := slices.IndexFunc(d.TownRecords, func(r mod.TownRecord) bool { return r.Entry.ID == id })
	rec := mod.TownRecord{Source: mod.Source{Mod: w.Package.ID, File: mod.TownsFile}, Entry: town.Entry{ID: id}}
	if i >= 0 {
		rec = d.TownRecords[i]
	}
	set := func(name string, differs bool) {
		at := slices.IndexFunc(rec.Fields, func(f mod.PatchField) bool { return f.Name == name })
		switch {
		case differs && at < 0:
			rec.Fields = append(rec.Fields, mod.PatchField{Name: name})
		case !differs && at >= 0:
			rec.Fields = slices.Delete(rec.Fields, at, at+1)
		}
	}
	switch {
	case field == "reset":
		if i >= 0 {
			d.TownRecords = slices.Delete(d.TownRecords, i, i+1)
		}
		return nil
	case field == "on":
		if i >= 0 && rec.Off {
			// The table the file held keeps every key its writer wrote; only a
			// record the file did not hold leaves.
			if j := slices.IndexFunc(d.TownRecordsOriginal, func(r mod.TownRecord) bool { return r.Entry.ID == id && !r.Off }); j >= 0 {
				d.TownRecords[i] = cloneTownRecords(d.TownRecordsOriginal[j : j+1])[0]
			} else {
				d.TownRecords = slices.Delete(d.TownRecords, i, i+1)
			}
		}
		return nil
	case field == "off":
		if m, ok := s.townNeededBy(w, book, id); ok {
			return s.neededError(s.inspector.word("editor.towns.err.townneeded"), m)
		}
		rec.Off, rec.Entry, rec.Fields = true, town.Entry{ID: id}, []mod.PatchField{{Name: mod.OffField}}
	case field == "name":
		v := strings.TrimSpace(value)
		if n := utf8.RuneCountInString(v); n > 40 || !utf8.ValidString(v) {
			return errors.New(x.word("editor.towns.err.name"))
		}
		rec.Entry.Name = v
		set("name", v != "" && v != base.Name)
	case strings.HasPrefix(field, "name.") || strings.HasPrefix(field, "brief."):
		// A town's name and its description text are each one mod text key
		// holding the text of every language.
		what, lang, _ := strings.Cut(field, ".")
		if !slices.Contains(textLanguages(), lang) {
			return x.modGone("editor.towns.err.gone")
		}
		keyOf := func(e *town.Entry) *string { return &e.NameKey }
		plainOf, limit, keyName, baseKey := func(e *town.Entry) *string { return &e.Name }, 40, "name-key", base.NameKey
		if what == "brief" {
			keyOf = func(e *town.Entry) *string { return &e.BriefKey }
			plainOf, limit, keyName, baseKey = func(e *town.Entry) *string { return &e.Brief }, maxTownBrief, "brief-key", base.BriefKey
		}
		v := strings.TrimSpace(value)
		if utf8.RuneCountInString(v) > limit || !utf8.ValidString(v) {
			return errors.New(x.word("editor.towns.err." + what))
		}
		err := kindFiles{s: s, w: w}.editRows(nil, textFiles(), func(t *mod.Data) error {
			sets := t.Strings
			key := *keyOf(&rec.Entry)
			if key == "" && v == "" {
				return nil
			}
			values := map[string]string{}
			if key != "" {
				for _, l := range textLanguages() {
					values[l] = sets[l][key]
				}
			}
			shared := key != "" && (slices.ContainsFunc(d.TownRecords, func(r mod.TownRecord) bool {
				return r.Entry.ID != id && *keyOf(&r.Entry) == key
			}) || s.keyCitedElsewhere(d, key, mod.TownsFile))
			if key == "" || shared {
				for _, l := range textLanguages() {
					if values[l] == "" && *plainOf(&rec.Entry) != "" {
						values[l] = *plainOf(&rec.Entry)
					}
				}
				key = newModText(sets, "town."+strconv.Itoa(id)+"."+what, values)
				*keyOf(&rec.Entry) = key
			}
			if v == "" {
				delete(sets[lang], key)
			} else {
				if sets[lang] == nil {
					sets[lang] = mod.Strings{}
				}
				sets[lang][key] = v
			}
			if !slices.ContainsFunc(textLanguages(), func(l string) bool { return sets[l][key] != "" }) {
				for _, l := range textLanguages() {
					delete(sets[l], key)
				}
				*keyOf(&rec.Entry) = ""
			}
			return nil
		})
		if err != nil {
			return err
		}
		set(keyName, *keyOf(&rec.Entry) != "" && *keyOf(&rec.Entry) != baseKey)
	case field == "picture":
		rec.Entry.Picture = strings.TrimSpace(value)
		set("picture", rec.Entry.Picture != "" && rec.Entry.Picture != base.Picture)
	case field == "opens":
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 0 {
			return x.modGone("editor.towns.err.gone")
		}
		rec.Entry.OpensAfter = n
		set("opens-after", n != base.OpensAfter)
	case field == "x" || field == "y":
		v := strings.TrimSpace(value)
		if v == "" {
			// One emptied number never takes the point the record states
			// away: it stays as written, and the page says why.
			if _, _, stated := rec.Entry.MapPoint.Stated(); stated && i >= 0 {
				return errors.New(x.word("editor.towns.err.halfpoint"))
			}
			return nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return errors.New(x.word("editor.towns.err.point"))
		}
		p, _, _ := now.MapPoint.Stated()
		if field == "x" {
			p.X = n
		} else {
			p.Y = n
		}
		rec.Entry.MapPoint = now.MapPoint.MovedTo(p, typedPointSize)
		set("map-point", true)
	default:
		return x.modGone("editor.towns.err.gone")
	}
	if !rec.Off {
		rec.Fields = slices.DeleteFunc(rec.Fields, func(f mod.PatchField) bool { return f.Name == mod.OffField })
	}
	rec.Entry.ID = id
	switch {
	case len(rec.Fields) == 0 && i >= 0:
		d.TownRecords = slices.Delete(d.TownRecords, i, i+1)
	case len(rec.Fields) == 0:
	case i >= 0:
		d.TownRecords[i] = rec
	default:
		d.TownRecords = append(d.TownRecords, rec)
	}
	return nil
}

// maxTownBrief is the most characters a town's description text holds.
const maxTownBrief = 400

// addTown adds a town of the mod's own: it takes the first town's
// description, hooks, offers and map point, and the name typed in the
// editor's language; the name, description text and picture are edited after
// as any town's.
func (s *mapInspectionEdits) addTown(w *editorWorkspaceState, book *townBook, name string) error {
	first, ok := book.catalog.Town(chapterTown)
	if !ok {
		return s.inspector.modGone("editor.towns.err.gone")
	}
	d := w.Project
	id := 0
	for _, n := range townIDs(book, d) {
		id = max(id, n)
	}
	id++
	d.TownRecords = append(d.TownRecords, mod.TownRecord{
		Source: mod.Source{Mod: w.Package.ID, File: mod.TownsFile},
		Entry:  town.Entry{ID: id, Description: first.Description, Hooks: first.Hooks, Offers: first.Offers, MapPoint: first.MapPoint},
		Fields: []mod.PatchField{{Name: "description"}, {Name: "hooks"}, {Name: "offers"}, {Name: "map-point"}},
	})
	return s.editTown(w, book, id, "name."+s.inspector.editorTextLanguage(), name)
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
		if err := s.ensureTalk(w, next); err != nil {
			return err
		}
		_, err = s.missionDraft(w)
		return err
	}
	return errors.New(s.inspector.word("editor.towns.err.nochapter"))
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

// editOffer applies the page's edit of field to the tavern offer k.
func (s *mapInspectionEdits) editOffer(w *editorWorkspaceState, k town.OfferKey, field, value string, gone error) error {
	rows, base, err := s.handoutRows(w)
	if err != nil {
		return err
	}
	r, present := keyed(rows, k)
	_, game := keyed(base, k)
	if !present {
		if !game {
			return gone
		}
		if field == "drop" {
			_, err := s.putHandout(w, rows, k, true, game, town.OfferRow{}, "remove")
			return err
		}
		return gone
	}
	if lang, ok := strings.CutPrefix(field, "talk."); ok {
		return s.writeTalk(w.Project, lang, r, value)
	}
	if field == "drop" {
		if err := s.offerNeeded(rows, r, w); err != nil {
			return err
		}
		op := "remove"
		if game {
			op = "off"
		}
		if _, err := s.putHandout(w, rows, k, true, game, r, op); err != nil {
			return err
		}
		if err := s.dropTalk(w, r); err != nil {
			return err
		}
		if game {
			return nil
		}
		return s.dropTalkDialogue(w, r)
	}
	if field == "talkopen" {
		// The button opens the talk in the dialogue window; it writes nothing.
		return nil
	}
	if field == "more" && offerRowOf(k.Table).Ordered {
		next, err := s.moreHandout(rows, r, value)
		if err != nil {
			return err
		}
		if _, err := s.putHandout(w, rows, k.Table.Key(next), false, false, next, "add"); err != nil {
			return err
		}
		return s.ensureTalk(w, next)
	}
	if field == "order" && offerRowOf(k.Table).Ordered {
		next, err := s.editHandout(w, r, field, value)
		if err != nil {
			return err
		}
		if key := k.Table.Key(next); key != k {
			if _, used := keyed(rows, key); used {
				return fmt.Errorf(s.inspector.word("editor.handout.order.taken"), next.NPC, next.Order)
			}
		}
		_, err = s.putHandout(w, rows, k, true, game, next, field)
		return err
	}
	if !slices.Contains([]string{"npc", "mission", "chapter", "won", "from", "town", "kind", "topic", "stages", "global", "globalcmp", "globalvalue",
		"talk", "when", "lasts", "once", "missionkey", "addwhen", "speaker", "payment"}, field) && !strings.HasPrefix(field, "when.") {
		return gone
	}
	next, err := s.editHandout(w, r, field, value)
	if err != nil {
		return err
	}
	if r.Kind == town.OfferMission && (next.Topic != r.Topic || next.Kind != r.Kind) {
		if err := s.offerNeeded(rows, r, w); err != nil {
			return err
		}
	}
	if _, err := s.putHandout(w, rows, k, true, game, next, field); err != nil {
		return err
	}
	if field == "town" && offerRowOf(k.Table).Quest {
		// A row given no town names none in the file and stands in Plagat.
		key := k.Table.Key(next)
		if i := slices.IndexFunc(w.Project.Towns, func(o mod.OfferRecord) bool { return o.Key() == key && !o.Off }); i >= 0 {
			w.Project.Towns[i].TownDefault = next.Town == mod.TavernTownDefault && (value == "" || value == "0")
		}
	}
	if err := s.moveOfferTalk(w, r, next); err != nil {
		return err
	}
	return s.ensureTalk(w, next)
}

// ensureTalk gives row r a talk text in each language where neither the
// project nor the install language's own text holds one.
func (s *mapInspectionEdits) ensureTalk(w *editorWorkspaceState, r town.OfferRow) error {
	x := s.inspector
	path, section, ok := s.talkAddress(r)
	if !ok {
		return nil
	}
	if _, common := talkFile(w.Project, mod.CommonFiles, path); common && section == "" {
		return nil
	}
	for _, l := range textLanguages() {
		src, available, err := s.talkSource(w.Project, l, path, section)
		if err != nil {
			return err
		}
		if !available || len(talkPart(src, section)) > 0 {
			continue
		}
		if section == "" && l == x.pageLanguage() && x.archives != nil && x.archives.Containers != nil &&
			installText(x.archives.Containers, townDialogueSource.named(path), TextCode{}).ok {
			continue
		}
		if err := s.writeTalk(w.Project, l, r, words.For(l).Text("editor.towns.talk.default")); err != nil {
			return err
		}
	}
	return nil
}
