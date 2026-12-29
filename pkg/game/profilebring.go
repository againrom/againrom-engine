package game

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"againrom/pkg/hostfile"
	"againrom/pkg/launch"
	"againrom/pkg/namefold"
	"againrom/pkg/savename"
	"againrom/pkg/ui"
)

// broughtFileName is the profile's list of the other profile's files it has
// taken: a line of size, write time and path each. A file in the list is not
// taken again, so a save the player deletes stays deleted. The line of a
// folder itself says that the profile serves in place of that folder; it goes
// when the files have come home.
const broughtFileName = "brought.txt"

func broughtLine(info os.FileInfo, path string) string {
	return fmt.Sprintf("%d\t%d\t%s", info.Size(), info.ModTime().UnixNano(), path)
}

func broughtFolder(root string) string { return "0\t0\t" + root }

func readBrought(root string) []string {
	raw, err := os.ReadFile(filepath.Join(root, broughtFileName))
	if err != nil {
		return nil
	}
	return strings.FieldsFunc(string(raw), func(r rune) bool { return r == '\r' || r == '\n' })
}

// listBrought writes lines as the profile's list.
func (p RuntimeProfile) listBrought(originalDir string, lines []string) error {
	into, err := p.bringTarget("", originalDir)
	if err != nil {
		return err
	}
	return into.put(bringRow{name: broughtFileName, data: []byte(strings.Join(lines, "\n") + "\n")})
}

// servedInPlaceOf reports whether the profile folder root has served a start
// of the program whose own profile folder is private, and still holds files
// that start left.
func servedInPlaceOf(root, private string) bool {
	return slices.Contains(readBrought(root), broughtFolder(private))
}

// UnmarkedSaves names the saves in a profile folder this install has no mark
// for. The answered function records the folder, which is then named no more.
func (p RuntimeProfile) UnmarkedSaves(originalDir string) (string, []string, func() error) {
	known, mark := readBrought(p.Directory), "noticed\t"+broughtFolder(p.unmarkedSaves)
	if p.unmarkedSaves == "" || slices.Contains(known, mark) {
		return "", nil, nil
	}
	names, _, _ := listProfileFiles(profileListing[string]{
		dir: p.unmarkedSaves, regular: true, exts: savename.Extensions(), order: strings.Compare,
		read: func(dir string, e os.DirEntry) (string, bool, error) {
			info, err := e.Info()
			if err != nil {
				return "", false, err
			}
			return e.Name(), !slices.Contains(known, broughtLine(info, filepath.Join(dir, e.Name()))), nil
		},
	})
	if len(names) == 0 {
		return "", nil, nil
	}
	return p.unmarkedSaves, names, func() error {
		return p.listBrought(originalDir, append(readBrought(p.Directory), mark))
	}
}

// profilePart is one folder of player files in a profile. listed files have
// a list the player chooses from, so both of two different files stay.
type profilePart struct {
	dir    string
	listed bool
	holds  func(name string) bool
}

func profileParts() []profilePart {
	settings := []string{optionsFileName, fameFileName, ui.PanelStateFile}
	parts := []profilePart{
		{holds: func(name string) bool { return slices.Contains(settings, name) }},
		{dir: launch.SavesFolder, listed: true, holds: savename.Is},
	}
	for _, row := range []characterStoreRow{firstCharacterFiles, secondCharacterFiles} {
		parts = append(parts, profilePart{dir: filepath.Join(characterFolder, row.dir), listed: true, holds: row.names})
	}
	return parts
}

