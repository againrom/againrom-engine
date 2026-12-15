package ui

import (
	"encoding/json"
	"maps"
	"testing"
)

// A profile file written before the rows were the host's loads as it did, and
// the file the editor writes keeps the keys it has always had.
func TestPanelProfileKeepsThePartyKeysAsWritten(t *testing.T) {
	old := `{"testparty":{"hero":2,"custom":true,"cards":{"hero":{"on":true,"skills":true,"spells":false,"best":true},"npc22":{"on":false,"skills":false,"spells":true,"best":false},"npc23":{"on":"yes"}}}}`
	p := readPanelProfile([]byte(old), nil)
	if p.partyHero != 2 || !p.partyCustom || len(p.party) != 2 {
		t.Fatalf("profile read %+v", p)
	}
	if want := (map[string]int{"on": testPartyTicked, "skills": testPartyTicked, "spells": 0, "best": testPartyTicked}); !maps.Equal(p.party["hero"], want) {
		t.Fatalf("hero card %v, want %v", p.party["hero"], want)
	}
	if got, want := testPartyMemberOf(p.party["npc22"], testRows()), tpm(false, false, true, false); got != want {
		t.Fatalf("npc22 card %+v, want %+v", got, want)
	}
	var back struct {
		Testparty struct {
			Cards map[string]map[string]bool
		}
	}
	if err := json.Unmarshal(p.bytes(), &back); err != nil {
		t.Fatal(err)
	}
	if want := (map[string]bool{"on": true, "skills": true, "spells": false, "best": true}); !maps.Equal(back.Testparty.Cards["hero"], want) {
		t.Fatalf("hero card written as %v", back.Testparty.Cards["hero"])
	}
}
