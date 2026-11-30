package game

import (
	"encoding/json"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// The guest record a save carries holds the chosen hero kind, so after a load
// the mission identity answers the same kind and the hero band takes it.
func TestGuestHeroKindSurvivesASaveAndLoad(t *testing.T) {
	m := guestDecl()
	m.Party = []mod.GuestMember{{Character: "npc22"}}
	d := mod.MissionData{Missions: []mod.Mission{m}}
	member := mapload.PartyMember{ID: "npc:22", Name: "Guest", CompanionNPC: 22, PlayerCharacter: true}
	for _, dir := range []data.FigureDir{data.FigureDirManFighter, data.FigureDirFor(true, true)} {
		g := &guestMission{mission: m, stash: []byte("town"), start: member, chain: d.Chain(m),
			hero: &guestHero{Mage: dir.Mage(), FigureDir: string(dir)}}
		raw, err := json.Marshal(currentSessionData{Guest: g.record()})
		if err != nil {
			t.Fatal(err)
		}
		var s currentSessionData
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		back, err := restoreGuest(&s, mapload.ModContext{Missions: d})
		if err != nil {
			t.Fatal(err)
		}
		if got := newMissionIdentity(m.Number, back, d).heroDir(); got != dir {
			t.Errorf("after a load the guest mission answers hero %q, want %q", got, dir)
		}
		if tr := guestHeroTraits(newMissionIdentity(m.Number, back, d).heroDir()); tr == nil || tr.Mage != dir.Mage() || tr.Female != dir.Female() {
			t.Errorf("after a load the hero band takes %+v for %q", tr, dir)
		}
	}
}

// A guest mission whose party leaves the main hero out binds the roles against
// the chosen kind: a companion alone is bound to its own role, and the main
// hero role is bound to nobody.
func TestGuestHeroBandBindsCompanionToItsOwnRole(t *testing.T) {
	table := shippedHeroTable(t)
	guest := *table
	guest.GuestHero = guestHeroTraits(data.FigureDirManFighter)
	// npc22 is a mage of the other sex than the main hero.
	party := []mapload.PartyMember{heroMember("npc:22", true, true, 1, func(p *mapload.PartyMember) { p.CompanionNPC = 22 })}
	id := func(i int) sim.EntityID { return sim.EntityID(100 + i) }

	refs := campaignScriptPartyRefs(&alm.Map{}, &guest, party, id, nil)
	if !refs.HasCompanion || refs.Companion != 100 {
		t.Errorf("the companion role is %v/%d, want it bound to the companion alone", refs.HasCompanion, refs.Companion)
	}
	if refs.HasHero {
		t.Errorf("the main hero role is bound to %d, want nobody", refs.Hero)
	}

	// A fighter of the chosen kind's own face and sex is no main hero either.
	twin := []mapload.PartyMember{heroMember("twin", false, false, 5)}
	if refs := campaignScriptPartyRefs(&alm.Map{}, &guest, twin, id, nil); refs.HasHero {
		t.Errorf("a companion that looks like the chosen kind is bound to the main hero role: %d", refs.Hero)
	}
}
