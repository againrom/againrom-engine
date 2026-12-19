package mod

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A folder's description and digest are remembered while its files stay as
// they were, and read again once a file changes, even by one byte of equal
// length; a changed copy of a returned description does not reach the next.
func TestTreeMemoFollowsTheFolder(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, ManifestName)
	write := func(version string, at time.Time) {
		t.Helper()
		body := "id = \"memo\"\ntitle = \"Memo\"\nversion = \"" + version + "\"\n"
		if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(manifest, at, at); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now().Add(-time.Hour)
	write("1.0.0", at)
	tree, err := OpenTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := tree.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := tree.Digest(); again != first {
		t.Fatalf("digest of an unchanged folder moved: %s then %s", first, again)
	}
	d, err := tree.Describe()
	if err != nil || len(d.Files) == 0 {
		t.Fatalf("description %v, %v", d, err)
	}
	d.Files[0].Path = "changed"
	if d2, _ := tree.Describe(); d2.Files[0].Path == "changed" {
		t.Fatal("a returned description is the remembered one")
	}
	write("2.0.0", at.Add(time.Minute))
	if next, err := tree.Digest(); err != nil || next == first {
		t.Fatalf("digest after the manifest changed: %s, %v", next, err)
	}
}
