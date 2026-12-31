package game

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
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
// words, or "" when it can or there is no campaign to ask. inn are the offer
// rows of a campaign of inns.
func (x *MapInspector) joinProblem(j mod.CompanionJoin, inn []town.OfferRow) string {
	c := x.joinCampaign()
	if c == nil && x.joinsAtInn() {
		c = &Campaign{}
	}
	if c == nil || j.Off {
		return ""
	}
	err := joinConditionRefusal(x.edition(), *c, j)
	if err == nil && x.joinsAtInn() {
		err = innTalkRefusal(inn, j)
	}
	if err != nil {
		return x.contextError(err)
	}
	return ""
}

// edition is the edition of the open install.
func (x *MapInspector) edition() base.Edition { return x.archives.Game().Edition() }

// joinsAtInn reports an open install whose companions join at an inn's talk.
func (x *MapInspector) joinsAtInn() bool {
	return x.archives != nil && x.archives.Containers != nil && joinsAtInn(x.edition())
}

// innRows are the offer rows a join of a campaign of inns waits on: the
// draft's campaign's. While the draft does not build, those the mod was opened
// with, or the install's, and the draft's own as it writes them. None in
// another campaign.
func (s *mapInspectionEdits) innRows() []town.OfferRow {
	x := s.inspector
	if !x.joinsAtInn() {
		return nil
	}
	drafted := s.workspace != nil && s.workspace.Project != nil
	if drafted {
		if rows, _, err := s.handoutRows(s.workspace); err == nil && rows != nil {
			return rows
		}
	}
	rows := townBookOf(x.archives.Base.Profile).offerRows()
	if x.mod != nil && x.mod.flow != nil {
		if opened := x.mod.flow.campaign.Towns.offerRows(); opened != nil {
			rows = opened
		}
	}
	if !drafted {
		return rows
	}
	d := s.workspace.Project
	own := cloneOffers(d.Towns)
	if err := mod.NumberOffers(s.workspace.Package.ID, mod.TownsFile, d.data().Missions, own); err != nil {
		return rows
	}
	rows = slices.Clone(rows)
	for _, r := range own {
		if !r.Off && r.Table == town.InnTable {
			rows = append(rows, r.Row)
		}
	}
	return rows
}

// innRows are the page's, read once for a page shown.
func (at *fieldAt) innRows() []town.OfferRow { return once(at, "innrows", at.s.innRows) }

