package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"againrom/pkg/hostfile"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/words"
)

// The refusals of PackMod.
var (
	ErrPackInstall = errors.New("a packed mod is never written into an install")
	ErrPackExists  = errors.New("a packed mod is written over an existing file only when asked")
)

// PackMod packs the mod folder folder into outDir/mod-<id>.res and returns
// that path. outDir is an existing folder below no folder that holds an
// install's archives. An existing file there is refused unless replace is
// set; then the new file takes its place whole. Nothing is left behind on a
// failure. A folder one of grants admits is written.
func PackMod(folder, outDir string, replace bool, grants ...*runtimeProfileAccess) (string, error) {
	return packMod(folder, outDir, replace, nil, nil, grants...)
}

// PackModReport names the copies left out of a successful command-line pack.
func PackModReport(folder, outDir string, replace bool, report func(string)) (string, error) {
	var skipped []string
	file, err := packMod(folder, outDir, replace, nil, &skipped)
	if err == nil && report != nil {
		for _, name := range skipped {
			report(fmt.Sprintf(words.For(locale.Fallback).Text("editor.mod.omitted"), name))
		}
	}
	return file, err
}

// packMod is PackMod over the file that was chosen to be replaced: one that is
// no longer that is refused. A nil was is the file there before the new bytes
// are written.
func packMod(folder, outDir string, replace bool, was *hostfile.State, skipped *[]string, grants ...*runtimeProfileAccess) (string, error) {
	st, err := os.Stat(outDir)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%s is not a folder", outDir)
	}
	resolved, err := resolvePathForSaveSafety(outDir)
	if err != nil {
		return "", err
	}
	if install, inside, err := requiredArchiveAncestor(resolved); err != nil {
		return "", err
	} else if inside && !admittedByGrant(outDir, grants) {
		return "", fmt.Errorf("%s is inside the install %s: %w", outDir, install, ErrPackInstall)
	}
	m, data, err := mod.PackReporting(folder, func(name string) {
		if skipped != nil {
			*skipped = append(*skipped, name)
		}
	})
	if err != nil {
		return "", err
	}
	target := filepath.Join(outDir, mod.PackedName(m.ID))
	if st, err := os.Lstat(target); err == nil {
		if !replace {
			return "", fmt.Errorf("%s exists: %w", target, ErrPackExists)
		}
		if !hostfile.IsFile(st) {
			return "", fmt.Errorf("%s is not a file", target)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if !replace {
		// A new file is created exclusively; a failed write removes it.
		_, err := hostfile.Commit(hostfile.Set{Files: []hostfile.File{{
			Path: target, Data: data, Perm: 0o644, Staging: hostfile.Direct, Overwrite: hostfile.Refuse,
		}}})
		if errors.Is(err, os.ErrExist) {
			return target, fmt.Errorf("%s exists: %w", target, ErrPackExists)
		}
		return target, err
	}
	if was == nil {
		if was, err = hostfile.Look(target); err != nil {
			return "", err
		}
	}
	// A replacement is staged beside the target and renamed over it whole.
	if _, err := hostfile.Commit(hostfile.Set{
		Files: []hostfile.File{{Path: target, Data: data, Overwrite: hostfile.Replace, Was: was}},
		Dir:   outDir,
		Temp:  mod.PackTemp(m.ID),
	}); err != nil {
		return "", err
	}
	return target, nil
}
