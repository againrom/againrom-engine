package game

import (
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// goneSpells are the numbers a mod can bring a spell of the other game under
// that no row of t is brought under now.
func goneSpells(t *mapload.Table) (mask uint32) {
	game := mapload.SpellGameOf(t)
	for n := 1; n < sim.SpellIDLimit; n++ {
		if rules.SpellBrought(game, n) {
			mask |= 1 << n
		}
	}
	return mask &^ sim.BroughtSpells(game, mapload.SpellRules(t))
}

// forgetGoneSpells takes each spell no mod brings now from a town loaded under
// changed mods: the books, the automatic spells and the quick cells here, and
// the pack's books and scrolls through loss. restored is the party the town
// takes; baseline, the second campaign's party and the waiting guests forget
// too.
func (s *CampaignSession) forgetGoneSpells(src *originalSource, t *mapload.Table, objects *cityObjectTopology, loss *modTownLoss, restored, baseline []mapload.PartyMember) error {
	if !src.mods.changed {
		return nil
	}
	game, gone := mapload.SpellGameOf(t), goneSpells(t)
	for i, q := range src.quickSpells {
		if q.Spell < sim.SpellIDLimit && gone&(1<<q.Spell) != 0 {
			src.quickSpells[i] = ui.Shortcut{}
		}
	}
	s.quickSpells = src.quickSpells
	forget := func(p *mapload.PartyMember) (lost uint32) {
		if p == nil {
			return 0
		}
		if lost = p.KnownSpells & gone; lost != 0 {
			p.Book, p.KnownSpells = p.Book.Forget(p.KnownSpells, lost)
		}
		if p.AutoSpell < sim.SpellIDLimit && gone&(1<<p.AutoSpell) != 0 {
			lost |= 1 << p.AutoSpell
			p.AutoSpell = 0
		}
		return lost
	}
	list := func(who string, lost uint32) {
		for n := 1; n < sim.SpellIDLimit; n++ {
			if lost&(1<<n) == 0 {
				continue
			}
			spell, _ := rules.GameSpellOf(game, n)
			row := ui.ModMismatchRow{Kind: ui.ModMismatchSpell, Who: who, What: spell.Name}
			if !slices.Contains(loss.rows, row) {
				loss.rows = append(loss.rows, row)
			}
		}
	}
	for i := range restored {
		p := &restored[i]
		lost := forget(p)
		for k, stack := range cityMemberStacks(*p, t) {
			id, ok := stack.BookSpell(game)
			if !ok {
				id, _, ok = sim.ScrollSpell(stack.ItemInstance)
			}
			if !ok || id >= sim.SpellIDLimit || gone&(1<<id) == 0 || objects == nil {
				continue
			}
			root, err := cityMutationParty(objects, p.ID)
			if err != nil {
				return err
			}
			object := stack.ObjectID
			if k < len(root.Pack) && root.Pack[k] != 0 {
				object = root.Pack[k]
			}
			lost |= 1 << id
			loss.items = append(loss.items, modLostItem{member: p.ID, id: object})
		}
		list(p.Name, lost)
	}
	others := [][]mapload.PartyMember{baseline}
	if c := secondOf(s); c != nil {
		others = append(others, c.party)
	}
	if g := src.guest; g != nil {
		others = append(others, g.rest)
		list(g.start.Name, forget(&g.start))
		if g.member != nil {
			list(g.member.Name, forget(g.member))
		}
	}
	for _, party := range others {
		for i := range party {
			list(party[i].Name, forget(&party[i]))
		}
	}
	return nil
}
