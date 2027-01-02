package game

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// townPick and rowPick are the picks of the graph's town and hand-out nodes:
// what selecting the node names and parsePick reads back.
func townPick(chapter int) string { return "town " + strconv.Itoa(chapter) }

func rowPick(k town.OfferKey) string {
	pick := fmt.Sprintf("row %s %d %d %d %d", k.Table, k.Town, k.Chapter, k.NPC, k.Topic)
	if k.Order != 0 {
		pick += " " + strconv.Itoa(k.Order)
	}
	return pick
}

// parsePick reads a pick: a town's chapter, or a row's key and true. A
// tavern row's order follows the key's other numbers when it is not 0.
func parsePick(p string) (int, town.OfferKey, bool, error) {
	var chapter int
	if _, err := fmt.Sscanf(p, "town %d", &chapter); err == nil {
		return chapter, town.OfferKey{}, false, nil
	}
	var table string
	var k town.OfferKey
	head, order, ordered := p, "", false
	if f := strings.Fields(p); len(f) == 7 {
		head, order, ordered = strings.Join(f[:6], " "), f[6], true
	}
	if _, err := fmt.Sscanf(head, "row %s %d %d %d %d", &table, &k.Town, &k.Chapter, &k.NPC, &k.Topic); err != nil {
		return 0, k, false, fmt.Errorf("no town or hand-out %q", p)
	}
	if ordered {
		n, err := strconv.Atoi(order)
		if err != nil || n == 0 {
			return 0, k, false, fmt.Errorf("no town or hand-out %q", p)
		}
		k.Order = n
	}
	k.Table = town.OfferTable(table)
	return k.Chapter, k, true, nil
}

// cloneOffers is a copy of records that shares no list with them.
func cloneOffers(records []mod.OfferRecord) []mod.OfferRecord {
	if records == nil {
		return nil
	}
	out := make([]mod.OfferRecord, len(records))
	for i, r := range records {
		r.Fields = slices.Clone(r.Fields)
		for _, l := range []*[]int{&r.Row.Stages, &r.Row.Zero, &r.Row.Nonzero, &r.Row.One, &r.Row.Any} {
			*l = slices.Clone(*l)
		}
		r.Row.When = slices.Clone(r.Row.When)
		r.Row.Who.Gear = town.HireGear(mod.RowGear(r.Row.Who.Gear).Clone())
		out[i] = r
	}
	return out
}

// cloneTownRecords is a copy of records that shares no list with them.
func cloneTownRecords(records []mod.TownRecord) []mod.TownRecord {
	if records == nil {
		return nil
	}
	out := make([]mod.TownRecord, len(records))
	for i, r := range records {
		r.Fields = slices.Clone(r.Fields)
		r.Entry.Missions, r.Entry.Cite = slices.Clone(r.Entry.Missions), slices.Clone(r.Entry.Cite)
		r.Entry.MapPoint.Point, r.Entry.MapPoint.Rect = slices.Clone(r.Entry.MapPoint.Point), slices.Clone(r.Entry.MapPoint.Rect)
		out[i] = r
	}
	return out
}

// draftOf is the campaign of the draft w: the one W shows when w is the
// workspace and the graph built it, else admitted now.
func (s *mapInspectionEdits) draftOf(w *editorWorkspaceState) (*campaignFlow, error) {
	if w == s.workspace && s.draftFlow != nil && bytes.Equal(s.flowImage, s.workspaceImage) {
		return s.draftFlow, nil
	}
	return s.missionDraft(w)
}

// handoutRows are the offer rows of the draft w's campaign, merged over
// layer 0, and layer 0, the install's.
func (s *mapInspectionEdits) handoutRows(w *editorWorkspaceState) (rows, base []town.OfferRow, err error) {
	stock := s.inspector.installFlow()
	if stock == nil {
		return nil, nil, wordErr("editor.graph.unbuilt")
	}
	base = stock.campaign.Towns.baseOffers(stock.campaign)
	flow, err := s.draftOf(w)
	if err != nil {
		return nil, nil, err
	}
	if merged := flow.campaign.Towns.offerRows(); merged != nil {
		return merged, base, nil
	}
	return base, base, nil
}

func keyed(rows []town.OfferRow, k town.OfferKey) (town.OfferRow, bool) {
	i := slices.IndexFunc(rows, func(r town.OfferRow) bool { return k.Table.Catalog().Key(r) == k })
	if i < 0 {
		return town.OfferRow{}, false
	}
	return rows[i], true
}

// handoutFields are the fields of the selected town or hand-out: a town adds
// a talk, a shop or a school hand-out; a hand-out shows its building, NPC,
// town, chapter, floor, mission, won missions and talk text, and switches
// off or drops the mod's row.
func (s *mapInspectionEdits) handoutFields() []ui.InspectionField {
	x := s.inspector
	if s.prepareWorkspace() != nil || s.workspace.Project == nil || x.mod == nil {
		return nil
	}
	chapter, k, isRow, err := parsePick(s.handout)
	if err != nil {
		return nil
	}
	line := func(key, text string) ui.InspectionField {
		return x.pageLine(ui.NoteNone, key, "", text)
	}
	if !isRow {
		label := "editor.handout.town"
		if s.townsBook().hasBank() {
			label = "editor.towns.town"
		}
		out := []ui.InspectionField{line("town", fmt.Sprintf(x.word(label), chapter))}
		for _, table := range x.editorTables().handoutBuildings {
			add := "add." + string(table)
			f := workspaceText(add, x.word("editor.handout."+add), "")
			f.Meaning = x.word("editor.handout." + add + ".hint")
			out = append(out, f)
		}
		return out
	}
	rows, base, err := s.handoutRows(s.workspace)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	r, ok := keyed(rows, k)
	if !ok {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "gone", "", x.word("editor.handout.gone"))}
	}
	buildings := x.editorTables().handoutBuildings
	if len(buildings) == 0 {
		return []ui.InspectionField{x.pageLine(ui.NoteInfo, "none", "", x.word("editor.tables.none"))}
	}
	return s.offerRecord(s.workspace, r, k, base).shows()
}

