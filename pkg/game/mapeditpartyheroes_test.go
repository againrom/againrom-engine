package game

import (
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The group choices of both games offer the party value first, by its name.
func TestGroupChoicesOfBothGamesOfferMainHeroesFirst(t *testing.T) {
	first := parameterEditor(t).Document().Script.Targets[mapload.ScriptGroup]
	d, err := secondTestInspector(t).inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	second := d.Script.Targets[mapload.ScriptGroup]
	for name, targets := range map[string][]ui.InspectionScriptTarget{"first game": first, "second game": second} {
		if len(targets) < 2 || targets[0].Value != scriptprofile.PartyHeroesGroup || targets[0].Name != "Main Heroes" {
			t.Errorf("%s: group choices start %+v, want Main Heroes first", name, targets)
		}
		if targets[1].Value == scriptprofile.PartyHeroesGroup {
			t.Errorf("%s: the party value is offered twice", name)
		}
	}
}

// The binding resolves the party value on a one-player map with a party and
// on no other, as it does the hero band.
func TestPartyValueResolvesOnlyOnAOnePlayerMapWithAParty(t *testing.T) {
	id := func(i int) sim.EntityID { return sim.EntityID(i) }
	party := []mapload.PartyMember{heroMember("hero", false, true, 3, starting), heroMember("mage", true, true, 1)}
	if refs := campaignScriptPartyRefs(&alm.Map{}, nil, party, id, nil); !refs.PartyHeroes {
		t.Error("a one-player map with a party left the party value unresolved")
	}
	multi := &alm.Map{}
	multi.Meta.Word70 = 4
	if refs := campaignScriptPartyRefs(multi, nil, party, id, nil); refs.PartyHeroes {
		t.Error("a map whose player capacity exceeds one resolved the party value")
	}
	if refs := campaignScriptPartyRefs(&alm.Map{}, nil, nil, id, nil); refs.PartyHeroes {
		t.Error("an empty party resolved the party value")
	}
}

// The editor writes the value into the group slot and the parameter reads back
// by the name.
func TestMainHeroesIsWrittenAndReadBackByName(t *testing.T) {
	e := parameterEditor(t)
	value := strconv.FormatUint(uint64(scriptprofile.PartyHeroesGroup), 10)
	scriptWindowSet(t, e, "Action", 0, "value1", value)
	e.Select(trigRecord(t, e, "Trigger", 0), false)
	for _, line := range e.PopupLines() {
		if strings.Contains(line, "Group Main Heroes,") {
			return
		}
	}
	t.Fatalf("the parameter does not read back as Main Heroes:\n%s", trigLines(e))
}

// Main Heroes are the permanent members only: a tavern hire is in the party and
// not among them.
func TestMainHeroIDsLeaveHiredMercenariesOut(t *testing.T) {
	hire := heroMember("hire", false, false, 5, func(p *mapload.PartyMember) { p.MercenaryType = 1; p.PlayerCharacter = false })
	party := []mapload.PartyMember{heroMember("hero", false, true, 3, starting), hire, heroMember("mage", true, true, 1)}
	got := mapload.MainHeroIDs(party, []sim.EntityID{40, 41, 42})
	if len(got) != 2 || got[0] != 40 || got[1] != 42 {
		t.Fatalf("main heroes are %v, want [40 42]", got)
	}
}

// The group choices offer one Player's group per player of the map right after
// Main Heroes, and the parameter reads back by that name.
func TestPlayersGroupIsOfferedAfterMainHeroesWrittenAndReadBack(t *testing.T) {
	e := parameterEditor(t)
	targets := e.Document().Script.Targets[mapload.ScriptGroup]
	if len(targets) < 2 || targets[1].Value <= scriptprofile.PlayerGroupBase || !strings.HasPrefix(targets[1].Name, "Player's group: ") {
		t.Fatalf("the choices after Main Heroes are %+v", targets)
	}
	value := strconv.FormatUint(uint64(targets[1].Value), 10)
	scriptWindowSet(t, e, "Action", 0, "value1", value)
	e.Select(trigRecord(t, e, "Trigger", 0), false)
	for _, line := range e.PopupLines() {
		if strings.Contains(line, "Group "+targets[1].Name+",") {
			return
		}
	}
	t.Fatalf("the parameter does not read back as %q:\n%s", targets[1].Name, trigLines(e))
}
