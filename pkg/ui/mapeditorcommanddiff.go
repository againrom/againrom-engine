package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// diff_mods reads two mod folders as data through the host's read of a mod
// (ModFolders) and answers their differences: missions and their graph
// links by key, each page of rows through the one encoder of a page's rows
// (modPageRows), the files and the strings by language. It changes nothing.

// ModFolderMission is a mission row of a mod read as data; Successor is -1
// for none and 0 for the install's or for Links, the successors by hero.
type ModFolderMission struct {
	Key, Kind, Map           string
	Number, After, Successor int
	Links                    []ModFolderLink
}

// ModFolderLink is a successor and the sex and class it is for, "" for any.
type ModFolderLink struct {
	Mission    int
	Sex, Class string
}

// ModFolderPage is a page of rows of a mod read as data: its scope, its
// fields as the page reads them with every row shown, and its kinds of row.
type ModFolderPage struct {
	Scope  string
	Fields []InspectionField
	Kinds  []ModRowKind
}

// ModFolderData is a mod folder read as data: the folder its files are in
// ("" for a packed mod), each file's digest by path, the mission rows, the
// strings by language and key, and the pages of rows.
type ModFolderData struct {
	Dir      string
	Files    map[string]string
	Missions []ModFolderMission
	Texts    map[string]map[string]string
	Pages    []ModFolderPage
}

// ModFolders is the optional host seam of diff_mods: a mod folder of the
// computer read as data, its pages read as the open mod's pages read.
type ModFolders interface {
	ModFolder(folder string) (ModFolderData, error)
}

// keyedDiff is what changed between two sets of keyed values: the keys only
// b holds, only a holds, and both hold with other values, each sorted.
type keyedDiff struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
}

func diffKeyed[V any](a, b map[string]V, same func(V, V) bool) keyedDiff {
	d := keyedDiff{Added: []string{}, Removed: []string{}, Changed: []string{}}
	for _, k := range slices.Sorted(maps.Keys(b)) {
		if va, ok := a[k]; !ok {
			d.Added = append(d.Added, k)
		} else if !same(va, b[k]) {
			d.Changed = append(d.Changed, k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(a)) {
		if _, ok := b[k]; !ok {
			d.Removed = append(d.Removed, k)
		}
	}
	return d
}

func (d keyedDiff) empty() bool { return len(d.Added)+len(d.Removed)+len(d.Changed) == 0 }

// pageRowValues is each row of page p by key, its fields' values by key; an
// action field holds no value.
func pageRowValues(p ModFolderPage) map[string]map[string]string {
	_, rows := modPageRows(p.Fields, p.Kinds)
	out := map[string]map[string]string{}
	for _, r := range everyRow(rows) {
		values := map[string]string{}
		for _, f := range r.fields {
			if !f.f.Action {
				values[f.key] = f.value
			}
		}
		out[r.key] = values
	}
	return out
}

// folderLinks are a mod's graph links by its rows: "KEY after N",
// "KEY successor N" and, for a hero, "KEY successor N female mage".
func folderLinks(m []ModFolderMission) map[string]bool {
	out := map[string]bool{}
	for _, r := range m {
		if r.After != 0 {
			out[r.Key+" after "+strconv.Itoa(r.After)] = true
		}
		if r.Successor != 0 {
			out[r.Key+" successor "+strconv.Itoa(r.Successor)] = true
		}
		for _, l := range r.Links {
			out[strings.Join(strings.Fields(r.Key+" successor "+strconv.Itoa(l.Mission)+" "+l.Sex+" "+l.Class), " ")] = true
		}
	}
	return out
}

func (e *MapEditor) readDiffMods(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ A, B string }](raw, editorCommandArgs("diff_mods"))
	if err != nil {
		return nil, err
	}
	host, ok := Seam[ModFolders](e.modEdits())
	if !ok {
		return nil, words.Refuse("editor.refusal.diff_mods_reads_mods")
	}
	var sides [2]ModFolderData
	for i, folder := range []string{a.A, a.B} {
		if sides[i], err = host.ModFolder(folder); err != nil {
			return nil, words.Refuse("editor.refusal.at", folder, e.mcpDisplay(err.Error()))
		}
	}
	equal := func(x, y string) bool { return x == y }
	missions := [2]map[string]ModFolderMission{{}, {}}
	for i, s := range sides {
		for _, m := range s.Missions {
			missions[i][m.Key] = m
		}
	}
	out := map[string]any{
		"missions": diffKeyed(missions[0], missions[1], func(x, y ModFolderMission) bool { return reflect.DeepEqual(x, y) }),
		"links":    diffKeyed(folderLinks(sides[0].Missions), folderLinks(sides[1].Missions), func(x, y bool) bool { return true }),
		"files":    diffKeyed(sides[0].Files, sides[1].Files, equal),
	}
	texts := map[string]keyedDiff{}
	for _, l := range slices.Sorted(maps.Keys(sides[0].Texts)) {
		texts[l] = keyedDiff{}
	}
	for l := range sides[1].Texts {
		texts[l] = keyedDiff{}
	}
	for l := range texts {
		if d := diffKeyed(sides[0].Texts[l], sides[1].Texts[l], equal); !d.empty() {
			texts[l] = d
		} else {
			delete(texts, l)
		}
	}
	out["texts"] = texts
	pages := map[string]any{}
	for _, pb := range sides[1].Pages {
		at := slices.IndexFunc(sides[0].Pages, func(p ModFolderPage) bool { return p.Scope == pb.Scope })
		if at < 0 {
			continue
		}
		ra, rb := pageRowValues(sides[0].Pages[at]), pageRowValues(pb)
		d := diffKeyed(ra, rb, func(x, y map[string]string) bool { return maps.Equal(x, y) })
		if d.empty() {
			continue
		}
		changed := []map[string]any{}
		for _, key := range d.Changed {
			fields := map[string][]string{}
			for f := range ra[key] {
				if rb[key][f] != ra[key][f] {
					fields[f] = []string{e.mcpDisplay(ra[key][f]), e.mcpDisplay(rb[key][f])}
				}
			}
			for f := range rb[key] {
				if _, ok := ra[key][f]; !ok {
					fields[f] = []string{"", e.mcpDisplay(rb[key][f])}
				}
			}
			changed = append(changed, map[string]any{"key": key, "fields": fields})
		}
		pages[ModRowPage{Scope: pb.Scope}.Name()] = map[string]any{"added": d.Added, "removed": d.Removed, "changed": changed}
	}
	out["pages"] = pages
	return out, nil
}
