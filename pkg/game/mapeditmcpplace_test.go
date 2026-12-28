package game

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/editormcp"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// graphMissionOf is the Graph page's mission node of the row key, and
// whether the graph holds one.
func graphMissionOf(s *mapInspectionEdits, key string) (ui.CampaignGraphNode, bool) {
	for _, n := range s.CampaignGraph().Nodes {
		if n.Kind == ui.GraphMission && n.MissionKey == key {
			return n, true
		}
	}
	return ui.CampaignGraphNode{}, false
}

// stateMissions is the missions a window command's report lists.
func stateMissions(t *testing.T, r editormcp.Result) []any {
	t.Helper()
	missions, ok := commandReport(t, r)["missions"].([]any)
	if !ok {
		t.Fatalf("the report lists no missions: %v", commandReport(t, r))
	}
	return missions
}

// A replacement moves to another campaign mission through a kind set and
// keeps its key; the Graph page shows it there, the game's mod reader
// refuses a number it refuses, and draft takes the row away again.
func TestPlaceMissionMovesAReplacementTheGraphShows(t *testing.T) {
	f, e, s, dir := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	lang := "maps/detour.alm"
	must("set", map[string]any{"at": atMission(lang), "kind": "replace", "number": 20})
	if n, ok := graphMissionOf(s, "detour"); !ok || n.Number != 20 {
		t.Fatalf("the graph shows the replacement at %+v", n)
	}
	missions := stateMissions(t, must("set", map[string]any{"at": "mod/missions/detour", "kind": "replace", "number": 31, "verbose": true}))
	want := map[string]any{"key": "detour", "map": lang, "kind": "replace", "number": float64(31)}
	if len(missions) < 2 || !reflect.DeepEqual(missions[1], want) {
		t.Fatalf("state's missions %v, want %v second", missions, want)
	}
	if n, ok := graphMissionOf(s, "detour"); !ok || n.Number != 31 || !n.MapMark {
		t.Fatalf("the graph shows the moved replacement at %+v", n)
	}
	for number, words := range map[int]string{99: "no mission of this install's campaign", 10: "is used again"} {
		msg := toolError(t, tool("set", map[string]any{"at": "mod/missions/detour", "kind": "replace", "number": number}))
		if !strings.Contains(msg, words) {
			t.Fatalf("replacing %d is refused with %q", number, msg)
		}
		if n, _ := graphMissionOf(s, "detour"); n.Number != 31 {
			t.Fatalf("the refused number %d moved the replacement to %d", number, n.Number)
		}
	}
	_ = e.Key("escape")
	saveMod(t, e)
	if row, ok := rowOf(reopened(t, f, dir), lang); !ok || row.Key != "detour" || row.Kind != mod.MissionReplace || row.Number != 31 {
		t.Fatalf("the saved row %+v", row)
	}
	missions = stateMissions(t, must("set", map[string]any{"at": "mod/missions/detour", "kind": "draft", "verbose": true}))
	draft := map[string]any{"map": lang, "kind": "draft"}
	if _, ok := graphMissionOf(s, "detour"); ok || !slices.ContainsFunc(missions, func(m any) bool { return reflect.DeepEqual(m, draft) }) {
		t.Fatalf("draft leaves the missions %v", missions)
	}
}

