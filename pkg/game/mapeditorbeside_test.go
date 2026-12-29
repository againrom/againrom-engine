package game

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// A save of a loose map loses no version another program wrote beside it: a
// page changed on both sides is kept in a folder beside the new one, a page
// changed only there stays and is named once, a labels file the map has no labels for stays, and
// one it writes over is copied. A file that is held closed is written over
// only once it is free.
func TestSaveOfALooseMapKeepsWhatAnotherProgramWrote(t *testing.T) {
	const theirLabels = `{"variables":[{"register":40,"label":"Theirs"}]}`
	for _, arm := range []string{"both", "outside only", "outside one by one", "one by one", "pending copy", "held", "labels came", "labels both", "changed under the write"} {
		t.Run(arm, func(t *testing.T) {
			_, e := workspaceFixture(t)
			workspacePage(t, e, "event01.txt", "Mine 1")
			dir := t.TempDir()
			file := filepath.Join(dir, "a.alm")
			s := formHost(e)
			if _, err := s.SaveAs(file); err != nil {
				t.Fatal(err)
			}
			page, labels := filepath.Join(dir, "a.text", "en", "event01.txt"), filepath.Join(dir, "a.variables")
			save := func() {
				t.Helper()
				if _, err := s.SaveInPlace(); err != nil {
					t.Fatal(err)
				}
			}
			aside := func(pattern string, want int) []string {
				t.Helper()
				got, _ := filepath.Glob(filepath.Join(dir, pattern))
				if len(got) != want {
					t.Fatalf("%s: %q, want %d", pattern, got, want)
				}
				return got
			}
			holds := func(path, want string) {
				t.Helper()
				if b, err := os.ReadFile(path); err != nil || string(b) != want {
					t.Fatalf("%s holds %q (%v), want %q", path, b, err, want)
				}
			}
			switch arm {
			case "both", "one by one":
				if arm == "one by one" {
					writeFileAll(t, filepath.Join(dir, "a.text", "readme.txt"), []byte("notes"))
				}
				writeFileAll(t, page, []byte("Theirs"))
				workspacePage(t, e, "event01.txt", "Mine 2")
				save()
				kept := aside("a.text.disk-*", 1)[0]
				holds(filepath.Join(kept, "en", "event01.txt"), "Theirs")
				holds(page, "Mine 2")
				if s.Dirty() || !strings.Contains(s.SaveNote(), kept) {
					t.Fatalf("dirty %v, note %q", s.Dirty(), s.SaveNote())
				}
				workspacePage(t, e, "event01.txt", "Mine 3")
				save()
				holds(page, "Mine 3")
				aside("a.text.disk-*", 1)
			case "outside only", "outside one by one":
				if arm == "outside one by one" {
					writeFileAll(t, filepath.Join(dir, "a.text", "readme.txt"), []byte("notes"))
				}
				outside := []string{"en/event01.txt", "en/event09.txt", "ru/event01.txt"}
				for _, rel := range outside {
					writeFileAll(t, filepath.Join(dir, "a.text", filepath.FromSlash(rel)), []byte("Theirs"))
				}
				if _, err := s.SetWorkspaceField("metadata", "name", "Renamed"); err != nil {
					t.Fatal(err)
				}
				for _, told := range []bool{true, false} {
					save()
					for _, rel := range outside {
						holds(filepath.Join(dir, "a.text", filepath.FromSlash(rel)), "Theirs")
						if strings.Contains(s.SaveNote(), rel) != told {
							t.Fatalf("told %v: note %q lacks or repeats %s", told, s.SaveNote(), rel)
						}
					}
				}
				aside("a.text.disk-*", 0)
				workspacePage(t, e, "event01.txt", "Mine 2")
				save()
				holds(filepath.Join(aside("a.text.disk-*", 1)[0], "en", "event01.txt"), "Theirs")
				if err := e.Open(file); err != nil {
					t.Fatal(err)
				}
				s = formHost(e)
				if save(); s.SaveNote() != "" {
					t.Fatalf("texts that lay there at the open are told: %q", s.SaveNote())
				}
			case "pending copy":
				folder := filepath.Join(dir, "a.text")
				writeFileAll(t, page, []byte("Earlier"))
				var first string
				synctest.Test(t, func(t *testing.T) {
					first = freeAside(folder)
					pending := freeAside(folder)
					if pending != first {
						t.Fatalf("the saves chose different names: %s and %s", first, pending)
					}
					pages := map[string][]byte{"en/event01.txt": []byte("Mine 2")}
					if err := s.writePagesOver(folder, pages, &editorWorkspaceState{}); err != nil {
						t.Fatal(err)
					}
					second, err := copyPagesAside(pending, map[string][]byte{"en/event01.txt": []byte("Theirs")})
					if err != nil || second != first+"-2" {
						t.Fatalf("second backup %s, want %s-2: %v", second, first, err)
					}
					if next := freeAside(folder); next != first+"-3" {
						t.Fatalf("next backup %s, want %s-3", next, first)
					}
				})
				holds(page, "Mine 2")
				aside("a.text.disk-*", 2)
				holds(filepath.Join(first, "en", "event01.txt"), "Earlier")
				holds(filepath.Join(first+"-2", "en", "event01.txt"), "Theirs")
			case "held":
				writeFileAll(t, page, []byte("Theirs"))
				workspacePage(t, e, "event01.txt", "Mine 2")
				free := closeToReaders(t, page)
				save()
				if !s.Dirty() || s.SaveNote() == "" {
					t.Fatalf("a page not written: dirty %v, note %q", s.Dirty(), s.SaveNote())
				}
				free()
				holds(page, "Theirs")
				save()
				holds(page, "Mine 2")
				holds(filepath.Join(aside("a.text.disk-*", 1)[0], "en", "event01.txt"), "Theirs")
			case "labels came":
				writeFileAll(t, labels, []byte(theirLabels))
				for _, told := range []bool{true, false} {
					save()
					holds(labels, theirLabels)
					if strings.Contains(s.SaveNote(), labels) != told {
						t.Fatalf("told %v: note %q", told, s.SaveNote())
					}
				}
			case "labels both":
				writeFileAll(t, labels, []byte(`{"variables":[{"register":40,"label":"Mine"}]}`))
				if err := e.Open(file); err != nil {
					t.Fatal(err)
				}
				s = formHost(e)
				writeFileAll(t, labels, []byte(theirLabels))
				save()
				holds(aside("a.variables.disk-*", 1)[0], theirLabels)
				if b, _ := os.ReadFile(labels); !strings.Contains(string(b), "Mine") {
					t.Fatalf("the save wrote the labels %q", b)
				}
				save()
				aside("a.variables.disk-*", 1)
			case "changed under the write":
				_, err := hostfile.Commit(hostfile.Set{Files: []hostfile.File{{Path: page, Data: []byte("new"),
					Overwrite: hostfile.Replace, Was: hostfile.StateOf([]byte("Mine 1"))}}, Temp: ".t-",
					Check: func(step hostfile.Step, _ int) error {
						if step == hostfile.StepPublish {
							writeFileAll(t, page, []byte("Theirs"))
						}
						return nil
					}})
				if !errors.Is(err, hostfile.ErrChanged) {
					t.Fatalf("a changed file: %v", err)
				}
				holds(page, "Theirs")
				if left := tree(t, filepath.Join(dir, "a.text")); len(left) != 1 {
					t.Fatalf("the refusal left %v", left)
				}
			}
		})
	}
}

