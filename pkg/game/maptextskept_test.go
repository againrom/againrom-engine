package game

import (
	"bytes"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/words"
)

// keptLanguages are the editor languages a refusal is read in.
var keptLanguages = map[string]string{"en": "english", "ru": "russian"}

// refusalLead is the words of the word-book line id before its first verb.
func refusalLead(x *MapInspector, id string) string {
	lead, _, _ := strings.Cut(words.For(x.pageLanguage()).Text(id), "%")
	return lead
}

// recordMapWithStray is bridge.almx holding its four pages inside, with a
// file that is no page in its texts folder.
func recordMapWithStray(t *testing.T) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "bridge.almx")
	original := withInside(t, insideMap(t, true), insidePages())
	writeTestPlayInput(t, source, original)
	writeTestPlayInput(t, filepath.Join(dir, "bridge.text", "readme.txt"), []byte("notes"))
	return source, original
}

// A map that holds its pages inside is never saved without them. With the
// switch off and a file in its texts folder that is no page, the save writes
// every page beside that file, and the game reads them. A save under a new
// name whose texts folder is another map's sets that folder aside.
func TestSwitchOffSaveNeverLosesTheMapsTexts(t *testing.T) {
	for lang, profile := range keptLanguages {
		x := insideInspector(t)
		x.archives.Base.Profile.Language = profile
		source, _ := recordMapWithStray(t)
		dir := filepath.Dir(source)
		s := insideHost(t, x, source)
		if !s.TextsInside() || s.Dirty() {
			t.Fatalf("%s: opened with the switch %v, changed %v", lang, s.TextsInside(), s.Dirty())
		}
		if err := s.SetTextsInside(false); err != nil || !s.Dirty() {
			t.Fatalf("%s: switching off: %v, changed %v", lang, err, s.Dirty())
		}
		if target, err := s.SaveInPlace(); err != nil || target != source || s.Dirty() || s.SaveNote() != "" {
			t.Fatalf("%s: the save answered %q, %v, dirty %v, note %q", lang, target, err, s.Dirty(), s.SaveNote())
		}
		b, _ := os.ReadFile(source)
		if _, held, _ := alm.TextsOf(b); held {
			t.Fatalf("%s: the switch-off save kept the record", lang)
		}
		want := insidePages()
		want["readme.txt"] = []byte("notes")
		if got := treeBytes(t, filepath.Join(dir, "bridge.text")); !maps.EqualFunc(got, want, bytes.Equal) {
			t.Fatalf("%s: the folder holds %q", lang, got)
		}
		for _, play := range []string{"en", "ru"} {
			files, _, err := mod.Mission{Map: "bridge.almx"}.ReadTexts(dir, play)
			if err != nil || !bytes.Equal(files["briefing.txt"], insidePages()[play+"/briefing.txt"]) || !bytes.Equal(files["event01.txt"], insidePages()[play+"/event01.txt"]) {
				t.Fatalf("%s: the game reads %q in %s: %v", lang, files, play, err)
			}
		}

		source, _ = recordMapWithStray(t)
		if err := os.Remove(filepath.Join(filepath.Dir(source), "bridge.text", "readme.txt")); err != nil {
			t.Fatal(err)
		}
		s = insideHost(t, x, source)
		if err := s.SetTextsInside(false); err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		writeTestPlayInput(t, filepath.Join(out, "copy.text", "en", "briefing.txt"), []byte("another map's"))
		if _, err := s.SaveAs(filepath.Join(out, "copy.almx")); err != nil || s.Dirty() {
			t.Fatalf("%s: the save beside another map's folder: %v, dirty %v", lang, err, s.Dirty())
		}
		if got := treeBytes(t, filepath.Join(out, "copy.text")); !maps.EqualFunc(got, insidePages(), bytes.Equal) {
			t.Fatalf("%s: the new map's folder holds %q", lang, got)
		}
		kept, _ := filepath.Glob(filepath.Join(out, "copy.text.disk-*"))
		if len(kept) != 1 || tree(t, kept[0])["en/briefing.txt"] != "another map's" || !strings.Contains(s.SaveNote(), kept[0]) {
			t.Fatalf("%s: the other map's folder is kept as %q, note %q", lang, kept, s.SaveNote())
		}
	}
}

