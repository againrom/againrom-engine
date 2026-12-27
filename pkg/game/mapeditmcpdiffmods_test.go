package game

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
)

// diffMod writes the mod folder id under a new folder: guest missions of
// numbers numbers (key m1, m2 ..., each after the one before, the first
// after 20) on maps of their own, the globals, the English strings and the
// extra files given.
func diffMod(t *testing.T, id string, numbers []int, globals, strs string, extra map[string]string) string {
	t.Helper()
	var missions strings.Builder
	after := 20
	for i, n := range numbers {
		fmt.Fprintf(&missions, "[[mission]]\nkey='m%d'\nnumber=%d\nmap='map%d.alm'\nafter=%d\nparty=[{character='npc22'}]\n", i+1, n, i+1, after)
		after = n
	}
	dir := writeNamedEditorMod(t, t.TempDir(), id, missions.String())
	files := map[string]string{mod.GlobalsFile: globals, mod.StringsFile("en"): strs}
	for i := range numbers {
		files[fmt.Sprintf("map%d.alm", i+1)] = string(synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "m"}))
	}
	for name, body := range extra {
		files[name] = body
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// A read of mod/diff answers the known differences of two mods: a mission renumbered
// and one added with its link, a global renamed and one added on the
// Globals page, strings changed, removed and added, and the files.
func TestDiffModsAnswersTheDifferencesOfTwoMods(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	s, tool, must := formHost(h.e), h.tool, h.must
	a := diffMod(t, "alpha", []int{21, 22}, "[[global]]\nid = 4\nname = \"goblins\"\n\n[[global]]\nid = 5\nname = \"wolves\"\n",
		"greet = \"Hello\"\nbye = \"Bye\"\n", map[string]string{"files/common/readme.txt": "a"})
	b := diffMod(t, "beta", []int{21, 23, 24}, "[[global]]\nid = 4\nname = \"goblins\"\n\n[[global]]\nid = 5\nname = \"wolves_driven\"\n\n[[global]]\nid = 6\nname = \"bears\"\n",
		"greet = \"Hi\"\nnew = \"New\"\n", nil)
	before := workspaceBytes(s.workspace)
	r := commandReport(t, must("read", map[string]any{"at": "mod/diff", "values": map[string]any{"a": a, "b": b}}))
	keys := func(v any) map[string]any { return asJSON(t, v).(map[string]any) }
	want := map[string]any{
		"missions": keys(map[string]any{"added": []string{"m3"}, "removed": []string{}, "changed": []string{"m2"}}),
		"links":    keys(map[string]any{"added": []string{"m3 after 23"}, "removed": []string{}, "changed": []string{}}),
		"files": keys(map[string]any{"added": []string{"map3.alm"}, "removed": []string{"files/common/readme.txt"},
			"changed": []string{"data/globals.toml", "data/missions.toml", "mod.toml", "text/en/strings.toml"}}),
		"texts": keys(map[string]any{"en": map[string]any{"added": []string{"new"}, "removed": []string{"bye"}, "changed": []string{"greet"}}}),
	}
	for k, w := range want {
		if got := asJSON(t, r[k]); !reflect.DeepEqual(got, w) {
			t.Errorf("%s: %v\nwant %v", k, got, w)
		}
	}
	pages, _ := r["pages"].(map[string]any)
	globals, _ := pages["globals"].(map[string]any)
	changed, _ := globals["changed"].([]any)
	if fmt.Sprint(globals["added"]) != "[global.2]" || fmt.Sprint(globals["removed"]) != "[]" || len(changed) != 1 {
		t.Fatalf("the Globals page differs by %v (pages %v)", globals, pages)
	}
	row := changed[0].(map[string]any)
	if got := fmt.Sprint(row["fields"].(map[string]any)["name"]); row["key"] != "global.1" || got != "[wolves wolves_driven]" {
		t.Fatalf("the changed global reads %v", row)
	}
	if string(workspaceBytes(s.workspace)) != string(before) {
		t.Fatal("the read of mod/diff changed the open mod")
	}
	if msg := toolError(t, tool("read", map[string]any{"at": "mod/diff", "values": map[string]any{"a": a, "b": filepath.Join(t.TempDir(), "none")}})); !strings.Contains(msg, "none") {
		t.Fatalf("a folder that holds no mod is refused with %q", msg)
	}
}
