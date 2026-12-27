package mapload

import (
	"encoding/json"
	"strings"
	"testing"

	"againrom/pkg/sim"
)

// Without a mod's places a member's record has the bytes it had before them.
func TestPartyMemberBytesNameNoPositionsWithoutAMod(t *testing.T) {
	b, err := json.Marshal([]PartyMember{{ID: "hero", CarriedItems: []sim.ItemInstance{sim.PlainItem(1)}}})
	if err != nil || strings.Contains(string(b), "Positions") || !strings.Contains(string(b), `,"Layers":null,`) {
		t.Fatalf("%s %v", b, err)
	}
	var back []PartyMember
	if err := json.Unmarshal([]byte(strings.Replace(string(b), `"Layers":null`, `"Layers":[4]`, 1)), &back); err != nil || back[0].ID != "hero" {
		t.Fatal(err)
	}
}