// A map without the record is saved the same way beside a file that is no
// page: nothing is said, and the file stays.
func TestSwitchOffSaveOfAMapWithoutTheRecordKeepsAStrayFile(t *testing.T) {
	x := insideInspector(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "bridge.almx")
	stray := filepath.Join(dir, "bridge.text", "readme.txt")
	writeTestPlayInput(t, source, insideMap(t, true))
	writeTestPlayInput(t, stray, []byte("notes"))
	s := insideHost(t, x, source)
	if target, err := s.SaveInPlace(); err != nil || target != source || s.saveNote != "" {
		t.Fatalf("the save answered %q, %v, note %q", target, err, s.saveNote)
	}
	if b, err := os.ReadFile(stray); err != nil || string(b) != "notes" {
		t.Fatalf("the stray file reads %q, %v", b, err)
	}
}

// A folder swap that fails after the map was replaced returns the map that
// held its pages inside. Windows refuses to rename a folder while a file in
// it is open; elsewhere the swap does not fail this way.
func TestFailedFolderSwapReturnsTheMapWithItsTexts(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("an open file holds its folder in place only on Windows")
	}
	x := insideInspector(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "bridge.almx")
	original := withInside(t, insideMap(t, true), insidePages())
	writeTestPlayInput(t, source, original)
	page := filepath.Join(dir, "bridge.text", "en", "event02.txt")
	writeTestPlayInput(t, page, []byte("Hold on."))
	s := insideHost(t, x, source)
	if err := s.SetTextsInside(false); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(page)
	if err != nil {
		t.Fatal(err)
	}
	target, err := s.SaveInPlace()
	_ = held.Close()
	if err == nil {
		t.Skipf("the folder swap did not fail with a page open (saved %s)", target)
	}
	if !strings.Contains(err.Error(), refusalLead(x, "editor.save.textsinside.kept")) {
		t.Fatalf("the failed swap answered %v", err)
	}
	if b, _ := os.ReadFile(source); !bytes.Equal(b, original) {
		t.Fatal("the failed swap left the map without its texts")
	}
	if got := tree(t, dir); len(got) != 2 || got["bridge.text/en/event02.txt"] != "Hold on." {
		t.Fatalf("the failed swap left %v", got)
	}
}

// Saved with the switch on, a map that with its pages inside is over the
// size the game reads a map's record from is refused in the editor's
// language and nothing is written; with the switch off the same pages save
// into the folder.
func TestSwitchOnSaveRefusesAMapTheGameReadsNoPageFrom(t *testing.T) {
	leads := map[string]string{}
	for lang, profile := range keptLanguages {
		x := insideInspector(t)
		x.archives.Base.Profile.Language = profile
		dir := t.TempDir()
		source := filepath.Join(dir, "bridge.almx")
		writeTestPlayInput(t, source, insideMap(t, true))
		big := bytes.Repeat([]byte("a"), 600<<10)
		writeTestPlayInput(t, filepath.Join(dir, "bridge.text", "en", "briefing.txt"), big)
		writeTestPlayInput(t, filepath.Join(dir, "bridge.text", "ru", "briefing.txt"), big)
		writeTestPlayInput(t, filepath.Join(dir, "bridge.text", "en", "event01.txt"), []byte("They come."))
		s := insideHost(t, x, source)
		if err := s.SetTextsInside(true); err != nil {
			t.Fatal(err)
		}
		lead := refusalLead(x, "editor.save.textsinside.size")
		leads[lang] = lead
		out := t.TempDir()
		target, err := s.SaveAs(filepath.Join(out, "big.almx"))
		if err == nil || target != "" || !strings.Contains(err.Error(), lead) || !strings.Contains(err.Error(), refusalLead(x, "editor.save.noencode")) {
			t.Fatalf("%s: the save answered %q, %v; want the refusal %q", lang, target, err, lead)
		}
		if got := tree(t, out); len(got) != 0 {
			t.Fatalf("%s: the refused save wrote %d files", lang, len(got))
		}
		if _, err := s.SaveInPlace(); err == nil || !strings.Contains(err.Error(), lead) {
			t.Fatalf("%s: the save in place answered %v", lang, err)
		}
		if b, _ := os.ReadFile(source); !bytes.Equal(b, insideMap(t, true)) {
			t.Fatalf("%s: the refused save changed the map", lang)
		}
		if err := s.SetTextsInside(false); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveAs(filepath.Join(out, "big.almx")); err != nil {
			t.Fatalf("%s: the switch-off save: %v", lang, err)
		}
		files, _, err := mod.Mission{Map: "big.almx"}.ReadTexts(out, "en")
		if err != nil || len(files) != 2 || len(files["briefing.txt"]) != len(big) {
			t.Fatalf("%s: the game reads %d pages from the folder: %v", lang, len(files), err)
		}
	}
	if leads["en"] == leads["ru"] || leads["en"] == "" || leads["ru"] == "" {
		t.Fatalf("the refusal reads %q in EN and %q in RU", leads["en"], leads["ru"])
	}
}

