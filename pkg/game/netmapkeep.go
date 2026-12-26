package game

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// The bounds of the profile's folder of received maps (DIV-7208).
const (
	keptMapFolder = "received-maps"
	keptMapCount  = 32
	keptMapBytes  = 1 << 26
	keptMapStem   = 48
)

// keptMapDir is the received maps' folder beside store's character folder.
func keptMapDir(store CharacterStore) string {
	if store.Dir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(store.Dir), keptMapFolder)
}

// keptMapName is the map's name made safe for a file, and its sum.
func keptMapName(name string, sum uint32) string {
	tail := fmt.Sprintf("-%08x", sum)
	stem := name
	if ext := filepath.Ext(stem); namefold.HostEqual(ext, ".alm") {
		stem = strings.TrimSuffix(stem, ext)
	}
	safe := []rune(strings.TrimSuffix(stem, tail))
	for i, r := range safe {
		if !(unicode.IsLetter(r) && r != unicode.ReplacementChar || unicode.IsDigit(r) || strings.ContainsRune(" -_()'", r)) {
			safe[i] = '_'
		}
	}
	stem = string(safe)
	if r := []rune(stem); len(r) > keptMapStem {
		stem = string(r[:keptMapStem])
	}
	return cmp.Or(strings.TrimSpace(stem), "map") + tail + ".alm"
}

// keptMapSum is the sum a kept file's name states, or false for a file the
// folder did not name.
func keptMapSum(file string) (uint32, bool) {
	stem, ok := strings.CutSuffix(file, ".alm")
	at := len(stem) - 9
	if !ok || at < 1 || stem[at] != '-' {
		return 0, false
	}
	sum, err := strconv.ParseUint(stem[at+1:], 16, 32)
	return uint32(sum), err == nil
}

// readKeptMap is the kept file at path with the dialogues beside it, when they
// still have the sum.
func readKeptMap(path string, sum uint32) (netMapFiles, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return netMapFiles{}, err
	}
	if !hostfile.IsFile(info) || info.Size() > netMapLimit {
		return netMapFiles{}, fmt.Errorf("%s is no kept map", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return netMapFiles{}, err
	}
	defer file.Close()
	b, err := io.ReadAll(io.LimitReader(file, netMapLimit+1))
	if err != nil {
		return netMapFiles{}, err
	}
	files := netMapFiles{data: b}
	if _, found := keptDialogueFolder(path); found && mapFileSum(b) != sum {
		files = withDialogues(b, path, keptDialogues{})
	}
	if len(b) > netMapLimit || mapFileSum(files.whole()) != sum {
		return netMapFiles{}, fmt.Errorf("%s is damaged", path)
	}
	return files, nil
}

// useKeptMap marks the kept file at path as used now.
func useKeptMap(path string) {
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}

// keepMap writes the received map into the profile's folder, its dialogues into
// a folder beside it, and lists it. A refused write leaves the map in memory
// only.
func (f *FrontEnd) keepMap(store CharacterStore, name string, files netMapFiles) error {
	if keptMapDir(store) == "" {
		return errors.New("no profile folder for received maps")
	}
	profile := RuntimeProfile{Directory: filepath.Dir(store.Dir), Saves: SaveStore{profile: store.profile}}
	dir, grant, err := profile.folder(keptMapFolder, f.Archives.Root)
	if err != nil {
		return err
	}
	identity, err := resolveSaveDirectory(dir)
	if err != nil {
		return err
	}
	file := keptMapName(name, mapFileSum(files.whole()))
	made, err := newDialogueFolder(filepath.Join(identity.path, file), files)
	if err != nil {
		return err
	}
	folder := mod.MissionPlace{Map: filepath.Join(identity.path, file)}.Dialogs()
	var set []hostfile.File
	if made {
		for _, at := range slices.Sorted(maps.Keys(files.dialogs)) {
			set = append(set, hostfile.File{Path: filepath.Join(folder, at+".toml"), Data: files.dialogs[at]})
		}
	}
	_, err = hostfile.Commit(hostfile.Set{
		Files: append(set, hostfile.File{Path: filepath.Join(identity.path, file), Data: files.data, Overwrite: hostfile.Replace}),
		Dir:   identity.path, Temp: ".againrom-map-*.tmp", Sync: true, Ops: osNamedSaveFiles{},
		Check: func(step hostfile.Step, _ int) error {
			if step != hostfile.StepPublish {
				return nil
			}
			current, err := resolveSaveDirectory(dir)
			if err != nil {
				return err
			}
			if !os.SameFile(identity.info, current.info) {
				return errors.New("received maps folder changed")
			}
			_, err = namedSaveDirectory(current.path, f.characterFences(), grant)
			return err
		},
		Words: hostfile.Words{
			Create:       "create temporary map file: %w",
			Write:        "write temporary map file: %w",
			Sync:         "synchronize temporary map file: %w",
			Close:        "close temporary map file: %w",
			Publish:      "publish map file %s: %w",
			NoCommit:     "publish map file %s returned without committing a final path",
			Cleanup:      "remove failed temporary map file %s: %w",
			CloseCleanup: "close failed temporary map file during cleanup: %w",
		},
	})
	if err != nil {
		if made {
			_ = os.Remove(folder)
		}
		return err
	}
	trimKeptMaps(identity.path, file)
	f.listKeptMaps(store)
	return nil
}

// trimKeptMaps removes the maps used longest ago, never fresh or a file the
// folder did not name, down to the bounds.
func trimKeptMaps(dir, fresh string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var kept []os.FileInfo
	for _, e := range entries {
		if _, ok := keptMapSum(e.Name()); !ok || !hostfile.IsFileEntry(e) {
			continue
		}
		if info, err := e.Info(); err == nil {
			kept = append(kept, info)
		}
	}
	slices.SortStableFunc(kept, func(a, b os.FileInfo) int {
		switch {
		case a.Name() == fresh:
			return -1
		case b.Name() == fresh:
			return 1
		}
		return b.ModTime().Compare(a.ModTime())
	})
	var total int64
	for i, info := range kept {
		path := filepath.Join(dir, info.Name())
		total += info.Size() + keptDialogueBytes(path)
		if i >= keptMapCount || total > keptMapBytes {
			removeKeptMap(path)
		}
	}
}

func readKeptMapEntry(dir, name, mark string) (MapEntry, bool) {
	sum, ok := keptMapSum(name)
	if !ok {
		return MapEntry{}, false
	}
	path := filepath.Join(dir, name)
	files, err := readKeptMap(path, sum)
	if err != nil {
		return MapEntry{}, false
	}
	e, err := receivedEntry(name, files, sum)
	if err != nil {
		return MapEntry{}, false
	}
	e.received = &receivedMap{path: path, sum: sum, mark: mark}
	return e, true
}

// listKeptMaps lists the received maps after the install's own. A damaged
// file, or one with an installed map's name, is left out.
func (f *FrontEnd) listKeptMaps(store CharacterStore) {
	f.Maps = slices.DeleteFunc(f.Maps, func(e MapEntry) bool { return e.received != nil })
	dir := keptMapDir(store)
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	mark := encodeEngineWord(f.Words.Engine.Text("mapchoice.received"), f.textSelector())
	for _, file := range entries {
		if slices.ContainsFunc(f.Maps, func(e MapEntry) bool { return !e.FromArchive && namefold.HostEqual(e.Source, file.Name()) }) {
			continue
		}
		if e, ok := readKeptMapEntry(dir, file.Name(), mark); ok {
			f.Maps = append(f.Maps, e)
		}
	}
}
