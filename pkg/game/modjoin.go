package game

import (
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
	c := f.Campaign.Value()
	for _, j := range d.Joins {
		bad := func(format string, args ...any) error {
			return itemFileError(j.Mod, j.File, j.Line, format, args...)
		}
		if bankMissions(tableCampaign(f.Table)) > 0 {
			return nil, bad("[[join]]: this campaign fixes when companions join; use [[inn]] with a companion condition to change a talk")
		}
		ch, ok := c.Chapters[j.Chapter]
		if !ok {
			return nil, bad("chapter %d is not a chapter of this install's campaign", j.Chapter)
		}
		if !c.townGrants(j.Companion) {
			return nil, bad("companion %d joins on a map, not in a town; no AddHero of this install's campaign grants it", j.Companion)
		}
		if !slices.Contains(ch.AddHero, j.Companion) {
			return nil, bad("the town of chapter %d does not grant companion %d", j.Chapter, j.Companion)
		}
		if talks := c.chapter(j.Chapter).InnNPC; !slices.Contains(talks, j.Talk) {
			return nil, bad("the tavern of chapter %d has no conversation with record %d (it has %v)", j.Chapter, j.Talk, talks)
		}
	}
	f.Table.Mods.Companions = d
	return overrides, nil
}
