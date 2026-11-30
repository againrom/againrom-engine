package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
)

// A mission started by its number over a new game, as the editor's test play
// starts it, plays for the hero the player chose: with the party leaving the
// main hero out, the main hero role (speaker 21) is drawn as that hero's kind
// and the companion's own role (speaker 22) keeps her own figure; with the
// hero in the party the roles are the same.
func TestTestPlayWithoutMainHeroKeepsEveryRole(t *testing.T) {
	for name, party := range map[string]string{
		"hero off": `[{ character = "npc22" }]`,
		"hero on":  `[{ hero = true }, { character = "npc22" }]`,
	} {
		t.Run(name, func(t *testing.T) {
			f := grantedPartyFront(t, party)
			f.NPCFaces = partySpeakerFaces(t)
			hero, ok := f.townInstall().character(mapload.CharacterSpec{Row: 28}, "Leader", nil)
			if !ok {
				t.Fatal("main hero definition was refused")
			}
			hero.ID, hero.StartingHero, hero.PlayerCharacter = "hero", true, true
			hero.Mage, hero.FigureDir = false, string(data.FigureDirFor(false, false))
			open, err := f.prepareNewGameWith(grantedPartyMission, 0, []mapload.PartyMember{hero})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
				t.Fatal(err)
			}
			want := map[int]data.FigureDir{21: data.FigureDirFor(false, false), 22: data.FigureDirFor(true, true)}
			for id, dir := range want {
				clear(f.live.figurePics)
				f.live.SpeakerFace(id)
				var got []data.FigureDir
				for key := range f.live.figurePics {
					got = append(got, key.fig.Dir)
				}
				if len(got) != 1 || got[0] != dir {
					t.Errorf("speaker %d is drawn as %v, want %v", id, got, dir)
				}
			}
		})
	}
}
