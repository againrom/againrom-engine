package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/sim"
	"againrom/pkg/vfs"
)

func missionPageName(name string) bool {
	if slices.Contains(missionPageFiles, name) {
		return true
	}
	if _, ok := objectivePageNumber(name); ok {
		return true
	}
	prefixes := []string{eventPagePrefix}
	for _, table := range tipTables {
		// A tip that is a section of the mission's text has no page file.
		if tip, ok := table.MissionTip(1, 0); ok && tip.Section == "" {
			prefixes = append(prefixes, strings.TrimSuffix(filepath.Base(tip.File), "00.txt"))
		}
	}
	for _, prefix := range prefixes {
		number, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		number, ok = strings.CutSuffix(number, ".txt")
		if !ok {
			return false
		}
		n, err := strconv.ParseUint(number, 10, 31)
		return err == nil && fmt.Sprintf("%s%02d.txt", prefix, n) == name
	}
	return false
}

// objectivePageNumber is the sub-objective a page file name holds, within
// the objective states a World keeps, and whether it holds one.
func objectivePageNumber(name string) (int, bool) {
	var n int
	form := objectiveKeyForm + ".txt"
	if _, err := fmt.Sscanf(name, form, &n); err != nil || n < 0 || n >= sim.ObjectiveSlots || fmt.Sprintf(form, n) != name {
		return 0, false
	}
	return n, true
}

// AssembleModMission copies the installed map of mission and its event and
// tip texts out of the install at root into maps/<lang>/m<N>.alm and the
// pages beside it, maps/<lang>/m<N>.text/<lang>/, of the mod folder out (the
// place rule, mod.MissionPlace), where a data/missions.toml row names
// map = "maps/{lang}/m<N>.alm". The texts are written as UTF-8 (DecodeInstallTextFile). out
// must be a mod folder (it holds mod.toml) outside the install; nothing is written anywhere else. It returns the files written,
// relative to out.
func AssembleModMission(root, lang string, mission int, out string) ([]string, error) {
	if lang == "" || strings.ContainsAny(lang, `/\.:`) {
		return nil, fmt.Errorf("language %q is not a language code", lang)
	}
	address, ok := MissionMap(mission)
	if !ok {
		return nil, fmt.Errorf("mission %d is not a mission number", mission)
	}
	inside, err := pathWithin(root, out)
	if err != nil {
		return nil, err
	}
	if inside {
		return nil, fmt.Errorf("-out %s is inside the install %s; the tool never writes into an install", out, root)
	}
	if st, err := os.Stat(filepath.Join(out, "mod.toml")); err != nil || !hostfile.IsFile(st) {
		return nil, fmt.Errorf("-out %s is not a mod folder: it holds no mod.toml", out)
	}
	a, err := OpenArchives(root)
	if err != nil {
		return nil, err
	}
	m, err := a.Containers.ReadFile(address)
	if err != nil {
		return nil, fmt.Errorf("the install holds no map for mission %d: %w", mission, err)
	}
	// An installed map holds no extended record.
	place := mod.PlaceLanguageMission(lang, mod.MissionStem(address), false)
	files := map[string][]byte{place.Map: m}
	pages, err := installedPages(a.Containers, mission)
	if err != nil {
		return nil, err
	}
	for name, b := range pages {
		files[place.Pages(lang)+"/"+name] = b
	}
	// Each file takes the place of the one the mod folder holds, its folders
	// made and kept; the files written before a failure stay.
	rels := make([]string, 0, len(files))
	rows := make([]hostfile.File, 0, len(files))
	for rel, b := range files {
		path := filepath.Join(out, filepath.FromSlash(rel))
		was, err := hostfile.Look(path)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(path), 0o755)
		}
		if err != nil {
			return nil, err
		}
		rels = append(rels, rel)
		rows = append(rows, hostfile.File{Path: path, Data: b, Perm: 0o644, Overwrite: hostfile.Replace, Was: was})
	}
	done, err := hostfile.Commit(hostfile.Set{Files: rows, Temp: mod.ModSaveTemp})
	if err != nil && done.Done == 0 {
		return nil, err
	} else if err != nil {
		return rels[:done.Done], err
	}
	return rels, nil
}

// installedPages is the text pages of installed mission n a mod mission
// carries, by file name. The mod folder holds UTF-8; a file the install
// decoder cannot give back byte for byte is kept as the install holds it,
// which a mod serves unchanged.
func installedPages(src *vfs.FS, n int) (map[string][]byte, error) {
	pages := map[string][]byte{}
	code := TextCode{Selector: LanguageSelector(src)}
	dir := missionPageDirSource.at(n)
	if !dir.ok {
		return pages, nil
	}
	prefix := dir.path
	for _, e := range src.Entries() {
		name, ok := strings.CutPrefix(namefold.Archive(e.Address), prefix)
		if !ok || !missionPageName(name) {
			continue
		}
		page := installText(src, installedPageSource.named(e.Address), code)
		if err := page.err(); err != nil {
			return nil, err
		}
		pages[name] = page.bytes()
	}
	return pages, nil
}

// pathWithin reports whether path is dir or lies beneath it, after both are
// made absolute and their links resolved as far as they exist.
func pathWithin(dir, path string) (bool, error) {
	resolve := func(p string) (string, error) {
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", err
		}
		if r, err := filepath.EvalSymlinks(abs); err == nil {
			return r, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return abs, nil
	}
	d, err := resolve(dir)
	if err != nil {
		return false, err
	}
	p, err := resolve(path)
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(d, p)
	if err != nil {
		return false, nil
	}
	return rel == "." || !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel), nil
}