// A guest mission moved to another number through a kind set keeps its
// key, so a town save that waits for it finds it at the new number; the
// Graph page shows it after the mission it follows, and an after the game's
// reader refuses is refused.
func TestPlaceMissionMovesAGuestThatKeepsItsKey(t *testing.T) {
	f, e, s, dir := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20})
	n, ok := graphMissionOf(s, "detour")
	if !ok || n.GuestAfter != 20 || !n.AddedMark {
		t.Fatalf("the graph shows the guest as %+v", n)
	}
	first := n.Number
	must("set", map[string]any{"at": "mod/missions/detour", "kind": "guest", "number": 25})
	if n, ok := graphMissionOf(s, "detour"); !ok || n.Number != 25 || n.GuestAfter != 20 {
		t.Fatalf("the graph shows the moved guest as %+v", n)
	}
	if msg := toolError(t, tool("set", map[string]any{"at": "mod/missions/detour", "kind": "guest", "after": 10})); !strings.Contains(msg, "not by a town") {
		t.Fatalf("a guest after mission 10 is refused with %q", msg)
	}
	_ = e.Key("escape")
	saveMod(t, e)
	d := reopened(t, f, dir)
	row, ok := rowOf(d, "maps/detour.alm")
	if !ok || row.Key != "detour" || row.Number != 25 || row.After != 20 {
		t.Fatalf("the saved guest %+v", row)
	}
	waiting := &currentSessionData{GuestWaiting: true, Guest: &currentGuest{Mod: row.Mod, Key: "detour", Number: first}}
	if gone := adoptChangedGuests(waiting, mapload.ModContext{Missions: d}); len(gone) != 0 || waiting.Guest == nil || waiting.Guest.Number != 25 {
		t.Fatalf("the waiting guest of %d: %+v, dropped %+v", first, waiting.Guest, gone)
	}
}

// TestPlaceMissionKeepsTheMovedMissionsDialogues moves a mission whose map is
// not open while the open map holds a dialogue of the same name: the moved
// mission's own dialogue file stays as it was and the mod reader serves it.
func TestPlaceMissionKeepsTheMovedMissionsDialogues(t *testing.T) {
	own := []byte("[[node]]\nid = 1\nen = \"Detour own\"\n")
	for _, c := range []struct {
		name  string
		moves []map[string]any
	}{
		{"replacement number", []map[string]any{
			{"at": "mod/missions/maps~1detour.alm", "kind": "replace", "number": 20},
			{"at": "mod/missions/detour", "kind": "replace", "number": 31},
		}},
		{"draft to guest", []map[string]any{
			{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20},
		}},
		{"guest number", []map[string]any{
			{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20},
			{"at": "mod/missions/detour", "kind": "guest", "number": 25},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, e := graphFixtureIn(t, "", nil, []string{"Ford", "Ambush", "Vault"})
			f.x.table = companionTable(t)
			f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return testPlayRegistry(), nil })
			dir := writeEditorMod(t, t.TempDir(), graphEditableRows)
			for _, file := range []string{"maps/first.alm", "maps/detour.alm"} {
				writeFileAll(t, filepath.Join(dir, filepath.FromSlash(file)), synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: file}))
			}
			writeFileAll(t, filepath.Join(dir, "maps", "first.dialogs", "talk.toml"), []byte("[[node]]\nid = 1\nen = \"From first\"\n"))
			writeFileAll(t, filepath.Join(dir, "maps", "detour.dialogs", "talk.toml"), own)
			if err := f.x.SetMod(dir); err != nil {
				t.Fatal(err)
			}
			if err := e.Open(filepath.Join(dir, "maps", "first.alm")); err != nil {
				t.Fatal(err)
			}
			showGraph(t, e)
			_, must := editorMCP(t, e)
			for _, args := range c.moves {
				must("set", args)
			}
			_ = e.Key("escape")
			saveMod(t, e)
			got, err := os.ReadFile(filepath.Join(dir, "maps", "detour.dialogs", "talk.toml"))
			if err != nil || !bytes.Equal(got, own) {
				t.Fatalf("the moved mission's dialogue file is %q, err %v", got, err)
			}
			entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
			if err != nil || len(entries) != 1 {
				t.Fatal(entries, err)
			}
			res, err := modrt.Load(entries, "rom1-en", nil, modrt.Options{})
			if err != nil {
				t.Fatalf("the saved mod is refused: %v", err)
			}
			row, ok := rowOf(res.Missions, "maps/detour.alm")
			if !ok || !bytes.Equal(row.DialogueFiles["talk"], own) {
				t.Fatalf("the mod reader serves %q for the moved mission", row.DialogueFiles["talk"])
			}
		})
	}
}

