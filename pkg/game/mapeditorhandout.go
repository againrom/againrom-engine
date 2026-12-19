package game

import (
	"bytes"
	"errors"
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
		return nil, nil, errors.New(s.inspector.word("editor.graph.unbuilt"))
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
	building := int64(slices.Index(buildings, k.Table))
	var choices []ui.InspectionChoice
	for i, t := range buildings {
		choices = append(choices, x.wordChoice(int64(i), "editor.handout.building."+string(t)))
	}
	out := []ui.InspectionField{{Key: "building", Label: x.word("editor.handout.building"), Value: building, Choices: choices}}
	if r.Place == "" {
		out = append(out, workspaceText("npc", x.word("editor.handout.npc"), strconv.Itoa(r.NPC)))
	}
	if r.Place == "" && offerRowOf(k.Table).Ordered {
		out = append(out, s.offerOrderFields("", r)...)
	}
	out = append(out, s.offerTownField("", k.Table, r), s.offerStageField("", k.Table, r), s.offerFromField("", k.Table, r))
	out = append(out, s.offerConditions("", k.Table, r)...)
	out = append(out, s.offerTopicFields("", k.Table, r)...)
	if r.Place == "" {
		out = append(out, line("talk", s.talkLine(r)))
	}
	if _, held := keyed(base, k); held {
		out = append(out, ui.InspectionField{Key: "off", Label: x.word("editor.handout.off"), Action: true})
	}
	if slices.ContainsFunc(s.workspace.Project.Towns, func(o mod.OfferRecord) bool { return o.Key() == k }) {
		out = append(out, ui.InspectionField{Key: "remove", Label: x.word("editor.handout.remove"), Action: true})
	}
	return out
}

