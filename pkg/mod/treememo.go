package mod

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"
)

// treeMemo holds, for each folder tree, the description and the digest of the
// state its files had: the editor asks for both on every edit of a draft whose
// folder has not changed, and each reads every page file of the mod.
var treeMemo = struct {
	sync.Mutex
	describe map[string]memoDescription
	digest   map[string]memoDigest
}{describe: map[string]memoDescription{}, digest: map[string]memoDigest{}}

const treeMemoMax = 8

type memoDescription struct {
	stamp string
	value TreeDescription
}

type memoDigest struct{ stamp, value string }

// stamp is the unique stamp of a held tree, and otherwise names the state of
// the folder tree's visible files by path, size and modification time; "" for
// a packed tree or a tree it cannot walk, which is never remembered.
func (t Tree) stamp() string {
	if t.held != "" {
		return t.held
	}
	if t.packed != nil {
		return ""
	}
	h := sha256.New()
	err := t.WalkVisible(func(rel string, d fs.DirEntry) error {
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%d\x00%d\x00%d\x00", rel, info.Size(), info.ModTime().UnixNano(), info.Mode())
		return nil
	})
	if err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// memoKey keeps the editor's reading of a folder apart from the game's.
func (t Tree) memoKey() string {
	if t.draft {
		return t.path + "\x00draft"
	}
	return t.path
}

// Describe is the file description shared by packing, hashing and the check report.
// A folder whose files are unchanged since the last description is not read again.
func (t Tree) Describe() (TreeDescription, error) {
	stamp := t.stamp()
	if stamp == "" {
		return t.describe()
	}
	treeMemo.Lock()
	m, ok := treeMemo.describe[t.memoKey()]
	treeMemo.Unlock()
	if ok && m.stamp == stamp {
		return cloneDescription(m.value), nil
	}
	d, err := t.describe()
	if err != nil {
		return d, err
	}
	treeMemo.Lock()
	if len(treeMemo.describe) >= treeMemoMax {
		clear(treeMemo.describe)
	}
	treeMemo.describe[t.memoKey()] = memoDescription{stamp, cloneDescription(d)}
	treeMemo.Unlock()
	return d, nil
}

func cloneDescription(d TreeDescription) TreeDescription {
	d.Files, d.Warnings, d.OldPaths, d.Kept = slices.Clone(d.Files), slices.Clone(d.Warnings), slices.Clone(d.OldPaths), slices.Clone(d.Kept)
	return d
}

// Digest is ContentDigest of the tree; a folder whose files are unchanged
// since the last digest is not read again.
func (t Tree) Digest() (string, error) {
	stamp := t.stamp()
	if stamp != "" {
		treeMemo.Lock()
		m, ok := treeMemo.digest[t.memoKey()]
		treeMemo.Unlock()
		if ok && m.stamp == stamp {
			return m.value, nil
		}
	}
	v, err := t.digest()
	if err != nil || stamp == "" {
		return v, err
	}
	treeMemo.Lock()
	if len(treeMemo.digest) >= treeMemoMax {
		clear(treeMemo.digest)
	}
	treeMemo.digest[t.memoKey()] = memoDigest{stamp, v}
	treeMemo.Unlock()
	return v, nil
}

// listings holds the last listing of each folder host walks: a read of one
// file looks each folder of its path up by name, and a mod of hundreds of
// mission pages lists the same folder for every page.
var listings = struct {
	sync.Mutex
	byDir map[string]memoListing
}{byDir: map[string]memoListing{}}

const listingsMax = 256

// listingQuiet is how long a folder must have gone unchanged before its
// listing is trusted: a change inside the folder's own time tick keeps the
// same modification time.
const listingQuiet = 2 * time.Second

// listingFresh lets repeated hits in one edit skip the folder check.
const listingFresh = 150 * time.Millisecond

type memoListing struct {
	mod     time.Time
	checked time.Time
	entries []fs.DirEntry
}

// A miss may be a file just written into a quiet folder.
func liveEntry(dir, name string) fs.DirEntry {
	listings.Lock()
	m, ok := listings.byDir[dir]
	listings.Unlock()
	if ok && time.Since(m.checked) < listingFresh {
		if e := matchingEntry(m.entries, name); e != nil {
			return e
		}
	}
	entries, err := listDir(dir, m, ok)
	if err != nil {
		return nil
	}
	return matchingEntry(entries, name)
}

func listDir(dir string, m memoListing, ok bool) ([]fs.DirEntry, error) {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return os.ReadDir(dir)
	}
	if ok && m.mod.Equal(st.ModTime()) {
		listings.Lock()
		m.checked = time.Now()
		listings.byDir[dir] = m
		listings.Unlock()
		return m.entries, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil || time.Since(st.ModTime()) < listingQuiet {
		return entries, err
	}
	listings.Lock()
	if len(listings.byDir) >= listingsMax {
		clear(listings.byDir)
	}
	listings.byDir[dir] = memoListing{st.ModTime(), time.Now(), entries}
	listings.Unlock()
	return entries, nil
}
