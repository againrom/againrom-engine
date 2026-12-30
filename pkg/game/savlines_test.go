package game

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
)

// saveLines is a save as "name = value" lines. A record goes by number and
// class, a raw block by name, offset and each byte that is not zero, a JSON block
// (with its leaf frame or without) by its keys; a zero is not listed. The engine document a second-game file
// carries follows its own.
func saveLines(t testing.TB, raw []byte) []string {
	t.Helper()
	var out []string
	seen := map[string]bool{}
	add := func(key string, value any) {
		for seen[key] {
			key += "'"
		}
		seen[key] = true
		out = append(out, fmt.Sprintf("%s = %v", key, value))
	}
	var walk func(string, reflect.Value)
	walk = func(at string, v reflect.Value) {
		if v.IsZero() {
			return
		}
		switch v.Kind() {
		case reflect.Pointer:
			walk(at, v.Elem())
		case reflect.String:
			if n, ok := v.Interface().(json.Number); !ok {
				add(at, fmt.Sprintf("%q", v.String()))
			} else if n != "0" {
				add(at, n)
			}
		case reflect.Interface:
			walk(at, v.Elem())
		case reflect.Map:
			keys := v.MapKeys()
			slices.SortFunc(keys, func(a, b reflect.Value) int { return strings.Compare(a.String(), b.String()) })
			for _, k := range keys {
				walk(at+"."+k.String(), v.MapIndex(k))
			}
		case reflect.Slice, reflect.Array:
			b, _ := v.Interface().([]byte)
			if len(b) > 8 && b[8] == '{' { // version, length, JSON, padding
				b = b[8:min(len(b), 8+int(binary.LittleEndian.Uint32(b[4:])))]
			}
			if len(b) != 0 && b[0] == '{' && json.Valid(b) {
				var tree any
				decoder := json.NewDecoder(bytes.NewReader(b))
				decoder.UseNumber()
				if err := decoder.Decode(&tree); err != nil {
					t.Fatal(err)
				}
				walk(at, reflect.ValueOf(tree))
				return
			}
			if v.Kind() == reflect.Slice {
				add(at+" len", v.Len())
			}
			for i := range v.Len() {
				walk(fmt.Sprintf("%s[%#x]", at, i), v.Index(i))
			}
		case reflect.Struct:
			if r, ok := v.Interface().(sav.DocumentRecordData); ok {
				add(at+" class", r.Class)
				for _, f := range r.Values {
					add(at+" "+f.Name, f.Value)
				}
				for _, f := range r.Texts {
					add(at+" "+f.Name, fmt.Sprintf("%q", f.Value))
				}
				for _, f := range r.Raw {
					walk(at+" "+f.Name, reflect.ValueOf(f.Bytes))
				}
				for _, f := range r.Counts {
					add(at+" "+f.Name+" count", f.Count)
				}
				for _, f := range r.RefSlots {
					add(at+" "+f.Name+" refs", f.Objects)
				}
				for _, f := range r.Inline {
					walk(at+" "+f.Name, reflect.ValueOf(f.Record))
				}
				walk(at+" group", reflect.ValueOf(r.Groups))
				return
			}
			// A state leaf or directory goes by its path, not by its place.
			if p := v.FieldByName("Path"); p.IsValid() && p.Kind() == reflect.String {
				at = at[:strings.LastIndexByte(at, '[')] + " " + p.String()
				add(at, "present")
				// The engine document is listed by itself, field by field.
				if strings.HasSuffix(p.String(), "/AgainromForm") {
					return
				}
			}
			if v.Type() == reflect.TypeFor[sav.BlockRecord]() {
				add(at, fmt.Sprintf("%+v", v.Interface()))
				return
			}
			for i := range v.NumField() {
				if f := v.Type().Field(i); f.IsExported() && f.Name != "Path" {
					walk(strings.TrimPrefix(at+"."+f.Name, "."), v.Field(i))
				}
			}
		default:
			add(at, v.Interface())
		}
	}
	document := func(prefix string, raw []byte) {
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		objects := doc.Objects
		doc.Objects = nil
		if prefix != "" {
			add(prefix+"document", "engine leaf")
		}
		v := reflect.ValueOf(doc)
		for i := range v.NumField() {
			walk(prefix+v.Type().Field(i).Name, v.Field(i))
		}
		for i := range objects {
			walk(fmt.Sprintf("%s#%d %s", prefix, i+1, objects[i].Class), reflect.ValueOf(objects[i]))
		}
	}
	document("", raw)
	if engine, err := sav.EngineDocument(raw); err != nil {
		t.Fatal(err)
	} else if !slices.Equal(engine, raw) {
		document("engine ", engine)
	}
	return out
}

