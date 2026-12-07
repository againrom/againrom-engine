package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// guestRowStep is what the game does for one row of mod.GuestRows: whether
// the install can grant it to a character (mage says that he casts), and the
// grant itself.
type guestRowStep struct {
	offered func(table *mapload.Table, mage bool) bool
	grant   func(p *mapload.PartyMember, table *mapload.Table) error
}

// guestRowSteps is the game's step of each row of mod.GuestRows, by index.
// A new row is its entry in mod.GuestRows and its entry here.
var guestRowSteps = [len(mod.GuestRows)]guestRowStep{
	{
		offered: func(*mapload.Table, bool) bool { return true },
		grant:   grantSkills,
	},
	{
		offered: func(_ *mapload.Table, mage bool) bool { return mage },
		grant:   grantSpells,
	},
	{
		offered: bestGearOffered,
		grant:   grantBestGear,
	},
}

// The window holds every row of mod.GuestRows.
var _ [ui.TestPlayMostRows - len(mod.GuestRows)]struct{}

// guestRows are the party window's rows after the plays row: the rows of
// mod.GuestRows as the window names them.
func guestRows() []ui.TestPlayRow {
	rows := make([]ui.TestPlayRow, len(mod.GuestRows))
	for i, r := range mod.GuestRows {
		rows[i] = ui.TestPlayRow{Label: r.Label, NoTip: r.NoTip, Profile: r.Profile}
	}
	return rows
}

// guestRowsOffered is the party window's rows a character can take, by row
// of mod.GuestRows.
func guestRowsOffered(table *mapload.Table, mage bool) (offered [ui.TestPlayMostRows]bool) {
	for i, s := range guestRowSteps {
		offered[i] = s.offered(table, mage)
	}
	return offered
}

// guestCard is the party window's card of a character.
func guestCard(table *mapload.Table, mage bool) ui.TestPlayCard {
	return ui.TestPlayCard{Offered: guestRowsOffered(table, mage)}
}

// grantSkills trains every skill of p to the rules' cap through the school's
// own writes; a skill the school refuses to train stays where it was left.
func grantSkills(p *mapload.PartyMember, table *mapload.Table) error {
	r := mapload.TableRules(table)
	level := min(int32(mod.GuestSkills), r.SkillCap())
	for slot := 1; slot < data.SkillSlots; slot++ {
		// A member who keeps the state of an original save trains as
		// the school trains him, a level at a time.
		for mapload.HasSourceActor(*p) && p.Hero.Skill[slot] < level {
			next, _, err := mapload.TrainSourceParty(*p, slot, r)
			if err != nil || next.Hero.Skill[slot] <= p.Hero.Skill[slot] {
				break
			}
			*p = next
		}
		if mapload.HasSourceActor(*p) {
			refreshDerivedPartyBook(p, table)
		} else if p.Hero.Skill[slot] < level {
			setPartySkill(p, slot, level, r.SkillXP(level), table)
		}
	}
	return nil
}

// grantSpells gives p every spell through the one read of a book, which
// admits only a spell a living mage does not know and a book of the game
// teaches. A member who cannot learn a spell keeps the book he has.
func grantSpells(p *mapload.PartyMember, table *mapload.Table) error {
	for _, s := range mapload.SpellRules(table) {
		readPartyBook(p, s.ID, table, func() bool { return true })
	}
	return nil
}