// townOffer is an offer row of either game's tables while a page shows or sets
// it: whether the install holds it, whether the mod switches it off, its when
// list, which the fields of a condition set, and every offer of the draft.
type townOffer struct {
	town.OfferRow
	k         town.OfferKey
	table     offerTableRow
	game, off bool
	when      []town.OfferCondition
	all       []town.OfferRow
}

type offerAt = recordAt[townOffer]

func newTownOffer(r town.OfferRow, k town.OfferKey, base []town.OfferRow) *townOffer {
	_, game := keyed(base, k)
	r.Stages, r.When = slices.Clone(r.Stages), slices.Clone(r.When)
	return &townOffer{OfferRow: r, k: k, table: offerRowOf(k.Table), game: game, when: r.Stated(town.FormWhen)}
}

// offerRecord is row r of key k in the draft w with the hand-out's fields.
func (s *mapInspectionEdits) offerRecord(w *editorWorkspaceState, r town.OfferRow, k town.OfferKey, base []town.OfferRow) *offerAt {
	return &offerAt{fieldAt: fieldAt{s: s, x: s.inspector, project: w.Project, k: kindFiles{s: s, w: w}}, kind: handoutOffers, r: newTownOffer(r, k, base)}
}

// editHandout is row r of key k in the draft w with field key set to value;
// all are the draft's offer rows, the install's and the mod's.
func (s *mapInspectionEdits) editHandout(w *editorWorkspaceState, r town.OfferRow, k town.OfferKey, all []town.OfferRow, key, value string) (town.OfferRow, error) {
	at := s.offerRecord(w, r, k, nil)
	at.r.all = all
	at.value, at.gone = value, handoutOffers.goneOf(key)
	err := at.sets(key)
	return at.r.OfferRow, err
}

// handoutOffers are the fields of the selected hand-out. The values the Towns
// page alone shows are taken too.
var handoutOffers = &recordKind[townOffer]{words: "editor.handout.", gone: func(key string) error { return wordErr("editor.mod.err.packagefield", key) },
	rows: slices.Concat([]fieldRow[townOffer]{
		{key: "building", show: func(at *offerAt) shown {
			buildings := at.x.editorTables().handoutBuildings
			f := at.choice(int64(slices.Index(buildings, at.r.k.Table)))
			for i, t := range buildings {
				f[0].Choices = append(f[0].Choices, at.x.wordChoice(int64(i), "editor.handout.building."+string(t)))
			}
			return f
		}, set: func(at *offerAt) error {
			i, err := at.s.number("building", at.value)
			buildings := at.x.editorTables().handoutBuildings
			if err == nil && (i < 0 || i >= len(buildings)) {
				_, err = at.s.number("building", "")
			}
			if err != nil {
				return err
			}
			oldPlace := at.r.Place
			if at.r.Place = buildings[i].Place(); at.r.Place != "" {
				at.r.NPC = 0
			} else if oldPlace != "" {
				if at.r.NPC == 0 {
					at.r.NPC = at.s.firstTalkNPC()
				}
				mission := ""
				if at.r.Topic > 0 {
					mission = strconv.Itoa(at.r.Topic)
				}
				next, err := at.s.moreHandout(at.r.all, at.r.OfferRow, mission)
				if err != nil {
					return err
				}
				at.r.Order = next.Order
			}
			return nil
		}},
		{key: "npc", when: offerIsTalk, show: func(at *offerAt) shown { return at.number(int64(at.r.NPC)) }, set: setOfferNPC},
	}, offerOrderRows(nil), []fieldRow[townOffer]{offerTownRow(nil)}, offerStageRows(showOfferChapter), []fieldRow[townOffer]{offerFromRow()}, offerConditionRows(),
		showFor(func(o *townOffer) bool { return !o.table.Topics }, fieldRow[townOffer]{key: "mission", show: func(at *offerAt) shown { return at.number(int64(at.r.Topic)) }, set: setOfferMission}),
		showFor(offerHasTopics, offerTopicRows()...),
		[]fieldRow[townOffer]{
			{key: "talk", show: func(at *offerAt) shown { return at.line(ui.NoteNone, at.s.talkLine(at.r.OfferRow)) }},
			{key: "off", show: func(at *offerAt) shown { return at.only(at.r.game, at.button) }, set: func(*offerAt) error { return nil }},
			{key: "remove", show: func(at *offerAt) shown {
				held := slices.ContainsFunc(at.project.Towns, func(o mod.OfferRecord) bool { return o.Key() == at.r.k })
				return at.only(held, at.button)
			}, set: func(*offerAt) error { return nil }},
		}, handoutQuestRows())}

// handoutQuestRows are the quest values the hand-out takes; a topic row shows
// its mission's key, its lifetime and how often it plays.
func handoutQuestRows() []fieldRow[townOffer] {
	rows := offerQuestRows()
	for i := range rows {
		shows := slices.Contains([]string{"missionkey", "lasts", "once"}, rows[i].key)
		showFor(func(o *townOffer) bool { return shows && o.table.Topics }, rows[i:i+1]...)
	}
	return rows
}

func offerIsTalk(o *townOffer) bool { return o.Place == "" }

func offerHasTopics(o *townOffer) bool { return o.table.Topics }

func offerIsQuest(o *townOffer) bool { return o.Place == "" && o.table.Quest }

