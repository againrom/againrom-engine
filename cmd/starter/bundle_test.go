package main

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/ini"
)

func TestStarterInAMacBundleKeepsItsProfileOutsideIt(t *testing.T) {
	config := t.TempDir()
	inside := filepath.Join("Applications", "AgainROM.app", "Contents", "MacOS", "starter")
	profile := filepath.Join(config, "Againrom")
	if got := bundleProfile(inside, "darwin", config); got != profile {
		t.Fatalf("bundle profile %q, want %q", got, profile)
	}
	for _, c := range []struct{ self, goos string }{
		{inside, "linux"},
		{filepath.Join("Downloads", "againrom", "starter"), "darwin"},
	} {
		if got := bundleProfile(c.self, c.goos, config); got != "" {
			t.Fatalf("%s on %s took the profile %q", c.self, c.goos, got)
		}
	}
	t.Setenv("AGAINROM_PROFILE", "")
	path, err := prepareBundleProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	read := func() settings {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, problems := ini.Parse(data)
		if len(problems) != 0 {
			t.Fatal(problems)
		}
		return loadSettings(f)
	}
	s := read()
	if s.ModsDir != filepath.Join(profile, "mods") || s.Saves != filepath.Join(profile, "saves") ||
		os.Getenv("AGAINROM_PROFILE") != profile {
		t.Fatalf("first settings: mods %q, saves %q, profile %q", s.ModsDir, s.Saves, os.Getenv("AGAINROM_PROFILE"))
	}
	if err := os.WriteFile(path, []byte("[mods]\ndir = kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareBundleProfile(profile); err != nil {
		t.Fatal(err)
	}
	if s = read(); s.ModsDir != "kept" {
		t.Fatalf("a second start rewrote the settings: %q", s.ModsDir)
	}
	if got := withoutProcessSerial([]string{"-psn_0_123", "-version"}); len(got) != 1 || got[0] != "-version" {
		t.Fatalf("arguments %q", got)
	}
}
