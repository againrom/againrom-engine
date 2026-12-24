package game

import (
	"fmt"
	"maps"
	"slices"
)

// heroGrant is one companion a chapter's AddHero array gives.
type heroGrant struct{ chapter, npc int }

// SAV-CAMPAIGN-084: town activation consumes the current AddHero array,
// even when a corresponding companion is already present. A later absence
// of that member must not recreate the grant.
func (t *Town) pendingNativeHeroGrants(chapter int) []int {
	if t == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(t.camp.Chapters[chapter].AddHero), func(npc int) bool {
		return t.heroGrants[heroGrant{chapter, npc}]
	})
}

// consumeHeroGrants marks the chapter's grants of npcs as handed out.
func (t *Town) consumeHeroGrants(chapter int, npcs []int) {
	if t.heroGrants == nil && len(npcs) != 0 {
		t.heroGrants = make(map[heroGrant]bool)
	}
	for _, npc := range npcs {
		t.heroGrants[heroGrant{chapter, npc}] = true
	}
}

// consumedHeroChapters is the chapters with no grant left, in order.
func (t *Town) consumedHeroChapters() []int {
	var out []int
	for g := range t.heroGrants {
		if len(t.pendingNativeHeroGrants(g.chapter)) == 0 && !slices.Contains(out, g.chapter) {
			out = append(out, g.chapter)
		}
	}
	sortInts(out)
	return out
}

func validateSnapshotHeroGrants(c Campaign, s Snapshot) error {
	if len(s.ConsumedHeroGrants) != 0 && !s.HeroGrantState {
		return fmt.Errorf("saved native companion grants have no native grant-state owner")
	}
	previous := 0
	for _, chapter := range s.ConsumedHeroGrants {
		if chapter <= previous || len(c.Chapters[chapter].AddHero) == 0 {
			return fmt.Errorf("saved native companion grant chapter %d is not an ordered authored grant", chapter)
		}
		previous = chapter
	}
	return nil
}

func restoreNativeHeroGrants(t *Town, s Snapshot) {
	t.heroGrants = maps.Clone(s.heroGrants)
	if s.HeroGrantState {
		for _, chapter := range s.ConsumedHeroGrants {
			t.consumeHeroGrants(chapter, t.camp.Chapters[chapter].AddHero)
		}
		return
	}
	// Old native AGS did not persist consumption. Their normal return path
	// visited the current and earlier town chapters before SAVE. Preserve
	// that reached-town state even if the granted companion has since died.
	// This is an explicit compatibility default (DIV-1181), not recovered
	// grant history. An unopened town still has all its grants pending.
	if !s.Open {
		return
	}
	current := t.Chapter()
	for _, chapter := range t.camp.Main {
		t.consumeHeroGrants(chapter, t.camp.Chapters[chapter].AddHero)
		if chapter == current {
			break
		}
	}
}
