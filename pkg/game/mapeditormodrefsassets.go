package game

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
)

// Compare the old rows with the whole project after the page writer runs.
type assetCleanup struct {
	enabled bool
	prefix  string
	before  map[string][]byte
	extra   []string
}

func (k kindFiles) cleanAfter(folder string) {
	c := k.cleanup
	c.enabled = true
	c.before = map[string][]byte{}
	if folder != "" {
		c.prefix = mod.AssetsFolder + "/" + folder + "/"
	}
}

func (f *referenceFile) rowFiles(kind mod.DataKind) ([]mod.RowReference, error) {
	if f.err != nil {
		return nil, f.err
	}
	if !f.rowsRead {
		f.rows, f.rowErr = kind.RowReferences(f.data)
		f.rowsRead = true
	}
	return f.rows, f.rowErr
}

func (f *referenceFile) townArt() ([]mod.TownArtFile, error) {
	if f.err != nil {
		return nil, f.err
	}
	if !f.artRead {
		d, err := town.Parse(f.data)
		if err == nil {
			f.art, err = mod.TownArtFiles(d)
		}
		f.artErr, f.artRead = err, true
	}
	return f.art, f.artErr
}

func (r *modRefs) assetUsers(c *assetCleanup, candidates map[string]string) (map[string][]string, error) {
	d := r.w.Project
	out := map[string][]string{}
	add := func(rel, where string) {
		key := namefold.ModTree(rel)
		out[key] = append(out[key], where)
	}
	for _, kind := range mod.DataKinds() {
		if !kind.CanNameAny(candidates) {
			continue
		}
		for _, rel := range kind.Files {
			var f *referenceFile
			switch rel {
			case mod.MissionsFile:
				// Map and text folder references cannot own a row asset.
				continue
			case mod.TownsFile:
				b, _, err := d.townsDraft()
				if err != nil {
					return nil, unreadRef(rel, err)
				}
				if b == nil {
					continue
				}
				f = r.read(rel, b, true)
			default:
				if _, written := c.before[rel]; written {
					if b, _ := r.view.Draft(rel); b == nil {
						continue
					}
				}
				i := slices.IndexFunc(r.view.names, func(p string) bool { return namesFile(p, rel) })
				if i < 0 {
					continue
				}
				f = r.file(r.view.names[i])
			}
			rows, err := f.rowFiles(kind)
			if err != nil {
				return nil, unreadRef(rel, err)
			}
			for _, row := range rows {
				where := fmt.Sprintf("%s:%d / %s", rel, row.Line, row.Field)
				add(row.Path, where)
				for _, b := range row.Ref.BesideNames(row.Path) {
					if row.Ref.Kind == mod.BodySheetPicture.Kind && namesFile(b.Path, c.extra...) {
						continue
					}
					add(b.Path, where)
				}
				if row.TownDescription() {
					file := r.file(row.Path)
					art, err := file.townArt()
					if err != nil {
						return nil, unreadRef(row.Path, err)
					}
					for _, pic := range art {
						add(pic.Path, row.Path+" / "+pic.Key)
					}
				}
			}
		}
	}
	return out, nil
}

func (k kindFiles) cleanAssets() error {
	c := k.cleanup
	refs := k.s.references(k.w).forChange()
	candidates := map[string]string{}
	take := func(rel string) {
		key := namefold.ModTree(rel)
		if strings.HasPrefix(key, c.prefix) && mod.HeldDraft(rel) && !mod.KeptByKey(rel) {
			if b, _ := refs.view.Draft(rel); b != nil {
				candidates[key] = rel
			}
		}
	}
	for _, rel := range c.extra {
		take(rel)
	}
	for _, kind := range mod.DataKinds() {
		if !kind.NamesFiles() {
			continue
		}
		for _, rel := range kind.Files {
			src := c.before[rel]
			if len(src) == 0 {
				continue
			}
			prior := referenceFile{rel: rel, data: src}
			rows, err := prior.rowFiles(kind)
			if err != nil {
				return unreadRef(rel, err)
			}
			if next, _ := refs.view.Draft(rel); next != nil {
				after, err := refs.file(rel).rowFiles(kind)
				if err != nil {
					return unreadRef(rel, err)
				}
				kept := map[string]bool{}
				for _, row := range after {
					kept[namefold.ModTree(row.Path)] = true
				}
				rows = slices.DeleteFunc(rows, func(row mod.RowReference) bool { return kept[namefold.ModTree(row.Path)] })
			}
			for _, row := range rows {
				take(row.Path)
				for _, b := range row.Ref.Beside(row.Path, func(p string) bool { data, _ := refs.view.Draft(p); return data != nil }) {
					take(b.Path)
				}
			}
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	users, err := refs.assetUsers(c, candidates)
	if err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(candidates)) {
		if len(users[key]) == 0 {
			if err := k.drop(candidates[key]); err != nil {
				return err
			}
		}
	}
	return nil
}
