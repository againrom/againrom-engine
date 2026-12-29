package game

import "testing"

const chainFallenMark = "stashed"

// chainFallenRows are link 35 with companion 22 and link 36 with party row.
func chainFallenRows(row string) string {
	return afterRow(35, 30, `party = ["hero", "npc22"]`) + afterRow(36, 35, row)
}

// A companion who falls in link 35 stays gone from the waiting party through
// link 36 (also after a SAVE and LOAD in it) and after the chain; a link that
// names him builds him new, not from the stash; the hero returns.
func TestAPartyCompanionWhoFallsInAChainLinkStaysGone(t *testing.T) {
	for _, c := range []struct {
		name, row string
		names     bool
		fall      bool
	}{
		{"link names the hero only", `party = ["hero"]`, false, true},
		{"link names the main party", ``, false, true},
		{"link names him", `party = ["hero", "npc22"]`, true, true},
		{"he did not fall", `party = ["hero"]`, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows := chainFallenRows(c.row)
			f := registryFront(t, registryRows(t, rows), false, true)
			openMissionFlow(t, f, 10)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			winMissionFlow(t, f, 0)
			i := -1
			for j, p := range f.Carried {
				if p.CompanionNPC == 22 {
					i = j
				}
			}
			if i < 0 {
				t.Fatal("the town of chapter 30 granted no companion 22")
			}
			f.Carried[i].Name, f.Carried[i].OwnName = chainFallenMark, true
			openMissionFlow(t, f, 30)
			winMissionFlow(t, f, 35)
			openMissionFlow(t, f, 35)
			if c.fall {
				k := -1
				for j, p := range f.live.mission.party {
					if p.CompanionNPC == 22 {
						k = j
					}
				}
				if k < 0 {
					t.Fatal("mission 35 opened without companion 22")
				}
				if err := f.live.world.HeadlessKill(f.live.mission.ids[k]); err != nil {
					t.Fatal(err)
				}
				tickMission(f, 32)
			}
			winMissionFlow(t, f, 36)
			openMissionFlow(t, f, 36)
			lead, plays := registryCompanion(f.liveParty)
			if c.fall && c.names && (!plays || lead.Name == chainFallenMark) {
				t.Fatalf("link 36 plays companion 22 named %q (plays %t): he fell and must not come from the stash", lead.Name, plays)
			}
			if !c.fall && c.names && (!plays || lead.Name != chainFallenMark) {
				t.Fatalf("link 36 plays companion 22 named %q (plays %t), want the one who stood", lead.Name, plays)
			}
			saved := guestMissionSave(t, f)
			winRegistry(t, f)

			g := registryFront(t, registryRows(t, rows), false, true)
			opener, town, err := g.RestoreOriginal(saved)
			if err != nil || town {
				t.Fatalf("LOAD inside mission 36: %t %v", town, err)
			}
			if _, _, _, _, _, _, _, _, _, _, err := opener(); err != nil {
				t.Fatal(err)
			}
			winRegistry(t, g)
			for name, x := range map[string]*FrontEnd{"played": f, "loaded": g} {
				member, held := registryCompanion(x.Carried)
				switch {
				case c.fall && !c.names && held:
					t.Fatalf("%s: companion 22 fell in link 35 and the party %v holds him", name, partyIDs(x.Carried))
				case c.fall && !c.names && x.Town.guest != nil && x.Town.guest.holds(companionKey(22)):
					t.Fatalf("%s: a record of the fallen companion waits", name)
				case c.fall && c.names && held && member.Name == chainFallenMark:
					t.Fatalf("%s: the party holds companion 22 from the stash", name)
				case !c.fall && !held:
					t.Fatalf("%s: companion 22 did not fall and the party %v lost him", name, partyIDs(x.Carried))
				}
				hero := false
				for _, p := range x.Carried {
					hero = hero || p.StartingHero
				}
				if !hero {
					t.Fatalf("%s: the party %v lost its hero", name, partyIDs(x.Carried))
				}
			}
		})
	}
}
