//go:build release

package game

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// Two campaign maps of the installed second game, open as tabs of one mod
// project: a mission-text section edited on the first is written into the
// mod's text file by a save of the first map, read back from the file, and
// not by a save of the second.
func TestSecondInstallSectionEditIsSavedOnlyWithItsOwnMap(t *testing.T) {
	assets := os.Getenv("AGAINROM_ASSETS")
	if assets == "" {
		t.Skip("no AGAINROM_ASSETS: needs lawful install")
	}
	x := installedInspector(t)
	sources, raws := installedSecondMaps(t, x)
	first, second, event := -1, -1, uint32(0)
	for i, s := range sources {
		if sourceMission(s) == 0 {
			continue
		}
		if first < 0 {
			d, err := x.Open(s)
			if err != nil {
				t.Fatal(s, err)
			}
			for _, target := range d.Script.Targets[ui.ScriptMessageParameter] {
				if _, interactive := mapload.InteractiveIndex(int32(target.Value)); len(target.Uses) > 0 && !interactive {
					first, event = i, target.Value
					break
				}
			}
		} else if sourceMission(s) != sourceMission(sources[first]) {
			second = i
			break
		}
	}
	if first < 0 || second < 0 {
		t.Fatal("the install has no two campaign maps with a message")
	}
	var missions strings.Builder
	for n, i := range []int{first, second} {
		fmt.Fprintf(&missions, "[[mission]]\nkind='replace'\nkey='m%d'\nnumber=%d\nmap='map%d.alm'\n", n+1, sourceMission(sources[i]), n+1)
	}
	dir := writeEditorMod(t, t.TempDir(), missions.String())
	manifest := strings.Replace(editorModManifest, `["rom1"]`, `["rom2-en", "rom2-ru"]`, 1)
	if err := os.WriteFile(filepath.Join(dir, mod.ManifestName), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for n, i := range []int{first, second} {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("map%d.alm", n+1)), raws[i], 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(filepath.Join(dir, "map1.alm")); err != nil {
		t.Fatal(err)
	}
	if err := e.OpenModMap(2); err != nil {
		t.Fatal(err)
	}
	openMapsTab(t, e, 0)
	a := e.Document().Edits.(*mapInspectionEdits)
	edited := "Againrom edited event " + strconv.Itoa(int(event)) + "."
	if _, err := a.SetWorkspaceField("pages", "page", "event"+strconv.Itoa(int(event))); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(a.WorkspaceFields("pages")[1].TextValue, "\n")
	at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "<") && containsFold(l, partMark+"1") })
	if at < 0 || at+1 >= len(lines) {
		t.Fatalf("event %d's section has no part 1: %q", event, lines)
	}
	lines[at+1] = edited
	if _, err := a.SetWorkspaceField("pages", "body", strings.Join(lines, "\n")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, filepath.FromSlash(path.Join(mod.FilesDir, x.eventTextLanguage(), a.workspace.Sections)))

	openMapsTab(t, e, 1)
	b := e.Document().Edits.(*mapInspectionEdits)
	if _, err := b.SaveIntoMod(); err != nil {
		t.Fatalf("save on the second map: %v", err)
	}
	if got, err := os.ReadFile(file); err == nil && strings.Contains(string(got), edited) {
		t.Fatalf("a save on the second map wrote the first map's edit into %s", file)
	}

	openMapsTab(t, e, 0)
	if _, err := a.SaveIntoMod(); err != nil {
		t.Fatalf("save on the first map: %v", err)
	}
	got, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(got), edited) {
		t.Fatalf("the save on the first map left %s without the edit: %v", file, err)
	}
	t.Logf("%s (%s): event %d of %s edited on the first tab, saved only with it into %s", assets, installLanguage(x), event, sources[first], filepath.ToSlash(file))
}
