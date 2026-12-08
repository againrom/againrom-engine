package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A SAV reader or writer takes its actor key maps from savedActorKeys.
func TestSavedActorKeyMapsHaveOneBuilder(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatalf("module root not found from %s: %v", wd, err)
	}
	for _, name := range []string{
		"savactoractions.go", "originalcellrecords.go", "savspellgraph.go",
		"savdelivery_current.go", "worldsave.go", "currentworldspatial.go",
		"originalgroups.go", "originalactorbooks.go",
	} {
		raw, err := os.ReadFile(filepath.Join(root, "pkg", "game", name))
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		for _, shape := range []string{"map[uint32]sim.EntityID", "map[sim.EntityID]uint32", "func recordKeys("} {
			if strings.Contains(src, shape) {
				t.Errorf("pkg/game/%s builds its own actor key map (%s); use savedActorKeys", name, shape)
			}
		}
	}
}
