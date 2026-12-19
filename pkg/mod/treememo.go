package mod

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"slices"
	"sync"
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

// stamp names the state of the folder tree's visible files by path, size and
// modification time; "" for a packed tree or a tree it cannot walk, which is
// never remembered.
func (t Tree) stamp() string {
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

// Describe is the file description shared by packing, hashing and the check report.
// A folder whose files are unchanged since the last description is not read again.
func (t Tree) Describe() (TreeDescription, error) {
	stamp := t.stamp()
	if stamp == "" {
		return t.describe()
	}
	treeMemo.Lock()
	m, ok := treeMemo.describe[t.path]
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
	treeMemo.describe[t.path] = memoDescription{stamp, cloneDescription(d)}
	treeMemo.Unlock()
	return d, nil
}

func cloneDescription(d TreeDescription) TreeDescription {
	d.Files, d.Warnings, d.OldPaths = slices.Clone(d.Files), slices.Clone(d.Warnings), slices.Clone(d.OldPaths)
	return d
}

// Digest is ContentDigest of the tree; a folder whose files are unchanged
// since the last digest is not read again.
func (t Tree) Digest() (string, error) {
	stamp := t.stamp()
	if stamp != "" {
		treeMemo.Lock()
		m, ok := treeMemo.digest[t.path]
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
	treeMemo.digest[t.path] = memoDigest{stamp, v}
	treeMemo.Unlock()
	return v, nil
}