// showFor is rows shown for the offers when tells alone, and taken for all.
func showFor(when func(o *townOffer) bool, rows ...fieldRow[townOffer]) []fieldRow[townOffer] {
	for i := range rows {
		if show := rows[i].show; show != nil {
			rows[i].show = func(at *offerAt) shown { return at.only(when(at.r), func() shown { return show(at) }) }
		}
	}
	return rows
}

// offerNumber takes the whole number of field key for put.
func offerNumber(key string, put func(o *townOffer, n int)) func(at *offerAt) error {
	return func(at *offerAt) error {
		n, err := at.s.number(key, at.value)
		if err == nil {
			put(at.r, n)
		}
		return err
	}
}

func setOfferNPC(at *offerAt) error {
	return offerNumber("npc", func(o *townOffer, n int) { o.NPC = n })(at)
}

// setOfferMission gives the row its mission, by its number or, a talk row, by
// the key of the mod's mission row.
func setOfferMission(at *offerAt) error {
	if at.r.Place == "" && at.value != "" && strings.Trim(at.value, "-0123456789") != "" {
		return at.s.missionByKey(at.k.w, at.r, at.value)
	}
	return offerNumber("mission", func(o *townOffer, n int) { o.Topic, o.Kind, o.MissionKey = n, town.MissionKind(n), "" })(at)
}

// offerOrderRows are a talk row's place among its NPC record's rows of the
// stage and a tavern's field that adds the next, as add does.
func offerOrderRows(add func(at *offerAt) error) []fieldRow[townOffer] {
	ordered := func(o *townOffer) bool { return o.Place == "" && o.table.Ordered }
	return []fieldRow[townOffer]{
		{key: "order", word: "editor.handout.order", when: offerIsTalk, show: func(at *offerAt) shown { return at.number(int64(at.r.Order)) }, set: func(at *offerAt) error {
			n, err := at.s.number("order", at.value)
			if err == nil && (n < -town.MaxOfferOrder || n > town.MaxOfferOrder) {
				_, err = at.s.number("order", "")
			}
			if err == nil {
				at.r.Order = n
			}
			return err
		}},
		{key: "more", word: "editor.handout.more", when: ordered, show: func(at *offerAt) shown { return at.typed("") }, set: add},
	}
}

// moreHandout is the next row of r's NPC record in r's chapter and town:
// the order after the record's last there, offering mission, its text a
// number; it keeps r's town and chapter or floor.
func (s *mapInspectionEdits) moreHandout(rows []town.OfferRow, r town.OfferRow, mission string) (town.OfferRow, error) {
	m := 0
	if text := strings.TrimSpace(mission); text != "" {
		n, err := s.number("mission", text)
		if err != nil {
			return r, err
		}
		m = n
	}
	next := town.ChapterOffer(r.Town, 0, r.NPC, m)
	next.Stages, next.From = slices.Clone(r.Stages), r.From
	for _, o := range rows {
		if o.Place == "" && o.NPC == r.NPC && o.Town == r.Town && o.Chapter() == r.Chapter() {
			next.Order = max(next.Order, o.Order+1)
		}
	}
	return next, nil
}

// offerStageRows are the chapter of a row, shown as chapter shows it, or the
// stages it lists.
func offerStageRows(chapter func(at *offerAt) shown) []fieldRow[townOffer] {
	return []fieldRow[townOffer]{
		{key: "chapter", word: "editor.handout.chapter", show: func(at *offerAt) shown {
			return at.only(!at.r.table.Topics || at.r.From > 0, func() shown { return chapter(at) })
		}, set: offerNumber("chapter", func(o *townOffer, n int) {
			if o.From > 0 {
				o.From = n
			} else {
				o.Stages = []int{n}
			}
		})},
		{key: "stages", word: "editor.handout.stages", show: func(at *offerAt) shown {
			return at.only(at.r.table.Topics && at.r.From <= 0, func() shown { return at.typed(numberList(at.r.Stages)) })
		}, set: func(at *offerAt) error {
			list, err := at.offerNumbers("stages")
			if err == nil {
				at.r.Stages, at.r.From = list, 0
			}
			return err
		}},
	}
}

func showOfferChapter(at *offerAt) shown { return at.number(int64(at.r.Chapter())) }

// numberList is a list of numbers as a field shows it, and offerNumbers the
// list typed in field key.
func numberList(list []int) string {
	words := make([]string, len(list))
	for i, n := range list {
		words[i] = strconv.Itoa(n)
	}
	return strings.Join(words, ", ")
}

func (at *fieldAt) offerNumbers(key string) ([]int, error) {
	var list []int
	for _, f := range strings.FieldsFunc(at.value, func(c rune) bool { return c == ',' || c == ' ' }) {
		n, err := at.s.number(key, f)
		if err != nil {
			return nil, err
		}
		list = append(list, n)
	}
	return list, nil
}

// offerFromRow is the choice of a row between its stated stages and every
// stage from its one on.
func offerFromRow() fieldRow[townOffer] {
	return fieldRow[townOffer]{key: "from", word: "editor.handout.from", show: func(at *offerAt) shown {
		floor := int64(0)
		if at.r.From > 0 {
			floor = 1
		}
		return at.choice(floor, at.x.wordChoice(0, at.r.table.FromWord), at.x.wordChoice(1, "editor.handout.from.on"))
	}, set: func(at *offerAt) error {
		r, on := at.r, at.value == "1"
		if on == (r.From > 0) {
			return nil
		}
		n := r.Chapter()
		if n == 0 && len(r.Stages) > 0 {
			n = slices.Min(r.Stages)
		}
		if n == 0 {
			n = 1
		}
		if r.Stages, r.From = []int{n}, 0; on {
			r.Stages, r.From = nil, n
		}
		return nil
	}}
}

