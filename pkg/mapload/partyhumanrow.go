package mapload

import (
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/sim"
)

// PartyHumanRow is the installed Humans row a party member's actor is bound
// to: the chargen row for the starting hero, the campaign row for a companion,
// the hire row for a Human mercenary, else the first row of his TypeID. Zero
// is no row. The SAV writer stores this row and the mission start reads the
// member's dying time from it (DAT-SCHEMA-007).
func PartyHumanRow(member, hero PartyMember, t *Table) int {
	if row, settled := namedHumanRow(member, hero, t); settled {
		return row
	}
	return classHumanRow(member, t)
}

// PartyPersonRow is the Humans row that says who a party member is, the type a
// script reads: PartyHumanRow without its last resort. The class of a member
// who is no hire is the body his equipment gives him, and it names nobody.
func PartyPersonRow(member, hero PartyMember, t *Table) int {
	row, settled := namedHumanRow(member, hero, t)
	if !settled && member.Hired() {
		return classHumanRow(member, t)
	}
	return row
}

// namedHumanRow is the row the member's kind names; settled is false where it
// names none and his class may.
func namedHumanRow(member, hero PartyMember, t *Table) (row int, settled bool) {
	if t == nil || t.Humans == nil {
		return 0, true
	}
	if member.StartingHero {
		fig := data.FigureDir(member.FigureDir)
		_, row, ok := data.ChargenBase(t.Humans, fig.Mage(), fig.Female())
		if !ok || row <= 0 || row > maxTokenRow {
			// A hero carrying a party identity is built from a Start_
			// template (R2-ENGINE-105), not a chargen row.
			if _, identified := PartyIdentity(member, t); identified {
				return templateHeroRow(member, t), true
			}
			return 0, true
		}
		return row, true
	}
	if member.Membership().Is(CampaignMember) {
		return int(member.DefinitionRow), true
	}
	if row, ok := identityRow(member, t); ok {
		return row, true
	}
	if member.Membership().Is(CompanionMember) {
		k := StartingHeroKind(HeroHold{Party: []PartyMember{hero}})
		if serverID, ok := t.NPC.CampaignServerID(int32(member.CompanionID()), 0, k.Mage(), k.Female()); ok {
			if row := data.FindHumanByServerID(t.Humans, serverID); row > 0 && row <= maxTokenRow {
				return row, true
			}
		}
	}
	if member.Membership().Is(TavernMember) && !member.UnitMember() {
		if row := int(member.DefinitionRow); row > 0 && row < t.Humans.Len() {
			return row, true
		}
		if row := data.FindHumanByName(t.Humans, member.Name); row > 0 && row <= maxTokenRow {
			return row, true
		}
	}
	return 0, false
}

// classHumanRow is the first row of the member's TypeID, zero for none.
func classHumanRow(member PartyMember, t *Table) int {
	row := data.FindHumanByType(t.Humans, member.Class)
	if row <= 0 || row > maxTokenRow {
		return 0
	}
	return row
}

// templateHeroRow is the row of a hero built from a template: the one his
// record names when it is a hero template, else the Start_ row of his class
// and sex, whose index template load writes to +0xc (R2-ENGINE-319).
func templateHeroRow(member PartyMember, t *Table) int {
	held := int(member.DefinitionRow)
	if held >= t.Humans.Len() {
		held = 0
	}
	if held > 0 && HeroTemplateRow(t.Humans.EntryName(held)) {
		return held
	}
	// StartRows runs in the picture order of the four kinds.
	fig := data.FigureDir(member.FigureDir)
	at := herokind.Of(fig.Mage(), fig.Female()).In(herokind.PictureOrder)
	if row := data.FindHumanByName(t.Humans, data.StartRows()[at]); row > 0 && row <= maxTokenRow {
		return row
	}
	return held
}

// BindHeroBand is the hero-band binder. It calls bind(k, i) for each actor
// the identity source of the table's edition names for script value
// 10001+k, in that source's order; i indexes the party, then placed. A
// caller keeps the first actor bound to each k.
func BindHeroBand(t *Table, party []PartyMember, placed []data.HeroTraits, bind func(k, i int)) {
	source, e := heroBand(t)
	source.bind(t, e, party, placed, bind)
}

// heroBandSource is one identity source, the row an edition's HeroBand
// names.
type heroBandSource interface {
	identities() bool
	bind(t *Table, e *base.Edition, party []PartyMember, placed []data.HeroTraits, bind func(k, i int))
}

var heroBandSources = [...]heroBandSource{
	base.HeroBandRole:     roleBand{},
	base.HeroBandIdentity: identityBand{},
}

// TableEdition is the edition a definition table was read under; a nil
// table, or one read without an edition, is the first game's. A caller reads
// the edition and never writes through it.
func TableEdition(t *Table) *base.Edition {
	if t == nil || t.Edition == nil {
		first := base.Game("").Edition()
		return &first
	}
	return t.Edition
}

