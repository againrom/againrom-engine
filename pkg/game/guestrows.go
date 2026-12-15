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
	grant   func(p *mapload.PartyMember, g mod.GuestMember, table *mapload.Table) error
}

// guestRowSteps is the game's step of each row of mod.GuestRows, by index.
// A new row is its entry in mod.GuestRows and its entry here.
var guestRowSteps = [len(mod.GuestRows)]guestRowStep{
	{
		offered: func(*mapload.Table, bool) bool { return true },
		grant: func(p *mapload.PartyMember, _ mod.GuestMember, table *mapload.Table) error {
			return grantSkills(p, table)
		},
	},
	{
		offered: func(_ *mapload.Table, mage bool) bool { return mage },
		grant: func(p *mapload.PartyMember, _ mod.GuestMember, table *mapload.Table) error {
			return grantSpells(p, table)
		},
	},
	{
		offered: bestGearOffered,
		grant:   grantGearChoice,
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
		for _, v := range r.Values {
			rows[i].Values = append(rows[i].Values, guestGearWords[v])
		}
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

// guestCard is the party window's card of a character: kits is the mask of
// the gear values, bit n for the nth, the character's Humans rows give him,
// and the best gear comes beside them where the item tables hold it.
func guestCard(table *mapload.Table, mage bool, kits uint8) ui.TestPlayCard {
	c := ui.TestPlayCard{Offered: guestRowsOffered(table, mage)}
	for i, r := range mod.GuestRows {
		if len(r.Values) == 0 {
			continue
		}
		c.Picks[i] = kits
		if c.Offered[i] {
			c.Picks[i] |= 1 << len(r.Values)
		}
		c.Offered[i] = c.Picks[i] != 0
	}
	return c
}

// grantSkills trains every skill of p to the rules' cap through the school's
// own writes; a skill the school refuses to train stays where it was left.
func grantSkills(p *mapload.PartyMember, table *mapload.Table) error {
	level := min(int32(mod.GuestSkills), mapload.TableRules(table).SkillCap())
	for slot := 1; slot < data.SkillSlots; slot++ {
		if p.Hero.Skill[slot] < level {
			setMemberSkill(p, slot, level, table)
		}
	}
	return nil
}

// setMemberSkill brings skill slot of member p to level, the one skill write
// of a grant and an adjustment. A member who keeps the state of an original
// save takes it on his source Human as the school trains him: his trained
// level moves by the difference, the items' bonus staying on top. Any other
// member takes the level and its experience.
func setMemberSkill(p *mapload.PartyMember, slot int, level int32, table *mapload.Table) {
	r := mapload.TableRules(table)
	if mapload.HasSourceActor(*p) {
		if trained, ok := mapload.SourceSkills(*p); ok && p.Hero.Skill[slot] != level {
			var skills [data.SkillSlots]int32
			skills[slot] = max(1, trained[slot]+level-p.Hero.Skill[slot])
			if next, err := mapload.EarnSourceParty(*p, [4]int32{}, skills, r); err == nil {
				*p = next
			}
		}
		refreshDerivedPartyBook(p, table)
		return
	}
	if p.Hero.Skill[slot] != level {
		setPartySkill(p, slot, level, r.SkillXP(level), table)
	}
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

// guestGearIsKit reports that a gear value is the cells of a Humans row, not
// the best gear.
func guestGearIsKit(v string) bool { return v != "" && v != mod.GuestGearBest }

// grantGearChoice is the gear row's step: the best gear is dressed on the
// built member; a kit is the cells the builder gave him (guestKit).
func grantGearChoice(p *mapload.PartyMember, g mod.GuestMember, table *mapload.Table) error {
	if g.Gear != mod.GuestGearBest {
		return nil
	}
	return grantBestGear(p, table)
}

// guestGearWords are the words of the gear values in the party window.
var guestGearWords = map[string]string{
	mod.GuestGearOwn:       "editor.testparty.gear.own",
	mod.GuestGearStarting:  "editor.testparty.gear.starting",
	mod.GuestGearMonastery: "editor.testparty.gear.monastery",
	mod.GuestGearPrisoner:  "editor.testparty.gear.prisoner",
	mod.GuestGearBest:      "editor.testparty.gear.best",
}