// offerConditionRows are the fields of the conditions of a row of every table.
// The when list is also taken as the towns file writes it.
func offerConditionRows() []fieldRow[townOffer] {
	return slices.Concat([]fieldRow[townOffer]{{key: "won", word: "editor.handout.won", show: func(at *offerAt) shown {
		var listed []int
		for _, c := range at.r.Stated(town.FormWon) {
			listed = append(listed, c.Won)
		}
		return at.typed(numberList(listed))
	}, set: func(at *offerAt) error {
		list, err := at.offerNumbers("won")
		if err != nil {
			return err
		}
		var won []town.OfferCondition
		for _, n := range list {
			won = append(won, town.OfferCondition{Won: n})
		}
		at.r.State(town.FormWon, won...)
		return nil
	}}}, offerGlobalRows(nil, true, func(o *townOffer) town.OfferGlobal { return o.Global() }, func(at *offerAt, g town.OfferGlobal) error {
		var stated []town.OfferCondition
		if g.Set() {
			stated = append(stated, town.OfferCondition{Global: g})
		}
		at.r.State(town.FormGlobal, stated...)
		return nil
	}), []fieldRow[townOffer]{
		offerHeroRow(town.FormClass), offerHeroRow(town.FormSex), offerWhenRow(),
		{key: "addwhen", word: "editor.towns.when.add", show: func(at *offerAt) shown {
			return at.choice(0, append([]ui.InspectionChoice{at.x.wordChoice(0, "editor.towns.when.add.choose")}, at.s.conditionKindChoices()...)...)
		}, set: func(at *offerAt) error {
			if at.value == "" || at.value == "0" {
				return nil
			}
			c, err := at.s.newCondition(at.k.w, at.r.OfferRow, at.value)
			if err != nil {
				return err
			}
			at.r.when = append(at.r.when, c)
			return stateOfferWhen(at)
		}},
		{key: "when", set: func(at *offerAt) error { return readOfferWhen(at, at.value) }},
	})
}

// offerWhenRow is the when list of a row, whose conditions count from 1.
func offerWhenRow() fieldRow[townOffer] {
	f := under(1, func(o *townOffer) *[]town.OfferCondition { return &o.when }, offerConditions)
	set := f.set
	f.set = func(at *offerAt) error {
		if err := set(at); err != nil {
			return err
		}
		return stateOfferWhen(at)
	}
	return f
}

// stateOfferWhen gives the row its when list read back as the towns file reads
// it (readOfferWhen), so a condition the file refuses is refused in its words.
func stateOfferWhen(at *offerAt) error {
	at.r.State(town.FormWhen, at.r.when...)
	text, _ := mod.OfferValue(at.s.townsBook().offerTable().Of(at.r.OfferRow), "when", at.r.OfferRow)
	return readOfferWhen(at, strings.TrimSpace(text))
}

func readOfferWhen(at *offerAt, text string) error {
	r := &at.r.OfferRow
	r.State(town.FormWhen)
	if text != "" {
		if err := mod.SetOfferValue(at.s.townsBook().offerTable().Of(*r), "when", text, r); err != nil {
			return err
		}
	}
	for i := range r.When {
		if r.When[i].Global.Set() && r.When[i].Form == town.FormWhen {
			r.When[i].Global.Mod = at.k.w.Package.ID
		}
	}
	return nil
}

// offerHeroRow is the choice of the starting hero's class or sex, by form,
// that a row is offered for, any hero when it states none: the mission form's
// heroField over the row's class or sex key.
func offerHeroRow(form string) fieldRow[townOffer] {
	return fieldRow[townOffer]{key: form, show: func(at *offerAt) shown {
		word := ""
		if text, ok := mod.OfferValue(at.s.townsBook().offerTable().Of(at.r.OfferRow), form, at.r.OfferRow); ok {
			word, _ = strconv.Unquote(text)
		}
		f := at.x.heroField(form, word)
		f.Key, f.Column = at.key, 0
		return shown{f}
	}, set: func(at *offerAt) error {
		word, ok := heroWord(form, at.value)
		if !ok {
			return wordErr("editor.towns.when.err.value", at.value)
		}
		if at.r.State(form); word == "" {
			return nil
		}
		return mod.SetOfferValue(at.s.townsBook().offerTable().Of(at.r.OfferRow), form, strconv.Quote(word), &at.r.OfferRow)
	}}
}

