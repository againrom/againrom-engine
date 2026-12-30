package game

import (
	"fmt"
	"slices"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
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
	if c == nil && x.joinsFixed() {
		c = &Campaign{}
	}
	if c == nil || j.Off {
		return ""
	}
	if err := joinConditionRefusal(campaignOf(x.archives.Game()), *c, j); err != nil {
		return x.contextError(err)
	}
	return ""
}

// joinsFixed reports an open install whose campaign takes no condition.
func (x *MapInspector) joinsFixed() bool {
	return x.archives != nil && x.archives.Containers != nil && fixesJoins(campaignOf(x.archives.Game()))
}

type joinAt = recordAt[mod.CompanionJoin]

// companionsRows is the Companions page. Its save gate refuses a join
// condition the campaign cannot run, naming the row.
var companionsRows = pageRows{files: heldFiles(mod.CompanionsFile), save: "editor.companions.err.save", records: []pageRecords{
	joinAdder, joinRecords(func(at *joinAt) string { return at.s.joinName(*at.r) })},
	check: func(s *mapInspectionEdits, held mod.Data) error {
		x := s.inspector
		for _, j := range held.Companions.Joins {
			if p := x.joinProblem(j); p != "" {
				return wordErr("editor.companions.err.save", s.joinName(j), p)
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

// joinAdder is the Add button of the join conditions. With no companion left
// to add, or in a campaign that fixes the joins, it would only refuse: the
// page says why in its place.
var joinAdder = &recordKind[mod.Data]{words: "editor.companions.", find: pageData, writes: []string{mod.CompanionsFile}, rows: []fieldRow[mod.Data]{
	{key: companionsAddKey, word: "add", show: func(at *pageAt) shown {
		if at.x.joinsFixed() {
			return at.line(ui.NoteInfo, at.x.word("editor.companions.err.fixed"))
		}
		if at.s.addJoin(&mod.CompanionData{Joins: slices.Clone(at.d.Companions.Joins)}) != nil {
			return at.line(ui.NoteWarning, at.x.word("editor.companions.err.none"))
		}
		return at.action()
	}, set: func(at *pageAt) error { return at.s.addJoin(&at.d.Companions) }}}}

// joinRecords are the join conditions, each under head, after first.
func joinRecords(head func(at *joinAt) string, first ...fieldRow[mod.CompanionJoin]) *recordKind[mod.CompanionJoin] {
	return &recordKind[mod.CompanionJoin]{pageKind: pageKind{name: "join"}, words: "editor.companions.", head: head,
		writes: []string{mod.CompanionsFile},
		list:   func(at *fieldAt) *[]mod.CompanionJoin { return &at.d.Companions.Joins },
		isOff:  func(j *mod.CompanionJoin) bool { return j.Off },
		rows: append(first, []fieldRow[mod.CompanionJoin]{
			{key: "off", word: "isoff", off: true, when: func(j *mod.CompanionJoin) bool { return j.Off }, show: (*joinAt).says},
			{key: "chapter", show: func(at *joinAt) shown {
				return at.joinNumber(at.r.Chapter, joinChapters(at.x.joinCampaign()), func(v int) string { return fmt.Sprintf(at.x.word("editor.companions.chapter.value"), v) })
			}, set: joinSetter(func(at *joinAt, n int) {
				at.r.Chapter = n
				if c := at.x.joinCampaign(); c != nil {
					// A companion or conversation the new chapter lacks gives way to its first.
					if grants := joinGrants(c, n); len(grants) > 0 && !slices.Contains(grants, at.r.Companion) {
						at.r.Companion = grants[0]
					}
					if talks := c.chapter(n).InnNPC; len(talks) > 0 && !slices.Contains(talks, at.r.Talk) {
						at.r.Talk = talks[0]
						at.r.SetField("talk")
					}
				}
			})},
			{key: "companion", show: func(at *joinAt) shown {
				return at.joinNumber(at.r.Companion, joinGrants(at.x.joinCampaign(), at.r.Chapter), at.s.characterLabel)
			}, set: joinSetter(func(at *joinAt, n int) { at.r.Companion = n })},
			{key: "building", show: func(at *joinAt) shown {
				return at.line(ui.NoteInfo, fmt.Sprintf(at.label(), at.x.joinBuilding(at.r.Building)))
			}},
			{key: "talk", show: func(at *joinAt) shown {
				var talks []int
				if c := at.x.joinCampaign(); c != nil {
					talks = c.chapter(at.r.Chapter).InnNPC
				}
				return at.joinNumber(at.r.Talk, talks, at.s.characterLabel)
			}, set: joinSetter(func(at *joinAt, n int) {
				at.r.Talk = n
				at.r.SetField("talk")
			})},
			{key: "state", show: func(at *joinAt) shown {
				if p := at.x.joinProblem(*at.r); p != "" {
					return at.line(ui.NoteWarning, fmt.Sprintf(at.label(), p))
				}
				return nil
			}},
			{key: "remove", off: true, show: (*joinAt).action, set: removeRecord[mod.CompanionJoin]},
		}...)}
}

// joinNumber is a field of the number v: a choice of vals, each labelled by
// name, where the install's campaign has any.
func (at *fieldAt) joinNumber(v int, vals []int, name func(int) string) shown {
	if len(vals) == 0 {
		return withBounds(at.number(int64(v)), 1, mod.MaxJoinNumber)
	}
	return at.choice(int64(v), at.x.joinChoices(vals, v, name)...)
}

// joinSetter takes a number for set; two conditions never name one companion
// of a chapter.
func joinSetter(set func(at *joinAt, n int)) func(at *joinAt) error {
	return func(at *joinAt) error {
		n, err := at.whole(1, mod.MaxJoinNumber, wordErr("editor.companions.err.number", 1, mod.MaxJoinNumber))
		if err != nil {
			return err
		}
		set(at, n)
		if !joinFree(*at.list, at.i, at.r.Chapter, at.r.Companion) {
			return wordErr("editor.companions.err.twice", at.s.joinName(*at.r))
		}
		return nil
	}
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
	if x.joinsFixed() {
		return wordErr("editor.companions.err.fixed")
	}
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
			return wordErr("editor.companions.err.none")
		}
		if talks := c.chapter(chapter).InnNPC; len(talks) > 0 {
			talk = talks[0]
		}
	} else {
		for !joinFree(d.Joins, -1, chapter, companion) {
			companion++
		}
	}
	j := mod.CompanionJoin{Key: joinKey(d.Joins, chapter, companion), Chapter: chapter, Companion: companion, Building: mod.BuildingTavern, Talk: talk}
	for _, f := range []string{"key", "building", "talk"} {
		j.SetField(f)
	}
	d.Joins = append(d.Joins, j)
	return nil
}

// joinKey is a key no condition holds: join_<chapter>_<companion>, with the
// next free numeric suffix when that is taken.
func joinKey(joins []mod.CompanionJoin, chapter, companion int) string {
	base := fmt.Sprintf("join_%d_%d", chapter, companion)
	return namefold.Suffix{Join: "_", First: 2}.Free(base, func(key string) bool {
		return slices.ContainsFunc(joins, func(j mod.CompanionJoin) bool { return j.Key == key })
	})
}
