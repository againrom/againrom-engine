package sim

import (
	"slices"

	"againrom/pkg/rules"
)

const (
	// KindModPress runs a function of a mod's page for the player who pressed
	// its button. Entity is the hero the page stands for or PressNoHero, and
	// Text the rest of the order.
	KindModPress uint8 = 0x59

	rulePressing   = rules.Pressing
	pressesPerStep = 4

	// PressNoHero is the Entity of a press on a page that asks for no hero.
	PressNoHero = ^EntityID(0)
)

// applyPress runs one press; earlier are those of the same player this step
// already took. Every machine takes or refuses it alike.
func (w *World) applyPress(c Command, earlier int) rules.PressAnswer {
	order, ok := rules.ReadPress(c.Text)
	answer := rules.PressAnswer{Player: c.Player, Hero: uint32(c.Entity), HasHero: c.Entity != PressNoHero, Mod: order.Mod, Page: order.Page,
		Refused: rules.Refusal{Word: "mods.act.gone"}}
	d := w.rules.Decision(rulePressing)
	if !ok || d.Decide == nil || earlier >= pressesPerStep || !w.HumanOwner(c.Player) || w.PlayerLeft(c.Player) {
		return answer
	}
	press := rules.Press{PressOrder: order, Player: c.Player, Gold: w.Balance(c.Player), Kills: w.PlayerTally(c.Player).Monsters, Answer: &answer}
	e := rules.Event{Tick: w.tick, NoHero: true, NoEnemy: true, Press: &press}
	if c.Entity != PressNoHero {
		i := indexOfEntity(w.entities, c.Entity)
		if i < 0 || w.entities[i].Owner != c.Player || w.entities[i].OffMap || !w.entities[i].InLife(LifeStanding) || !InPersistBand(w.entities[i].TypeID) {
			return answer
		}
		e.Hero, e.NoHero, press.Mage = ruleUnit(&w.entities[i]), false, skillMage(w.entities[i])
	}
	for field := range w.rules.LiveFields() {
		press.Live = append(press.Live, w.LiveValue(EntityID(e.Hero.ID), int32(field)))
	}
	for _, id := range w.windowParty(c.Player) {
		e.Party = append(e.Party, ruleUnit(&w.entities[indexOfEntity(w.entities, id)]))
	}
	press.Purse = !e.NoHero && slices.Contains(w.leadHeroes, c.Entity)
	w.askRule(rulePressing, d, e, nil)
	return answer
}

// windowParty lists owner's permanent heroes for his windows and his presses:
// the one he started with, then the others as they stand in the party. A downed
// hero is still listed, a dead one is not.
func (w *World) windowParty(owner uint32) (out []EntityID) {
	for _, id := range w.mainHeroes {
		i := indexOfEntity(w.entities, id)
		switch {
		case i < 0 || w.entities[i].Owner != owner || w.entities[i].Dead() || !InPersistBand(w.entities[i].TypeID):
		case slices.Contains(w.leadHeroes, id):
			out = slices.Insert(out, 0, id)
		default:
			out = append(out, id)
		}
	}
	return out
}

// PartyOf is owner's permanent heroes in the order a page lists them.
func (u *ScriptUnits) PartyOf(owner uint32) (out []uint32) {
	for _, id := range u.w.windowParty(owner) {
		out = append(out, uint32(id))
	}
	return out
}

// pressStore writes what the player who pressed may: a setting as his own
// order does, and the memory of the mod, of a hero only his own.
type pressStore struct {
	eventStore
	player uint32
}

func (s pressStore) WriteLive(id uint32, field, value int32) bool {
	fields := s.w.rules.LiveFields()
	if field < 0 || int(field) >= len(fields) {
		return false
	}
	switch f := fields[field]; {
	case !f.State:
		c := SetModSetting(s.player, field, value)
		if f.Hero {
			c = SetHeroSetting(s.player, EntityID(id), field, value)
		}
		if !s.w.MaySetLive(c) {
			return false
		}
	case f.Hero:
		if i := indexOfEntity(s.w.entities, EntityID(id)); i < 0 || s.w.entities[i].Owner != s.player {
			return false
		}
	}
	return s.eventStore.WriteLive(id, field, value)
}

// Cells names the things of a hero in the order his page lists them: the worn
// places, the places a mod adds, the pack.
func (u *ScriptUnits) Cells(id uint32) (out []rules.PressCell) {
	v, ok := u.view(id)
	if !ok {
		return nil
	}
	for slot := range v.worn {
		if !v.worn[slot].Empty() {
			out = append(out, rules.PressCell{Slot: slot + 1})
		}
	}
	for _, p := range v.places {
		out = append(out, rules.PressCell{Slot: p.Slot})
	}
	for i := range v.pack {
		if !v.pack[i].Empty() {
			out = append(out, rules.PressCell{Pack: i + 1, Count: v.pack[i].Count})
		}
	}
	return out
}

// Book is the spells a hero knows in the order of his book.
func (u *ScriptUnits) Book(id uint32) (out []uint16) {
	v, ok := u.view(id)
	if !ok {
		return nil
	}
	rows := rules.SpellBookRows(u.w.SpellGame())
	if words, ok := u.w.scripted.words.(interface{ BookRows() []uint16 }); ok {
		rows = words.BookRows()
	}
	ordered, _ := BookOrder(u.w.spells, rows)
	for _, rule := range ordered {
		if _, known := BookRuleFor(*v.e, rule); known && rule.ID != 0 {
			out = append(out, rule.ID)
		}
	}
	return out
}

// BookOrder lists the table in cell-row order when every row is in it (true), else in table order.
// A row 0 is an empty cell and lists a rule of ID 0.
func BookOrder(table []SpellRule, rows []uint16) ([]SpellRule, bool) {
	byID := make(map[uint16]SpellRule, len(table))
	for _, rule := range table {
		byID[rule.ID] = rule
	}
	ordered := make([]SpellRule, 0, len(rows))
	for _, id := range rows {
		if rule, ok := byID[id]; ok {
			ordered = append(ordered, rule)
		} else if id == 0 {
			ordered = append(ordered, SpellRule{})
		}
	}
	if len(rows) != 0 && len(ordered) == len(rows) {
		return ordered, true
	}
	return table, false
}
