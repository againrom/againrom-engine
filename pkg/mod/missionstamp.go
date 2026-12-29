package mod

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MissionStamps answers the stamps of one mod's mission files, listing each
// folder once: the rows of a mod share their folders. It is made for one pass
// over the rows and not kept.
type MissionStamps struct {
	tree   Tree
	listed map[string][]fs.DirEntry
}

// StampMissions is the stamps of the mod at dir.
func StampMissions(dir string) *MissionStamps {
	t, err := OpenTree(dir)
	if err != nil {
		return &MissionStamps{}
	}
	return &MissionStamps{tree: t, listed: map[string][]fs.DirEntry{}}
}

func (s *MissionStamps) list(dir string) ([]fs.DirEntry, error) {
	if entries, ok := s.listed[dir]; ok {
		return entries, nil
	}
	entries, err := os.ReadDir(dir)
	if err == nil {
		rel, _ := filepath.Rel(s.tree.path, dir)
		entries = withoutKept(filepath.ToSlash(rel), entries)
		s.listed[dir] = entries
	}
	return entries, err
}

// Of is the stamp of the files ReadFiles reads for m: each one's place, size
// and time. Equal stamps name the same files unchanged. It is empty when the
// files have no stamp: a packed mod, a row with no map, a map not there.
func (s *MissionStamps) Of(m Mission) string {
	if s == nil || s.listed == nil || s.tree.packed != nil || m.Map == "" {
		return ""
	}
	var b strings.Builder
	file := func(host string) bool {
		st, err := os.Stat(host)
		if err != nil {
			return false
		}
		fmt.Fprintf(&b, "%s %d %d %s\n", host, st.Size(), st.ModTime().UnixNano(), st.Mode())
		return true
	}
	host, err := s.tree.hostIn(m.Map, s.list)
	if err != nil || !file(host) {
		return ""
	}
	at := m.pageFolders(m.pageLang(m.language))
	for _, folder := range append(append([]string{MissionPlace{Map: m.Map}.Dialogs(), at.fallback}, at.own...), at.other...) {
		if folder == "" {
			continue
		}
		dir, err := s.tree.hostIn(folder, s.list)
		if err != nil {
			continue
		}
		entries, err := s.list(dir)
		if err != nil {
			return ""
		}
		fmt.Fprintf(&b, "%s\n", dir)
		for _, e := range entries {
			if !e.IsDir() && !file(filepath.Join(dir, e.Name())) {
				return ""
			}
		}
	}
	return b.String()
}
