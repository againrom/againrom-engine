package game

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// saveFolderFixture is an editor over a synthetic install whose executable
// sits inside it, so its player profile is Againrom/ in the install.
type saveFolderFixture struct {
	install string
	maps    string
	x       *MapInspector
	edits   *mapInspectionEdits
}

func newSaveFolderFixture(t *testing.T, language string) *saveFolderFixture {
	t.Helper()
	install := profileInstall(t)
	if resolved, err := filepath.EvalSymlinks(install); err == nil {
		install = resolved
	}
	exe := filepath.Join(install, "mapedit.exe")
	f := &saveFolderFixture{install: install, maps: filepath.Join(install, "Againrom", "maps")}
	for name, data := range map[string][]byte{
		ScenarioArchive: synth.Archive([]synth.File{{Path: "scenario.reg", Data: testPlayRegistry()}}),
		MainArchive:     synth.Archive([]synth.File{{Path: "text/battle/m20/event02.txt", Data: []byte("Page two")}}),
	} {
		if err := os.WriteFile(filepath.Join(install, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	containers, err := vfs.Open([]string{filepath.Join(install, ScenarioArchive), filepath.Join(install, MainArchive)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	archives := &Archives{Root: install, Containers: containers}
	archives.Base.Profile.Language = language
	f.x = &MapInspector{tiles: &terrain.Tileset{}, archives: archives}
	f.x.SetTestPlay(TestPlayHost{Profile: func() (RuntimeProfile, error) {
		return ResolveRuntimeProfile("", exe, t.TempDir(), install)
	}})
	d, err := f.x.Open("new/32x32")
	if err != nil {
		t.Fatal(err)
	}
	f.edits = d.Edits.(*mapInspectionEdits)
	return f
}

// installFiles is every file under the install with its bytes, by path.
func installFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		out[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Save As into the profile's maps folder writes the map, though the profile
// sits inside the install; a relative path from the fallback prompt lands in
// the same folder.
func TestSaveAsWritesIntoTheProfileMapsFolderInsideTheInstall(t *testing.T) {
	f := newSaveFolderFixture(t, "")
	want, err := f.edits.model.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(f.maps, "new.alm")
	got, err := f.edits.SaveAs(target)
	if err != nil {
		t.Fatalf("Save As into the maps folder: %v", err)
	}
	if b, err := os.ReadFile(target); err != nil || !bytes.Equal(b, want) || filepath.Clean(got) != target {
		t.Fatalf("maps/new.alm = %d bytes, %v, answered %s; want %d bytes", len(b), err, got, len(want))
	}
	if _, err := f.edits.SaveAs("typed.alm"); err != nil {
		t.Fatalf("a relative path: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.maps, "typed.alm")); err != nil {
		t.Fatalf("a relative path did not resolve against the maps folder: %v", err)
	}
	if _, ok := f.edits.OwnFile(); !ok {
		t.Fatal("a map saved in the maps folder has no file of its own to save over")
	}
	if _, err := f.edits.SaveInPlace(); err != nil {
		t.Fatalf("Save over a map in the maps folder: %v", err)
	}
	// Over another map it writes too, and keeps that map with its texts
	// (DIV-7331).
	other := filepath.Join(f.maps, "other.alm")
	writeTestPlayInput(t, other, []byte("another map"))
	writeTestPlayInput(t, filepath.Join(f.maps, "other.text", "en", "event01.txt"), []byte("Its page"))
	if _, err := f.edits.SaveAs(other); err != nil {
		t.Fatalf("Save As over another map: %v", err)
	}
	if b, err := os.ReadFile(other); err != nil || !bytes.Equal(b, want) {
		t.Fatalf("the file holds %d bytes, %v; want the saved map", len(b), err)
	}
	kept, at := map[string]string{"other.alm": "another map", "other.text/en/event01.txt": "Its page"}, f.edits.ReplacedCopy()
	if at == "" || !reflect.DeepEqual(tree(t, at), kept) || !strings.Contains(f.edits.SaveNote(), at) {
		t.Fatalf("the copy at %q holds %v, note %q", at, tree(t, at), f.edits.SaveNote())
	}
	if left := tree(t, filepath.Join(f.maps, "other.text")); len(left) != 0 {
		t.Fatalf("the saved map took over the pages %v", left)
	}
}

// A map saved beside its own file under another extension shares its dialogue
// files with it: the save keeps a copy of the one it writes over.
func TestSaveAsBesideTheSourceKeepsItsDialogue(t *testing.T) {
	f := newSaveFolderFixture(t, "")
	save := func(text, name string) {
		t.Helper()
		d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Name: "start", Text: bothLanguages(text)}}}
		if _, err := f.edits.WriteDialogue("intro", d); err != nil {
			t.Fatal(err)
		}
		if _, err := f.edits.SaveAs(filepath.Join(f.maps, name)); err != nil {
			t.Fatal(err)
		}
	}
	save("First.", "one.alm")
	first, err := os.ReadFile(filepath.Join(f.maps, "one.dialogs", "intro.toml"))
	if err != nil {
		t.Fatal(err)
	}
	save("Second.", "one.almx")
	kept, at := map[string]string{"one.dialogs/intro.toml": string(first)}, f.edits.ReplacedCopy()
	if at == "" || !reflect.DeepEqual(tree(t, at), kept) || !strings.Contains(f.edits.SaveNote(), at) {
		t.Fatalf("the copy at %q, note %q", at, f.edits.SaveNote())
	}
}

func TestSaveProtectsOutsideDialogueEdits(t *testing.T) {
	f := newSaveFolderFixture(t, "")
	s := f.edits
	edit := func(text string) {
		t.Helper()
		d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Name: "start", Text: bothLanguages(text)}}}
		if _, err := s.WriteDialogue("intro", d); err != nil {
			t.Fatal(err)
		}
	}
	edit("First.")
	target, err := s.SaveAs(filepath.Join(f.maps, "one.almx"))
	if err != nil {
		t.Fatal(err)
	}
	file := dialogueFile(target, "intro")
	outside := bytes.ReplaceAll(s.dialogueHeld()["intro"], []byte("First."), []byte("Outside."))
	writeTestPlayInput(t, file, outside)
	if _, err := s.SaveInPlace(); err != nil || checkWritten(file, outside) != nil {
		t.Fatal("untouched dialogue replaced", err)
	}
	edit("Second.")
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	copies, err := filepath.Glob(file + ".disk-*")
	if err != nil || len(copies) != 1 || checkWritten(copies[0], outside) != nil || checkWritten(file, s.dialogueHeld()["intro"]) != nil {
		t.Fatalf("dialogue conflict: %v, %v", copies, err)
	}
}

// Every other folder in the install stays refused, with nothing written there
// but the recovery copy in the maps folder and no install file changed: the install, the profile beside the maps folder, the
// saves folder and a folder the install holds.
func TestSaveAsRefusesTheRestOfTheInstall(t *testing.T) {
	f := newSaveFolderFixture(t, "")
	if dir, _ := f.x.mapsFolder(); dir == "" {
		t.Fatal("no maps folder")
	}
	if err := os.Mkdir(filepath.Join(f.install, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	before := installFiles(t, f.install)
	for _, dir := range []string{f.install, filepath.Join(f.install, "Againrom"), filepath.Join(f.install, "Againrom", "saves"), filepath.Join(f.install, "sub")} {
		if _, err := f.edits.SaveAs(filepath.Join(dir, "new.alm")); err == nil {
			t.Fatalf("Save As into %s was admitted", dir)
		}
	}
	after := installFiles(t, f.install)
	recovery, _ := filepath.Rel(f.install, filepath.Join(f.maps, editorRecoveryFolder))
	maps.DeleteFunc(after, func(p, _ string) bool { return strings.Contains(filepath.ToSlash(p), filepath.ToSlash(recovery)) })
	if len(after) != len(before) {
		t.Fatalf("install files %d before, %d after the refusals", len(before), len(after))
	} else {
		for p, b := range before {
			if after[p] != b {
				t.Fatalf("install file changed: %s", p)
			}
		}
	}
}

// A link from the maps folder into the install does not carry a write there.
func TestSaveAsRefusesALinkFromTheMapsFolderIntoTheInstall(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the fixture link is a Windows junction")
	}
	f := newSaveFolderFixture(t, "")
	if dir, _ := f.x.mapsFolder(); dir == "" {
		t.Fatal("no maps folder")
	}
	sub := filepath.Join(f.install, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(f.maps, "link")
	// Only joins two owned temporary fixture paths.
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, sub).CombinedOutput(); err != nil {
		t.Fatalf("create temporary junction: %v %s", err, out)
	}
	defer os.Remove(link)
	if _, err := f.edits.SaveAs(filepath.Join(link, "new.alm")); err == nil {
		t.Fatal("a write through a link from the maps folder into the install was admitted")
	}
	if _, err := os.Stat(filepath.Join(sub, "new.alm")); !os.IsNotExist(err) {
		t.Fatalf("the refusal wrote into the install: %v", err)
	}
}

// The Save As window starts in the map's own folder when the editor may write
// there, else in the maps folder.
func TestSaveFolderForEachKindOfMap(t *testing.T) {
	f := newSaveFolderFixture(t, "")
	outside := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(outside); err == nil {
		outside = resolved
	}
	for _, c := range []struct{ name, source, want string }{
		{"new map", "new/32x32", f.maps},
		{"archive map", "scenario/m10/map.alm", f.maps},
		{"loose map", "loose/maps/a.alm", f.maps},
		{"outside map", filepath.Join(outside, "a.alm"), outside},
		{"map in the install", filepath.Join(f.install, "a.alm"), f.maps},
		{"map in the maps folder", filepath.Join(f.maps, "a.alm"), f.maps},
	} {
		f.edits.source = c.source
		if got := f.edits.SaveFolder(); got != c.want {
			t.Errorf("%s: starts in %q, want %q", c.name, got, c.want)
		}
	}
	if _, err := os.Stat(f.maps); err != nil {
		t.Fatalf("the window did not make the maps folder: %v", err)
	}
}

// The refusal names the folder and the maps folder in the editor's language.
func TestSaveAsInstallRefusalReadsInTheEditorsLanguage(t *testing.T) {
	for _, c := range []struct{ language, head, mid string }{
		{"en", "Cannot save here: ", "Save the map in another folder, such as "},
		{"ru", "Сюда сохранить нельзя: ", "Сохраните карту в другую папку, например "},
	} {
		f := newSaveFolderFixture(t, c.language)
		_, err := f.edits.SaveAs(filepath.Join(f.install, "new.alm"))
		if err == nil {
			t.Fatal("Save As into the install was admitted")
		}
		msg := err.Error()
		if !strings.Contains(msg, c.head+f.install) || !strings.Contains(msg, c.mid+f.maps+".") || strings.Contains(msg, "refusing to write") {
			t.Errorf("%s refusal = %q", c.language, msg)
		}
	}
}

// The Open window starts in the profile's maps folder, the folder the editor
// saves into; an inspector with no player profile names none.
func TestMapsFolderIsTheFolderTheEditorSavesInto(t *testing.T) {
	f := newSaveFolderFixture(t, "")
	if got := f.x.MapsFolder(); got != f.maps {
		t.Errorf("maps folder %q, want %q", got, f.maps)
	}
	if got := (&MapInspector{}).MapsFolder(); got != "" {
		t.Errorf("an inspector with no profile names %q", got)
	}
}

// A save that takes an extended .alm into an .almx that is there already
// writes it and keeps the earlier file, in a mod and outside one.
func TestAnExtendedSaveKeepsTheAlmxItWritesOver(t *testing.T) {
	f, e := workspaceFixture(t)
	s := e.Document().Edits.(*mapInspectionEdits)
	b := mustSaveBytes(t, s)
	dir := writeEditorMod(t, t.TempDir(), "")
	for _, tc := range []struct {
		name, own string
		save      func(*mapInspectionEdits) (string, error)
	}{
		{"no mod", filepath.Join(t.TempDir(), "hill.alm"), (*mapInspectionEdits).SaveInPlace},
		{"mod", filepath.Join(dir, "maps", "hill.alm"), (*mapInspectionEdits).SaveMapInMod},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeTestPlayInput(t, tc.own, b)
			writeTestPlayInput(t, tc.own+"x", []byte("a week of work"))
			if tc.name == "mod" {
				if err := f.x.SetMod(dir); err != nil {
					t.Fatal(err)
				}
			}
			d, err := f.x.Open(tc.own)
			if err != nil {
				t.Fatal(err)
			}
			s := d.Edits.(*mapInspectionEdits)
			if _, err := s.ExtendScript(); err != nil {
				t.Fatal(err)
			}
			at, err := tc.save(s)
			if err != nil || !sameSaveName(at, tc.own+"x") {
				t.Fatalf("saved %q, %v", at, err)
			}
			if got, err := os.ReadFile(at); err != nil || len(got) < len(b) {
				t.Fatalf("the .almx holds %d bytes, %v; want the saved map", len(got), err)
			}
			if kept := s.ReplacedCopy(); kept == "" || tree(t, kept)["hill.almx"] != "a week of work" || !strings.Contains(s.SaveNote(), kept) {
				t.Fatalf("the copy at %q, note %q", kept, s.SaveNote())
			}
		})
	}
}

// A map of the same stem with another extension reads the same dialogue
// files: a Save As that writes over them keeps their copy.
func TestSaveAsKeepsTheDialoguesOfAMapOfTheSameStem(t *testing.T) {
	f := newSaveFolderFixture(t, "")
	writeTestPlayInput(t, filepath.Join(f.maps, "other.almx"), []byte("another map"))
	writeTestPlayInput(t, filepath.Join(f.maps, "other.dialogs", "intro.toml"), []byte("its words"))
	d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Name: "start", Text: bothLanguages("Short.")}}}
	if _, err := f.edits.WriteDialogue("intro", d); err != nil {
		t.Fatal(err)
	}
	if _, err := f.edits.SaveAs(filepath.Join(f.maps, "other.alm")); err != nil {
		t.Fatal(err)
	}
	kept, at := map[string]string{"other.dialogs/intro.toml": "its words"}, f.edits.ReplacedCopy()
	if at == "" || !reflect.DeepEqual(tree(t, at), kept) || !strings.Contains(f.edits.SaveNote(), at) {
		t.Fatalf("the copy at %q, note %q", at, f.edits.SaveNote())
	}
}
