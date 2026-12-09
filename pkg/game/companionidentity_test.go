package game

import (
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
)

// Speakers and registry name one companion per placement: by type none, by
// server id the first row of a shared id.
func TestSpeakersAndRegistryAgreeOnWhichPlacementIsACompanion(t *testing.T) {
	const serverID = 10220
	edition := base.Game("").Edition()
	edition.PartyProfile.Rows = []base.PartyIdentity{
		{Identity: 22, ServerID: serverID, Trigger: base.JoinTalkEnd},
		{Identity: 23, ServerID: serverID, Trigger: base.JoinLeave},
	}
	row := figureRow(3, 8, 0)
	row[0x18] = serverID
	table := &mapload.Table{Edition: &edition, Humans: dbCollection{{}, {name: "Row", params: row}}}
	for _, tc := range []struct {
		name string
		unit alm.Unit
		want int
	}{
		{"placement by type", alm.Unit{ClassID: 3, ClassSubID: 5}, 0},
		{"placement by server id", alm.Unit{ClassID: 3, DefID: serverID}, 22},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &alm.Map{Units: []alm.Unit{tc.unit}}
			speakers := entitySpeakers(m, table)
			if len(speakers) != 1 {
				t.Fatalf("%d candidates, want 1", len(speakers))
			}
			id, ok := mapload.RegistryNPC(tc.unit, table)
			if ok != speakers[0].hero || (ok && int32(id) != speakers[0].npc) {
				t.Errorf("registry says %d %t, speakers say %d %t", id, ok, speakers[0].npc, speakers[0].hero)
			}
			if got := int(speakers[0].npc); got != tc.want {
				t.Errorf("speaker companion %d, want %d", got, tc.want)
			}
		})
	}
}
