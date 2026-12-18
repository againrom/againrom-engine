package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
)

const (
	regKindRoot = 0x11
	regKindDir  = 0x01
	regKindInt  = 0x02
)

func campaignModScenario(missions ...int) []byte {
	var sections []synth.RegNode
	for _, n := range missions {
		section := synth.RegNode{Name: "Mission" + strconv.Itoa(n), Kind: regKindDir}
		if n == 30 {
			section.Children = []synth.RegNode{{Name: "LastMission", Kind: regKindInt, Int: 1}}
		}
		sections = append(sections, section)
	}
	return synth.Reg(regKindRoot, sections)
}

func writeCampaignMod(t *testing.T, mods, id string, scenario []byte) {
	t.Helper()
	writeMod(t, mods, id, goodManifest(id))
	path := filepath.Join(mods, id, "files", "common", "scenario", "scenario.reg")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, scenario, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A mod's own campaign outside the original frame is refused when the mods
// load, not at play: a mission number not a multiple of 10, or one above 150.
func TestAModCampaignOutsideTheFrameIsRefusedAtLoad(t *testing.T) {
	root := writeInstall(t, installOptions{
		archiveMaps:      []string{"10.alm", "20.alm"},
		scenarioRegistry: campaignModScenario(10, 20),
	})
	for _, tc := range []struct {
		name     string
		modID    string
		missions []int
		want     string
	}{
		{"not a multiple of ten", "frame15", []int{10, 15}, `mod "frame15": files/common/scenario/scenario.reg: mission 15 is not a multiple of 10`},
		{"above 150", "frame160", []int{10, 160}, `mod "frame160": files/common/scenario/scenario.reg: mission 160 is above 150`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mods := t.TempDir()
			writeCampaignMod(t, mods, tc.modID, campaignModScenario(tc.missions...))
			code, out, stderr := checkRun(t, []string{"-assets", root, "-check", "-picker", "-mods", tc.modID, "-mods-dir", mods}, "")
			if code == 0 || out != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d out %q stderr %q, want a refusal naming %q", code, out, stderr, tc.want)
			}
		})
	}
}
