package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/random"
)

func drawsOf(lead func(*random.MSVC)) int {
	if lead == nil {
		return 0
	}
	r := random.MSVC{State: random.OriginalStartSeed}
	lead(&r)
	probe := random.MSVC{State: random.OriginalStartSeed}
	for n := 0; n < 100; n++ {
		if probe.State == r.State {
			return n
		}
		probe.Rand()
	}
	return -1
}

func TestFameStartupDrawsFollowTheHallSource(t *testing.T) {
	dir := t.TempDir()
	s := fameStore{Dir: dir}
	if got := drawsOf(s.startupDraws()); got != 9 {
		t.Fatalf("absent hall: %d draws, want 9", got)
	}
	path := filepath.Join(dir, fameFileName)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := drawsOf(s.startupDraws()); got != 9 {
		t.Fatalf("empty hall: %d draws, want 9", got)
	}
	if err := os.WriteFile(path, []byte{0, 0, 0, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := drawsOf(s.startupDraws()); got != 0 {
		t.Fatalf("non-empty hall: %d draws, want 0", got)
	}
	// Start-up reads the profile's hall once the save seams name the profile,
	// and builds the grids after its draws (DIV-2735).
	f := currentPoolFixtureFront(t, 91)
	if got := drawsOf(f.hallLead()); got != 9 {
		t.Fatalf("launch without a profile: %d draws, want 9", got)
	}
	f.ConfigureSaveSeams(f.App("hall lead"), SaveStore{Dir: filepath.Join(dir, "saves")}, OriginalStore{}, nil)
	if got := drawsOf(f.hallLead()); got != 0 {
		t.Fatalf("the profile's non-empty hall: %d draws, want 0", got)
	}
}
