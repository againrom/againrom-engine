package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// place_mission and write_mission name a companion in party and never write
// guest, and the saved row reads back as the companion.
func TestMCPWritesPartyNeverGuest(t *testing.T) {
	_, e, _, dir := graphEditFixture(t, "")
	_, must := editorMCP(t, e)
	must("place_mission", map[string]any{"mission": "maps/detour.alm", "kind": "guest", "after": 20})
	must("write_mission", map[string]any{"mission": "detour", "fields": []any{
		map[string]any{"key": "landing", "value": "0"}, map[string]any{"key": "gold", "value": "300"}}})
	_ = e.Key("escape")
	saveMod(t, e)
	b, err := os.ReadFile(filepath.Join(dir, "data", "missions.toml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if strings.Contains(text, "guest") || !strings.Contains(text, `party = "npc22"`) {
		t.Fatalf("the saved missions are\n%s", text)
	}
}

// A replacing mission put on the main party is written party = "main".
func TestMCPWritesPartyMain(t *testing.T) {
	_, e, _, dir := graphEditFixture(t, "")
	_, must := editorMCP(t, e)
	must("place_mission", map[string]any{"mission": "maps/detour.alm", "kind": "replace", "number": 20})
	must("write_mission", map[string]any{"mission": "detour", "fields": []any{
		map[string]any{"key": "landing", "value": "2"}}})
	_ = e.Key("escape")
	saveMod(t, e)
	b, err := os.ReadFile(filepath.Join(dir, "data", "missions.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(b); strings.Contains(text, "guest") || !strings.Contains(text, `party = "main"`) {
		t.Fatalf("the saved missions are\n%s", text)
	}
}
