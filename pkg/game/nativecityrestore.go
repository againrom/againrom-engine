package game

import (
	"fmt"

	"againrom/pkg/mapload"
)

const legacyCityHireRebuildCap = 12

// restoreHiredMercenaries rebuilds a hired type whose hire flag is set but
// whose file held no party member of that type: an engine save written before
// hire actor records, or a siege hire held only as the legacy Human actor of
// Units row 0 (DIV-5836). Every other hire loads from its record. It builds
// through hireMembers, the live hire's producer, from the saved working-pool
// count, which stays authoritative while hired (MERC-POOL-012, SAV-1085).
// The file's objects know nothing of the men, so they get their places among
// the objects of the city here.
func (s *CampaignSession) restoreHiredMercenaries(table *mapload.Table) error {
	if s == nil {
		return nil
	}
	before := len(s.Carried)
	if err := s.rebuildHired(table, legacyCityHireRebuildCap); err != nil {
		return err
	}
	if len(s.Carried) != before {
		s.rootCityParty(table)
	}
	return nil
}

// restartHireRebuildCap bounds a restarted mission's squad, whose pool a LOAD
// may have read from a file.
const restartHireRebuildCap = 255

// rebuildHired gives the party the squad of each hired type it holds no man
// of, and refuses a pool over limit. Of a mod's own it is the one way a squad
// comes back that left the party while the mod was off: it goes behind
// everybody, for the objects of the city are bound to the ids of those who stand.
func (s *CampaignSession) rebuildHired(table *mapload.Table, limit int) error {
	if s == nil || s.Town == nil {
		return nil
	}
	t := s.Town
	present := make(map[int]bool, len(s.Carried))
	for _, member := range s.Carried {
		if member.Membership().Is(mapload.TavernMember) {
			present[int(member.TavernType())] = true
		}
	}
	insertAt := len(s.Carried)
	for i, member := range s.Carried {
		if member.Membership().Is(mapload.TavernMember) {
			insertAt = i
			break
		}
	}
	types := make([]int, 0, len(t.mercHired))
	for typ := 1; typ < len(t.mercHired); typ++ {
		types = append(types, typ)
	}
	if p := t.hires(); p.moment == hireAtOffer {
		for _, r := range p.rows {
			if r.ours() {
				types = append(types, r.identity)
			}
		}
	}
	for _, typ := range types {
		count := t.hiredSquad(typ)
		if present[typ] || count <= 0 {
			continue
		}
		if count > limit {
			return fmt.Errorf("original city save: hired type %d's own MercenaryWorking cell is %d, over the %d-member roster cap", typ, count, limit)
		}
		members, ok := hireMembers(t.hires(), hireState{town: t, table: table}, typ, count)
		if !ok {
			continue
		}
		if mapload.OwnHire(typ) {
			s.Carried = mapload.OwnParty(append(mapload.CloneParty(s.Carried), members...))
			continue
		}
		grown := make([]mapload.PartyMember, 0, len(s.Carried)+len(members))
		grown = append(grown, s.Carried[:insertAt]...)
		grown = append(grown, members...)
		grown = append(grown, s.Carried[insertAt:]...)
		// mapload.NameParty mints a hired member's id from his array
		// position and never renames one that holds an id. The insert moves
		// every member at or past insertAt, so their ids are cleared and
		// minted again at their final positions.
		for i := insertAt + len(members); i < len(grown); i++ {
			grown[i].ID = ""
		}
		// OwnParty always replaces the backing array (CloneParty's own
		// make+copy), never mutates in place: bindOriginalCity's earlier
		// overlay already wrote into the OLD array, and mutating it here
		// would corrupt that binding rather than replace it.
		s.Carried = mapload.OwnParty(grown)
		insertAt += len(members)
	}
	return nil
}
