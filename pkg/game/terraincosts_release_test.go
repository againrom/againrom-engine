package game

import (
	"os"
	"testing"

	"againrom/pkg/mapload"
)

// TestReleaseInstalledTerrainCostTable reads either game's installed map.reg
// into the definitions table. On the shipped roots of both games it holds the
// compiled shipped values (R2-ENGINE-2593), so a shipped mission's cost plane
// is unchanged.
func TestReleaseInstalledTerrainCostTable(t *testing.T) {
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: the installed cost table needs a lawful install")
	}
	archives, err := OpenArchives(root)
	if err != nil {
		t.Fatal(err)
	}
	defs, err := LoadDefinitionsOf(archives.Containers, archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	if defs.Table.TerrainCosts == nil {
		t.Fatalf("%v install read no Terrain cost table", archives.Game())
	}
	if got, want := *defs.Table.TerrainCosts, (*mapload.Table)(nil).TerrainCostTable(); got != want {
		t.Fatalf("installed Terrain cost table %v, compiled shipped values %v", got, want)
	}
}