// BringPlayerFiles copies into the profile the saves, characters and settings
// of the folder that served in its place, or that it serves in place of, and
// answers how many saves and characters came. A newer file is never replaced,
// a replaced older one stays under a name of its own, and the other folder is
// only read. A file that fails is in the error and stops no other. Every
// install of the user shares the folder that serves in place, so once all
// files are home its mark goes, and the next start takes nothing from it.
func (p RuntimeProfile) BringPlayerFiles(originalDir string) (int, error) {
	if p.other == "" {
		return 0, nil
	}
	serves := p.WriteFault != nil
	known := readBrought(p.Directory)
	var lines []string
	if serves {
		lines = append(lines, broughtFolder(p.other))
	}
	for _, line := range known {
		if at := strings.LastIndexByte(line, '\t'); !insideDir(p.other, line[at+1:]) {
			lines = append(lines, line)
		}
	}
	brought := 0
	var failures []error
	for _, part := range profileParts() {
		from := filepath.Join(p.other, part.dir)
		entries, err := os.ReadDir(from)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			failures = append(failures, err)
		}
		for _, e := range entries {
			if !hostfile.IsFileEntry(e) || !part.holds(e.Name()) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				failures = append(failures, err)
				continue
			}
			line := broughtLine(info, filepath.Join(from, e.Name()))
			if !slices.Contains(known, line) {
				came, err := p.bringFile(originalDir, part, from, info, known)
				if err != nil {
					failures = append(failures, fmt.Errorf("bring %s: %w", filepath.Join(from, e.Name()), err))
					continue
				}
				if came && part.listed {
					brought++
				}
			}
			lines = append(lines, line)
		}
	}
	if !slices.Equal(known, lines) {
		if err := p.listBrought(originalDir, lines); err != nil {
			failures = append(failures, err)
		}
	}
	if !serves && len(failures) == 0 {
		mark := broughtFolder(p.Saves.profile.root.path)
		left := slices.DeleteFunc(readBrought(p.other), func(line string) bool { return line == mark })
		served := runtimeProfileStores(filepath.Join(p.other, launch.SavesFolder), originalDir, nil)
		if err := served.listBrought(originalDir, left); err != nil {
			failures = append(failures, err)
		}
	}
	return brought, errors.Join(failures...)
}

// bringFile takes the file info names in from, or answers false when the
// profile holds it already or holds settings of its own. A settings file does
// not say which install wrote it, so a held one gives way only in the folder
// that serves in place, and only while it is the copy known lists from here.
func (p RuntimeProfile) bringFile(originalDir string, part profilePart, from string, info os.FileInfo, known []string) (bool, error) {
	name := info.Name()
	data, err := (SaveStore{Dir: from}).Read(name)
	if err != nil {
		return false, err
	}
	into, err := p.bringTarget(part.dir, originalDir)
	if err != nil {
		return false, err
	}
	held, heldInfo, err := into.read(name)
	if err != nil || heldInfo != nil && bytes.Equal(held, data) {
		return false, err
	}
	was := hostfile.NoFile()
	if heldInfo != nil {
		was = hostfile.StateOf(held)
	}
	rows := []bringRow{{name: name, data: data, mod: info.ModTime(), was: was}}
	fits := heldInfo == nil || info.ModTime().After(heldInfo.ModTime())
	if !part.listed && heldInfo != nil {
		fits = fits && p.WriteFault != nil && slices.Contains(known, broughtLine(heldInfo, filepath.Join(from, name)))
	}
	if part.dir == launch.SavesFolder {
		owner, ok := slotOwnerRow(from, into.dir.path, name, data, info.ModTime())
		if fits = fits && ok; fits && owner.name != "" {
			rows = append([]bringRow{owner}, rows...)
		}
	}
	switch {
	case fits && heldInfo != nil:
		aside, there, err := into.aside(name, held, heldInfo.ModTime())
		if err != nil {
			return false, err
		}
		if !there {
			rows = append([]bringRow{aside}, rows...)
		}
	case !fits && !part.listed:
		return false, nil
	case !fits:
		aside, there, err := into.aside(name, data, info.ModTime())
		if err != nil || there {
			return false, err
		}
		rows = []bringRow{aside}
	}
	return true, into.put(rows...)
}

