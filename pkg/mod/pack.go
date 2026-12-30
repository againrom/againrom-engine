package mod

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"againrom/pkg/formats/res"
	"againrom/pkg/hostfile"
	"againrom/pkg/namefold"
)

// Pack is the mod folder dir packed into one RES file, and its manifest.
// Table-admitted regular files go in at their paths; dotted names are ignored.
// Two paths equal without
// case (namefold.ModTree: ASCII and CP866 Cyrillic), which a packed mod could not tell
// apart, are refused naming both. A link or another
// non-regular file, a file over MaxInstallFileBytes, or an invalid component
// is refused naming the file. Names the RES cannot hold use a name table.
// The packed tree is read back and its digest must equal the folder's.
func Pack(dir string) (Manifest, []byte, error) { return PackReporting(dir, nil) }

// PackReporting calls skipped for each editor copy the pack walk passes over.
func PackReporting(dir string, skipped func(string)) (Manifest, []byte, error) {
	t, err := OpenTree(dir)
	if err != nil {
		return Manifest{}, nil, err
	}
	if t.Packed() {
		return Manifest{}, nil, refuseWords("packedalready", "%s is a packed mod already; pack takes a mod folder", dir)
	}
	e := Load(dir)
	if e.Err != nil {
		return Manifest{}, nil, refuseIn("editor.mod.wrap.modfolder", fmt.Errorf("mod folder %s: %v", dir, e.Err), e.Err, dir)
	}
	id := e.Manifest.ID
	if _, err := ReadInstallFiles(id, e.Manifest.Density(), dir, CommonFiles); err != nil {
		return Manifest{}, nil, err
	}
	description, err := t.Describe()
	if err != nil {
		return Manifest{}, nil, err
	}
	var entries []res.WriteEntry
	err = t.walkVisible(func(rel string, d fs.DirEntry) error {
		bad := func(word, format string, args ...any) error {
			return refuseSource(Source{Mod: id, File: rel}, word, format, args...)
		}
		switch {
		case d.IsDir():
			entries = append(entries, res.WriteEntry{Path: rel, Dir: true})
			return nil
		case !hostfile.IsFileEntry(d):
			return bad("packlink", "is a link or another non-regular file; a packed mod holds folders and files")
		}
		if !description.Admits(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return bad("packread", "%v", err)
		}
		if info.Size() > MaxInstallFileBytes {
			return bad("packsize", "is larger than %d bytes, more than any mod reader takes", MaxInstallFileBytes)
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return bad("packread", "%v", err)
		}
		if namefold.ModTree(rel) == namefold.ModTree(ManifestName) {
			b = SharedManifest(b)
		}
		entries = append(entries, res.WriteEntry{Path: rel, Data: b})
		return nil
	}, skipped)
	if err != nil {
		return Manifest{}, nil, err
	}
	if err := refuseFoldTwins(id, entries); err != nil {
		return Manifest{}, nil, err
	}
	used := map[string]bool{}
	for _, e := range entries {
		used[namefold.ModTree(e.Path)] = true
	}
	names := packedNames{Version: 1}
	encoded := map[string]string{".": ""}
	serial := 0
	for i := range entries {
		e := &entries[i]
		original := e.Path
		parent, name := path.Dir(original), path.Base(original)
		if err := checkPackedComponent(name); err != nil {
			return Manifest{}, nil, refuseSource(Source{Mod: id, File: original}, "unpackable", "cannot be packed: %v", err)
		}
		short := name
		if _, err := res.EncodeName(name); len(name) > res.MaxNameBytes || err != nil {
			for {
				serial++
				short = fmt.Sprintf("~%014x", serial)
				key := namefold.ModTree(path.Join(parent, short))
				if !used[key] {
					used[key] = true
					break
				}
			}
			names.Entries = append(names.Entries, packedName{Path: path.Join(encoded[parent], short), Name: name})
		}
		e.Path = path.Join(encoded[parent], short)
		encoded[original] = e.Path
	}
	if len(names.Entries) > 0 {
		data, err := json.Marshal(names)
		if err != nil {
			return Manifest{}, nil, err
		}
		if len(data) > MaxInstallFileBytes {
			return Manifest{}, nil, refuseSource(Source{Mod: id, File: packedNamesFile}, "packnames", "name table is larger than %d bytes", MaxInstallFileBytes)
		}
		entries = append(entries, res.WriteEntry{Path: packedNamesFile, Data: data})
	}
	b, err := res.Write(entries)
	var name *res.NameError
	if errors.As(err, &name) {
		return Manifest{}, nil, refuseSource(Source{Mod: id, File: name.Path}, "unpackable", "cannot be packed: %s", name.Reason)
	}
	if err != nil {
		return Manifest{}, nil, refuseIn("editor.mod.wrap.mod", fmt.Errorf("mod %q: %w", id, err), err, id)
	}
	packed, err := openPackedBytes(PackedName(id), b)
	if err != nil {
		return Manifest{}, nil, refuseIn("editor.mod.wrap.packback", fmt.Errorf("mod %q: the packed file does not read back: %w", id, err), err, id)
	}
	want, err := t.Digest()
	if err != nil {
		return Manifest{}, nil, refuseIn("editor.mod.wrap.mod", fmt.Errorf("mod %q: %w", id, err), err, id)
	}
	if got, err := packed.Digest(); err != nil || got != want {
		return Manifest{}, nil, fmt.Errorf("mod %q: the packed file reads back as other files than the folder (%v)", id, err)
	}
	return e.Manifest, b, nil
}

// refuseFoldTwins refuses two entries whose paths are one name under
// namefold.ModTree, naming both.
func refuseFoldTwins(id string, entries []res.WriteEntry) error {
	seen := map[string]string{}
	for _, e := range entries {
		k := namefold.ModTree(e.Path)
		if other, dup := seen[k]; dup {
			return refuseSource(Source{Mod: id, File: e.Path}, "packtwin", "cannot be packed: names the same file as %s; names compare without case", other)
		}
		seen[k] = e.Path
	}
	return nil
}
