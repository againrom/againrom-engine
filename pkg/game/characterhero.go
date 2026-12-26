package game

import (
	"fmt"
	"math"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alch"
	"againrom/pkg/formats/sav"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// firstArchive is member as the archive of the first game's long form: the
// graph the save writer makes of a party member who stands on no map. It is
// empty where that writer, or the reader of the file, does not take him.
func firstArchive(member mapload.PartyMember, t *mapload.Table) []byte {
	p, err := absentHero(member, t)
	// A count past the record's word stands beside the records, and the first
	// game's file has no place for it.
	if err != nil || slices.ContainsFunc(p.Template.Items, func(r currentOwnedObject) bool { return r.CountLift != nil }) {
		return nil
	}
	blob, err := sav.EncodeActorArchive(p.Template.Records)
	if err != nil || len(blob) > maxCharacterFile/2 {
		return nil
	}
	if err := new(storedCharacter).readArchive(blob, t); err != nil {
		return nil
	}
	return blob
}

// holdsGraph is whether doc is a first-game character file with an archived
// hero, or an extended one, whose records hold him.
func holdsGraph(doc []byte) bool {
	if isExtendedCharacter(doc) {
		return true
	}
	c, err := alch.Read(doc)
	if err != nil || c.Flags&alch.FlagShort != 0 {
		return false
	}
	l, err := alch.ReadLong(c.Long)
	return err == nil && len(l.Archive()) > 0
}

// readArchive takes the archived hero over what the named fields of a long
// form gave. The reader of the saves' Character records makes him a party
// member; his statistics, experience and items also stand in the fields every
// character file has.
func (s *storedCharacter) readArchive(blob []byte, t *mapload.Table) error {
	hero, err := sav.DecodeActorArchive(blob)
	if err != nil {
		return err
	}
	c := hero.Character
	for i, xp := range c.SkillXP {
		if xp > math.MaxInt32 {
			return fmt.Errorf("skill %d experience %d is out of range", i, xp)
		}
	}
	// The archive holds the player's own hero, never a hire or a companion.
	c.Hero = true
	member := restoredMember(c, data.BodyList{}, t, &RestoredParty{})
	member.FigureFace = ordinaryPartyFace(hero)
	s.archived, s.skillXP, s.spells = &member, member.Carry.SkillXP, member.KnownSpells
	s.hasXP = s.hasXP || s.skillXP != [data.SkillSlots]int32{}
	// The archived Human gives class and sex, not the header (HERO-246).
	if kind := int32(c.Basis.Human.TypeID) - sim.HumanTypeID; kind >= 0 && kind <= int32(herokind.FemaleMage) && len(s.result.Choices) > 0 {
		k := herokind.Kind(kind)
		s.result.Choices[chargenChoiceSex] = int(boolInt32(k.Female()))
		s.result.Choices[chargenChoiceClass] = int(boolInt32(k.Mage()))
	}
	if len(s.result.Stats) != 0 {
		for i, row := range characterStats {
			s.result.Stats[row] = archivedStat(c, i, s.result.Stats[row], t)
		}
	}
	s.items = &storedItems{worn: member.WornItems, carried: sim.FoldItems(member.CarriedItems), at: sim.PackIndexOf(c.LoadState.InsertIndex)}
	return nil
}

// archivedOver is the archived hero as the member a map entry takes. The
// file made generated, so his identity, class and start weapon stand; a face
// the archive leaves out does too. The archive's place, pools and load
// belong to the map he left (PARTY-LOSS-006). Every other fact is the archive's.
func archivedOver(generated, archived mapload.PartyMember) mapload.PartyMember {
	p := mapload.CloneParty([]mapload.PartyMember{archived})[0]
	p.ID, p.Name, p.DefinitionRow = generated.ID, generated.Name, generated.DefinitionRow
	p.Mage, p.Profile, p.FigureDir = generated.Mage, generated.Profile, generated.FigureDir
	p.Hero, p.MainSkill, p.Weapon = generated.Hero, generated.MainSkill, generated.Weapon
	p.SuppressCorpseLoot = generated.SuppressCorpseLoot
	if p.FigureFace == 0 {
		p.FigureFace = generated.FigureFace
	}
	p.Saved, p.Carry = nil, nil
	return p
}

// archivedStat is the hero's own i-th statistic. The archived word holds the
// worn items' bonus, in an original's archive under the game's bounds
// (HERO-CAP-015): the header's value stands where the bounds give that word;
// else the bonus comes off the word.
func archivedStat(c sav.Character, i, header int, t *mapload.Table) int {
	word, bonus := int(int16(c.Stats[i])), int(int8(c.Basis.Human.Fields.Modifier[i]))
	bound := rules.FirstGameStatCap
	if t != nil && t.ClassStatCaps {
		bound = rules.StatCeiling
	}
	if min(min(header, int(bound))+bonus, int(rules.StatCeiling)) == word {
		return header
	}
	return min(max(word-bonus, 0), maxStoredStat)
}