// slotOwnerRow is the ownership record that comes with the save name when it
// is a quick save or an autosave; a blank row for any other save. It is false
// when the save cannot take its slot: it has no valid record, or its place in
// the rotation disagrees with the write times of the slots in into.
func slotOwnerRow(from, into, name string, data []byte, mod time.Time) (bringRow, bool) {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	for _, k := range allOwnedSlotKinds() {
		for slot := range 3 {
			if !sameSaveName(stem, string(k.slotBase(slot))) {
				continue
			}
			record, ok := k.deleteCompanion(filepath.Join(from, name), data)
			if !ok || !savename.Is(name) {
				return bringRow{}, false
			}
			sequence, err := k.validatePair(slot, data, record.old)
			if err != nil {
				return bringRow{}, false
			}
			for at, held := range k.scan(into) {
				if held.sequence == 0 {
					continue
				}
				if at == slot && held.ext != filepath.Ext(name) {
					return bringRow{}, false
				}
				info, err := os.Lstat(filepath.Join(into, string(k.slotBase(at))+held.ext))
				if err != nil || (sequence > held.sequence) != mod.After(info.ModTime()) {
					return bringRow{}, false
				}
			}
			return bringRow{name: filepath.Base(record.path), data: record.old, mod: record.before.ModTime()}, true
		}
	}
	return bringRow{}, true
}

// bringRow is one file to write; a zero mod keeps the time of the write.
type bringRow struct {
	name string
	data []byte
	mod  time.Time
	was  *hostfile.State
}

// bringTarget is one folder of the profile with its write fence.
type bringTarget struct {
	dir         saveDirectoryIdentity
	grant       *runtimeProfileAccess
	originalDir string
}

func (p RuntimeProfile) bringTarget(dir, originalDir string) (bringTarget, error) {
	t := bringTarget{originalDir: originalDir}
	at, path := "", ""
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		var err error
		at = filepath.Join(at, part)
		if path, t.grant, err = p.folder(at, originalDir); err != nil {
			return t, err
		}
	}
	var err error
	t.dir, err = resolveSaveDirectory(path)
	return t, err
}

// read is the file name of the folder, with no info when there is none.
func (t bringTarget) read(name string) ([]byte, os.FileInfo, error) {
	info, err := os.Lstat(filepath.Join(t.dir.path, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !hostfile.IsFile(info) {
		return nil, nil, fmt.Errorf("%s is not a regular file", name)
	}
	data, err := (SaveStore{Dir: t.dir.path}).Read(name)
	return data, info, err
}

// aside is data under a free name made of name and its write time, or true
// when the folder holds it under such a name.
func (t bringTarget) aside(name string, data []byte, mod time.Time) (bringRow, bool, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext) + "-" + mod.UTC().Format("20060102-150405")
	for base := range (namefold.Suffix{Join: "-", First: 2, Last: 99}).Names(stem) {
		row := bringRow{name: base + ext, data: data, mod: mod, was: hostfile.NoFile()}
		held, info, err := t.read(row.name)
		if err != nil {
			return bringRow{}, false, err
		}
		if info == nil {
			return row, false, nil
		}
		if bytes.Equal(held, data) {
			return bringRow{}, true, nil
		}
	}
	return bringRow{}, false, fmt.Errorf("no free name for the older %s", name)
}

// put writes the rows as one set and gives each its write time.
func (t bringTarget) put(rows ...bringRow) error {
	files := make([]hostfile.File, len(rows))
	for i, r := range rows {
		held, info, err := t.read(r.name)
		if err != nil {
			return err
		}
		files[i] = hostfile.File{Path: filepath.Join(t.dir.path, r.name), Data: r.data, Seen: hostfile.SeenAbsent, Was: hostfile.NoFile()}
		if info != nil {
			files[i].Overwrite, files[i].Seen, files[i].Prior = hostfile.Backup, hostfile.SeenPresent, held
			files[i].Was = hostfile.StateOf(held)
		}
		if r.was != nil && *files[i].Was != *r.was {
			return &hostfile.ChangedError{Path: files[i].Path}
		}
	}
	if _, err := commitSaveRow(t.dir, saveWriteRow{files: files, temp: ".againrom-brought-*",
		fence: func(current saveDirectoryIdentity, _ int) error {
			return refuseProfileWriteTarget(current.path, t.originalDir, t.grant)
		},
	}); err != nil {
		return err
	}
	var failures []error
	for i, r := range rows {
		if !r.mod.IsZero() {
			failures = append(failures, os.Chtimes(files[i].Path, r.mod, r.mod))
		}
	}
	return errors.Join(failures...)
}
