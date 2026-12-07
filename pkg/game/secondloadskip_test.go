package game

import (
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
)

func TestSecondMissionFileSkipsAHeadDifficultyNamingNoLevel(t *testing.T) {
	for _, c := range []struct {
		word uint32
		want mapload.Difficulty
	}{{1, mapload.DifficultyEasy}, {3, mapload.DifficultyHard}, {0, mapload.DifficultyNormal}, {7, mapload.DifficultyNormal}, {0xffffffff, mapload.DifficultyNormal}} {
		sf, err := sav.Open(secondMissionFile(secondMissionFixtureHero(), secondMissionStore(4, 0, -1)))
		if err != nil {
			t.Fatal(err)
		}
		sf.SetDifficulty(c.word)
		f, _, _ := secondMissionLoadFile(t, sf.Marshal())
		if f.Difficulty != c.want {
			t.Fatalf("head word %#x loaded at %d, want %d", c.word, f.Difficulty, c.want)
		}
	}
}

func TestSecondMissionFileSkipsASelectionIdNoObjectCarries(t *testing.T) {
	nodes := secondMissionStoreNodes(4, 0, -1)
	for i := range nodes {
		if nodes[i].Name == "Objects" {
			nodes[i].Children = []synth.RegNode{{Name: "Selection", Kind: 0x06, Ints: []int32{1, 9999}}}
		}
	}
	f, _, _ := secondMissionLoadFile(t, secondMissionFile(secondMissionFixtureHero(), synth.Reg(0x11, nodes)))
	e := secondMissionActor(t, f.live.world)
	if v := secondMissionStateOf(t, f).view; !slices.Equal(v.Selection, []uint32{uint32(e.ID)}) {
		t.Fatalf("selection %v, want the hero alone", v.Selection)
	}
}
