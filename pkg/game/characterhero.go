package game

import (
	"fmt"
	"math"

	"againrom/pkg/formats/alch"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// storedSpells are the spells an archived hero knows and his book.
type storedSpells struct {
	known   uint32
	book    sim.Spellbook
	present bool
}

// firstArchive is member as the archive of the first game's long form: the
// graph the save writer makes of a party member who stands on no map. It is
// empty where that writer, or the reader of the file, does not take him.
func firstArchive(member mapload.PartyMember, t *mapload.Table) []byte {
	member = mapload.DropObjectIDs(mapload.CloneParty([]mapload.PartyMember{member}))[0]
	member.Saved, member.Kept, member.PotionEffect = nil, nil, nil
	if member.Carry != nil {
		member.Carry.NativeHistory = nil
	}
	member = currentCityMember(member, t)
	p, err := captureCurrentPartyTemplate(1, member, member, t)
	if err != nil {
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
// hero.
func holdsGraph(doc []byte) bool {
	c, err := alch.Read(doc)
	if err != nil || c.Flags&alch.FlagShort != 0 {
		return false
	}
	l, err := alch.ReadLong(c.Long)
	return err == nil && len(l.Archive()) > 0
}

// readArchive takes the archived hero over what the named fields of a long
// form gave: his statistics, experience, items, spells and face. The other
// facts of the graph belong to the map he left (PARTY-LOSS-006).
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
		s.skillXP[i] = int32(xp)
		s.hasXP = s.hasXP || xp != 0
	}
	if len(s.result.Stats) != 0 {
		for i, row := range characterStats {
			s.result.Stats[row] = archivedStat(c, i, s.result.Stats[row], t)
		}
	}
	worn, carried := restoredItemLoadout(c, &RestoredParty{}, t)
	s.items = &storedItems{worn: worn, carried: sim.FoldItems(carried), at: sim.PackIndexOf(c.LoadState.InsertIndex)}
	s.face = ordinaryPartyFace(hero)
	s.spells = &storedSpells{known: c.KnownSpells(), book: importedSpellbook(c.HasSpellbook, c.Spells), present: c.HasSpellbook}
	return nil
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
