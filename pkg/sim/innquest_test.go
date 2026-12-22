package sim

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInnQuestSurvivesTheCurrentSAVPolicy(t *testing.T) {
	w := rom2FormWorld(t, false)
	raw, err := json.Marshal(w.currentROM2Policy())
	if err != nil {
		t.Fatal(err)
	}
	input := strings.TrimSuffix(string(raw), "}") + `,"InnQuests":[{"Kind":5,"Owner":1,"Giver":9,"Target":10,"Subject":3661,"Reward":1000},{"Kind":2,"State":3,"Owner":1,"Giver":9,"Subject":3,"Count":2,"OfferPasses":7}]}`
	var policy CurrentROM2Policy
	if err = json.Unmarshal([]byte(input), &policy); err != nil {
		t.Fatalf("cannot load a delivery between inns: %v", err)
	}
	if err = w.restoreCurrentROM2Policy(&policy); err != nil {
		t.Fatal(err)
	}
	bytes, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err = cold.UnmarshalBinary(bytes); err != nil {
		t.Fatal(err)
	}
	saved, err := json.Marshal(cold.currentROM2Policy())
	if err != nil || !strings.Contains(string(saved), `"Subject":3661`) || w.Hash() != cold.Hash() {
		t.Fatal("delivery did not survive the world and SAV producers", err)
	}
}