// offerOrderFields are a tavern talk row's place among its NPC record's
// rows of the chapter and the field that adds the record's next row.
func (s *mapInspectionEdits) offerOrderFields(prefix string, r town.OfferRow) []ui.InspectionField {
	x := s.inspector
	order := workspaceText(prefix+"order", x.word("editor.handout.order"), strconv.Itoa(r.Order))
	order.Meaning = x.word("editor.handout.order.hint")
	more := workspaceText(prefix+"more", x.word("editor.handout.more"), "")
	more.Meaning = x.word("editor.handout.more.hint")
	return []ui.InspectionField{order, more}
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

func (s *mapInspectionEdits) offerStageField(prefix string, table town.OfferTable, r town.OfferRow) ui.InspectionField {
	if !offerRowOf(table).Topics || r.From > 0 {
		return workspaceText(prefix+"chapter", s.inspector.word("editor.handout.chapter"), strconv.Itoa(r.Chapter()))
	}
	var stages []string
	for _, n := range r.Stages {
		stages = append(stages, strconv.Itoa(n))
	}
	f := workspaceText(prefix+"stages", s.inspector.word("editor.handout.stages"), strings.Join(stages, ", "))
	f.Meaning = s.inspector.word("editor.handout.stages.hint")
	return f
}

// offerFromField is the choice of row r between its stated stages and every
// stage from its one on.
func (s *mapInspectionEdits) offerFromField(prefix string, table town.OfferTable, r town.OfferRow) ui.InspectionField {
	x := s.inspector
	floor := int64(0)
	if r.From > 0 {
		floor = 1
	}
	exact := offerRowOf(table).FromWord
	return ui.InspectionField{Key: prefix + "from", Label: x.word("editor.handout.from"), Value: floor, Choices: []ui.InspectionChoice{
		x.wordChoice(0, exact),
		x.wordChoice(1, "editor.handout.from.on")}}
}

// offerConditions are the one builder of the fields of a row's conditions,
// for a row of every table: the won missions, the global condition and the
// when list, each condition of it by its kind's fields (conditionFields)
// under when.N, numbered from 1, then the field that adds one.
func (s *mapInspectionEdits) offerConditions(prefix string, table town.OfferTable, r town.OfferRow) []ui.InspectionField {
	x := s.inspector
	var listed []string
	for _, c := range r.Stated(town.FormWon) {
		listed = append(listed, strconv.Itoa(c.Won))
	}
	won := workspaceText(prefix+"won", x.word("editor.handout.won"), strings.Join(listed, ", "))
	won.Meaning = x.word("editor.handout.won.hint")
	out := append([]ui.InspectionField{won}, s.offerGlobalFields(prefix, r.Global(), true)...)
	out = append(out, s.offerHeroField(prefix, town.FormClass, r), s.offerHeroField(prefix, town.FormSex, r))
	for i, c := range r.Stated(town.FormWhen) {
		out = append(out, s.conditionFields(prefix+"when."+strconv.Itoa(i+1)+".", i+1, r, c)...)
	}
	add := ui.InspectionField{Key: prefix + "addwhen", Label: x.word("editor.towns.when.add"), Meaning: x.word("editor.towns.when.add.hint"),
		Choices: append([]ui.InspectionChoice{x.wordChoice(0, "editor.towns.when.add.choose")}, s.conditionKindChoices()...)}
	return append(out, add)
}

// offerHeroField is the choice of the starting hero's class or sex, by form,
// that row r is offered for, any hero when it states none: the mission form's
// heroField over the row's class or sex key.
func (s *mapInspectionEdits) offerHeroField(prefix, form string, r town.OfferRow) ui.InspectionField {
	word := ""
	if text, ok := mod.OfferValue(s.townsBook().offerTable().Of(r), form, r); ok {
		word, _ = strconv.Unquote(text)
	}
	f := s.inspector.heroField(form, word)
	f.Key, f.Column = prefix+form, 0
	return f
}

// offerGlobalFields are the fields of a global condition g, when the mod
// declares a global or g names one: the global by name, with a choice of
// none when none holds, then, once one is picked, the comparison by word
// and the value.
func (s *mapInspectionEdits) offerGlobalFields(prefix string, g town.OfferGlobal, none bool) []ui.InspectionField {
	x := s.inspector
	declared := x.modGlobalList(s.workspace)
	if len(declared) == 0 && !g.Set() {
		return nil
	}
	pick := ui.InspectionField{Key: prefix + "global", Label: x.word("editor.handout.global"), Meaning: x.word("editor.handout.global.hint"), Value: int64(g.ID)}
	if none {
		pick.Choices = []ui.InspectionChoice{x.wordChoice(0, "editor.handout.global.none")}
	}
	for _, d := range declared {
		pick.Choices = append(pick.Choices, x.textChoice(int64(d.ID), d.Name))
	}
	if g.Set() && !slices.ContainsFunc(declared, func(d mod.Global) bool { return d.ID == g.ID }) {
		pick.Choices = append(pick.Choices, x.textChoice(pick.Value, fmt.Sprintf(x.word("editor.handout.global.missing"), g.ID)))
	}
	if !g.Set() {
		return []ui.InspectionField{pick}
	}
	cmp := ui.InspectionField{Key: prefix + "globalcmp", Label: x.word("editor.handout.global.cmp"), Value: int64(g.Cmp), Choices: s.cmpChoices()}
	return []ui.InspectionField{pick, cmp, workspaceText(prefix+"globalvalue", x.word("editor.handout.global.value"), strconv.Itoa(int(g.Value)))}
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

// editOfferGlobal is global condition g with field key set to value:
// global picks a global the open mod declares in w or none, globalcmp a
// comparison code and globalvalue the value.
func (s *mapInspectionEdits) editOfferGlobal(w *editorWorkspaceState, g town.OfferGlobal, key, value string) (town.OfferGlobal, error) {
	x := s.inspector
	n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32)
	switch {
	case key == "global" && err == nil && n == 0:
		g = town.OfferGlobal{}
	case key == "global" && err == nil && x.mod != nil && slices.ContainsFunc(x.modGlobalList(w), func(d mod.Global) bool { return int64(d.ID) == n }):
		g.Mod, g.ID = x.mod.id, int32(n)
	case key == "global" || !g.Set():
		return g, errors.New(x.word("editor.handout.global.err"))
	case key == "globalcmp" && err == nil && n >= 0 && n <= scriptprofile.MaxCompare:
		g.Cmp = int32(n)
	case key == "globalvalue" && err == nil:
		g.Value = int32(n)
	default:
		return g, errors.New(x.word("editor.handout.global.err.number"))
	}
	return g, nil
}

func (s *mapInspectionEdits) offerTopicFields(prefix string, table town.OfferTable, r town.OfferRow) []ui.InspectionField {
	x := s.inspector
	if !offerRowOf(table).Topics {
		return []ui.InspectionField{workspaceText(prefix+"mission", x.word("editor.handout.mission"), strconv.Itoa(r.Topic))}
	}
	return []ui.InspectionField{workspaceText(prefix+"topic", x.word("editor.handout.topic"), strconv.Itoa(r.Topic)),
		{Key: prefix + "kind", Label: x.word("editor.handout.kind"), Value: int64(r.Kind), Choices: []ui.InspectionChoice{
			x.wordChoice(town.OfferTalk, "editor.handout.building.inn"),
			x.wordChoice(town.OfferMission, "editor.handout.mission")}}}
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
		return nil, errors.New(s.inspector.word("editor.graph.readonly"))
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
		return "", nil, errors.New(s.inspector.word("editor.graph.readonly"))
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
			return pick, errors.New(s.inspector.word("editor.handout.gone"))
		}
		before = r
		if key == "more" && r.Place == "" && offerRowOf(k.Table).Ordered {
			// The NPC record's next row is a new row beside this one.
			next, err = s.moreHandout(rows, r, value)
			isRow, op = false, "add"
		} else {
			next, err = s.editHandout(w, r, key, value)
		}
	}
	if err != nil {
		return pick, err
	}
	if op == "order" && k.Table.Key(next) != k {
		if _, used := keyed(rows, k.Table.Key(next)); used {
			return pick, fmt.Errorf(s.inspector.word("editor.handout.order.taken"), next.NPC, next.Order)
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
	if (offerRowOf(k.Table).Topics || key == "more") && op != "off" && op != "remove" {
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
		return 0, fmt.Errorf(s.inspector.word("editor.handout.err.number"), s.inspector.word("editor.handout."+key))
	}
	return n, nil
}

// newHandout is the row an add field of the town of chapter makes: in the
// town of the chapter's first row, else the chapter town, in that chapter.
func (s *mapInspectionEdits) newHandout(rows []town.OfferRow, chapter int, key, value string) (town.OfferRow, error) {
	place, ok := strings.CutPrefix(key, "add.")
	table := town.OfferTable(place)
	if !ok || !slices.Contains(s.inspector.editorTables().handoutBuildings, table) {
		return town.OfferRow{}, fmt.Errorf(s.inspector.word("editor.mod.err.packagefield"), key)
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
		return town.OfferRow{}, errors.New(s.inspector.word("editor.handout." + key + ".hint"))
	}
	id := chapterTown
	if offerRowOf(table).Topics {
		id, chapter = chapter, 0
	} else {
		at := innState{every: true, stage: chapter}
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

// editHandout is row r of the draft w with field key set to value.
func (s *mapInspectionEdits) editHandout(w *editorWorkspaceState, r town.OfferRow, key, value string) (town.OfferRow, error) {
	r.Stages, r.When = slices.Clone(r.Stages), slices.Clone(r.When)
	switch key {
	case "off", "remove":
		return r, nil
	case "global", "globalcmp", "globalvalue":
		g, err := s.editOfferGlobal(w, r.Global(), key, value)
		if err != nil {
			return r, err
		}
		var stated []town.OfferCondition
		if g.Set() {
			stated = append(stated, town.OfferCondition{Global: g})
		}
		r.State(town.FormGlobal, stated...)
	case "building":
		i, err := s.number(key, value)
		buildings := s.inspector.editorTables().handoutBuildings
		if err == nil && (i < 0 || i >= len(buildings)) {
			_, err = s.number(key, "")
		}
		if err != nil {
			return r, err
		}
		r.Place = buildings[i].Place()
		if r.Place != "" {
			r.NPC = 0
		}
	case "from":
		on := strings.TrimSpace(value) == "1"
		if on == (r.From > 0) {
			return r, nil
		}
		n := r.Chapter()
		if n == 0 && len(r.Stages) > 0 {
			n = slices.Min(r.Stages)
		}
		if n == 0 {
			n = 1
		}
		r.Stages, r.From = []int{n}, 0
		if on {
			r.Stages, r.From = nil, n
		}
	case "won", "stages":
		var list []int
		var won []town.OfferCondition
		for _, f := range strings.FieldsFunc(value, func(c rune) bool { return c == ',' || c == ' ' }) {
			n, err := s.number(key, f)
			if err != nil {
				return r, err
			}
			list, won = append(list, n), append(won, town.OfferCondition{Won: n})
		}
		if key == "won" {
			r.State(town.FormWon, won...)
		} else {
			r.Stages, r.From = list, 0
		}
	case town.FormClass, town.FormSex:
		word, ok := s.inspector.editorTables().heroWord(key, value)
		if !ok {
			return r, fmt.Errorf(s.inspector.word("editor.towns.when.err.value"), value)
		}
		r.State(key)
		if word != "" {
			if err := mod.SetOfferValue(s.townsBook().offerTable().Of(r), key, strconv.Quote(word), &r); err != nil {
				return r, err
			}
		}
	case "addwhen":
		text := strings.TrimSpace(value)
		if text == "" || text == "0" {
			return r, nil
		}
		c, err := s.newCondition(w, r, text)
		if err != nil {
			return r, err
		}
		r.State(town.FormWhen, append(r.Stated(town.FormWhen), c)...)
		return s.conditionsRead(w, r)
	case "when":
		r.State(town.FormWhen)
		if text := strings.TrimSpace(value); text != "" {
			if err := mod.SetOfferValue(s.townsBook().offerTable().Of(r), key, text, &r); err != nil {
				return r, err
			}
		}
		for i := range r.When {
			if r.When[i].Global.Set() && r.When[i].Form == town.FormWhen {
				r.When[i].Global.Mod = w.Package.ID
			}
		}
	case "talk", "lasts", "once", "missionkey", "speaker", "payment":
		if r.Place != "" || !offerRowOf(s.townsBook().offerTable()).Quest {
			return r, fmt.Errorf(s.inspector.word("editor.mod.err.packagefield"), key)
		}
		return s.tavernQuestValue(w, r, key, strings.TrimSpace(value))
	case "town":
		if text := strings.TrimSpace(value); r.Place == "" && offerRowOf(s.townsBook().offerTable()).Quest && (text == "" || text == "0") {
			r.Town = mod.TavernTownDefault
			return r, nil
		}
		n, err := s.number(key, value)
		if err != nil {
			return r, err
		}
		r.Town = n
	case "order":
		if r.Place != "" || !offerRowOf(s.townsBook().offerTable()).Ordered {
			return r, fmt.Errorf(s.inspector.word("editor.mod.err.packagefield"), key)
		}
		n, err := s.number(key, value)
		if err == nil && (n < -town.MaxOfferOrder || n > town.MaxOfferOrder) {
			_, err = s.number(key, "")
		}
		if err != nil {
			return r, err
		}
		r.Order = n
	case "npc", "chapter", "mission", "topic", "kind":
		if text := strings.TrimSpace(value); key == "mission" && r.Place == "" && text != "" && strings.Trim(text, "-0123456789") != "" {
			return s.missionByKey(w, r, text)
		}
		n, err := s.number(key, value)
		if err != nil {
			return r, err
		}
		switch key {
		case "kind":
			r.Kind = n
		case "topic":
			r.Topic = n
		case "npc":
			r.NPC = n
		case "chapter":
			if r.From > 0 {
				r.From = n
			} else {
				r.Stages = []int{n}
			}
		default:
			r.Topic, r.Kind, r.MissionKey = n, town.MissionKind(n), ""
		}
	default:
		if cond, ok := strings.CutPrefix(key, "when."); ok {
			return s.editCondition(w, r, cond, strings.TrimSpace(value))
		}
		return r, fmt.Errorf(s.inspector.word("editor.mod.err.packagefield"), key)
	}
	return r, nil
}

// tavernQuestValue is tavern row r with key talk, lasts, once, missionkey,
// speaker or payment set to text as the towns file writes it. A talk is its
// bare name or its number in the mod's dialogue folder (talkNames), empty
// text takes the key out; missionkey names the mission by the key of the
// mod's mission row of that number, 0 by its number; once is the page's 0
// or 1; payment is the campaign mission row's Payment, 0 to
// mod.MaxMissionPayment, and needs a campaign mission row of the mod.
func (s *mapInspectionEdits) tavernQuestValue(w *editorWorkspaceState, r town.OfferRow, key, text string) (town.OfferRow, error) {
	x := s.inspector
	switch key {
	case "payment":
		n, err := strconv.Atoi(text)
		if err != nil || n < 0 || n > mod.MaxMissionPayment {
			return r, fmt.Errorf(x.word("editor.towns.err.payment"), mod.MaxMissionPayment)
		}
		m := questMission(w.Project, r)
		if m == nil {
			return r, errors.New(x.word("editor.towns.err.paymentmission"))
		}
		if n == 0 {
			m.Payment = nil
		} else {
			v := n
			m.Payment = &v
		}
		return r, nil
	case "missionkey":
		n, err := strconv.Atoi(text)
		if err != nil {
			return s.missionByKey(w, r, text)
		}
		if n == 0 {
			r.MissionKey = ""
			return r, nil
		}
		i := slices.IndexFunc(w.Project.Missions, func(m mod.Mission) bool { return m.Number == n && m.Key != "" && !m.Off })
		if i < 0 {
			return r, fmt.Errorf(x.word("editor.towns.err.missionkey"), text)
		}
		return s.missionByKey(w, r, w.Project.Missions[i].Key)
	case "once":
		// The page's choice gives 0 or 1, the file true or false.
		switch text {
		case "", "0", "false":
			r.Once = false
		case "1", "true":
			r.Once = true
		default:
			return r, fmt.Errorf(x.word("editor.towns.err.once"), text)
		}
		return r, nil
	case "speaker":
		n, err := strconv.Atoi(text)
		if text == "" || err == nil && n == 0 {
			r.Speaker = 0
			return r, nil
		}
		if err != nil || !slices.ContainsFunc(s.modSpeakerRecords(), func(sp mod.Speaker) bool { return int(sp.ID) == n }) {
			return r, fmt.Errorf(x.word("editor.towns.err.speaker"), text)
		}
		r.Speaker = n
		return r, nil
	}
	switch key {
	case "talk":
		if n, err := strconv.Atoi(text); err == nil {
			names := s.talkNames(w)
			switch {
			case n == 0:
				text = ""
			case n > 0 && n <= len(names):
				text = names[n-1]
			default:
				return r, fmt.Errorf(x.word("editor.towns.err.talkname"), text)
			}
		}
		if r.Talk = (town.TalkDialogue{}); text != "" {
			text = strconv.Quote(text)
		}
	default:
		r.Lasts = 0
	}
	if text == "" {
		return r, nil
	}
	if err := mod.SetOfferValue(offerQuestTable, key, text, &r); err != nil {
		return r, err
	}
	if r.Talk.Name != "" {
		r.Talk.Mod = w.Package.ID
	}
	return r, nil
}

// missionByKey is tavern row r naming the mission row of key of the open
// mod by that key, as the towns file names it.
func (s *mapInspectionEdits) missionByKey(w *editorWorkspaceState, r town.OfferRow, key string) (town.OfferRow, error) {
	if err := mod.SetOfferValue(offerQuestTable, "mission", strconv.Quote(key), &r); err != nil {
		return r, err
	}
	i := slices.IndexFunc(w.Project.Missions, func(m mod.Mission) bool { return m.Key == key && !m.Off })
	if i < 0 {
		return r, fmt.Errorf(s.inspector.word("editor.towns.err.missionkey"), key)
	}
	r.Topic, r.Kind = w.Project.Missions[i].Number, town.OfferMission
	return r, nil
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
			return "", fmt.Errorf(s.inspector.word("editor.handout.duplicate"), key.NPC, key.Topic)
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
			case "global", "globalcmp", "globalvalue", town.FormClass, town.FormSex:
				stated := next.Global().Set()
				field = "global"
				if op == town.FormClass || op == town.FormSex {
					field, stated = op, len(next.Stated(op)) > 0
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
	i := at(old)
	switch {
	case held:
		gone := town.ChapterOffer(old.Town, old.Chapter, old.NPC, old.Topic)
		gone.Order = old.Order
		put(i, mod.OfferRecordOf(old.Table, gone, true))
		i = at(key)
	case i >= 0 && old.Table != key.Table:
		// The file's table names the place: the old row leaves and the
		// row of the new table is added.
		d.Towns = slices.Delete(d.Towns, i, i+1)
		i = at(key)
	}
	put(i, mod.OfferRecordOf(table, next, false))
	return rowPick(key), nil
}
