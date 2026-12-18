package game

import (
	"fmt"
	"slices"
	"strconv"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// companionsAddKey is the Companions page's adder.
const companionsAddKey = "newjoin"

// joinCampaign is the install's campaign, nil when the install has none.
func (x *MapInspector) joinCampaign() *Campaign {
	flow := x.installFlow()
	if flow == nil || len(flow.campaign.Chapters) == 0 {
		return nil
	}
	return &flow.campaign
}

// joinGrants are the companions the town of chapter ch grants.
func joinGrants(c *Campaign, ch int) []int {
	var out []int
	if c == nil {
		return out
	}
	for _, id := range c.Chapters[ch].AddHero {
		if c.townGrants(id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// joinChapters are the chapters whose town grants a companion, ascending.
func joinChapters(c *Campaign) []int {
	var out []int
	if c == nil {
		return out
	}
	for ch := range c.Chapters {
		if len(joinGrants(c, ch)) > 0 {
			out = append(out, ch)
		}
	}
	slices.Sort(out)
	return out
}

// joinProblem is why the campaign cannot run condition j, in the page's
// words, or "" when it can or there is no campaign to ask.
func (x *MapInspector) joinProblem(j mod.CompanionJoin) string {
	c := x.joinCampaign()
	if c == nil || j.Off {
		return ""
	}
	if _, ok := c.Chapters[j.Chapter]; !ok {
		return fmt.Sprintf(x.word("editor.companions.err.chapter"), j.Chapter)
	}
	if !slices.Contains(joinGrants(c, j.Chapter), j.Companion) {
		return fmt.Sprintf(x.word("editor.companions.err.grant"), j.Chapter, j.Companion)
	}
	if !slices.Contains(c.chapter(j.Chapter).InnNPC, j.Talk) {
		return fmt.Sprintf(x.word("editor.companions.err.talk"), j.Chapter, j.Talk)
	}
	return ""
}

// companionsRows is the Companions page as rows: written whole, and its
// save gate, which refuses a join condition the campaign cannot run, naming
// the row.
var companionsRows = pageRows{kinds: []pageKind{placedKind("join", func(d mod.Data) int { return len(d.Companions.Joins) })},
	draft: (*mapInspectionEdits).companionsDraft, files: heldFiles(mod.CompanionsFile), save: "editor.companions.err.save",
	check: func(s *mapInspectionEdits, held mod.Data) error {
		x := s.inspector
		for _, j := range held.Companions.Joins {
			if p := x.joinProblem(j); p != "" {
				return fmt.Errorf(x.word("editor.companions.err.save"), s.joinName(j), p)
			}
		}
		return nil
	}}

// joinBuilding is the building a conversation happens in, in the page's
// words; a building without a word stays as the file names it.
func (x *MapInspector) joinBuilding(name string) string {
	if name == mod.BuildingTavern {
		return x.word("editor.companions.building.tavern")
	}
	return name
}

// joinName names a condition by its companion and chapter.
func (s *mapInspectionEdits) joinName(j mod.CompanionJoin) string {
	return fmt.Sprintf(s.inspector.word("editor.companions.name"), s.characterLabel(j.Companion), j.Chapter)
}

// joinChoices are the choices of numbers vals, with cur when it is none of
// them.
func (x *MapInspector) joinChoices(vals []int, cur int, label func(int) string) []ui.InspectionChoice {
	if cur > 0 && !slices.Contains(vals, cur) {
		vals = append(slices.Clone(vals), cur)
	}
	out := make([]ui.InspectionChoice, len(vals))
	for i, v := range vals {
		out[i] = x.textChoice(int64(v), label(v))
	}
	return out
}

// companionsFields is W's Companions page: the Add button, then each
// condition's chapter, companion, tavern conversation and removal.
func (s *mapInspectionEdits) companionsFields() []ui.InspectionField {
	return s.companionsFieldsUnder(nil)
}

// companionsFieldsUnder is companionsFields with each condition's fields
// under its group if groupOf is set, each group headed by a Companion line;
// nil groupOf keeps each condition under its own name.
func (s *mapInspectionEdits) companionsFieldsUnder(groupOf func(mod.CompanionJoin) string) []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	held, err := s.heldRows(project, nil, mod.CompanionsFile)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	out := []ui.InspectionField{{Key: companionsAddKey, Label: x.word("editor.companions.add"), Meaning: x.word("editor.companions.add.help"), Action: true, Column: 1}}
	// With no companion left to add, the button would only refuse: the page
	// says why in its place.
	if s.addJoin(&mod.CompanionData{Joins: slices.Clone(held.Companions.Joins)}) != nil {
		out[0] = x.pageLine(ui.NoteWarning, companionsAddKey, "", x.word("editor.companions.err.none"))
	}
	c := x.joinCampaign()
	chapterLabel := func(v int) string { return fmt.Sprintf(x.word("editor.companions.chapter.value"), v) }
	number := func(key, label, hint string, v int, vals []int, name func(int) string) ui.InspectionField {
		var f ui.InspectionField
		if c != nil && len(vals) > 0 {
			f = ui.InspectionField{Key: key, Label: label, Value: int64(v), Choices: x.joinChoices(vals, v, name)}
		} else {
			f = workspaceText(key, label, strconv.Itoa(v))
		}
		f.Meaning = hint
		return f
	}
	seen := map[string]bool{}
	for i, j := range held.Companions.Joins {
		key := "join." + strconv.Itoa(i) + "."
		group := s.joinName(j)
		if groupOf != nil {
			group = groupOf(j)
		}
		start := len(out)
		if groupOf != nil && !seen[group] {
			seen[group] = true
			head := x.pageLine(ui.NoteNone, key+"head", group, x.word("editor.companions.companion"))
			head.Label, head.Meaning = x.word("editor.companions.companion"), x.word("editor.characters.companions")
			out = append(out, head)
		}
		if j.Off {
			out = append(out, x.pageLine(ui.NoteInfo, key+"off", "", x.word("editor.companions.isoff")))
		} else {
			talks := []int(nil)
			if c != nil {
				talks = c.chapter(j.Chapter).InnNPC
			}
			out = append(out,
				number(key+"chapter", x.word("editor.companions.chapter"), x.word("editor.companions.chapter.help"), j.Chapter, joinChapters(c), chapterLabel),
				number(key+"companion", x.word("editor.companions.companion"), x.word("editor.companions.companion.help"), j.Companion, joinGrants(c, j.Chapter), s.characterLabel),
				x.pageLine(ui.NoteInfo, key+"building", "", fmt.Sprintf(x.word("editor.companions.building"), x.joinBuilding(j.Building))),
				number(key+"talk", x.word("editor.companions.talk"), x.word("editor.companions.talk.help"), j.Talk, talks, s.characterLabel))
			if p := x.joinProblem(j); p != "" {
				out = append(out, x.pageLine(ui.NoteWarning, key+"state", "", fmt.Sprintf(x.word("editor.companions.state"), p)))
			}
		}
		out = append(out, ui.InspectionField{Key: key + "remove", Label: x.word("editor.companions.remove"), Meaning: x.word("editor.companions.remove.help"), Action: true, Column: 1})
		for k := start; k < len(out); k++ {
			out[k].Group = group
		}
	}
	return out
}

// editJoins is one draft step of the companions file in the project w.
func (s *mapInspectionEdits) editJoins(w *editorWorkspaceState, edit func(*mod.CompanionData) error) error {
	return kindFiles{s: s, w: w}.editRows(nil, []string{mod.CompanionsFile}, func(d *mod.Data) error { return edit(&d.Companions) })
}

// setCompanionsField makes one edit of the Companions page a draft step.
func (s *mapInspectionEdits) setCompanionsField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, s.companionsEdit)
}

func (s *mapInspectionEdits) companionsEdit(key, value string) (*ui.InspectionDocument, error) {
	return s.editKind(func(k kindFiles) error { return s.companionsDraft(k, key, value) })
}

// companionsDraft is the Companions page's edit of key to value in the
// draft step k.
func (s *mapInspectionEdits) companionsDraft(k kindFiles, key, value string) error {
	x := s.inspector
	gone := x.modGone("editor.companions.err.gone", key)
	if key == companionsAddKey {
		return s.editJoins(k.w, func(d *mod.CompanionData) error { return s.addJoin(d) })
	}
	kind, i, field, ok := modRowKey(key)
	if !ok || kind != "join" {
		return gone
	}
	return s.editJoins(k.w, func(d *mod.CompanionData) error {
		if i >= len(d.Joins) {
			return gone
		}
		return s.editJoin(d, i, field, value, gone)
	})
}

// joinFree reports whether no condition but index skip names the companion of
// the chapter.
func joinFree(joins []mod.CompanionJoin, skip, chapter, companion int) bool {
	for n, j := range joins {
		if n != skip && j.Chapter == chapter && j.Companion == companion {
			return false
		}
	}
	return true
}

// addJoin appends a condition for the first companion a town grants that has
// none, tavern conversation first of its chapter's; without a campaign, the
// first free numbers.
func (s *mapInspectionEdits) addJoin(d *mod.CompanionData) error {
	x := s.inspector
	c := x.joinCampaign()
	chapter, companion, talk := 1, 1, 1
	if c != nil {
		found := false
		for _, ch := range joinChapters(c) {
			for _, id := range joinGrants(c, ch) {
				if !found && joinFree(d.Joins, -1, ch, id) {
					chapter, companion, found = ch, id, true
				}
			}
		}
		if !found {
			return fmt.Errorf("%s", x.word("editor.companions.err.none"))
		}
		if talks := c.chapter(chapter).InnNPC; len(talks) > 0 {
			talk = talks[0]
		}
	} else {
		for !joinFree(d.Joins, -1, chapter, companion) {
			companion++
		}
	}
	d.Joins = append(d.Joins, mod.CompanionJoin{Key: joinKey(d.Joins, chapter, companion), Chapter: chapter, Companion: companion,
		Building: mod.BuildingTavern, Talk: talk})
	return nil
}

// editJoin makes the edit of field of condition i.
func (s *mapInspectionEdits) editJoin(d *mod.CompanionData, i int, field, value string, gone error) error {
	x := s.inspector
	if field == "remove" {
		d.Joins = slices.Delete(d.Joins, i, i+1)
		return nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > mod.MaxJoinNumber {
		return fmt.Errorf(x.word("editor.companions.err.number"), 1, mod.MaxJoinNumber)
	}
	j := &d.Joins[i]
	if j.Off {
		return gone
	}
	set := func(name string) {
		if fields := j.PatchFields(); !slices.ContainsFunc(fields, func(f mod.PatchField) bool { return f.Name == name }) {
			j.Fields = append(slices.Clone(fields), mod.PatchField{Name: name, Line: j.Line})
		}
	}
	switch field {
	case "chapter":
		j.Chapter = n
		if c := x.joinCampaign(); c != nil {
			// A companion or conversation the new chapter lacks gives way to its first.
			if grants := joinGrants(c, n); len(grants) > 0 && !slices.Contains(grants, j.Companion) {
				j.Companion = grants[0]
			}
			if talks := c.chapter(n).InnNPC; len(talks) > 0 && !slices.Contains(talks, j.Talk) {
				j.Talk = talks[0]
				set("talk")
			}
		}
	case "companion":
		j.Companion = n
	case "talk":
		j.Talk = n
		set("talk")
	default:
		return gone
	}
	if !joinFree(d.Joins, i, j.Chapter, j.Companion) {
		return fmt.Errorf(x.word("editor.companions.err.twice"), s.joinName(*j))
	}
	return nil
}

// joinKey is a key no condition holds: join_<chapter>_<companion>, with the
// next free numeric suffix when that is taken.
func joinKey(joins []mod.CompanionJoin, chapter, companion int) string {
	base := fmt.Sprintf("join_%d_%d", chapter, companion)
	key := base
	for n := 2; slices.ContainsFunc(joins, func(j mod.CompanionJoin) bool { return j.Key == key }); n++ {
		key = fmt.Sprintf("%s_%d", base, n)
	}
	return key
}
