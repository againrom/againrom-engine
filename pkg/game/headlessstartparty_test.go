package game

import (
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mapload"
)

func TestStartMissionFromWithdrawsAPartyCompanionTheMapPlaces(t *testing.T) {
	const paladinType, paladinServerID, companionNPC, placedUnit = 5, 777, 25, 2
	p := humansParams(20, 0, 1)
	p[16], p[18], p[24] = paladinType, 0, paladinServerID
	npcReg, err := reg.Parse(synth.Reg(kindRoot, []synth.RegNode{
		{Name: "npc25", Kind: kindDir, Children: []synth.RegNode{
			{Name: "Flags", Kind: 0x00, Str: "Hero,Human"},
			{Name: "DataBinID", Kind: kindInt, Int: paladinServerID},
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	table := &mapload.Table{Humans: dbCollection{{}, {name: "Paladin", params: p}}, NPC: data.LoadNPCDefs(npcReg)}
	const side = 128
	m := &alm.Map{Width: side, Height: side, Tiles: make([]uint16, side*side), Overlay: make([]uint8, side*side),
		Units: []alm.Unit{{X: 0x0E80, Y: 0x0C80, ClassID: paladinType, ClassSubID: companionNPC, Flags: 1,
			UnitID: placedUnit, Owner: 2}}}
	party := []mapload.PartyMember{
		{ID: "hero", Name: "Hero", StartingHero: true, PlayerCharacter: true, Class: 1,
			FigureDir: string(data.FigureDirManFighter), FigureFace: 5},
		{ID: "npc:25", Name: "Paladin", PlayerCharacter: true, CompanionNPC: companionNPC},
	}
	ms, err := StartMissionFrom(m, "fixture.alm", 10, table, mapload.DifficultyNormal, party)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(ms.World.Entities()); n != 2 {
		t.Errorf("%d entities, want the hero and the companion once", n)
	}
	if got := ms.Party[1].PlacedUnit; got != placedUnit {
		t.Errorf("companion unit number %d, want %d", got, placedUnit)
	}
	// He takes the number also where the start left his placement out.
	mapload.WithdrawPartyPlacements(&alm.Map{}, table, party, ms.authoredUnits)
	if got := party[1].PlacedUnit; got != placedUnit {
		t.Errorf("companion of a left-out placement has unit number %d, want %d", got, placedUnit)
	}
	if len(ms.authoredUnits) != 1 {
		t.Errorf("%d authored units recorded, want 1", len(ms.authoredUnits))
	}
}
