package mod

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// CloneManifest is m with lists of its own.
func CloneManifest(m Manifest) Manifest {
	for _, k := range ManifestKeys {
		if k.Value == ManifestList {
			k.Set(&m, slices.Clone(k.Get(m).([]string)))
		}
	}
	return m
}

// WriteManifest sets top-level keys, preserving the source outside their values.
// Parsing the result remains the caller's admission boundary.
func WriteManifest(source []byte, values map[string]any) ([]byte, error) {
	encoded := map[string]string{}
	for key, value := range values {
		if !slices.Contains(manifestKeyNames(), key) {
			return nil, Refuse("editor.mod.why.man.notkey", fmt.Errorf("%q is not a mod.toml key", key), key)
		}
		switch v := value.(type) {
		case string:
			q, err := writeString(v)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", key, err), err, key)
			}
			encoded[key] = q
		case []string:
			q, err := writeStringList(v)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", key, err), err, key)
			}
			encoded[key] = q
		case int:
			encoded[key] = strconv.Itoa(v)
		default:
			return nil, Refuse("editor.mod.why.man.valuetype", fmt.Errorf("%s: unsupported manifest value %T", key, value), key, value)
		}
	}
	return writeRowFile(source, encoded, rowFile[map[string]string]{
		parse: func(data []byte) (map[string]string, error) { return manifestValues(data) },
		rows:  manifestValueRows,
		plan: func(source []byte) ([]sourceRow, []sourceRow, error) {
			held, err := manifestValues(source)
			if err != nil {
				return nil, nil, err
			}
			was, err := manifestValueRows(held)
			if err != nil {
				return nil, nil, err
			}
			maps.Copy(held, encoded)
			after, err := manifestValueRows(held)
			return was, after, err
		},
		file: ManifestName,
		write: func(source []byte, _, _ []sourceRow) ([]byte, error) {
			return layManifest(source, maps.Clone(encoded))
		},
	})
}

// SharedManifest is source as a mod.toml is given to others: the whole line
// of the top-level second-game key removed, every other byte kept. A source
// without that key, or one that does not parse, comes back unchanged.
func SharedManifest(source []byte) []byte {
	tables, err := parseTOMLWith(source, tomlOptions{})
	if err != nil {
		return source
	}
	for _, p := range tables[0].pairs {
		if p.key != SecondGameKey {
			continue
		}
		lines := strings.SplitAfter(string(bytes.TrimPrefix(source, utf8BOM)), "\n")
		out := []byte(strings.Join(slices.Concat(lines[:p.line-1], lines[p.last:]), ""))
		if bytes.HasPrefix(source, utf8BOM) {
			out = append(slices.Clone(utf8BOM), out...)
		}
		return out
	}
	return source
}

// manifestValues is the top-level pairs of a mod.toml, each key with its
// value as the file writes it.
func manifestValues(data []byte) (map[string]string, error) {
	tables, err := parseTOMLWith(data, tomlOptions{})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, p := range tables[0].pairs {
		out[p.key] = tomlText(p.val)
	}
	return out, nil
}

// tomlText is v as the writers write it: a string quoted, a list of strings
// as writeStringList does.
func tomlText(v tomlValue) string {
	switch v.kind {
	case tomlString:
		return quoteText(v.str)
	case tomlInt:
		return strconv.FormatInt(v.num, 10)
	case tomlBool:
		return strconv.FormatBool(v.flag)
	}
	parts := make([]string, 0, len(v.list)+len(v.tbl))
	for _, e := range v.list {
		parts = append(parts, tomlText(e))
	}
	for _, p := range v.tbl {
		parts = append(parts, p.key+" = "+tomlText(p.val))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// manifestValueRows is the values of a mod.toml as the row shell sees them:
// one unnamed table of its pairs.
func manifestValueRows(values map[string]string) ([]sourceRow, error) {
	row := sourceRow{identity: "mod.toml"}
	for _, k := range slices.Sorted(maps.Keys(values)) {
		row.pairs = append(row.pairs, missionPair{k, values[k]})
	}
	return []sourceRow{row}, nil
}

// layManifest is source with the encoded values set and the rest kept.
func layManifest(source []byte, encoded map[string]string) ([]byte, error) {
	tables, err := parseTOMLWith(source, tomlOptions{})
	if err != nil {
		return nil, err
	}
	lines := strings.SplitAfter(string(bytes.TrimPrefix(source, utf8BOM)), "\n")
	for _, p := range tables[0].pairs {
		value, change := encoded[p.key]
		if !change {
			continue
		}
		if _, err := rewritePair(lines, p.line-1, 0, value); err != nil {
			return nil, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", p.line, err), err, p.line)
		}
		delete(encoded, p.key)
	}
	split := len(lines)
	if len(tables) > 1 {
		split = tables[1].line - 1
	}
	if len(tables[0].pairs) != 0 {
		split = lastOwnLine(lines, 0, split)
	}
	newline := lineEnd(source)
	var out strings.Builder
	var bom []byte
	if bytes.HasPrefix(source, utf8BOM) {
		bom = utf8BOM
		out.Write(bom)
	}
	out.WriteString(strings.Join(lines[:split], ""))
	for _, key := range manifestKeyNames() {
		if value, ok := encoded[key]; ok {
			if out.Len() > len(bom) && !strings.HasSuffix(out.String(), "\n") {
				out.WriteString(newline)
			}
			out.WriteString(key + " = " + value + newline)
		}
	}
	out.WriteString(strings.Join(lines[split:], ""))
	return []byte(out.String()), nil
}
