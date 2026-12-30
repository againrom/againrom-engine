package game

import (
	"fmt"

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

type townSpells struct {
	game rules.SpellGame
	gone uint32
}

func (s townSpells) forget(p *mapload.PartyMember) (lost uint32) {
	if lost = p.KnownSpells & s.gone; lost != 0 {
		p.Book, p.KnownSpells = p.Book.Forget(p.KnownSpells, lost)
	}
	for _, id := range p.AutoSpells.IDs() {
		if s.gone&(1<<id) != 0 {
			lost |= 1 << id
			p.AutoSpells = p.AutoSpells.Without(id)
		}
	}
	return lost
}

func (s townSpells) list(loss *modTownLoss, who string, lost uint32) {
	for n := 1; n < sim.SpellIDLimit; n++ {
		if lost&(1<<n) != 0 {
			spell, _ := rules.GameSpellOf(s.game, n)
			loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchSpell, Who: who, What: spell.Name})
		}
	}
}

func (s townSpells) itemSpell(item sim.ItemInstance) uint16 {
	id, ok := item.BookSpell(s.game)
	if !ok {
		id, _, ok = sim.ScrollSpell(item)
	}
	if !ok || id >= sim.SpellIDLimit || s.gone&(1<<id) == 0 {
		return 0
	}
	return id
}

func (s *CampaignSession) forgetGoneSpells(src *originalSource, t *mapload.Table, objects *cityObjectTopology, loss *modTownLoss, restored, baseline []mapload.PartyMember) error {
	if !src.mods.changed {
		return nil
	}
	spells := townSpells{game: mapload.SpellGameOf(t), gone: goneSpells(t)}
	for i, q := range src.quickSpells {
		if q.Spell < sim.SpellIDLimit && spells.gone&(1<<q.Spell) != 0 {
			src.quickSpells[i] = ui.Shortcut{}
		}
	}
	s.quickSpells = src.quickSpells
	for h := range (campaignHeroes{party: restored}).walk() {
		p := h.member()
		lost := spells.forget(p)
		for k, stack := range cityMemberStacks(*p, t) {
			id := spells.itemSpell(stack.ItemInstance)
			if id == 0 || objects == nil {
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
		spells.list(loss, p.Name, lost)
	}
	others := [][]mapload.PartyMember{baseline}
	if c := secondOf(s); c != nil {
		others = append(others, c.party)
	}
	for _, party := range others {
		for i := range party {
			spells.list(loss, party[i].Name, spells.forget(&party[i]))
		}
	}
	return loss.takeWaitingLoss(src, t, spells)
}

// A won link reports its final member. Its starting party is history.
func (loss *modTownLoss) takeWaitingLoss(src *originalSource, t *mapload.Table, spells townSpells) error {
	links, _ := (campaignHeroes{records: src.guest}).links()
	for _, g := range links {
		for _, layer := range src.mods.waitingLayers[[2]string{g.mission.Mod, g.mission.Key}] {
			loss.add(layer)
		}
		records := []*mapload.PartyMember{&g.start}
		if g.member != nil {
			records = append(records, g.member)
		}
		for i := range g.rest {
			records = append(records, &g.rest[i])
		}
		for _, p := range records {
			rows := loss
			if g.member != nil && p != g.member {
				rows = &modTownLoss{}
			}
			lost := spells.forget(p)
			next, err := memberWithoutUnits(*p, t, func(item sim.ItemInstance) bool {
				id := spells.itemSpell(item)
				if id == 0 {
					return false
				}
				lost |= 1 << id
				return true
			})
			if err != nil {
				return fmt.Errorf("waiting mission %d, member %q: %w", g.mission.Number, p.Name, err)
			}
			*p = next
			if err := rows.capMember(p, t); err != nil {
				return fmt.Errorf("waiting mission %d: %w", g.mission.Number, err)
			}
			spells.list(rows, p.Name, lost)
		}
	}
	return nil
}
