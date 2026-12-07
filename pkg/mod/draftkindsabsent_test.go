package mod

import "testing"

type noDrafts struct{}

func (noDrafts) Draft(string) ([]byte, bool) { return nil, false }
func (noDrafts) Drafted() []string           { return nil }

// Absent terrain and speakers drafts clear the records.
func TestOverlayDraftsOfAbsentTerrainAndSpeakersClearsTheRecords(t *testing.T) {
	d := Data{}
	d.Terrain.Groups = []TerrainGroup{{}}
	d.Speakers.Speakers = []Speaker{{}}
	if err := OverlayDrafts(DataReader{Mod: "m", Dir: t.TempDir(), Lang: "en"}, &d, noDrafts{}); err != nil {
		t.Fatal(err)
	}
	if !d.Terrain.Empty() || len(d.Speakers.Speakers) != 0 {
		t.Fatalf("terrain %d groups, %d speakers stay", len(d.Terrain.Groups), len(d.Speakers.Speakers))
	}
}
