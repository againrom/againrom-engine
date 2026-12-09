package game

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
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

func (s *mapInspectionEdits) characterLabel(npc int) string {
	x := s.inspector
	if t := x.table; t != nil && t.NPCCatalog != nil {
		if e, ok := t.NPCCatalog.Entry(int32(npc)); ok {
			return fmt.Sprintf("%s (%d)", x.npcName(e, nil), npc)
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
	if s.townsBook().offerTable() == town.InnTable {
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

func townsOfferName(k town.OfferKey) string {
	if k.Table == town.InnTable {
		return fmt.Sprintf("inn.%d.%d.", k.Topic, k.NPC)
	}
	return fmt.Sprintf("offer.%d.%d.%d.", k.Town, k.Chapter, k.NPC)
}

// townsFields is W's Towns page: the towns of the game and the mod, then the
// tavern offers of each town and chapter; a change shows its mark and the
// game's value beside it.
func (s *mapInspectionEdits) townsFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() || s.workspace.Project == nil {
		return nil
	}
	book := s.townsBook()
	if book == nil {
		return nil
	}
	d := s.workspace.Project
	var out []ui.InspectionField
	_, all := s.campaignMissions(d)
	opens := []ui.InspectionChoice{x.wordChoice(0, "editor.towns.opens.start")}
	for _, n := range all {
		opens = append(opens, x.textChoice(int64(n), s.missionLabel(d, n)))
	}
	for _, id := range townIDs(book, d) {
		base, now, rec, _ := townValues(book, d, id)
		name := x.townShown(now)
		start := len(out)
		prefix := "town." + strconv.Itoa(id) + "."
		switch {
		case rec != nil && rec.Off:
			name = fmt.Sprintf(x.word("editor.towns.isoff"), name)
			out = append(out, ui.InspectionField{Key: prefix + "on", Label: x.word("editor.towns.switchon"), Meaning: x.word("editor.towns.switchon.hint"), Action: true, Column: 1})
		default:
			if rec != nil {
				name = fmt.Sprintf(x.word("editor.towns.changed"), name)
				out = append(out, x.pageLine(prefix+"game", "", fmt.Sprintf(x.word("editor.towns.game"), x.townShown(base), s.missionLabel(d, base.OpensAfter))))
			}
			f := workspaceText(prefix+"name", x.word("editor.towns.name"), now.Name)
			f.Meaning = x.word("editor.towns.name.hint")
			out = append(out, f)
			o := ui.InspectionField{Key: prefix + "opens", Label: x.word("editor.towns.opens"), Meaning: x.word("editor.towns.opens.hint"), Value: int64(now.OpensAfter), Choices: slices.Clone(opens)}
			if !slices.ContainsFunc(o.Choices, func(c ui.InspectionChoice) bool { return c.Value == o.Value }) {
				o.Choices = append(o.Choices, x.textChoice(o.Value, s.missionLabel(d, now.OpensAfter)))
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
					if !slices.Contains([]string{"name", "opens-after", "map-point", mod.OffField}, f.Name) {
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
		for j := start; j < len(out); j++ {
			out[j].Group = fmt.Sprintf("%s (%d)", name, id)
		}
	}
	shown, off, base, err := s.townOffers(s.workspace)
	if err != nil {
		return append(out, x.pageLine("error", "", err.Error()))
	}
	main, _ := s.campaignMissions(d)
	cur := func(n int) []ui.InspectionChoice { return s.characterChoices(n) }
	add := ui.InspectionField{Key: "add", Label: x.word("editor.towns.offer.add"), Meaning: x.word("editor.towns.offer.add.hint"),
		Choices: append([]ui.InspectionChoice{x.wordChoice(0, "editor.towns.offer.choose")}, cur(0)...)}
	if book.offerTable() == town.InnTable && len(add.Choices) == 1 {
		add = workspaceText("add", add.Label, "")
		add.Meaning = x.word("editor.handout.npc")
	}
	out = append(out, add)
	for _, r := range off {
		out = append(out, s.offerOffFields(r)...)
	}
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
	for _, r := range shown {
		k := book.offerTable().Key(r)
		prefix := townsOfferName(k)
		group := s.offerGroup(book, d, r)
		_, game := keyed(base, k)
		start := len(out)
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
		if k.Table == town.InnTable {
			out = append(out, s.offerTopicFields(prefix, k.Table, r)...)
			out = append(out, workspaceText(prefix+"town", x.word("editor.handout.townid"), strconv.Itoa(r.Town)))
		} else {
			out = append(out, mission)
		}
		if k.Table == town.InnTable {
			chapter = s.offerStageField(prefix, k.Table, r)
		}
		out = append(out, chapter)
		if k.Table == town.InnTable {
			out = append(out, s.offerFromField(prefix, k.Table, r))
		}
		out = append(out, s.offerConditions(prefix, k.Table, r)...)
		if k.Table != town.InnTable {
			out = append(out, s.tavernQuestFields(prefix, k.Table, r)...)
		}
		if path, section, ok := s.talkAddress(r); ok {
			l := x.editorTextLanguage()
			source, available, err := readTalk(l, path, section)
			switch {
			case !available:
			case err != nil:
				out = append(out, x.pageLine(prefix+"talk."+l, "", err.Error()))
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
		for j := start; j < len(out); j++ {
			out[j].Group = group
		}
	}
	return out
}

// tavernQuestFields are a tavern row's keys of its typed row table beside
// its key and its conditions: the mission row key it names its mission by
// (a write of mission names one), then talk and lasts as the towns file
// writes them, a talk by its bare name.
func (s *mapInspectionEdits) tavernQuestFields(prefix string, table town.OfferTable, r town.OfferRow) []ui.InspectionField {
	x := s.inspector
	out := []ui.InspectionField{{Key: prefix + "missionkey", Label: x.word("editor.towns.offer.key"), ReadOnly: true, Text: true, TextValue: r.MissionKey}}
	for _, k := range []struct{ key, word string }{{"talk", "dialogue"}, {"lasts", "lasts"}} {
		v, _ := mod.OfferValue(table, k.key, r)
		if name, err := strconv.Unquote(v); err == nil {
			v = name
		}
		f := workspaceText(prefix+k.key, x.word("editor.towns.offer."+k.word), v)
		f.Meaning = x.word("editor.towns.offer." + k.word + ".hint")
		out = append(out, f)
	}
	return out
}

func (s *mapInspectionEdits) offerGroup(book *townBook, d *editorModDocument, r town.OfferRow) string {
	x := s.inspector
	if book.offerTable() == town.InnTable {
		return fmt.Sprintf(x.word("editor.towns.inn.group"), s.characterLabel(r.NPC), r.Topic)
	}
	_, entry, _, _ := townValues(book, d, r.Town)
	return fmt.Sprintf(x.word("editor.towns.offer.group"), x.townShown(entry), r.Chapter(), s.characterLabel(r.NPC), s.missionLabel(d, r.Topic))
}

// offerOffFields is the group of a game offer the mod has switched off.
func (s *mapInspectionEdits) offerOffFields(r town.OfferRow) []ui.InspectionField {
	x := s.inspector
	group := fmt.Sprintf(x.word("editor.towns.offer.isoff"), s.offerGroup(s.townsBook(), s.workspace.Project, r))
	return []ui.InspectionField{{Key: townsOfferName(s.townsBook().offerTable().Key(r)) + "drop", Label: x.word("editor.towns.offer.on"), Meaning: x.word("editor.towns.offer.on.hint"), Action: true, Column: 1, Group: group}}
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
		return s.addOffer(w, npc)
	case strings.HasPrefix(key, "town.") && townCatalogTakesLayer(book.catalog):
		_, id, field, ok := modRowKey(key)
		if !ok || field == "" {
			return gone
		}
		if err := s.editTown(w, book, id, field, value); err != nil {
			return err
		}
		_, err := s.missionDraft(w)
		return err
	case strings.HasPrefix(key, "offer.") || strings.HasPrefix(key, "inn."):
		k := town.OfferKey{Table: book.offerTable()}
		ids := []*int{&k.Town, &k.Chapter, &k.NPC}
		prefix := "offer"
		if k.Table == town.InnTable {
			ids, prefix = []*int{&k.Topic, &k.NPC}, "inn"
		}
		kind, id, field, ok := modRowIDs(key, len(ids))
		numbers := strings.Split(id, ".")
		if !ok || field == "" || kind != prefix || len(numbers) != len(ids) {
			return gone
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
	}}, townOfferKind("offer", "town", 3), townOfferKind("inn", "", 2)}}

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
	switch field {
	case "reset":
		if i >= 0 {
			d.TownRecords = slices.Delete(d.TownRecords, i, i+1)
		}
		return nil
	case "on":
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
	case "off":
		if m, ok := s.townNeededBy(w, book, id); ok {
			return s.neededError(s.inspector.word("editor.towns.err.townneeded"), m)
		}
		rec.Off, rec.Entry, rec.Fields = true, town.Entry{ID: id}, []mod.PatchField{{Name: mod.OffField}}
	case "name":
		v := strings.TrimSpace(value)
		if n := utf8.RuneCountInString(v); n > 40 || !utf8.ValidString(v) {
			return errors.New(x.word("editor.towns.err.name"))
		}
		rec.Entry.Name = v
		set("name", v != "" && v != base.Name)
	case "opens":
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 0 {
			return x.modGone("editor.towns.err.gone")
		}
		rec.Entry.OpensAfter = n
		set("opens-after", n != base.OpensAfter)
	case "x", "y":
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

// addOffer adds a tavern offer of character npc in the first chapter the
// character has none, with a talk text in each language.
func (s *mapInspectionEdits) addOffer(w *editorWorkspaceState, npc int) error {
	rows, base, err := s.handoutRows(w)
	if err != nil {
		return err
	}
	main, _ := s.campaignMissions(w.Project)
	book := s.townsBook()
	table := book.offerTable()
	if table == town.InnTable {
		main = book.catalog.IDs()
	}
	for _, n := range main {
		next, err := s.newHandout(rows, n, "add."+string(table), fmt.Sprintf("%d 0", npc))
		if err != nil {
			return err
		}
		if table == town.InnTable {
			for {
				_, used := keyed(rows, table.Key(next))
				_, installed := keyed(base, table.Key(next))
				if !used && !installed {
					break
				}
				next.Topic++
			}
		} else if slices.ContainsFunc(rows, func(r town.OfferRow) bool { return r.Place == "" && r.NPC == npc && r.Chapter() == n }) {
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
		return s.dropTalk(w, r)
	}
	if !slices.Contains([]string{"npc", "mission", "chapter", "won", "from", "town", "kind", "topic", "stages", "global", "globalcmp", "globalvalue", "talk", "when", "lasts"}, field) {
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