// A language map (maps/{lang}/x.alm, one file per language) becomes a guest or
// a replacement through a kind set, add at mod/missions and the Maps page's
// make button; the saved row keeps the {lang} path and the game's mod reader
// resolves it to each language's file. A refused number leaves the edit as it
// was.
func TestLanguageMapBecomesAMissionTheReaderResolves(t *testing.T) {
	const pattern = "maps/{lang}/detour.alm"
	routes := map[string]func(t *testing.T, e *ui.MapEditor, s *mapInspectionEdits, must func(string, any) editormcp.Result){
		"place guest": func(t *testing.T, e *ui.MapEditor, s *mapInspectionEdits, must func(string, any) editormcp.Result) {
			must("set", map[string]any{"at": atMission(pattern), "kind": "guest", "after": 20})
		},
		"place replace": func(t *testing.T, e *ui.MapEditor, s *mapInspectionEdits, must func(string, any) editormcp.Result) {
			must("set", map[string]any{"at": atMission(pattern), "kind": "replace", "number": 20})
		},
		"add guest": func(t *testing.T, e *ui.MapEditor, s *mapInspectionEdits, must func(string, any) editormcp.Result) {
			must("add", map[string]any{"at": "mod/missions", "path": pattern, "kind": "guest"})
		},
		"add replace": func(t *testing.T, e *ui.MapEditor, s *mapInspectionEdits, must func(string, any) editormcp.Result) {
			must("add", map[string]any{"at": "mod/missions", "path": pattern, "kind": "replace", "number": 20})
		},
		"make button": func(t *testing.T, e *ui.MapEditor, s *mapInspectionEdits, must func(string, any) editormcp.Result) {
			if _, err := s.SetWorkspaceField("package", "makemission", pattern); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, route := range routes {
		t.Run(name, func(t *testing.T) {
			f, e, s, dir := graphEditFixture(t, "")
			_, must := editorMCP(t, e)
			route(t, e, s, must)
			_ = e.Key("escape")
			saveMod(t, e)
			if d := reopened(t, f, dir); len(d.Missions) < 2 {
				t.Fatalf("the saved mod holds %d rows", len(d.Missions))
			}
			saved, err := os.ReadFile(filepath.Join(dir, "data", "missions.toml"))
			if err != nil || !strings.Contains(string(saved), pattern) {
				t.Fatalf("missions.toml lacks %s: %v\n%s", pattern, err, saved)
			}
			entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
			if err != nil || len(entries) != 1 {
				t.Fatal(entries, err)
			}
			for _, lang := range []string{"en", "ru"} {
				res, err := modrt.Load(entries, "rom1-"+lang, nil, modrt.Options{})
				if err != nil {
					t.Fatalf("%s: the saved mod is refused: %v", lang, err)
				}
				row, ok := rowOf(res.Missions, "maps/"+lang+"/detour.alm")
				if !ok || row.Key != "detour" {
					t.Fatalf("%s: the reader reads no detour row: %+v", lang, res.Missions.Missions)
				}
			}
		})
	}
	t.Run("refused", func(t *testing.T) {
		_, e, s, _ := graphEditFixture(t, "")
		tool, _ := editorMCP(t, e)
		before := workspaceBytes(s.workspace)
		msg := toolError(t, tool("set", map[string]any{"at": atMission(pattern), "kind": "replace", "number": 99}))
		if strings.Contains(msg, "has no map") || !strings.Contains(msg, "not a mission of this install's campaign") {
			t.Fatalf("the refusal reads %q", msg)
		}
		if !bytes.Equal(before, workspaceBytes(s.workspace)) {
			t.Fatal("a refused number changed the edit")
		}
	})
}
