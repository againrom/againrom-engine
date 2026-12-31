package game

import (
	"errors"
	"fmt"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// setModCompanions records the join conditions the mods declare, merged by
// mod.MergeCompanions over the campaign's own comings. Each names a companion
// the campaign's town grants and a tavern conversation of that town's own
// list, or, in a campaign of inns, a companion of the campaign and a stage; a
// condition the campaign does not bear out is refused with the mod, the file
// and the line. The inn's talk is judged once the offer rows stand
// (checkInnJoins).
func (f *FrontEnd) setModCompanions(d mod.CompanionData) ([]mod.Override, error) {
	e := tableEdition(f.Table)
	d, overrides, err := mod.MergeCompanions(d, ownComings(e)...)
	if err != nil {
		return nil, err
	}
	for _, j := range d.Joins {
		if err := joinConditionRefusal(e, f.Campaign.Value(), j); err != nil {
			return nil, joinRefused(j, err)
		}
	}
	f.Table.Mods.Companions = d
	return overrides, nil
}

// joinRefused is refusal err of condition j at its file and line.
func joinRefused(j mod.CompanionJoin, err error) error {
	return mod.WithWords(itemFileError(j.Mod, j.File, j.Line, "%v", err), err)
}

// checkInnJoins refuses a condition that waits for a talk the inn does not
// offer at its chapter, over the offer rows of the campaign with the mods' in.
func (f *FrontEnd) checkInnJoins() error {
	if f.Table == nil || !joinsAtInn(tableEdition(f.Table)) {
		return nil
	}
	book := f.Campaign.Value().Towns
	if book.offerRows() == nil {
		book = secondBook()
	}
	for _, j := range f.Table.Mods.Companions.Joins {
		if err := innTalkRefusal(book.offerRows(), j); err != nil {
			return joinRefused(j, err)
		}
	}
	return nil
}

// joinsAtInn reports that companions of edition e's campaign join at an inn's
// talk, by the campaign's own comings and the mods', and that no town grants
// them.
func joinsAtInn(e base.Edition) bool { return bankMissions(campaignOf(e.Game)) > 0 }

// joinConditionRefusal is why campaign c of edition e cannot run condition j,
// worded for the launch and for the editor; nil when it can.
func joinConditionRefusal(e base.Edition, c Campaign, j mod.CompanionJoin) error {
	if joinsAtInn(e) {
		return innConditionRefusal(e, j)
	}
	switch {
	case j.Building == mod.BuildingInn:
		return mod.Refuse("editor.companions.err.tavern", errors.New(`building is "inn"; in this game a companion joins at a talk of the tavern: write building = "tavern"`))
	case j.Topic != 0:
		return mod.Refuse("editor.companions.err.topic", errors.New("topic names a talk of the second game's inn; in this game leave topic out"))
	}
	ch, ok := c.Chapters[j.Chapter]
	if !ok {
		return mod.Refuse("editor.companions.err.chapter", fmt.Errorf("chapter %d is not a chapter of this install's campaign", j.Chapter), j.Chapter)
	}
	if !c.townGrants(j.Companion) {
		return mod.Refuse("editor.companions.err.grant", fmt.Errorf("companion %d joins on a map, not in a town; no AddHero of this install's campaign grants it", j.Companion), j.Chapter, j.Companion)
	}
	if !slices.Contains(ch.AddHero, j.Companion) {
		return mod.Refuse("editor.companions.err.grant", fmt.Errorf("the town of chapter %d does not grant companion %d", j.Chapter, j.Companion), j.Chapter, j.Companion)
	}
	if talks := c.chapter(j.Chapter).InnNPC; !slices.Contains(talks, j.Talk) {
		return mod.Refuse("editor.companions.err.talk", fmt.Errorf("the tavern of chapter %d has no conversation with record %d (it has %v)", j.Chapter, j.Talk, talks), j.Chapter, j.Talk)
	}
	return nil
}

// innConditionRefusal is joinConditionRefusal in a campaign of inns.
func innConditionRefusal(e base.Edition, j mod.CompanionJoin) error {
	companions := editionCompanions(e)
	switch {
	case j.Building != mod.BuildingInn:
		return mod.Refuse("editor.companions.err.inn", fmt.Errorf("building is %q; in this game a companion joins at a talk of the inn: write building = \"inn\" with talk and topic", j.Building), j.Building)
	case !slices.Contains(companions, j.Companion):
		return mod.Refuse("editor.companions.err.companion", fmt.Errorf("companion %d is not a companion of this campaign; it has %v", j.Companion, companions), j.Companion)
	case !campaignStage(j.Chapter):
		return mod.Refuse("editor.companions.err.stage", fmt.Errorf("chapter %d is not a stage of this campaign; its stages are %d to %d by %d", j.Chapter, mainMissionStride, creditsStage-mainMissionStride, mainMissionStride),
			j.Chapter, mainMissionStride, creditsStage-mainMissionStride, mainMissionStride)
	case j.Topic == 0:
		return mod.Refuse("editor.companions.err.notopic", errors.New("[[join]] has no topic; talk and topic together name an inn talk"))
	}
	return nil
}

// campaignStage reports a stage a campaign of inns plays, before its credits.
func campaignStage(n int) bool { return n > 0 && n < creditsStage && n%mainMissionStride == 0 }

// innTalkRefusal is why no row of rows bears out condition j of a campaign of
// inns, for the launch and the editor: none seats its talk on its topic at its
// stage. Conditions that come and go in play are not judged.
func innTalkRefusal(rows []town.OfferRow, j mod.CompanionJoin) error {
	if slices.ContainsFunc(innTalks(rows, j.Chapter), func(r town.OfferRow) bool { return r.NPC == j.Talk && r.Topic == j.Topic }) {
		return nil
	}
	return mod.Refuse("editor.companions.err.inntalk", fmt.Errorf("the inn of chapter %d has no talk of record %d on topic %d", j.Chapter, j.Talk, j.Topic), j.Chapter, j.Talk, j.Topic)
}

// innTalks are the talks of rows the inn seats at stage, in row order.
func innTalks(rows []town.OfferRow, stage int) []town.OfferRow {
	at := stageCensus(stage)
	return slices.DeleteFunc(slices.Clone(rows), func(r town.OfferRow) bool { return r.Place != "" || r.Topic == 0 || !at.standsHere(r) })
}
