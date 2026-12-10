package game

import (
	"os"
	"path/filepath"
	"strings"
)

// modsFolderOption is the options key that remembers the mods folder the mod
// window's Start page chose.
const modsFolderOption = "ModsFolder"

// ModsFolder is the mods folder remembered in the profile, empty when none.
func (s OptionsStore) ModsFolder() (string, error) {
	values, err := s.readAll()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(values[modsFolderOption]), nil
}

// SetModsFolder remembers dir as the mods folder; an empty dir forgets it.
func (s OptionsStore) SetModsFolder(dir string) error {
	return s.update(func(values map[string]string) error {
		if dir == "" {
			delete(values, modsFolderOption)
		} else {
			values[modsFolderOption] = dir
		}
		return nil
	})
}

// modsFolderChoice is the mods folder the window reads and writes: the one
// remembered in the profile while it exists, else the host's resolved one.
// gone names a remembered folder that no longer exists, so the page can say
// the default stands in.
func (x *MapInspector) modsFolderChoice() (dir, gone string) {
	if x.testPlay == nil {
		return "", ""
	}
	dir = strings.TrimSpace(x.testPlay.ModsFolder)
	if x.testPlay.Profile == nil {
		return dir, ""
	}
	profile, err := x.testPlay.Profile()
	if err != nil {
		return dir, ""
	}
	remembered, err := profile.Options.ModsFolder()
	if err != nil || remembered == "" {
		return dir, ""
	}
	if info, err := os.Stat(remembered); err != nil || !info.IsDir() {
		return dir, remembered
	}
	return remembered, ""
}

// setModsFolder takes in the Start page's mods folder: an existing folder is
// remembered in the profile and read from then on; a blank value forgets it.
func (x *MapInspector) setModsFolder(value string) error {
	value = strings.TrimSpace(value)
	if x.testPlay == nil || x.testPlay.Profile == nil {
		return os.ErrInvalid
	}
	profile, err := x.testPlay.Profile()
	if err != nil {
		return err
	}
	if value != "" {
		abs, err := filepath.Abs(value)
		if err != nil {
			return err
		}
		if info, err := os.Stat(abs); err != nil {
			return err
		} else if !info.IsDir() {
			return &os.PathError{Op: "mods folder", Path: abs, Err: os.ErrInvalid}
		}
		value = filepath.Clean(abs)
	}
	return profile.Options.SetModsFolder(value)
}
