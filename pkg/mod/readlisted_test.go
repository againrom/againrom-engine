package mod

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadListedAnswersAsReadInside(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"a.txt": "one", "b.txt": "two"} {
		if err := os.WriteFile(filepath.Join(dir, "pages", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := OpenTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := tree.ReadDir("pages")
	if err != nil || len(entries) != 2 {
		t.Fatalf("listing: %v, %d entries", err, len(entries))
	}
	read := tree.ReadListed("pages")
	for _, e := range entries {
		want, wantRel, err := tree.ReadInside("pages/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		got, rel, err := read(e)
		if err != nil || string(got) != string(want) || rel != wantRel {
			t.Fatalf("%s: got %q %q %v, want %q %q", e.Name(), got, rel, err, want, wantRel)
		}
	}
}
