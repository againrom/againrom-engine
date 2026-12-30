package game

import (
	"errors"
	"fmt"
	"slices"

	"againrom/pkg/mod"
)

// setModCompanions records the join conditions the mods declare, merged by
// mod.MergeCompanions. Each names a companion the campaign's town grants and
// a tavern conversation of that town's own list; a condition the campaign
// does not bear out is refused with the mod, the file and the line.
func (f *FrontEnd) setModCompanions(d mod.CompanionData) ([]mod.Override, error) {
	d, overrides, err := mod.MergeCompanions(d)
	if err != nil {
		return nil, err
	}
	for _, j := range d.Joins {
		if err := joinConditionRefusal(tableCampaign(f.Table), f.Campaign.Value(), j); err != nil {
			return nil, mod.WithWords(itemFileError(j.Mod, j.File, j.Line, "%v", err), err)
		}
	}
	f.Table.Mods.Companions = d
	return overrides, nil
}

// fixesJoins reports that a campaign of rules decides itself when companions
// join, and takes no condition.
func fixesJoins(rules *campaignService) bool { return bankMissions(rules) > 0 }

// joinConditionRefusal is why campaign c of rules cannot run condition j, worded for
// the launch and for the editor; nil when it can.
func joinConditionRefusal(rules *campaignService, c Campaign, j mod.CompanionJoin) error {
	if fixesJoins(rules) {
		return mod.Refuse("editor.companions.err.fixed", errors.New("[[join]]: this campaign fixes when companions join; use [[inn]] with a companion condition to change a talk"))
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
