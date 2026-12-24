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
func (s *CampaignSession) restoreHiredMercenaries(table *mapload.Table) error {
	return s.rebuildHired(table, legacyCityHireRebuildCap)
}

// restartHireRebuildCap bounds a restarted mission's squad, whose pool a LOAD
// may have read from a file.
const restartHireRebuildCap = 255

// rebuildHired gives the party the squad of each hired type it holds no man
// of, and refuses a pool over limit.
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
	for typ := 1; typ < len(t.mercHired); typ++ {
		count := t.hiredSquad(typ)
		if present[typ] || count <= 0 {
			continue
		}
		if count > limit {
			return fmt.Errorf("original city save: hired type %d's own MercenaryWorking cell is %d, over the %d-member roster cap", typ, count, limit)
		}
		members, ok := hireMembers(&tavernHires, hireState{town: t, table: table}, typ, count)
		if !ok {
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
