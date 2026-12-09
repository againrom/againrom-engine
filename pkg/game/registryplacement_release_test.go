package game

import (
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The installed map of mission 40 places a companion: on the first game
// companion 25 (unit 6, owner 2), on the second identity 23 (unit 89, owner
// 3), and its script hands him over. Met before, with a waiting record
// that carries the quest document, he enters from that record under the
// map's unit number and owner; never met, he enters as the map holds him.
func TestReleaseMissionFortyPlacesAMetCompanionFromHisRecord(t *testing.T) {
	f := releaseFront(t)
	second := f.Archives.Base.Profile.GameOf() == base.GameROM2
	id, unit, owner, handed := 25, uint16(6), uint32(2), []int{25}
	hero := identityHero()
	if second {
		id, unit, owner, handed = 23, 89, 3, []int{23}
	} else {
		hero = bestGearMember(t, f, false)
	}
	s := &CampaignSession{Town: NewTown(Campaign{}), Carried: []mapload.PartyMember{hero}}
	if !s.joinMember(f.townInstall(), base.PartyIdentity{Identity: id, Chapter: 40, Trigger: base.JoinMap}) {
		t.Fatalf("companion %d was not built", id)
	}
	record := s.Carried[1]
	record.CarriedItems = append(record.CarriedItems, sim.PlainItem(uint16(data.QuestDocumentCode)))
	record.Carried = append(record.Carried, uint16(data.QuestDocumentCode))
	addr, _ := MissionMap(40)
	raw, err := f.Archives.Containers.ReadFile(addr)
	if err != nil {
		t.Fatal(err)
	}
	for _, met := range []bool{true, false} {
		name := "met"
		if !met {
			name = "never met"
		}
		t.Run(name, func(t *testing.T) {
			m, err := tableFiles(f.Table).openMap(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := mapload.MapHandovers(m, f.Table); !slices.Equal(got, handed) {
				t.Fatalf("map 40 hands over %v, want %v", got, handed)
			}
			table := *f.Table
			if met {
				table.Waiting = []mapload.PartyMember{record}
			}
			w, st, err := mapload.StartMission(m, &table, mapload.DifficultyNormal, []mapload.PartyMember{hero})
			if err != nil {
				t.Fatal(err)
			}
			for i, u := range m.Units {
				if u.UnitID != unit {
					continue
				}
				e := sim.EntityID(i)
				p, got := st.Roster[e], sim.Entity{}
				got, _ = w.Entity(e)
				if got.MapUnitID != unit || got.Owner != owner || carriesQuestDocument(w, e) != met {
					t.Fatalf("companion %d enters as %q, unit %d, owner %d, quest document %t; met %t",
						id, p.ID, got.MapUnitID, got.Owner, carriesQuestDocument(w, e), met)
				}
				return
			}
			t.Fatalf("map 40 placed no companion %d", id)
		})
	}
}