// A map opened again takes no file beside it for one it wrote itself: a
// version another program put back is kept as a copy, or left where the map
// has nothing to write, in a mod and outside one. Unchanged, the map then
// saves twice with no further copy.
func TestReopenedMapForgetsWhatItRememberedBesideIt(t *testing.T) {
	const labels = `{"variables":[{"register":40,"label":"North"}]}`
	for _, arm := range []string{"labels put back", "page put back", "page put back in a mod", "map written over in a mod"} {
		t.Run(arm, func(t *testing.T) {
			f, e := workspaceFixture(t)
			root := t.TempDir()
			dir, inMod := root, strings.HasSuffix(arm, "in a mod")
			if inMod {
				dir = writeEditorMod(t, root, "[[mission]]\nkey = 'first'\nnumber = 25\nmap = \"maps/a.alm\"\nafter = 20\nparty = [{character = 'npc22'}]\n")
				dir = filepath.Join(dir, "maps")
			}
			a, b := filepath.Join(dir, "a.alm"), filepath.Join(dir, "b.alm")
			page, names := filepath.Join(dir, "a.text", "en", "event01.txt"), filepath.Join(dir, "a.variables")
			open := func(file string) {
				t.Helper()
				if err := e.Open(file); err != nil {
					t.Fatal(err)
				}
				if formHost(e).source != file {
					t.Fatalf("still showing %q, wanted %q", formHost(e).source, file)
				}
			}
			save := func() {
				t.Helper()
				if _, err := formHost(e).SaveInPlace(); err != nil {
					t.Fatal(err)
				}
			}
			copies := func() (found []string) {
				t.Helper()
				if err := filepath.WalkDir(root, func(at string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() && strings.Contains(at, ".disk-") {
						found = append(found, at)
					}
					return err
				}); err != nil {
					t.Fatal(err)
				}
				return found
			}
			holds := func(path, want string) {
				t.Helper()
				if got, err := os.ReadFile(path); err != nil || string(got) != want {
					t.Fatalf("%s holds %q (%v), want %q, note %q", path, got, err, want, formHost(e).SaveNote())
				}
			}
			if inMod {
				writeFileAll(t, a, e.Document().SourceBytes)
				writeFileAll(t, b, e.Document().SourceBytes)
				writeFileAll(t, page, []byte("Start"))
				if err := f.x.SetMod(filepath.Dir(dir)); err != nil {
					t.Fatal(err)
				}
				if e.ModWindowOpen() {
					_ = e.Key("escape")
				}
				open(a)
			} else {
				workspacePage(t, e, "event01.txt", "Start")
				if _, err := formHost(e).SaveAs(a); err != nil {
					t.Fatal(err)
				}
				raw, err := os.ReadFile(a)
				if err != nil {
					t.Fatal(err)
				}
				writeFileAll(t, b, raw)
			}
			// The maps of a mod are tabs, so there the one open map is opened
			// again to be read again.
			away := func() {
				if !inMod {
					open(b)
				}
			}
			away()
			if arm == "map written over in a mod" {
				script := filepath.Join(filepath.Dir(dir), "main.star")
				writes := []func(*mapInspectionEdits) (string, error){(*mapInspectionEdits).SaveIntoMod, (*mapInspectionEdits).SaveMapInMod}
				n := 0
				// A row of the mod names a, no row names b.
				for _, file := range []string{a, b} {
					open(file)
					if d := formHost(e).workspace.Project; (d.Selected < 0) != (file == b) {
						t.Fatalf("%s: selected %d, loose %q", file, d.Selected, d.Loose)
					}
					for _, write := range writes {
						save := func() []byte {
							t.Helper()
							if _, err := write(formHost(e)); err != nil {
								t.Fatal(err)
							}
							got, err := os.ReadFile(file)
							if err != nil {
								t.Fatalf("no map after the save: %v, note %q", err, formHost(e).SaveNote())
							}
							return got
						}
						mine := string(save())
						theirs, edited := fmt.Sprintf("outside %d", n), fmt.Sprintf("# outside %d\n", n)
						writeFileAll(t, file, []byte(theirs))
						writeFileAll(t, script, []byte(edited))
						save()
						n++
						holds(file, mine)
						holds(script, edited)
						kept := copies()
						if len(kept) != n {
							t.Fatalf("copies %q after %d outside versions", kept, n)
						}
						i := slices.IndexFunc(kept, func(at string) bool { b, _ := os.ReadFile(at); return string(b) == theirs })
						if i < 0 || !strings.Contains(formHost(e).SaveNote(), kept[i]) {
							t.Fatalf("copies %q, note %q", kept, formHost(e).SaveNote())
						}
						if err := os.Remove(file); err != nil {
							t.Fatal(err)
						}
						save()
						holds(file, mine)
						if len(copies()) != n || strings.Contains(formHost(e).SaveNote(), ".disk-") {
							t.Fatalf("a removed map: copies %q, note %q", copies(), formHost(e).SaveNote())
						}
					}
				}
				return
			}
			if arm == "labels put back" {
				writeFileAll(t, names, []byte(labels))
				open(a)
				open(b)
				if err := os.Rename(names, names+".away"); err != nil {
					t.Fatal(err)
				}
				open(a)
				if err := os.Rename(names+".away", names); err != nil {
					t.Fatal(err)
				}
				if _, err := formHost(e).SetWorkspaceField("metadata", "name", "Renamed"); err != nil {
					t.Fatal(err)
				}
				save()
				holds(names, labels)
			} else {
				open(a)
				workspacePage(t, e, "event01.txt", "North")
				save()
				holds(page, "North")
				away()
				writeFileAll(t, page, []byte("South"))
				open(a)
				if got := formHost(e).workspace.Pages["event01.txt"]; string(got) != "South" {
					t.Fatalf("reopened %q", got)
				}
				workspacePage(t, e, "event01.txt", "West")
				writeFileAll(t, page, []byte("North"))
				save()
				holds(page, "West")
				kept := copies()
				if len(kept) != 1 {
					t.Fatalf("copies %q, note %q", kept, formHost(e).SaveNote())
				}
				holds(kept[0], "North")
			}
			before := len(copies())
			away()
			open(a)
			save()
			save()
			if after := copies(); len(after) != before {
				t.Fatalf("an unchanged map made copies: %q, note %q", after, formHost(e).SaveNote())
			}
		})
	}
	// The second game keeps a map's pages in an event text file of the mod:
	// the language folder's, else the common one. The map open before the
	// reload holds what it saved there, or an unsaved draft of it.
	for _, c := range []struct {
		folder  string
		drafted bool
	}{{"en", false}, {mod.CommonFiles, false}, {"en", true}} {
		t.Run(fmt.Sprintf("second game event text in %s, drafted %v", c.folder, c.drafted), func(t *testing.T) {
			x, dir := secondProjectMod(t)
			rel := "files/" + c.folder + "/main/text/mission5.txt"
			text := filepath.Join(dir, filepath.FromSlash(rel))
			north := []byte("#event5\r\nNorth\r\n")
			writeFileAll(t, text, north)
			if err := x.SetMod(dir); err != nil {
				t.Fatal(err)
			}
			open := func() *mapInspectionEdits {
				t.Helper()
				d, err := x.Open(filepath.Join(dir, "map1.alm"))
				if err != nil {
					t.Fatal(err)
				}
				s := d.Edits.(*mapInspectionEdits)
				if err := s.prepareWorkspace(); err != nil {
					t.Fatal(err)
				}
				return s
			}
			old := open()
			held := north
			if c.drafted {
				held = []byte("#event5\r\nDraft\r\n")
			}
			old.workspace.Project.Files[rel] = held
			old.savedWorkspace = workspaceBytes(old.workspace)
			draft := cloneWorkspace(old.workspace)
			draft.Project.Files[rel] = []byte("unsaved")
			old.undoWorkspace = []editorWorkspaceSnapshot{{workspace: draft}, {workspace: old.workspace}}
			old.redoWorkspace = []editorWorkspaceSnapshot{{workspace: old.workspace}}
			x.openMaps = []*mapInspectionEdits{old}
			writeFileAll(t, text, []byte("#event5\r\nSouth\r\n"))
			open()
			_, holds := old.workspace.Project.Files[rel]
			sum := x.mod.snapshot[namefold.ModTree(rel)]
			for _, step := range []editorWorkspaceSnapshot{old.undoWorkspace[1], old.redoWorkspace[0]} {
				if _, ok := step.workspace.Project.Files[rel]; ok != c.drafted {
					t.Fatal("history lost a draft or kept saved bytes")
				}
			}
			if string(old.undoWorkspace[0].workspace.Project.Files[rel]) != "unsaved" {
				t.Fatal("undo lost an edit")
			}
			if c.drafted {
				if !holds || sum != sha256.Sum256(north) {
					t.Fatalf("an unsaved draft: held %v, its digest retaken %v", holds, sum != sha256.Sum256(north))
				}
				return
			}
			if holds {
				t.Fatal("the saved copy is still held as a draft")
			}
			writeFileAll(t, text, north)
			kept, _, err := x.mod.keepDiskFiles(map[string][]byte{rel: []byte("#event5\r\nWest\r\n")}, true, "")
			if err != nil || kept[rel] == "" {
				t.Fatalf("a version put back is written over with no copy: %q, %v", kept, err)
			}
		})
	}
}

