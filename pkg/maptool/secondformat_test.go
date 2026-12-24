package maptool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
)

// A map in the second game's grammar is read by the format its header
// declares, by every verb that needs no game folder.
func TestSecondFormatMapOpensByItsHeader(t *testing.T) {
	doc, err := alm.NewMap(alm.DefaultNewMapOf(alm.SecondFormat))
	if err != nil {
		t.Fatalf("new map: %v", err)
	}
	path := filepath.Join(t.TempDir(), "second.alm")
	if err := os.WriteFile(path, doc.Write(), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, verb := range map[string]func() error{
		"info":      func() error { return cmdInfo(path) },
		"content":   func() error { return cmdContent(path, "") },
		"roster":    func() error { return cmdRoster(path) },
		"roundtrip": func() error { return cmdRoundtrip(path) },
		"script":    func() error { return cmdScript(path) },
		"loot":      func() error { return cmdLoot(path, "") },
	} {
		out, err := captureStdout(t, verb)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if strings.Contains(out, "MISMATCH") {
			t.Errorf("%s: %s", name, out)
		}
	}
}
