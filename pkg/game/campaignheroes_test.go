package game

import (
	"slices"
	"testing"

	"againrom/pkg/mapload"
)

func TestCampaignHeroesKeepHomeRolesAndNewestRecords(t *testing.T) {
	record := func(npc int, name string, previous *guestMission) *guestMission {
		return &guestMission{member: &mapload.PartyMember{CompanionNPC: npc, Name: name, StartingHero: true}, previous: previous}
	}
	home := []mapload.PartyMember{
		{ID: "hero", Name: "hero", StartingHero: true, PlayerCharacter: true},
		{ID: "home", Name: "home", CompanionNPC: 22, PlayerCharacter: true},
		{CompanionNPC: 24, Name: "fallen"},
	}
	early := record(22, "early", record(23, "monk", nil))
	late := record(22, "late", record(24, "fallen", record(25, "scout", nil)))
	guest := []mapload.PartyMember{{Name: "guest", CompanionNPC: 26, StartingHero: true}, {Name: "one"}, {Name: "two"}}
	hires := bankHires
	hires.rows = hires.rows[:1]
	type step struct {
		name, key string
		where     heroPlace
		main      bool
	}
	for _, tc := range []struct {
		name   string
		source campaignHeroes
		want   []step
	}{
		{"party", campaignHeroes{party: home, records: early}, []step{
			{"hero", "hero", withPlayer, true}, {"home", "npc:22", withPlayer, false},
			{"fallen", "npc:24", withPlayer, false}, {"monk", "npc:23", fromChain, false},
		}},
		{"guest and waiting town", campaignHeroes{party: guest, waiting: home, records: early, won: late,
			fallen: []string{companionKey(24)}, hire: &hires}, []step{
			{"guest", "npc:26", withPlayer, false}, {"one", "", withPlayer, false}, {"two", "", withPlayer, false},
			{"hero", "hero", inWaiting, true}, {"late", "npc:22", inWaiting, false},
			{"scout", "npc:25", fromChain, false}, {"monk", "npc:23", fromChain, false}, {"", "hire:1", forHire, false},
		}},
		{"won links", campaignHeroes{records: early, won: late}, []step{
			{"late", "npc:22", fromChain, false}, {"fallen", "npc:24", fromChain, false},
			{"scout", "npc:25", fromChain, false}, {"monk", "npc:23", fromChain, false},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []step
			for h := range tc.source.walk() {
				v := step{key: h.key, where: h.where, main: h.main}
				if h.where != forHire {
					m := h.member()
					if h.where == withPlayer && m != &tc.source.party[h.index] {
						t.Errorf("%s lost its party slot", h.key)
					}
					v.name = m.Name
					if h.where == fromChain && m.StartingHero {
						t.Errorf("%s kept the guest role", h.key)
					}
				}
				got = append(got, v)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("walk %v, want %v", got, tc.want)
			}
			if _, ok := tc.source.lookup(""); ok {
				t.Error("an empty key matched")
			}
			if tc.source.waiting != nil {
				m, ok := tc.source.lookup(companionKey(22))
				if !ok || m.ID != "home" || m.Name != "late" || m.StartingHero || !m.PlayerCharacter {
					t.Errorf("waiting companion %+v, found %t", m, ok)
				}
			}
		})
	}
	if home[1].Name != "home" || !late.member.StartingHero {
		t.Fatal("reading changed a source")
	}
	played := campaignHeroes{party: guest, records: late, fallen: []string{companionKey(24)}}
	copies := campaignHeroes{waiting: mapload.CloneParty(home), fallen: played.fallen}
	var writes []string
	for h := range played.walk(copies) {
		if h.where == withPlayer {
			continue
		}
		writes = append(writes, h.key)
		if h.link != nil {
			h.link.member.Name += "!"
		} else {
			h.member().Name += "!"
		}
	}
	if !slices.Equal(writes, []string{"npc:22", "npc:25", "hero"}) ||
		late.member.Name != "late!" || !late.member.StartingHero || copies.waiting[0].Name != "hero!" ||
		copies.waiting[1].Name != "home" || home[0].Name != "hero" {
		t.Fatalf("writes %v, linked %q, copies %q and %q", writes, late.member.Name, copies.waiting[0].Name, copies.waiting[1].Name)
	}
	running := &guestMission{previous: late}
	merged := running.over(early).without(played.fallen)
	var names []string
	for g := merged; g != nil; g = g.previous {
		if g.member == nil {
			names = append(names, "running")
		} else {
			names = append(names, g.member.Name)
		}
	}
	if !slices.Equal(names, []string{"running", "late!", "scout!", "monk"}) {
		t.Fatalf("merged links %v", names)
	}
}
