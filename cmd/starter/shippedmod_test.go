package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/launch"
)

// The mod the packages bring is listed and switched off, and the game started
// then has none. The page knows the hidden copy macOS runs.
func TestShippedModComesSwitchedOff(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n")
	dir := filepath.Join(r.dir, "mods", launch.ShippedMod)
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "docs", "mods", "examples", launch.ShippedMod))); err != nil {
		t.Fatal(err)
	}
	a := r.app()
	rows := a.modRows()
	if len(rows) != 1 || rows[0].id != launch.ShippedMod || rows[0].enabled || rows[0].why != nil || rows[0].about == "" {
		t.Fatalf("rows %+v", rows)
	}
	b, _ := a.gameBase(a.tab)
	if cmd, err := a.command(b); err != nil || strings.Contains(cmd, "-"+launch.Mods.Flag) {
		t.Fatalf("command %q, %v", cmd, err)
	}
	profile := filepath.Join(r.dir, "profile")
	t.Setenv(launch.ProfileEnv, profile)
	own := filepath.Join(profile, "mods")
	hidden := filepath.Join("/private", "AppTranslocation", "x", "AgainROM.app", "Contents", "MacOS", "starter")
	for _, c := range []struct {
		self, goos, named string
		want              bool
	}{
		{hidden, "darwin", "", true},
		{hidden, "darwin", own, true},
		{hidden, "darwin", "chosen", false},
		{hidden, "linux", "", false},
		{r.self, "windows", "", false},
		{filepath.Join("Applications", "AgainROM.app", "Contents", "MacOS", "starter"), "darwin", "", false},
	} {
		if got := translocated(c.self, c.goos, c.named); got != c.want {
			t.Errorf("%s on %s, named %q: %v", c.self, c.goos, c.named, got)
		}
	}
}
