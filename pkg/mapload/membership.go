package mapload

import (
	"fmt"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/sim"
)

type MembershipKind uint8

const (
	FullMember MembershipKind = iota
	TavernMember
	CampaignMember
	CompanionMember
)

// Membership is a party member's kind, identity, collection and continuity.
// PartyMember's legacy fields are the wire representation of this value.
type Membership struct {
	Kind      MembershipKind
	Identity  int
	Units     bool
	Temporary bool
}

// The numbers of the hires a mod brings. No hire of either game has one, and
// no array the games keep by hire reaches them.
const (
	FirstOwnHire = 101
	LastOwnHire  = 200
)

// campaignHire reports the number of a hire of the second game.
func campaignHire(id int) bool { return id >= 1 && id <= 20 }

// OwnHire reports the number of a hire a mod brings.
func OwnHire(id int) bool { return id >= FirstOwnHire && id <= LastOwnHire }

// own reports the member a mod's own hire makes.
func (s CampaignActorSpec) own() bool {
	return OwnHire(int(s.MercenaryType)) || s.Hire && OwnHire(s.Identity)
}

func (p PartyMember) Membership() Membership {
	m := Membership{Temporary: p.Temporary}
	switch {
	case p.MercenaryType != 0:
		m.Kind, m.Identity = TavernMember, int(p.MercenaryType)
		m.Units = TableEdition(nil).TavernUnit(m.Identity) || OwnHire(m.Identity) && p.CampaignUnit
	case p.Temporary && (campaignHire(int(p.CampaignHire)) || OwnHire(int(p.CampaignHire))):
		m.Kind, m.Identity, m.Units = CampaignMember, int(p.CampaignHire), p.CampaignUnit
	case p.Temporary && p.CampaignHire == 0 && p.CampaignUnit && p.DefinitionRow != 0:
		m.Kind, m.Units = CampaignMember, true
	case p.CompanionNPC != 0:
		m.Kind, m.Identity = CompanionMember, p.CompanionNPC
	}
	return m
}

func (m Membership) Is(kind MembershipKind) bool { return m.Kind == kind }
func (m Membership) Matches(kind MembershipKind, id int) bool {
	return m.Kind == kind && m.Identity == id
}
func (m Membership) Hired() bool { return m.Is(TavernMember) || m.Is(CampaignMember) }

// Own reports a hire a mod brings.
func (m Membership) Own() bool { return m.Hired() && OwnHire(m.Identity) }

// ByRow reports a hired creature the Units row he keeps makes: every one but
// the tavern's own two, whom their class names.
func (m Membership) ByRow() bool { return m.Units && (m.Is(CampaignMember) || m.Own()) }

// Hired recognizes tavern and campaign hires; script companions are full heroes.
func (p PartyMember) Hired() bool { return p.Membership().Hired() }

// MainHero reports a permanent party member: a player character that is not a
// tavern or campaign hire. The main hero and the companions are; mercenaries
// are not.
func (p PartyMember) MainHero() bool { return p.PlayerCharacter && !p.Hired() }

// MainHeroIDs are the entities of the party's main heroes; ids is parallel to
// party.
func MainHeroIDs(party []PartyMember, ids []sim.EntityID) []sim.EntityID {
	var out []sim.EntityID
	for i, p := range party {
		if i < len(ids) && p.MainHero() {
			out = append(out, ids[i])
		}
	}
	return out
}

// StartingHeroIDs are the entities of the heroes the players started with; ids
// is parallel to party.
func StartingHeroIDs(party []PartyMember, ids []sim.EntityID) []sim.EntityID {
	var out []sim.EntityID
	for i, p := range party {
		if i < len(ids) && p.StartingHero {
			out = append(out, ids[i])
		}
	}
	return out
}

func (p PartyMember) UnitMember() bool { return p.Membership().Units }
func (p PartyMember) TavernType() uint8 {
	if m := p.Membership(); m.Is(TavernMember) {
		return uint8(m.Identity)
	}
	return 0
}
func (p PartyMember) CampaignHireID() int {
	if m := p.Membership(); m.Is(CampaignMember) {
		return m.Identity
	}
	return 0
}
func (p PartyMember) CompanionID() int {
	if m := p.Membership(); m.Is(CompanionMember) {
		return m.Identity
	}
	return 0
}

func (p PartyMember) ValidMembership() bool {
	own := OwnHire(int(p.MercenaryType))
	return !(p.CampaignHire != 0 && !campaignHire(int(p.CampaignHire)) && !OwnHire(int(p.CampaignHire)) || p.CampaignUnit && p.CampaignHire == 0 && !own ||
		(p.CampaignHire != 0 || own) && (!p.Temporary || p.PlayerCharacter) || p.CampaignHire != 0 && p.MercenaryType != 0)
}

// ID builds the stable identity for a membership; index orders a tavern squad.
func (m Membership) ID(index int) string {
	switch m.Kind {
	case CompanionMember:
		return fmt.Sprintf("npc:%d", m.Identity)
	case TavernMember:
		return fmt.Sprintf("mercenary:%d:%d", m.Identity, index+1)
	case CampaignMember:
		return fmt.Sprintf("hire:%d", m.Identity)
	}
	return ""
}

func inferredPartyID(p PartyMember, index int) string {
	if p.StartingHero {
		return "hero"
	}
	if m := p.Membership(); m.Is(CompanionMember) || m.Is(TavernMember) {
		return m.ID(index)
	}
	if p.PlayerCharacter && p.Name != "" {
		return "player:" + stablePartyName(p.Name)
	}
	return fmt.Sprintf("temporary:%d", index+1)
}

// PartyIdentity encodes the identity word using the profile's identity rows.
func PartyIdentity(p PartyMember, t *Table) (int, bool) {
	source, e := heroBand(t)
	if !source.identities() {
		return 0, false
	}
	if p.StartingHero {
		return e.HeroIdentity, true
	}
	m := p.Membership()
	if m.Is(CampaignMember) {
		return m.Identity, true
	}
	if _, ok := CompanionIdentity(m.Identity, t); m.Is(CompanionMember) && ok {
		return m.Identity, true
	}
	return 0, false
}

func CompanionIdentity(id int, t *Table) (base.PartyIdentity, bool) {
	source, e := heroBand(t)
	p, ok := e.PartyIdentity(id)
	return p, source.identities() && ok && id != e.HeroIdentity
}

// RecordKindWord is the kind word a second-game record's template word holds
// in its low word: a party identity or a row's kind (R2-ENGINE-525).
func RecordKindWord(word uint32) uint16 { return uint16(word) }

// DecodePartyIdentity validates the companion identity word and its Humans row.
func DecodePartyIdentity(word uint32, row uint16, hero, human bool, t *Table) (int, bool) {
	if hero || !human || t == nil || t.Humans == nil {
		return 0, false
	}
	id := int(RecordKindWord(word))
	p, ok := CompanionIdentity(id, t)
	if !ok || int(row) != data.FindHumanByServerID(t.Humans, p.ServerID) {
		return 0, false
	}
	return id, true
}