// offerGlobalRows are the fields of a global condition a record when tells
// holds at of, shown when the mod declares a global or the condition names
// one: the global, with a choice of none where none is true, then its
// comparison and value; put takes it back.
func offerGlobalRows[R any](when func(r *R) bool, none bool, of func(r *R) town.OfferGlobal, put func(at *recordAt[R], g town.OfferGlobal) error) []fieldRow[R] {
	// part is a field of a global picked, whose number n set takes; false for
	// one out of its bounds.
	part := func(key, word string, show func(at *recordAt[R], g town.OfferGlobal) shown, set func(g *town.OfferGlobal, n int32) bool) fieldRow[R] {
		return fieldRow[R]{key: key, word: word, when: when, show: func(at *recordAt[R]) shown {
			g := of(at.r)
			return at.only(g.Set(), func() shown { return show(at, g) })
		}, set: func(at *recordAt[R]) error {
			g := of(at.r)
			if !g.Set() {
				return wordErr("editor.handout.global.err")
			}
			n, err := strconv.ParseInt(at.value, 10, 32)
			if err != nil || !set(&g, int32(n)) {
				return wordErr("editor.handout.global.err.number")
			}
			return put(at, g)
		}}
	}
	return []fieldRow[R]{
		{key: "global", word: "editor.handout.global", when: when, show: func(at *recordAt[R]) shown {
			g, declared := of(at.r), at.x.modGlobalList(at.work())
			if len(declared) == 0 && !g.Set() {
				return nil
			}
			f := at.choice(int64(g.ID))
			if none {
				f[0].Choices = append(f[0].Choices, at.x.wordChoice(0, "editor.handout.global.none"))
			}
			for _, d := range declared {
				f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(d.ID), d.Name))
			}
			if g.Set() && !slices.ContainsFunc(declared, func(d mod.Global) bool { return d.ID == g.ID }) {
				f[0].Choices = append(f[0].Choices, at.x.textChoice(f[0].Value, fmt.Sprintf(at.x.word("editor.handout.global.missing"), g.ID)))
			}
			return f
		}, set: func(at *recordAt[R]) error {
			n, err := strconv.ParseInt(at.value, 10, 32)
			g := of(at.r)
			switch {
			case err == nil && n == 0:
				g = town.OfferGlobal{}
			case err == nil && at.x.mod != nil && slices.ContainsFunc(at.x.modGlobalList(at.k.w), func(d mod.Global) bool { return int64(d.ID) == n }):
				g.Mod, g.ID = at.x.mod.id, int32(n)
			default:
				return wordErr("editor.handout.global.err")
			}
			return put(at, g)
		}},
		part("globalcmp", "editor.handout.global.cmp", func(at *recordAt[R], g town.OfferGlobal) shown { return at.choice(int64(g.Cmp), at.s.cmpChoices()...) },
			func(g *town.OfferGlobal, n int32) bool { g.Cmp = n; return n >= 0 && n <= scriptprofile.MaxCompare }),
		part("globalvalue", "editor.handout.global.value", func(at *recordAt[R], g town.OfferGlobal) shown { return at.number(int64(g.Value)) },
			func(g *town.OfferGlobal, n int32) bool { g.Value = n; return true }),
	}
}

// cmpChoices are the script comparisons by word.
func (s *mapInspectionEdits) cmpChoices() []ui.InspectionChoice {
	var out []ui.InspectionChoice
	for c := int64(0); c <= scriptprofile.MaxCompare; c++ {
		id, _ := ui.CmpWordID(c)
		out = append(out, s.inspector.wordChoice(c, id))
	}
	return out
}

// offerTopicRows are the topic of a row keyed by one and its kind.
func offerTopicRows() []fieldRow[townOffer] {
	return []fieldRow[townOffer]{
		{key: "topic", word: "editor.handout.topic", show: func(at *offerAt) shown { return at.number(int64(at.r.Topic)) },
			set: offerNumber("topic", func(o *townOffer, n int) { o.Topic, o.MissionKey = n, "" })},
		{key: "kind", word: "editor.handout.kind", show: func(at *offerAt) shown {
			return at.choice(int64(at.r.Kind), at.x.wordChoice(town.OfferTalk, "editor.handout.building.inn"), at.x.wordChoice(town.OfferMission, "editor.handout.mission"))
		}, set: offerNumber("kind", func(o *townOffer, n int) {
			if o.Kind = n; n != town.OfferMission {
				o.MissionKey = ""
			}
		})},
	}
}

// talkLine says which text file the tavern row r speaks in its chapter and
// whether the mod or the install holds it.
func (s *mapInspectionEdits) talkLine(r town.OfferRow) string {
	x := s.inspector
	path, section, ok := s.talkAddress(r)
	if !ok {
		return x.word("editor.handout.talk.none")
	}
	shown := path
	if section != "" {
		shown += " #" + section
	}
	if x.mod.loaded != nil {
		for _, f := range x.mod.loaded.Files.Files {
			if mod.FoldAddress(f.Address) == mod.FoldAddress(path) {
				return fmt.Sprintf(x.word("editor.handout.talk.mod"), shown, f.File)
			}
		}
	}
	if x.archives != nil && x.archives.Containers != nil {
		if installText(x.archives.Containers, townDialogueSource.named(path), TextCode{}).ok {
			return fmt.Sprintf(x.word("editor.handout.talk.install"), shown)
		}
	}
	return fmt.Sprintf(x.word("editor.handout.talk.missing"), shown)
}

// setHandoutField selects a town or hand-out ("select", no edit), or makes
// one edit of the selected one a draft step: a field of its row, a new row
// of a town, switching an install row off or dropping the mod's row. The
// edited draft passes the game's check or is refused with its words.
func (s *mapInspectionEdits) setHandoutField(key, value string) (*ui.InspectionDocument, error) {
	if key == "select" {
		if _, _, _, err := parsePick(value); err != nil {
			return nil, err
		}
		s.handout = value
		return nil, nil
	}
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if s.workspace.Project == nil || s.inspector.mod == nil {
		return nil, wordErr("editor.graph.readonly")
	}
	if err := s.modPageGate(); err != nil {
		return nil, err
	}
	if _, _, _, err := parsePick(s.handout); err != nil {
		return nil, err
	}
	pick := s.handout
	doc, err := s.changeWorkspace(func(w *editorWorkspaceState) (err error) {
		pick, err = s.editHandoutPick(w, pick, key, value)
		return err
	})
	if err == nil {
		s.handout = pick
	}
	return doc, err
}

// WriteModHandout sets fields, in order, of the town or hand-out of pick as
// the Graph page's pick fields set them, as one edit: an add field of a
// town makes a hand-out the later fields then set. It answers the pick of
// the hand-out the write leaves, which the Graph page then holds selected.
func (s *mapInspectionEdits) WriteModHandout(pick string, fields []ui.ModField) (_ string, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return "", nil, err
	}
	if s.workspace.Project == nil || s.inspector.mod == nil {
		return "", nil, wordErr("editor.graph.readonly")
	}
	if err := s.modPageGate(); err != nil {
		return "", nil, err
	}
	if _, _, _, err := parsePick(pick); err != nil {
		return "", nil, err
	}
	at := pick
	doc, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		trial := s.editsOver(w)
		for _, f := range fields {
			next, err := trial.editHandoutPick(w, at, f.Key, f.Value)
			if err != nil {
				return err
			}
			at = next
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	s.handout = at
	return at, doc, nil
}