func TestFailedSaveKeepsOutsideChanges(t *testing.T) {
	dir := writeEditorMod(t, t.TempDir(), "")
	x := &MapInspector{}
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "main.star")
	writeFileAll(t, name, []byte("outside"))
	if err := x.writeEditorProject(dir, x.mod.id, nil, map[string][]byte{"main.star": []byte("draft")}, missionPackagePlan{}, true); err == nil || !strings.Contains(err.Error(), "main.star") {
		t.Fatalf("unguarded write: %v", err)
	}
	root := t.TempDir()
	_, e := workspaceFixture(t)
	s := formHost(e)
	s.inspector.testPlay = nil
	target := s.savePath(filepath.Join(root, "without-copy.alm"))
	writeFileAll(t, target, []byte("old"))
	labels := mod.MapLabelFile(target)
	writeFileAll(t, labels, []byte("names"))
	if _, err := s.saveOver(target); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(target); err != nil || len(got) == 0 || string(got) == "old" {
		t.Fatalf("replacement without a copy %d bytes: %v", len(got), err)
	}
	if s.ReplacedCopy() != "" || !strings.Contains(s.SaveNote(), s.inspector.word("editor.save.nomapsfolder")) {
		t.Fatalf("missing copy note: %q", s.SaveNote())
	}
	if err := checkWritten(labels, []byte("names")); err != nil {
		t.Fatal(err)
	}
	k := &replacedMap{
		target: filepath.Join(root, "a.alm"), at: t.TempDir(),
		files: map[string][]byte{"a.alm": []byte("original"), "a.variables": []byte("names")},
	}
	for rel, b := range k.files {
		writeFileAll(t, k.path(rel), b)
		writeFileAll(t, filepath.Join(k.at, rel), b)
	}
	side := k.path("a.variables")
	writeFileAll(t, side, []byte("outside"))
	if err := k.clear(); err == nil || !strings.Contains(err.Error(), "a.variables") || len(k.taken) != 0 {
		t.Fatalf("clear changed file: %v, removed %v", err, k.taken)
	}
	if err := checkWritten(side, []byte("outside")); err != nil {
		t.Fatal(err)
	}
	writeFileAll(t, side, []byte("names"))
	k.files["a.dialogs/gone.toml"] = []byte("gone")
	writeFileAll(t, filepath.Join(k.at, "a.dialogs", "gone.toml"), []byte("gone"))
	if err := k.clear(); err != nil {
		t.Fatal(err)
	}
	if len(k.taken) != 1 || !k.cleared(side) {
		t.Fatalf("cleared %v", k.taken)
	}
	k.wrote = []byte("attempt")
	writeFileAll(t, k.target, k.wrote)
	writeFileAll(t, side, []byte("outside"))
	if got := k.putBack(); got != side {
		t.Fatalf("restore refusal %q", got)
	}
	for path, want := range map[string]string{name: "outside", k.target: "original", side: "outside", filepath.Join(k.at, "a.variables"): "names"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", path, got, err)
		}
	}
	for _, current := range []string{"original", "attempt", "", "third"} {
		modMap := &replacedMap{
			target: filepath.Join(t.TempDir(), "maps", "old.alm"), modPath: "maps/old.alm",
			files: map[string][]byte{"old.alm": []byte("original")}, at: t.TempDir(),
		}
		writeFileAll(t, filepath.Join(modMap.at, "old.alm"), []byte("original"))
		modMap.recordWrite(map[string][]byte{"maps/old.alm": []byte("attempt")})
		writeFileAll(t, modMap.target, []byte(current))
		if current == "" {
			if err := os.Remove(modMap.target); err != nil {
				t.Fatal(err)
			}
		}
		want, conflict := "original", ""
		if current == "third" {
			want, conflict = current, modMap.target
		}
		if got := modMap.putBack(); got != conflict {
			t.Fatalf("map %q: conflict %q, want %q", current, got, conflict)
		}
		if err := checkWritten(modMap.target, []byte(want)); err != nil {
			t.Fatal(err)
		}
	}
}
