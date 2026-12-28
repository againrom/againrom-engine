package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/game"
)

// TestReleaseMissionStageLoadsMods runs the first campaign mission with and
// without a mod whose row raises the hero's body, and reads the party from the
// mission's report.
func TestReleaseMissionStageLoadsMods(t *testing.T) {
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: the mission stage over a lawful install needs one")
	}
	match, err := game.DetectBase(root)
	if err != nil {
		t.Fatal(err)
	}
	mission := match.Profile.Mission()
	mods := t.TempDir()
	writeMod(t, mods, "witness", "id = \"witness\"\ntitle = \"Witness\"\nversion = \"1\"\napplies-to = [\"common\"]\n")
	data := filepath.Join(mods, "witness", "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	row := fmt.Sprintf("[[mission]]\nkind = \"campaign\"\nkey = \"witness\"\nnumber = %d\nadjust = [{ hero = true, body = \"+20\" }]\n", mission)
	if err := os.WriteFile(filepath.Join(data, "missions.toml"), []byte(row), 0o644); err != nil {
		t.Fatal(err)
	}
	scenario := filepath.Join(t.TempDir(), "mission.json")
	body := fmt.Sprintf(`{"version":11,"stage":"mission","mission":%d,"steps":[{"command":"report","name":"party"}]}`, mission)
	if err := os.WriteFile(scenario, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	code, plainOut, plainErr := checkRun(t, []string{"-assets", root, "--headless", scenario}, "")
	if code != 0 {
		t.Fatalf("plain mission: exit %d: %s", code, plainErr)
	}
	code, modOut, modErr := checkRun(t, []string{"-assets", root, "--headless", scenario, "-mods", "witness", "-mods-dir", mods}, "")
	if code != 0 {
		t.Fatalf("mod mission: exit %d: %s", code, modErr)
	}
	plainHP, modHP := reportPartyMaxHP(t, plainOut), reportPartyMaxHP(t, modOut)
	if modHP <= plainHP {
		t.Fatalf("party max hp with mod %d, without %d, want the mod's adjustment to raise it", modHP, plainHP)
	}
	t.Logf("first mission %d: party max hp %d without mod, %d with it", mission, plainHP, modHP)
}

func reportPartyMaxHP(t *testing.T, out string) int32 {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(out))
	for {
		var event game.HeadlessEvent
		if err := dec.Decode(&event); err != nil {
			break
		}
		if event.World == nil {
			continue
		}
		for _, unit := range event.World.Units {
			if unit.Ref == "p0" {
				return unit.MaxHP
			}
		}
	}
	t.Fatalf("no party member p0 in %q", out)
	return 0
}
