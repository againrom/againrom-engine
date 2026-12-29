package mod

import (
	"os"
	"path/filepath"
	"strings"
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
	if err := os.Chtimes(dir, at, at); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.ReadFile(ManifestName); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "one")
	if err := os.WriteFile(file, []byte("page"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := tree.ReadFile("one"); err != nil || string(b) != "page" {
		t.Fatalf("new page %q, %v", b, err)
	}
	if err := os.Chtimes(dir, at.Add(time.Minute), at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.ReadFile("one"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.ReadFile("one"); !os.IsNotExist(err) {
		t.Fatalf("read removed file: %v", err)
	}
	if _, err := tree.ReadDir("one"); !os.IsNotExist(err) {
		t.Fatalf("list removed path: %v", err)
	}
	if _, err := tree.Stat("one"); !os.IsNotExist(err) {
		t.Fatalf("stat removed file: %v", err)
	}
	if _, err := tree.Lstat("one"); !os.IsNotExist(err) {
		t.Fatalf("lstat removed file: %v", err)
	}
	if _, _, err := tree.ReadInside("one"); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Fatalf("resolve removed file: %v", err)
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
