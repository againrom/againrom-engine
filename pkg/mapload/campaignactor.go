package mapload

import (
	"fmt"

	"againrom/pkg/data"
)

// CampaignActorProfile selects templates and membership without a game branch.
type CampaignActorProfile struct {
	HumanName                             string
	UnitName                              string
	ServerBase, ServerStride              int32
	StageDivisor, StageBias               int
	Temporary, PlayerCharacter            bool
	RowFigure, RowRotation, RowDefinition bool
	// UnitPerson: a Units row taken as a person.
	UnitPerson bool
}

type CampaignActorSpec struct {
	CharacterSpec
	Profile         CampaignActorProfile
	Identity, Stage int
	MercenaryType   uint8
	Hire            bool
	// Unit makes Row a Units row.
	Unit bool
}

// CampaignActor resolves one campaign member through the installed row decoders.
func CampaignActor(t *Table, s CampaignActorSpec, party []PartyMember) (PartyMember, bool) {
	if t == nil {
		return PartyMember{}, false
	}
	profile := s.Profile
	row, unit := s.Row, s.Unit
	own := s.own()
	if s.NPC != 0 && row == 0 && t.Edition != nil {
		if identity, ok := t.Edition.PartyIdentity(int(s.NPC)); ok {
			row = data.FindHumanByServerID(t.Humans, identity.ServerID)
			if row == 0 {
				return PartyMember{}, false
			}
		}
	}
	if profile.HumanName != "" {
		row = data.FindHumanByName(t.Humans, fmt.Sprintf(profile.HumanName, s.Identity, s.Stage))
		if row == 0 {
			return PartyMember{}, false
		}
	}
	if profile.UnitName != "" {
		unit = true
		row = data.FindByName(t.Units, profile.UnitName)
		if row == 0 {
			return PartyMember{}, false
		}
	}
	if profile.ServerBase != 0 {
		key := profile.ServerBase + profile.ServerStride*int32(s.Identity)
		row, unit = campaignKeyRow(t, key)
		if row == 0 && profile.ServerStride != 0 && s.Identity > 0 {
			row, unit = campaignKeyRow(t, int32(s.Identity))
		} else if row != 0 && profile.StageDivisor != 0 {
			for suffix := int32(1); suffix <= 9; suffix++ {
				if keyedRow(t, unit, key+suffix) != 0 {
					if variant := keyedRow(t, unit, key+profile.tier(s.Stage)); variant != 0 {
						row = variant
					}
					break
				}
			}
		}
	}
	var p PartyMember
	var ok bool
	if unit {
		if t.Units == nil || row < 1 || row >= t.Units.Len() {
			return PartyMember{}, false
		}
		name := t.Units.EntryName(row)
		d, err := data.NewUnitDef(name, t.Units.EntryParams(row))
		if err != nil {
			return PartyMember{}, false
		}
		p = PartyMember{Name: name, Class: d.TypeID, FigureFace: int(d.Face),
			Hero:    data.Hero{Body: d.Body, Reaction: d.Reaction, Mind: d.Mind, Spirit: d.Spirit},
			Profile: data.Profile{HealthColumn: true, ManaColumn: d.ManaMax > 0}, HiredRotationSpeed: d.RotationSpeed}
	} else {
		s.CharacterSpec.Row = row
		p, ok = characterTemplate(t, s.CharacterSpec, party, profile.HumanName != "" || own)
		if !ok {
			return PartyMember{}, false
		}
		if profile.RowFigure || profile.RowRotation {
			d, err := data.NewHumanDef(t.Humans.EntryName(row), t.Humans.EntryParams(row))
			if err != nil {
				return PartyMember{}, false
			}
			if profile.RowFigure {
				look := d.Face
				if s.Face > 0 {
					look = s.Face
				}
				dir, face := data.FigureFor(d.TypeID, look, d.Gender)
				p.FigureDir, p.FigureFace, p.Mage = string(dir), face, dir.Mage()
			}
			if profile.RowRotation {
				p.HiredRotationSpeed = d.RotationSpeed
			}
		}
	}
	p.Temporary, p.PlayerCharacter, p.MercenaryType = profile.Temporary, profile.PlayerCharacter, s.MercenaryType
	if profile.RowDefinition {
		p.DefinitionRow = uint16(row)
	}
	if profile.UnitPerson && unit {
		p.Temporary, p.CampaignUnit, p.DefinitionRow = true, true, uint16(row)
	}
	if p.Membership().Is(TavernMember) {
		p.ID = ""
		if !unit && p.Carried == nil {
			p.Carried = make([]uint16, 0)
		}
	}
	if unit && own {
		p.CampaignUnit, p.DefinitionRow = true, uint16(row)
	}
	if s.Hire {
		if !campaignHire(s.Identity) && !own {
			return PartyMember{}, false
		}
		p.ID = (Membership{Kind: CampaignMember, Identity: s.Identity}).ID(0)
		p.CampaignHire, p.CampaignUnit = uint8(s.Identity), unit
	}
	if !unit {
		p.Profile.Female = femaleCaps(p, t)
	}
	return p, true
}

// tier is the last figure of the row key of stage.
func (p CampaignActorProfile) tier(stage int) int32 {
	return int32(p.StageBias + stage/p.StageDivisor)
}

// keyedRow is the Humans or Units row keyed key, 0 for none.
func keyedRow(t *Table, unit bool, key int32) int {
	if unit {
		return data.FindUnitByServerID(t.Units, key)
	}
	return data.FindHumanByServerID(t.Humans, key)
}

// CampaignActorTier reports whether t holds a row of s's own for its stage,
// so that CampaignActor builds another actor there than at no stage.
func CampaignActorTier(t *Table, s CampaignActorSpec) bool {
	profile := s.Profile
	switch {
	case t == nil:
		return false
	case profile.HumanName != "":
		return data.FindHumanByName(t.Humans, fmt.Sprintf(profile.HumanName, s.Identity, s.Stage)) != 0
	case profile.ServerBase == 0 || profile.StageDivisor == 0:
		return false
	}
	key := profile.ServerBase + profile.ServerStride*int32(s.Identity)
	row, unit := campaignKeyRow(t, key)
	tier := profile.tier(s.Stage)
	return row != 0 && tier >= 1 && tier <= 9 && keyedRow(t, unit, key+tier) != 0
}

func campaignKeyRow(t *Table, key int32) (int, bool) {
	if row := data.FindHumanByServerID(t.Humans, key); row != 0 {
		return row, false
	}
	return data.FindUnitByServerID(t.Units, key), true
}