// saveDiff is "name: old > new" for each line that differs; "-" is no line.
func saveDiff(old, new []string) []string {
	values := func(lines []string) map[string]string {
		m := map[string]string{}
		for _, l := range lines {
			k, v, _ := strings.Cut(l, " = ")
			m[k] = v
		}
		return m
	}
	a, b := values(old), values(new)
	var out []string
	for _, l := range append(slices.Clone(old), new...) {
		k, _, _ := strings.Cut(l, " = ")
		was, had := a[k]
		now, has := b[k]
		if was == now && had == has {
			continue
		}
		if !had {
			was = "-"
		}
		if !has {
			now = "-"
		}
		out = append(out, fmt.Sprintf("%s: %s > %s", k, was, now))
		delete(a, k)
		delete(b, k)
	}
	return out
}

// saveDiffText counts diff by kind of field, each with its first line: a kind
// is the name without the places in its lists.
func saveDiffText(diff []string) string {
	count, lines := map[string]int{}, []string{}
	kind := func(line string) string {
		name, _, _ := strings.Cut(line, ": ")
		return savePlaces.ReplaceAllString(name, "$1")
	}
	for _, line := range diff {
		count[kind(line)]++
	}
	for _, line := range diff {
		if n := count[kind(line)]; n != 0 {
			lines = append(lines, fmt.Sprintf("%d of %s", n, line))
			count[kind(line)] = 0
		}
	}
	return fmt.Sprintf("%d fields of %d kinds differ\n%s", len(diff), len(lines), strings.Join(lines, "\n"))
}

var savePlaces = regexp.MustCompile(`(\[|#)(0x)?[0-9a-f]+`)

// The one place that pins what a save holds: one listing for each kind.
// AGAINROM_WRITE_SAVE_LISTINGS=1 rewrites them after a change made on purpose.
func TestSaveListings(t *testing.T) {
	export := func(f *FrontEnd, s Snapshot, label string) []byte {
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	town := currentTrainingCity(t)
	town.Campaign = resolved(saveCampaign(), nil)
	town.Town, town.Offered = saveTown(t), 20
	mission, _ := itemMutationOpen(t, 1, false)
	// A file with all that the original writes and an install with its table
	// of cell costs: without them the World has no cell planes.
	install := secondMissionContent{terrain: true}
	file := secondMissionStatedFile(t, secondMissionRealHero())
	loaded, _, dir := secondMissionLoadFileOf(t, install, file)
	saved, secondFirst := worldCarrierSave(t, loaded, dir)
	cold, _ := secondMissionLoadOf(t, install, dir, saved)
	_, resave := worldCarrierSave(t, cold, t.TempDir())
	if diff := saveDiff(saveLines(t, secondFirst), saveLines(t, resave)); len(diff) != 0 {
		t.Errorf("rom2 mission LOAD and SAVE: %s", saveDiffText(diff))
	}
	for name, raw := range map[string][]byte{
		"rom1_town":    exportTown(t, town),
		"rom1_mission": export(mission, snapshotCurrentObjects(t, mission), "listing"),
		"rom2_town":    secondTownSave(t),
		"rom2_mission": secondFirst,
	} {
		got := saveLines(t, raw)
		path := filepath.Join("testdata", "save_listing_"+name+".txt")
		if os.Getenv("AGAINROM_WRITE_SAVE_LISTINGS") == "1" {
			if err := os.WriteFile(path, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if diff := saveDiff(strings.Split(strings.TrimSuffix(string(want), "\n"), "\n"), got); len(diff) != 0 {
			t.Errorf("%s: %s", name, saveDiffText(diff))
		}
	}
}