func TestTextsInsideRefusesIncompleteTranslations(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "bridge.almx")
	original := insideMap(t, true)
	writeTestPlayInput(t, source, original)
	ru := filepath.Join(dir, "bridge.text", "ru", "event01.txt")
	writeTestPlayInput(t, ru, []byte("Vpered."))
	writeTestPlayInput(t, filepath.Join(dir, "bridge.text", "en", "event01.txt"), []byte("Go."))
	s := insideHost(t, insideInspector(t), source)
	if err := s.prepareWorkspace(); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTextsInside(true); err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, ru, bytes.Repeat([]byte("x"), mod.MaxFileBytes+1))
	if target, err := s.SaveInPlace(); err == nil || target != "" || !s.Dirty() {
		t.Fatalf("incomplete export saved as %q, error %v, dirty %v", target, err, s.Dirty())
	}
	if b, err := os.ReadFile(source); err != nil || !bytes.Equal(b, original) {
		t.Fatalf("refused save changed the map: %v", err)
	}
	writeTestPlayInput(t, ru, []byte("Vpered."))
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	if got := pagesOf(t, source); string(got["ru/event01.txt"]) != "Vpered." || string(got["en/event01.txt"]) != "Go." {
		t.Fatalf("translations after retry: %q", got)
	}
}

// A map just under the size with its pages inside saves, and the game reads
// its pages: the refusal is the reader's own bound, not a lower one.
func TestSwitchOnSaveWritesAMapTheGameReads(t *testing.T) {
	x := insideInspector(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "bridge.almx")
	writeTestPlayInput(t, source, insideMap(t, true))
	writeTestPlayInput(t, filepath.Join(dir, "bridge.text", "en", "briefing.txt"), bytes.Repeat([]byte("a"), 900<<10))
	s := insideHost(t, x, source)
	if err := s.SetTextsInside(true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(source); st.Size() > mod.MaxFileBytes {
		t.Fatalf("the map is %d bytes", st.Size())
	}
	if err := os.RemoveAll(filepath.Join(dir, "bridge.text")); err != nil {
		t.Fatal(err)
	}
	if files, _, err := (mod.Mission{Map: "bridge.almx"}).ReadTexts(dir, "en"); err != nil || len(files["briefing.txt"]) != 900<<10 {
		t.Fatalf("the game reads %d pages: %v", len(files), err)
	}
}

// Opening a mod that shows no mission of its own re-inspects the open map
// from its saved bytes, which hold no record; the switch stays as it was.
func TestOpeningAModKeepsTheSwitch(t *testing.T) {
	x := insideInspector(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "bridge.almx")
	writeTestPlayInput(t, source, withInside(t, insideMap(t, true), insidePages()))
	s := insideHost(t, x, source)
	if !s.TextsInside() {
		t.Fatal("the map opened with the switch off")
	}
	d, err := s.openWorkspace(writeEditorMod(t, t.TempDir(), ""))
	if err != nil {
		t.Fatal(err)
	}
	next := d.Edits.(*mapInspectionEdits)
	if next == s || !next.TextsInside() || next.Dirty() {
		t.Fatalf("after the mod opened the switch is %v, changed %v", next.TextsInside(), next.Dirty())
	}
}

// keptModMissions are two missions of a mod, each on its own extended map.
const keptModMissions = "[[mission]]\nkey='first'\nnumber=25\nmap='maps/first.almx'\nafter=20\nparty=[{character='npc22'}]\n" +
	"[[mission]]\nkey='second'\nnumber=26\nmap='maps/second.almx'\nafter=25\nparty=[{character='npc22'}]\n"

// keptMod is a mod of two missions; first is the bytes of the first map.
func keptMod(t *testing.T, first []byte) (*mapInspectionEdits, string) {
	t.Helper()
	f, e := workspaceFixture(t)
	_ = f
	dir := writeEditorMod(t, t.TempDir(), keptModMissions)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "first.almx"), first)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "second.almx"), insideMap(t, true))
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	return e.Document().Edits.(*mapInspectionEdits), dir
}

