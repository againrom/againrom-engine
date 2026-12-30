package mapload

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// CharacterSpec names one persistent party member to build: a campaign NPC
// record, or a definition row of the Humans collection, with the face and the
// equipment cells a party declaration sets over that row.
type CharacterSpec struct {
	// NPC is the scenario npc record the member is; zero builds Row.
	NPC int32
	// Mission is the mission a composed NPC record is resolved for: its
	// forty-mission band selects the row (HERO-JOIN-120).
	Mission int
	// Row explicitly selects a Humans row, also for an NPC without DataBinID.
	Row int
	// Face, when positive, replaces the row's face column.
	Face int32
	// Cells replace the row's equipment cells by position (data.HumanCell*).
	Cells map[int]string
}

// CampaignNPCMember builds the persistent party template behind one campaign
// NPC record, resolved for mission against the party's primary member.
func CampaignNPCMember(t *Table, npc int32, mission int, party []PartyMember) (PartyMember, bool) {
	return CharacterMember(t, CharacterSpec{NPC: npc, Mission: mission}, party)
}

// CharacterMember builds the persistent party template s names. It uses the
// same Humans row, item-instance resolver and roster constructor as an NPC
// placement, so a town AddHero, a map-script handover and a mod's guest party
// cannot disagree about statistics, spellbook, carried items or worn effects.
// A face or equipment cell s sets is read through an edited copy of the row,
// the install-wide table unchanged.
//
// An NPC member's identity is stable across missions and saves. Its localized
// display name and installed body are presentation facts applied by pkg/game;
// this tier retains the row name and exact numeric payload.
func CharacterMember(t *Table, s CharacterSpec, party []PartyMember) (PartyMember, bool) {
	return CampaignActor(t, CampaignActorSpec{CharacterSpec: s, Profile: CampaignActorProfile{PlayerCharacter: true}}, party)
}

// CharacterRow is the Humans row the character of s is built from beside
// party, and its server id.
func CharacterRow(t *Table, s CharacterSpec, party []PartyMember, exactRow bool) (row int, serverID int32, ok bool) {
	if t == nil || t.Humans == nil {
		return 0, 0, false
	}
	row = s.Row
	if s.NPC != 0 && row == 0 {
		if t.NPC == nil || len(party) == 0 {
			return 0, 0, false
		}
		hero := StartingHeroKind(HeroHold{Party: party})
		id, ok := t.NPC.CampaignServerID(s.NPC, s.Mission, hero.Mage(), hero.Female())
		if !ok {
			return 0, 0, false
		}
		serverID, row = id, data.FindHumanByServerID(t.Humans, id)
		if row == data.NotFound {
			return 0, 0, false
		}
		return row, serverID, true
	}
	if row < 1 || row >= t.Humans.Len() {
		return 0, 0, false
	}
	id, ok := data.HumanServerID(t.Humans.EntryParams(row))
	if !exactRow && (!ok || data.FindHumanByServerID(t.Humans, id) != row) {
		return 0, 0, false
	}
	return row, id, true
}

func characterTemplate(t *Table, s CharacterSpec, party []PartyMember, exactRow bool) (PartyMember, bool) {
	row, serverID, ok := CharacterRow(t, s, party, exactRow)
	if !ok {
		return PartyMember{}, false
	}
	local := t
	if s.Face > 0 || len(s.Cells) > 0 {
		edit := data.RowEdit{Cells: s.Cells}
		if s.Face > 0 {
			edit.Params = map[int]int32{data.HumanSlotFace: s.Face}
		}
		edited := *t
		edited.Humans = data.NewEditedRows(t.Humans, map[int]data.RowEdit{row: edit})
		local = &edited
	}
	// A server-id placement, in the table's own key form, reaches the same
	// Humans row without depending on the table's mission-local composed
	// lookup. The constructor below then resolves the row's complete item
	// cells through the ordinary placement path.
	u := t.unitKeys().humanPlacement(serverID)
	var rows []int
	if exactRow {
		rows = []int{row}
	}
	member, ok := rosterTemplate(u, local, 0, rows...)
	if !ok {
		return PartyMember{}, false
	}
	if s.NPC != 0 {
		member.ID = (Membership{Kind: CompanionMember, Identity: int(s.NPC)}).ID(0)
		member.CompanionNPC = int(s.NPC)
	}
	member.StartingHero = false
	member.PlayerCharacter = true
	return member, true
}

// CheckAuthoredCells also refuses effects an installed row would drop.
func CheckAuthoredCells(t *Table, cells map[int]string) error {
	_, _, err := checkCharacterCells(t, cells, true)
	return err
}

// ErrHeldPair marks the refusal of a weapon whose added row does not have
// the pair the name asks for.
var ErrHeldPair = errors.New("its tiers and materials hold it to other pairs")

// UnreadItem says why ItemByModName reads no item from name.
func UnreadItem(name string, t *Table) error {
	c := itemHead(name, t, shownLast)
	if fault := c.droppedElement(); fault != nil {
		return fault
	}
	if c.err != nil {
		return fmt.Errorf("%q: %w", name, c.err)
	}
	_, _, err := checkCharacterCells(t, map[int]string{data.HumanCellWeapon: ModItemCell(name, t)}, false)
	if errors.Is(err, ErrHeldPair) {
		return fmt.Errorf("%q: %w", name, ErrHeldPair)
	}
	return fmt.Errorf("%q is no item of the item tables", name)
}

// CheckCharacterCells refuses an equipment cell that names no item of its
// cell's kind: the weapon cell a weapon, the shield cell a shield, every
// other cell of the row an armour piece, a cell past the row an item of an
// added place. An empty cell is an empty slot.
func CheckCharacterCells(t *Table, cells map[int]string) error {
	_, _, err := checkCharacterCells(t, cells, false)
	return err
}

func checkCharacterCells(t *Table, cells map[int]string, authored bool) (row equipmentRow, added map[int]sim.Position, err error) {
	for _, pos := range slices.Sorted(maps.Keys(cells)) {
		name := cells[pos]
		if pos < 0 || pos >= len(row) && name == "" {
			return row, nil, fmt.Errorf("no equipment cell %d", pos)
		}
		if name == "" {
			continue
		}
		c := itemHead(name, t, shownLast)
		if fault := c.droppedElement(); authored && fault != nil {
			return row, nil, fault
		}
		var item sim.ItemInstance
		switch {
		case pos == data.HumanCellWeapon:
			var w data.Weapon
			w, item, err = c.weapon(t)
			if err == nil && t.HeldPairMissing(w.Code) {
				err = ErrHeldPair
			}
		case pos == data.HumanCellShield:
			_, item, err = c.shield(t)
		case pos >= len(row):
			_, item, err = c.shield(t)
			if err != nil {
				_, item, err = c.armor(t)
			}
		default:
			_, item, err = c.armor(t)
		}
		if err != nil {
			return row, nil, fmt.Errorf("%q: %w", name, err)
		}
		if m, ok := PositionFor(t, item.Code); ok && pos != data.HumanCellWeapon {
			if added == nil {
				added = make(map[int]sim.Position)
			}
			added[pos] = sim.Position{Key: m.Position.Key, Slot: m.Position.Slot, Item: item}
		} else if pos < len(row) {
			row[pos] = c
		} else {
			return row, nil, fmt.Errorf("%q: no item of an added wear position", name)
		}
	}
	return row, added, nil
}