// editHandoutPick sets key of the town or hand-out of pick in w to value
// as the Graph page's pick fields do, and answers the pick of the hand-out
// the edit leaves selected.
func (s *mapInspectionEdits) editHandoutPick(w *editorWorkspaceState, pick, key, value string) (string, error) {
	chapter, k, isRow, err := parsePick(pick)
	if err != nil {
		return pick, err
	}
	rows, base, err := s.handoutRows(w)
	if err != nil {
		return pick, err
	}
	var before, next town.OfferRow
	op := key
	if !isRow {
		next, err = s.newHandout(rows, chapter, key, value)
	} else {
		r, ok := keyed(rows, k)
		if !ok {
			return pick, wordErr("editor.handout.gone")
		}
		before = r
		if key == "more" && r.Place == "" && offerRowOf(k.Table).Ordered {
			// The NPC record's next row is a new row beside this one.
			next, err = s.moreHandout(rows, r, value)
			isRow, op = false, "add"
		} else {
			next, err = s.editHandout(w, r, k, rows, key, value)
		}
	}
	if err != nil {
		return pick, err
	}
	if op == "building" && before.Equal(next) {
		return pick, nil
	}
	if op == "order" && k.Table.Key(next) != k {
		if _, used := keyed(rows, k.Table.Key(next)); used {
			return pick, wordErr("editor.handout.order.taken", next.NPC, next.Order)
		}
	}
	_, held := keyed(base, k)
	if !isRow {
		k.Table = s.townsBook().offerTable()
	}
	pick, err = s.putHandout(w, rows, k, isRow, held, next, op)
	if err != nil {
		return pick, err
	}
	if isRow {
		after := next
		if op == "off" || op == "remove" {
			after = town.OfferRow{}
		}
		if err := s.moveOfferTalk(w, before, after); err != nil {
			return pick, err
		}
	}
	moved := isRow && next.Place == "" && next.Talk.Name == "" &&
		before.Topic == next.Topic && before.Kind == next.Kind && k.Table.Key(next) != k
	if (offerRowOf(k.Table).Topics || key == "more" || moved) && op != "off" && op != "remove" {
		if err := s.ensureTalk(w, next); err != nil {
			return pick, err
		}
	}
	_, err = s.missionDraft(w)
	return pick, err
}

// number reads a whole number of field key.
func (s *mapInspectionEdits) number(key, value string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		if key == "town" {
			key = "townid"
		}
		return 0, wordErr("editor.handout.err.number", wordRef("editor.handout."+key))
	}
	return n, nil
}

// newHandout is the row an add field of the town of chapter makes: in the
// town of the chapter's first row, else the chapter town, in that chapter.
func (s *mapInspectionEdits) newHandout(rows []town.OfferRow, chapter int, key, value string) (town.OfferRow, error) {
	place, ok := strings.CutPrefix(key, "add.")
	table := town.OfferTable(place)
	if !ok || !slices.Contains(s.inspector.editorTables().handoutBuildings, table) {
		return town.OfferRow{}, wordErr("editor.mod.err.packagefield", key)
	}
	fields := strings.Fields(value)
	want := 1
	if table.Place() == "" {
		want = 2
	}
	var n []int
	for _, f := range fields {
		v, err := strconv.Atoi(f)
		if err != nil {
			break
		}
		n = append(n, v)
	}
	if len(fields) != want || len(n) != want {
		return town.OfferRow{}, wordErr("editor.handout." + key + ".hint")
	}
	id := chapterTown
	if offerRowOf(table).Topics {
		id, chapter = chapter, 0
	} else {
		at := stageCensus(chapter)
		if i := slices.IndexFunc(rows, func(r town.OfferRow) bool { return r.Town > 0 && at.admits(r) }); i >= 0 {
			id = rows[i].Town
		}
	}
	npc, topic := 0, n[0]
	if table.Place() == "" {
		npc, topic = n[0], n[1]
	}
	r := town.ChapterOffer(id, chapter, npc, topic)
	r.Place = table.Place()
	return r, nil
}

