package game

import (
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// A mod mission started by its number with a party that names no main hero is
// played for the hero of the game it starts over: the guest record keeps his
// kind and the world opens with it, so the speakers whose face depends on the
// player's hero take it from him and not from the party's first member. A
// party that names the hero keeps the kind out of the world.
func TestGuestMissionWithoutMainHeroKeepsTheStartingHerosKind(t *testing.T) {
	for name, tc := range map[string]struct {
		party string
		want  data.FigureDir
	}{
		"hero off": {`[{ character = "npc22" }]`, data.FigureDirFor(false, false)},
		"hero on":  {`[{ hero = true }, { character = "npc22" }]`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := mod.ParseMissions("flow", mod.MissionsFile, []byte(`[[mission]]
key = "monk"
number = 25
map = "maps/monk.alm"
after = 20
class = "fighter"
sex = "male"
party = `+tc.party+`
`), func(string) (string, bool) { return "", false }, "en")
			if err != nil {
				t.Fatal(err)
			}
			d.Missions[0].MapBytes = synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "monk"})
			f := missionFlowFront(t, false, d)
			hero, ok := f.townInstall().character(mapload.CharacterSpec{Row: 28}, "Leader", nil)
			if !ok {
				t.Fatal("main hero definition was refused")
			}
			hero.ID, hero.StartingHero, hero.PlayerCharacter = "hero", true, true
			hero.Mage, hero.FigureDir = false, string(data.FigureDirFor(false, false))
			if k := mapload.StartingHeroKind(mapload.HeroHold{Party: []mapload.PartyMember{hero}}); k != herokind.MaleFighter {
				t.Fatalf("the hero is a %s", k)
			}
			newGame, err := f.prepareNewGameWith(10, 0, []mapload.PartyMember{hero})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, _, _, _, _, _, _, _, _, err := newGame(); err != nil {
				t.Fatal(err)
			}
			f.Carried = []mapload.PartyMember{hero}
			openMissionFlow(t, f, 25)
			if got := f.live.mission.hero.Dir; got != tc.want {
				t.Errorf("the world speaks for %q, want %q", got, tc.want)
			}
		})
	}
}