// heroBand is the identity source of the table's edition, with that
// edition.
func heroBand(t *Table) (heroBandSource, *base.Edition) {
	e := TableEdition(t)
	return heroBandSources[e.HeroBand], e
}

// identityBand binds 10001+k to the first party member carrying identity
// HeroIdentity+k (R2-ENGINE-107).
type identityBand struct{}

func (identityBand) identities() bool { return true }

func (b identityBand) bind(t *Table, e *base.Edition, party []PartyMember, _ []data.HeroTraits, bind func(k, i int)) {
	hero := e.HeroIdentity
	for i, p := range party {
		if id, ok := PartyIdentity(p, t); ok && !p.Membership().Own() && id >= hero && id-hero <= 999 {
			bind(id-hero, i)
		}
	}
}

// roleBand binds 10001+k to the first actor that passes hero ordinal k's
// role test against the starting hero (TRIG-HEROORD-075, TRIG-HEROTPL-076).
// No member carries a party identity under it.
type roleBand struct{}

func (roleBand) identities() bool { return false }

func (roleBand) bind(t *Table, _ *base.Edition, party []PartyMember, placed []data.HeroTraits, bind func(k, i int)) {
	if len(party) == 0 {
		return
	}
	primary := 0
	for i, p := range party {
		if p.StartingHero {
			primary = i
			break
		}
	}
	var npc *data.NPCDefs
	if t != nil {
		npc = t.NPC
	}
	// A hired unit has no name, and the binder passes it by (PARTY-060).
	var roster []data.HeroTraits
	var at []int
	for i, p := range party {
		if !p.Hired() {
			roster, at = append(roster, heroTraits(p)), append(at, i)
		}
	}
	for i, h := range placed {
		roster, at = append(roster, h), append(at, len(party)+i)
	}
	first, main := 0, heroTraits(party[primary])
	if t != nil && t.GuestHero != nil {
		// The party leaves the main hero out: the roles resolve against the
		// chosen kind, and the main hero role (ordinal 0) is bound to nobody.
		first, main = 1, *t.GuestHero
	}
	for k := first; k <= maxHeroOrdinal; k++ {
		if i, ok := npc.ResolveHero(k, main, roster); ok {
			bind(k, at[i])
		}
	}
}

// maxHeroOrdinal: ordinal k reads section 21+k of a 256-section table (TRIG-HEROFAIL-078).
const maxHeroOrdinal = 234

// heroTraits is what a hero ordinal reads of a member.
func heroTraits(p PartyMember) data.HeroTraits {
	return data.HeroTraits{
		Female: data.FigureDir(p.FigureDir).Female(),
		Mage:   p.Mage,
		Face:   uint8(p.FigureFace) & 0x3f,
	}
}

// identityRow is the Humans row of the identity row a companion was built
// from.
func identityRow(member PartyMember, t *Table) (int, bool) {
	id, ok := PartyIdentity(member, t)
	if !ok || member.StartingHero {
		return 0, false
	}
	p, _ := t.Edition.PartyIdentity(id)
	row := data.FindHumanByServerID(t.Humans, p.ServerID)
	return row, row > 0 && row <= maxTokenRow
}

// partyPersonRows are the PartyPersonRow of the persons of party by their ids
// in the World.
func partyPersonRows(party []PartyMember, ids []sim.EntityID, t *Table) map[sim.EntityID]uint16 {
	out, hero := map[sim.EntityID]uint16{}, StartingHero(party)
	for i, p := range party {
		if p.UnitMember() || i >= len(ids) {
			continue
		}
		if row := PartyPersonRow(p, hero, t); row > 0 {
			out[ids[i]] = uint16(row)
		}
	}
	return out
}

// SettlePersonRows gives w, a mission started or loaded to the end, the rows of
// its persons. A LOAD may start with the hero alone and bring the rest of party
// after that, and a member's actor has no binding to read a row from.
func SettlePersonRows(w *sim.World, party []PartyMember, ids []sim.EntityID, t *Table) {
	w.SetPersonRows(partyPersonRows(party, ids, t))
	w.SettlePersonRows()
}

// partyDyingTime is the dying time SourceActorSeed reads for the binding the
// SAV writer gives this member, so a fresh member and the same member loaded
// from a SAV take one value. A member with no bound row keeps none.
func partyDyingTime(member, hero PartyMember, typeID int32, t *Table) (int32, error) {
	row := PartyHumanRow(member, hero, t)
	binding := sim.SourceBinding{Class: sim.GeneratedHumanBinding, TokenRow: uint16(row), TypeID: uint16(typeID)}
	if row <= 0 && binding.DefinitionRow() == 0 || t == nil || t.Humans == nil || int(binding.DefinitionRow()) >= t.Humans.Len() {
		return 0, nil
	}
	seed, err := SourceActorSeed(binding, t)
	if err != nil {
		return 0, err
	}
	return seed.DyingTime, nil
}
