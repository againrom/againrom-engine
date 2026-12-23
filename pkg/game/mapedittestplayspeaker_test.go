package game

import (
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// partySpeakerFaces are the registry records of the first game's six hero
// roles, speakers 21 to 26, and the four archetypes the unanswered ones take.
func partySpeakerFaces(t *testing.T) map[int32]data.NPCFace {
	t.Helper()
	section := func(name, flags string, face int32) synth.RegNode {
		children := []synth.RegNode{{Name: "Flags", Kind: 0, Str: flags}}
		if face != 0 {
			children = append(children, synth.RegNode{Name: "Face", Kind: kindInt, Int: face})
		}
		return synth.RegNode{Name: name, Kind: kindDir, Children: children}
	}
	registry, err := reg.Parse(synth.Reg(kindRoot, []synth.RegNode{
		section("MaleFighter", "", 5), section("MaleMage", "", 3),
		section("FemaleFighter", "", 1), section("FemaleMage", "", 1),
		section("npc21", "Hero,Me,Start", 0),
		section("npc22", "Hero,Mage,!MySex,Start", 0),
		section("npc23", "Hero,!Mage,!MySex,Start", 0),
		section("npc24", "Hero,!MyClass,MySex,Start", 0),
		section("npc25", "Hero", 0),
		section("npc26", "Hero,Mage", 0),
	}))
	if err != nil {
		t.Fatal(err)
	}
	return data.LoadNPCFaces(registry)
}

// guestSpeakerFigures starts a mission whose party is the guest party of the
// test play of a hero of kind k, with the main hero in it or switched off, and
// returns the figure each hero role speaker 21 to 26 is drawn as.
func guestSpeakerFigures(t *testing.T, k herokind.Kind, heroOn bool) map[int]figureID {
	t.Helper()
	return guestSpeakerFiguresWith(t, k, heroOn, nil)
}

// guestSpeakerFiguresWith is guestSpeakerFigures after tune has edited the
// fixture's Humans rows.
func guestSpeakerFiguresWith(t *testing.T, k herokind.Kind, heroOn bool, tune func(humans dbCollection)) map[int]figureID {
	t.Helper()
	pf, _, s := partyFixture(t)
	if tune != nil {
		tune(pf.x.table.Humans.(dbCollection))
	}
	game := &FrontEnd{InstallResources: InstallResources{Table: pf.x.table, Archives: pf.x.archives}}
	_, members := s.testPlayOffer(k)
	if len(members) != 6 {
		t.Fatalf("%s: the offer holds %d members", k, len(members))
	}
	if !heroOn {
		members = members[1:]
	}
	ref := []mapload.PartyMember{{ID: "hero", StartingHero: true, PlayerCharacter: true, Mage: k.Mage(),
		FigureDir: string(data.FigureDirFor(k.Mage(), k.Female())), Hero: data.Hero{Body: 10}}}
	declared := mod.Mission{Number: 10, Party: members}
	party, err := game.guestParty(declared, pf.x.testPlayNumber(s.workspace), ref, nil, true)
	if err != nil {
		t.Fatal(err)
	}

	f := missionFrontEnd(t)
	f.Table = &mapload.Table{Humans: pf.x.table.Humans}
	f.NPCFaces = partySpeakerFaces(t)
	f.Carried = party
	f.Town = &Town{}
	if !heroOn {
		// The start reads the waiting party from its town save.
		f.Campaign = resolved(saveCampaign(), nil)
		f.Town.guest = &guestMission{mission: declared, stash: city1099Fixture(t), start: party[0], rest: party[1:],
			hero: &guestHero{Mage: k.Mage(), FigureDir: string(data.FigureDirFor(k.Mage(), k.Female()))}}
	}
	app := f.App("guest speakers")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	// The picture needs no art: the figure the speaker is composed from is
	// the key the driver caches it under.
	out := map[int]figureID{}
	for id := 21; id <= 26; id++ {
		clear(f.live.figurePics)
		f.live.SpeakerFace(id)
		for key := range f.live.figurePics {
			out[id] = key.fig
		}
	}
	return out
}

// A guest mission whose party leaves the main hero out is played for the hero
// of the chosen kind: each hero role speaker takes the face the campaign gives
// that role beside that main hero, as it does with the hero in the party. The
// main hero role, speaker 21, takes the figure of the chosen kind.
func TestGuestMissionWithoutMainHeroSpeaksForTheChosenKind(t *testing.T) {
	for _, k := range []herokind.Kind{herokind.MaleFighter, herokind.FemaleFighter, herokind.MaleMage, herokind.FemaleMage} {
		want := guestSpeakerFigures(t, k, true)
		got := guestSpeakerFigures(t, k, false)
		for id := 21; id <= 26; id++ {
			if want[id] == (figureID{}) {
				t.Errorf("%s: with the hero on, speaker %d has no figure", k, id)
			}
			if got[id] != want[id] {
				t.Errorf("%s: speaker %d is %+v with the main hero off, %+v with him on", k, id, got[id], want[id])
			}
		}
	}
}

// With the main hero left out, the main hero role speaks with the face of the
// chosen kind's chargen base row, whatever that face is.
func TestGuestMainHeroSpeaksWithTheChargenRowFace(t *testing.T) {
	for _, k := range []herokind.Kind{herokind.MaleFighter, herokind.FemaleFighter, herokind.MaleMage, herokind.FemaleMage} {
		const marked = 9
		got := guestSpeakerFiguresWith(t, k, false, func(humans dbCollection) {
			for _, name := range data.ChargenBaseNames() {
				if i := data.FindHumanByName(humans, name); i != data.NotFound {
					humans[i].params[17] = marked
				}
			}
		})
		if got[21].Face != marked || got[21].Dir != data.FigureDirFor(k.Mage(), k.Female()) {
			t.Errorf("%s: the main hero speaks as %+v, want face %d of the chargen row", k, got[21], marked)
		}
	}
}