// innChoices are the numbers of answers over the inn talks of rows at stage,
// ascending.
func innChoices(rows []town.OfferRow, stage int, of func(town.OfferRow) int) []int {
	var out []int
	for _, r := range innTalks(rows, stage) {
		if n := of(r); n > 0 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func innSpeakers(rows []town.OfferRow, stage int) []int {
	return innChoices(rows, stage, func(r town.OfferRow) int { return r.NPC })
}

func innTopics(rows []town.OfferRow, stage, npc int) []int {
	return innChoices(rows, stage, func(r town.OfferRow) int {
		if r.NPC != npc {
			return 0
		}
		return r.Topic
	})
}

// innStages are the stages of a campaign of inns one of whose talks a
// companion can join at.
func innStages(rows []town.OfferRow) []int {
	var out []int
	for n := mainMissionStride; campaignStage(n); n += mainMissionStride {
		if len(innTalks(rows, n)) > 0 {
			out = append(out, n)
		}
	}
	return out
}

// seatInnJoin gives condition j of a campaign of inns a talk its stage has: its
// own while the stage has it, else the companion's, else the first. With no
// talk there the numbers of the pair stand in, and the page says what is wrong.
func seatInnJoin(j *mod.CompanionJoin, rows []town.OfferRow) {
	if npcs := innSpeakers(rows, j.Chapter); len(npcs) > 0 && !slices.Contains(npcs, j.Talk) {
		j.Talk = npcs[0]
		if slices.Contains(npcs, j.Companion) {
			j.Talk = j.Companion
		}
	}
	if topics := innTopics(rows, j.Chapter, j.Talk); len(topics) > 0 && !slices.Contains(topics, j.Topic) {
		j.Topic = topics[0]
	}
	j.Talk, j.Topic = cmp.Or(j.Talk, j.Companion), cmp.Or(j.Topic, j.Chapter)
	j.Building = mod.BuildingInn
	for _, f := range []string{"key", "building", "talk", "topic"} {
		j.SetField(f)
	}
}

// ownComing reports a coming the campaign has itself.
func (x *MapInspector) ownComing(j mod.CompanionJoin) bool {
	return !joinFree(ownComings(x.edition()), -1, j.Chapter, j.Companion)
}

// ownPairs are the numbers of answers over the campaign's own comings,
// ascending.
func (x *MapInspector) ownPairs(of func(mod.CompanionJoin) int) []int {
	var out []int
	for _, j := range ownComings(x.edition()) {
		if n := of(j); n > 0 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

type joinAt = recordAt[mod.CompanionJoin]

// companionsRows is the Companions page. Its save gate refuses a join
// condition the campaign cannot run, naming the row.
var companionsRows = pageRows{files: heldFiles(mod.CompanionsFile), save: "editor.companions.err.save", records: []pageRecords{
	joinAdder, joinRecords(func(at *joinAt) string { return at.s.joinName(*at.r) })},
	check: func(s *mapInspectionEdits, held mod.Data) error {
		if len(held.Companions.Joins) == 0 {
			return nil
		}
		inn := s.innRows()
		for _, j := range held.Companions.Joins {
			if p := s.inspector.joinProblem(j, inn); p != "" {
				return wordErr("editor.companions.err.save", s.joinName(j), p)
			}
		}
		return nil
	}}

// joinBuilding is the building a conversation happens in, in the page's
// words; a building without a word stays as the file names it.
func (x *MapInspector) joinBuilding(name string) string {
	switch name {
	case mod.BuildingTavern:
		return x.word("editor.companions.building.tavern")
	case mod.BuildingInn:
		return x.word("editor.companions.building.inn")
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
// to add it would only refuse: the page says why in its place.
var joinAdder = &recordKind[mod.Data]{words: "editor.companions.", find: pageData, writes: []string{mod.CompanionsFile}, rows: []fieldRow[mod.Data]{
	{key: companionsAddKey, word: "add", show: func(at *pageAt) shown {
		if at.x.joinsAtInn() {
			at.hint = "editor.companions.add.inn"
		}
		if at.s.addJoin(&mod.CompanionData{Joins: slices.Clone(at.d.Companions.Joins)}, at.innRows()) != nil {
			return at.line(ui.NoteWarning, at.x.word("editor.companions.err.none"))
		}
		return at.action()
	}, set: func(at *pageAt) error {
		if at.value == "" {
			return at.s.addJoin(&at.d.Companions, at.innRows())
		}
		pair := strings.Fields(at.value)
		if len(pair) != 2 {
			return wordErr("editor.companions.err.number", 1, mod.MaxJoinNumber)
		}
		return at.s.addPair(&at.d.Companions, pair[0], pair[1], at.innRows())
	}}}}

// joinRecords are the join conditions, each under head, after first.
func joinRecords(head func(at *joinAt) string, first ...fieldRow[mod.CompanionJoin]) *recordKind[mod.CompanionJoin] {
	return &recordKind[mod.CompanionJoin]{pageKind: pageKind{name: "join"}, words: "editor.companions.", head: head,
		writes: []string{mod.CompanionsFile},
		list:   func(at *fieldAt) *[]mod.CompanionJoin { return &at.d.Companions.Joins },
		isOff:  func(j *mod.CompanionJoin) bool { return j.Off },
		rows: append(first, []fieldRow[mod.CompanionJoin]{
			{key: "off", word: "isoff", off: true, when: func(j *mod.CompanionJoin) bool { return j.Off }, show: func(at *joinAt) shown {
				return at.only(!at.x.joinsAtInn(), at.says)
			}},
			{key: "cancelled", off: true, when: func(j *mod.CompanionJoin) bool { return j.Off }, show: func(at *joinAt) shown {
				return at.only(at.x.joinsAtInn(), at.says)
			}},
			{key: "chapter", off: true, show: func(at *joinAt) shown {
				if at.x.joinsAtInn() {
					at.hint = "editor.companions.chapter.inn"
					stages := innStages(at.innRows())
					if at.r.Off {
						stages = at.x.ownPairs(func(j mod.CompanionJoin) int { return j.Chapter })
					}
					return at.joinNumber(at.r.Chapter, stages, func(v int) string { return fmt.Sprintf(at.x.word("editor.companions.chapter.value"), v) })
				}
				if at.r.Off {
					return nil
				}
				return at.joinNumber(at.r.Chapter, joinChapters(at.x.joinCampaign()), func(v int) string { return fmt.Sprintf(at.x.word("editor.companions.chapter.value"), v) })
			}, set: joinSetter(func(at *joinAt, n int) {
				at.r.Chapter = n
				if at.x.joinsAtInn() {
					if own := at.x.ownPairs(ofChapter(at)); at.r.Off && len(own) > 0 && !slices.Contains(own, at.r.Companion) {
						at.r.Companion = own[0]
					}
					seatJoin(at)
					return
				}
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
			{key: "companion", off: true, show: func(at *joinAt) shown {
				if at.x.joinsAtInn() {
					at.hint = "editor.companions.companion.inn"
					companions := editionCompanions(at.x.edition())
					if at.r.Off {
						companions = at.x.ownPairs(ofChapter(at))
					}
					return at.joinNumber(at.r.Companion, companions, at.s.characterLabel)
				}
				if at.r.Off {
					return nil
				}
				return at.joinNumber(at.r.Companion, joinGrants(at.x.joinCampaign(), at.r.Chapter), at.s.characterLabel)
			}, set: joinSetter(func(at *joinAt, n int) { at.r.Companion = n })},
			{key: "building", show: func(at *joinAt) shown {
				return at.line(ui.NoteInfo, fmt.Sprintf(at.label(), at.x.joinBuilding(at.r.Building)))
			}},
			{key: "talk", show: func(at *joinAt) shown {
				if at.x.joinsAtInn() {
					at.hint = "editor.companions.talk.inn"
					return at.joinNumber(at.r.Talk, innSpeakers(at.innRows(), at.r.Chapter), at.s.characterLabel)
				}
				var talks []int
				if c := at.x.joinCampaign(); c != nil {
					talks = c.chapter(at.r.Chapter).InnNPC
				}
				return at.joinNumber(at.r.Talk, talks, at.s.characterLabel)
			}, set: joinSetter(func(at *joinAt, n int) {
				at.r.Talk = n
				at.r.SetField("talk")
				if at.x.joinsAtInn() {
					seatJoin(at)
				}
			})},
			{key: "topic", show: func(at *joinAt) shown {
				return at.only(at.x.joinsAtInn(), func() shown {
					return at.joinNumber(at.r.Topic, innTopics(at.innRows(), at.r.Chapter, at.r.Talk), strconv.Itoa)
				})
			}, set: func(at *joinAt) error {
				if !at.x.joinsAtInn() {
					return at.gone
				}
				return joinSetter(func(at *joinAt, n int) {
					at.r.Topic = n
					at.r.SetField("topic")
				})(at)
			}},
			{key: "cancel", show: func(at *joinAt) shown {
				return at.only(at.x.joinsAtInn() && at.x.ownComing(*at.r), at.action)
			}, set: func(at *joinAt) error {
				if !at.x.joinsAtInn() || !at.x.ownComing(*at.r) {
					return at.gone
				}
				at.r.Off, at.r.Fields = true, []mod.PatchField{{Name: mod.OffField}}
				return nil
			}},
			{key: "restore", off: true, when: func(j *mod.CompanionJoin) bool { return j.Off }, show: func(at *joinAt) shown {
				return at.only(at.x.joinsAtInn(), at.action)
			}, set: func(at *joinAt) error {
				if !at.x.joinsAtInn() {
					return at.gone
				}
				at.r.Off, at.r.Fields = false, nil
				seatJoin(at)
				return nil
			}},
			{key: "state", show: func(at *joinAt) shown {
				if p := at.x.joinProblem(*at.r, at.innRows()); p != "" {
					return at.line(ui.NoteWarning, fmt.Sprintf(at.label(), p))
				}
				return nil
			}},
			{key: "remove", off: true, show: func(at *joinAt) shown {
				if at.x.joinsAtInn() {
					at.hint = "editor.companions.remove.inn"
				}
				return at.action()
			}, set: removeRecord[mod.CompanionJoin]},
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

// ofChapter answers the companion of a condition of the row's chapter, 0 for
// another chapter's.
func ofChapter(at *joinAt) func(j mod.CompanionJoin) int {
	return func(j mod.CompanionJoin) int {
		if j.Chapter != at.r.Chapter {
			return 0
		}
		return j.Companion
	}
}

// seatJoin completes the row of a campaign of inns with a key and a talk of its
// stage; a cancelled coming states neither.
func seatJoin(at *joinAt) {
	if at.r.Off {
		return
	}
	if at.r.Key == "" {
		at.r.Key = joinKey(*at.list, at.r.Chapter, at.r.Companion)
	}
	seatInnJoin(at.r, at.innRows())
}

// joinSetter takes a number for set; two conditions never name one companion
// of a chapter. A row switched off sets its pair in a campaign of inns alone,
// where the pair names the coming it cancels.
func joinSetter(set func(at *joinAt, n int)) func(at *joinAt) error {
	return func(at *joinAt) error {
		if at.r.Off && !at.x.joinsAtInn() {
			return at.gone
		}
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

// addInnJoin appends a condition of a campaign of inns: the first of the
// campaign's own comings no row names, else the first free stage and companion.
func (s *mapInspectionEdits) addInnJoin(d *mod.CompanionData, rows []town.OfferRow) error {
	e := s.inspector.edition()
	pairs := ownComings(e)
	for _, stage := range innStages(rows) {
		for _, id := range editionCompanions(e) {
			pairs = append(pairs, mod.CompanionJoin{Chapter: stage, Companion: id})
		}
	}
	for _, p := range pairs {
		if !joinFree(d.Joins, -1, p.Chapter, p.Companion) {
			continue
		}
		d.Joins = append(d.Joins, s.newJoin(d.Joins, p.Chapter, p.Companion, rows))
		return nil
	}
	return wordErr("editor.companions.err.none")
}

// addJoin appends a condition for the first companion a town grants that has
// none, tavern conversation first of its chapter's; without a campaign, the
// first free numbers. inn are the offer rows of a campaign of inns.
func (s *mapInspectionEdits) addJoin(d *mod.CompanionData, inn []town.OfferRow) error {
	x := s.inspector
	if x.joinsAtInn() {
		return s.addInnJoin(d, inn)
	}
	c := x.joinCampaign()
	chapter, companion := 1, 1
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
	} else {
		for !joinFree(d.Joins, -1, chapter, companion) {
			companion++
		}
	}
	d.Joins = append(d.Joins, s.newJoin(d.Joins, chapter, companion, inn))
	return nil
}

// newJoin is a condition of companion and chapter beside joins, at the first
// talk the campaign gives them there.
func (s *mapInspectionEdits) newJoin(joins []mod.CompanionJoin, chapter, companion int, inn []town.OfferRow) mod.CompanionJoin {
	j := mod.CompanionJoin{Key: joinKey(joins, chapter, companion), Chapter: chapter, Companion: companion}
	if s.inspector.joinsAtInn() {
		seatInnJoin(&j, inn)
		return j
	}
	j.Building, j.Talk = mod.BuildingTavern, 1
	if c := s.inspector.joinCampaign(); c != nil {
		if talks := c.chapter(chapter).InnNPC; len(talks) > 0 {
			j.Talk = talks[0]
		}
	}
	for _, f := range []string{"key", "building", "talk"} {
		j.SetField(f)
	}
	return j
}

// addPair appends the condition of the chapter and companion given as text. A
// copied row takes its pair at once: set one after the other, the numbers
// could meet the pair of another row on the way.
func (s *mapInspectionEdits) addPair(d *mod.CompanionData, chapter, companion string, inn []town.OfferRow) error {
	var pair [2]int
	for i, v := range []string{chapter, companion} {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > mod.MaxJoinNumber {
			return wordErr("editor.companions.err.number", 1, mod.MaxJoinNumber)
		}
		pair[i] = n
	}
	j := s.newJoin(d.Joins, pair[0], pair[1], inn)
	if !joinFree(d.Joins, -1, j.Chapter, j.Companion) {
		return wordErr("editor.companions.err.twice", s.joinName(j))
	}
	x := s.inspector
	c := x.joinCampaign()
	if c == nil && x.joinsAtInn() {
		c = &Campaign{}
	}
	if c != nil {
		if err := joinConditionRefusal(x.edition(), *c, j); err != nil {
			return wordErr("editor.companions.err.save", s.joinName(j), x.contextError(err))
		}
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