// offerQuestRows are a talk row's values beside its key and its conditions. A
// row keyed by topic has no payment and no lifetime.
func offerQuestRows() []fieldRow[townOffer] {
	return []fieldRow[townOffer]{
		{key: "missionkey", word: "editor.towns.offer.key", when: offerIsTalk, show: func(at *offerAt) shown {
			f := at.choice(0, at.x.wordChoice(0, "editor.towns.offer.key.none"))
			for _, m := range at.project.Missions {
				if m.Key != "" && !m.Off && m.Number > 0 {
					f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(m.Number), m.Key))
				}
			}
			if at.r.MissionKey != "" {
				f[0].Value = int64(at.r.Topic)
			}
			return f
		}, set: func(at *offerAt) error {
			// The key of the mod's mission row of that number, 0 by its number.
			key := at.value
			if n, err := strconv.Atoi(key); err == nil {
				if n == 0 {
					at.r.MissionKey = ""
					return nil
				}
				i := slices.IndexFunc(at.project.Missions, func(m mod.Mission) bool { return m.Number == n && m.Key != "" && !m.Off })
				if i < 0 {
					return wordErr("editor.towns.err.missionkey", key)
				}
				key = at.project.Missions[i].Key
			}
			return at.s.missionByKey(at.k.w, at.r, key)
		}},
		showFor(offerIsTalk, offerDialogueChoice("talk", "editor.towns.offer.dialogue", "editor.towns.offer.dialogue.none", offerTalk))[0],
		{key: "payment", word: "editor.towns.offer.payment", when: offerIsQuest, show: func(at *offerAt) shown {
			return at.number(int64(at.s.questPayment(at.project, at.r.OfferRow)))
		}, set: func(at *offerAt) error {
			n, err := at.whole(0, mod.MaxMissionPayment, wordErr("editor.towns.err.payment", mod.MaxMissionPayment))
			if err != nil {
				return err
			}
			i := questMission(at.project, at.r.OfferRow)
			if i < 0 {
				return wordErr("editor.towns.err.paymentmission")
			}
			if n == 0 {
				at.project.Missions[i].Payment = nil
				return nil
			}
			m, err := at.s.makeRow(at.k.w, i)
			if err == nil {
				m.Payment = &n
			}
			return err
		}},
		showFor(offerIsTalk, offerDialogueOpen("talkopen", "talk", offerTalk))[0],
		{key: "speaker", word: "editor.towns.offer.speaker", when: offerIsTalk, show: showOfferSpeaker, set: func(at *offerAt) error {
			n, err := strconv.Atoi(at.value)
			if at.value == "" || err == nil && n == 0 {
				at.r.Speaker = 0
				return nil
			}
			if err != nil || !slices.ContainsFunc(at.s.modSpeakerRecords(), func(sp mod.Speaker) bool { return int(sp.ID) == n }) {
				return wordErr("editor.towns.err.speaker", at.value)
			}
			at.r.Speaker = n
			return nil
		}},
		{key: "lasts", word: "editor.towns.offer.lasts", when: offerIsTalk, show: func(at *offerAt) shown {
			lasts, _ := mod.OfferValue(at.r.k.Table, "lasts", at.r.OfferRow)
			return at.typed(lasts)
		}, set: func(at *offerAt) error {
			at.r.Lasts = 0
			return setOfferQuest(at, "lasts", at.value)
		}},
		{key: "once", word: "editor.towns.offer.once", when: offerIsTalk, show: func(at *offerAt) shown {
			v := int64(0)
			if at.r.Once {
				v = 1
			}
			return at.choice(v, at.x.wordChoices("editor.towns.offer.once.every", "editor.towns.offer.once.on")...)
		}, set: func(at *offerAt) error {
			// The page's choice gives 0 or 1, the file true or false.
			if !slices.Contains([]string{"", "0", "false", "1", "true"}, at.value) {
				return wordErr("editor.towns.err.once", at.value)
			}
			at.r.Once = at.value == "1" || at.value == "true"
			return nil
		}},
	}
}

func offerTalk(r *town.OfferRow) *town.TalkDialogue { return &r.Talk }

// offerDialogueChoice is the choice of the mod's dialogue a row names under
// key, the one of names; none is the word of a row that names none.
func offerDialogueChoice(key, word, none string, of func(r *town.OfferRow) *town.TalkDialogue) fieldRow[townOffer] {
	return fieldRow[townOffer]{key: key, word: word, show: func(at *offerAt) shown {
		f := at.choice(0, at.x.wordChoice(0, none))
		names, now := at.offerTalks(), of(&at.r.OfferRow).Name
		for i, name := range names {
			f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(i+1), name))
		}
		if now == "" {
			return f
		}
		if f[0].Value = int64(slices.Index(names, now) + 1); f[0].Value == 0 {
			f[0].Value = int64(len(names) + 1)
			f[0].Choices = append(f[0].Choices, at.x.textChoice(f[0].Value, fmt.Sprintf(at.x.word("editor.towns.offer.dialogue.missing"), now)))
		}
		return f
	}, set: func(at *offerAt) error {
		// Its bare name or its number in the mod's dialogue folder.
		text := at.value
		if n, err := strconv.Atoi(text); err == nil {
			names := at.offerTalks()
			switch {
			case n == 0:
				text = ""
			case n > 0 && n <= len(names):
				text = names[n-1]
			default:
				return wordErr("editor.towns.err.talkname", text)
			}
		}
		if *of(&at.r.OfferRow) = (town.TalkDialogue{}); text == "" {
			return nil
		}
		table := offerQuestTable
		if at.r.table.Hires {
			table = at.r.table.Table
		}
		if err := mod.SetOfferValue(table, key, strconv.Quote(text), &at.r.OfferRow); err != nil {
			return err
		}
		of(&at.r.OfferRow).Mod = at.k.w.Package.ID
		return nil
	}}
}

// offerDialogueOpen is the button under field of, which opens the dialogue the
// row names in the dialogue window and writes nothing.
func offerDialogueOpen(key, field string, of func(r *town.OfferRow) *town.TalkDialogue) fieldRow[townOffer] {
	return fieldRow[townOffer]{key: key, word: "editor.towns.offer.dialogue.open", show: func(at *offerAt) shown {
		name := of(&at.r.OfferRow).Name
		if name == "" {
			return nil
		}
		f := at.action()
		f[0].Of, f[0].Dialogue = at.prefix+field, ui.DialogueRef{Folder: mod.ModDialogs, Name: name}
		return f
	}}
}

// offerTalks are the names of the mod's dialogues a row may speak.
func (at *fieldAt) offerTalks() []string {
	return once(at, "talks", func() []string { return at.s.talkNames(at.work()) })
}

// setOfferQuest gives the row the value of key as the towns file writes it,
// none for "".
func setOfferQuest(at *offerAt, key, text string) error {
	if text == "" {
		return nil
	}
	if err := mod.SetOfferValue(offerQuestTable, key, text, &at.r.OfferRow); err != nil {
		return err
	}
	if at.r.Talk.Name != "" {
		at.r.Talk.Mod = at.k.w.Package.ID
	}
	return nil
}

