package modrt

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/mod"
)

// A load reads one view of the mod's files: a replacement of equal length and
// time between two loads gives a new digest, and a rewrite during the load
// does not change the digest of that load.
func TestModLoadReadsOneViewOfItsFiles(t *testing.T) {
	entriesOf := func(files map[string]string) []mod.Entry {
		t.Helper()
		return makeMods(t, map[string]map[string]string{"view": files})
	}
	manifest := "id = \"view\"\ntitle = \"View\"\nversion = \"1\"\n"
	script := "def init(game, settings):\n    game.rules.skill_cap = 120\n"
	entries := entriesOf(map[string]string{mod.ManifestName: manifest, EntryName: script})
	before, err := Load(entries, "rom1-en", nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(entries[0].Dir, EntryName)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	replacement := "def init(game, settings):\n    game.rules.skill_cap = 121\n"
	if len(replacement) != len(script) {
		t.Fatal("the scripts differ in length")
	}
	if err := os.WriteFile(path, []byte(replacement), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	after, err := Load(entries, "rom1-en", nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if before.Set.Mods[0].Digest == after.Set.Mods[0].Digest {
		t.Fatalf("digest did not follow the replaced script: %s", after.Set.Mods[0].Digest)
	}

	original := map[string]string{
		mod.ManifestName: manifest,
		EntryName:        "def init(game, settings):\n    print(\"loading\")\n",
	}
	want, err := Load(entriesOf(original), "rom1-en", nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	entries = entriesOf(original)
	rewrite := filepath.Join(entries[0].Dir, EntryName)
	printed := false
	var writeErr error
	got, err := Load(entries, "rom1-en", nil, Options{Print: func(id, msg string) {
		printed = true
		writeErr = os.WriteFile(rewrite, []byte(replacement), 0o644)
	}})
	if err != nil {
		t.Fatal(err)
	}
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	if !printed {
		t.Fatal("the script did not print during the load")
	}
	was, is := want.Set.Mods[0], got.Set.Mods[0]
	if is.Digest != was.Digest || is.Rest != was.Rest {
		t.Fatalf("the marks of the load saw the rewrite: %s %s, not %s %s", is.Digest, is.Rest, was.Digest, was.Rest)
	}
}