// A mod's draft of a map never drops the pages the map holds inside. When
// the record cannot be made the draft stays as it was; with the switch off
// the record's pages go into the drafts of the map's folder with the map.
func TestModDraftNeverLosesTheMapsTexts(t *testing.T) {
	t.Run("the record cannot be made", func(t *testing.T) {
		s, dir := keptMod(t, insideMap(t, true))
		big := bytes.Repeat([]byte("a"), 600<<10)
		writeTestPlayInput(t, filepath.Join(dir, "maps", "first.text", "en", "briefing.txt"), big)
		writeTestPlayInput(t, filepath.Join(dir, "maps", "first.text", "ru", "briefing.txt"), big)
		if err := s.SetTextsInside(true); err != nil || !s.Dirty() {
			t.Fatalf("switching on: %v, changed %v", err, s.Dirty())
		}
		if _, err := s.withTexts(s.model.Bytes()); err == nil {
			t.Fatal("the fixture's record fits")
		}
		before := s.workspace
		if _, err := s.activateWorkspaceMission(2, true); err == nil || s.workspace != before || !s.TextsInside() || !s.Dirty() {
			t.Fatalf("failed draft changed the open map or lost its error: %v", err)
		}
		if b, drafted := s.workspace.Project.Files["maps/first.almx"]; drafted {
			t.Fatalf("a draft of %d bytes replaced the map whose record cannot be made", len(b))
		}
	})
	t.Run("the switch is off", func(t *testing.T) {
		s, _ := keptMod(t, withInside(t, insideMap(t, true), insidePages()))
		if !s.TextsInside() {
			t.Fatal("the mod's map opened with the switch off")
		}
		if err := s.SetTextsInside(false); err != nil {
			t.Fatal(err)
		}
		if _, err := s.activateWorkspaceMission(2, true); err != nil {
			t.Fatal(err)
		}
		files := s.workspace.Project.Files
		b, drafted := files["maps/first.almx"]
		if _, held, _ := alm.TextsOf(b); !drafted || held {
			t.Fatalf("the draft: present %v, record %v", drafted, held)
		}
		for name, page := range insidePages() {
			if got := files[path.Join("maps/first.text", name)]; !bytes.Equal(got, page) {
				t.Fatalf("the draft of %s holds %q", name, got)
			}
		}
	})
	t.Run("the switch is on", func(t *testing.T) {
		s, _ := keptMod(t, insideMap(t, true))
		if err := s.SetTextsInside(true); err != nil {
			t.Fatal(err)
		}
		if _, err := s.activateWorkspaceMission(2, true); err != nil {
			t.Fatal(err)
		}
		if _, held, _ := alm.TextsOf(s.workspace.Project.Files["maps/first.almx"]); !held {
			t.Fatal("the switch alone did not reach the mod's draft")
		}
		if _, err := s.activateWorkspaceMission(1, true); err != nil || !s.TextsInside() {
			t.Fatalf("back on the map the switch is %v: %v", s.TextsInside(), err)
		}
	})
}