// missionByKey gives row r the mission row of key of the open mod by that key,
// as the towns file names it.
func (s *mapInspectionEdits) missionByKey(w *editorWorkspaceState, r *townOffer, key string) error {
	if err := mod.SetOfferValue(offerQuestTable, "mission", strconv.Quote(key), &r.OfferRow); err != nil {
		return err
	}
	i := slices.IndexFunc(w.Project.Missions, func(m mod.Mission) bool { return m.Key == key && !m.Off })
	if i < 0 {
		return wordErr("editor.towns.err.missionkey", key)
	}
	r.Topic, r.Kind = w.Project.Missions[i].Number, town.OfferMission
	return nil
}

// putHandout writes the edit op of the row of key old (none for a new row;
// held when the install holds it) as next into w's offer records and
// answers the pick of the row it leaves selected. A row whose key changes
// leaves an install row switched off and a mod row replaced in its place.
func (s *mapInspectionEdits) putHandout(w *editorWorkspaceState, rows []town.OfferRow, old town.OfferKey, isRow, held bool, next town.OfferRow, op string) (string, error) {
	d := w.Project
	at := func(k town.OfferKey) int {
		return slices.IndexFunc(d.Towns, func(r mod.OfferRecord) bool { return r.Key() == k })
	}
	put := func(i int, r mod.OfferRecord) {
		r.Mod, r.File = w.Package.ID, mod.TownsFile
		if i >= 0 {
			r.Source, r.TownDefault = d.Towns[i].Source, d.Towns[i].TownDefault
			d.Towns[i] = r
			return
		}
		d.Towns = append(d.Towns, r)
	}
	table := old.Table.Catalog().Of(next)
	key := table.Key(next)
	if offerRowOf(table).Topics && op != "remove" && op != "off" && (!isRow || key != old) {
		if _, used := keyed(rows, key); used {
			return "", wordErr("editor.handout.duplicate", key.NPC, key.Topic)
		}
		if slots := s.townsBook().catalog.HeroSlots; slots != nil {
			next.When = slices.DeleteFunc(slices.Clone(next.When), func(c town.OfferCondition) bool {
				switch c.Hero {
				case town.HeroWarrior:
					next.Zero = append(slices.Clone(next.Zero), slots.Mage)
				case town.HeroMale:
					next.Zero = append(slices.Clone(next.Zero), slots.Female)
				case town.HeroMage:
					next.Nonzero = append(slices.Clone(next.Nonzero), slots.Mage)
				case town.HeroFemale:
					next.Nonzero = append(slices.Clone(next.Nonzero), slots.Female)
				default:
					return false
				}
				return true
			})
		}
	}
	switch {
	case op == "remove":
		if i := at(old); i >= 0 {
			d.Towns = slices.Delete(d.Towns, i, i+1)
		}
		return rowPick(old), nil
	case op == "off":
		put(at(old), mod.OfferRecordOf(old.Table, next, true))
		return rowPick(old), nil
	case offerRowOf(table).Topics && key == old && isRow:
		i := at(key)
		rec := mod.OfferRecordOf(table, next, false)
		if i >= 0 || held {
			rec.Fields = nil
			if i >= 0 {
				rec.Fields = slices.Clone(d.Towns[i].Fields)
			}
			field := op
			switch op {
			case "building":
				return rowPick(key), nil
			case "chapter", "from", "stages":
				rec.Fields = slices.DeleteFunc(rec.Fields, func(f mod.PatchField) bool { return f.Name == "stages" || f.Name == "from" })
				field = "stages"
				if next.From > 0 {
					field = "from"
				}
			case "npc", "topic":
				return rowPick(key), nil
			case "mission", "missionkey", "kind":
				rec.Fields = slices.DeleteFunc(rec.Fields, func(f mod.PatchField) bool { return f.Name == "mission" || f.Name == "kind" })
				if field = "kind"; next.MissionKey != "" {
					field = "mission"
				}
			case "global", "globalcmp", "globalvalue", town.FormClass, town.FormSex, "order", "lasts":
				stated := next.Global().Set()
				field = "global"
				switch op {
				case town.FormClass, town.FormSex:
					field, stated = op, len(next.Stated(op)) > 0
				case "order", "lasts":
					field = op
					_, stated = mod.OfferValue(table, op, next)
				}
				if rec.Fields = slices.DeleteFunc(rec.Fields, func(f mod.PatchField) bool { return f.Name == field }); !stated {
					if len(rec.Fields) == 0 && i >= 0 {
						d.Towns = slices.Delete(d.Towns, i, i+1)
					} else if len(rec.Fields) > 0 {
						put(i, rec)
					}
					return rowPick(key), nil
				}
			}
			if !slices.ContainsFunc(rec.Fields, func(f mod.PatchField) bool { return f.Name == field }) {
				rec.Fields = append(rec.Fields, mod.PatchField{Name: field})
			}
		}
		put(i, rec)
		return rowPick(key), nil
	case !isRow || key == old:
		put(at(key), mod.OfferRecordOf(table, next, false))
		return rowPick(key), nil
	}
	i, to := at(old), at(key)
	switch {
	case held:
		gone := town.ChapterOffer(old.Town, old.Chapter, old.NPC, old.Topic)
		gone.Order = old.Order
		put(i, mod.OfferRecordOf(old.Table, gone, true))
		i = at(key)
	case i >= 0 && (old.Table != key.Table || to >= 0 && d.Towns[to].Off):
		d.Towns = slices.Delete(d.Towns, i, i+1)
		i = at(key)
		// Moving back can restore the original row without a patch.
		if stock := s.inspector.installFlow(); stock != nil && i >= 0 && d.Towns[i].Off {
			base, ok := keyed(stock.campaign.Towns.baseOffers(stock.campaign), key)
			if ok && base.Equal(next) {
				d.Towns = slices.Delete(d.Towns, i, i+1)
				return rowPick(key), nil
			}
		}
	}
	put(i, mod.OfferRecordOf(table, next, false))
	return rowPick(key), nil
}
