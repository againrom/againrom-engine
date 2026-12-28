package mod

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// The settings file is read by a TOML subset that adds to the manifest's:
//
//   - "[name]" tables, whose names are plain keys;
//   - values that are a string, a decimal integer, true or false, a one-line
//     array of values, or a one-line inline table "{ key = value, ... }".
//
// Dotted keys, multi-line values, dates and exponents are errors, and so is a
// number with a fraction outside a file whose rows hold some.

type tomlKind int

const (
	tomlString tomlKind = iota
	tomlInt
	tomlBool
	tomlArray
	tomlInline
	tomlDecimal
)

type tomlValue struct {
	kind tomlKind
	str  string
	num  int64
	dec  float64
	flag bool
	list []tomlValue
	tbl  []tomlPair
}

type tomlPair struct {
	key  string
	val  tomlValue
	line int
	// last is the line the pair's value ends on; it is line unless an array
	// runs over lines.
	last int
}

type tomlTable struct {
	name  string
	line  int
	pairs []tomlPair
	// array marks a "[[name]]" table; every occurrence is its own table.
	array bool
}

// tomlOptions widens the subset for the data files.
type tomlOptions struct {
	// arrays admits "[[name]]" tables, repeated under one name.
	arrays bool
	// quotedKeys admits keys written as a basic or literal string, which may
	// hold any character, in place of a plain key.
	quotedKeys bool
	// decimals admits numbers with a fraction, as 0.5.
	decimals bool
}

func (k tomlKind) String() string {
	return [...]string{"a string", "an integer", "a boolean", "an array", "an inline table", "a decimal number"}[k]
}

// parseTOML reads the subset. Top-level pairs come first as the table with the
// empty name; every other table follows in file order.
func parseTOML(data []byte) ([]tomlTable, error) {
	return parseTOMLWith(data, tomlOptions{})
}

// maxDataFile bounds a data or text file of a mod.
const maxDataFile = 1 << 20

// parseTOMLWith reads the subset with the options o adds.
func parseTOMLWith(data []byte, o tomlOptions) ([]tomlTable, error) {
	limit := maxManifest
	if o.arrays || o.quotedKeys {
		limit = maxDataFile
	}
	if len(data) > limit {
		return nil, refuseWords("tomlsize", "file is larger than %d bytes", limit)
	}
	tables := []tomlTable{{}}
	seenTable, seenArray := map[string]bool{}, map[string]bool{}
	lines := strings.Split(string(bytes.TrimPrefix(data, utf8BOM)), "\n")
	for n := 0; n < len(lines); n++ {
		t := strings.TrimSpace(lines[n])
		if t == "" || t[0] == '#' {
			continue
		}
		if t[0] == '[' {
			if strings.HasPrefix(t, "[[") {
				if !o.arrays {
					return nil, refuseWords("tomlarrays", "line %d: arrays of tables are not supported", n+1)
				}
				end := strings.Index(t, "]]")
				if end < 0 {
					return nil, Refuse("editor.mod.why.tomlheader", fmt.Errorf("line %d: unterminated table header", n+1), n+1)
				}
				name := strings.TrimSpace(t[2:end])
				if !validKey(name) {
					return nil, Refuse("editor.mod.why.tomltable", fmt.Errorf("line %d: %q is not a plain table name", n+1, name), n+1, name)
				}
				if err := onlyComment(t[end+2:]); err != nil {
					return nil, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", n+1, err), err, n+1)
				}
				if seenTable[name] && !seenArray[name] {
					return nil, refuseWords("tomltabarray", "line %d: %s is a table and an array of tables", n+1, name)
				}
				seenTable[name], seenArray[name] = true, true
				tables = append(tables, tomlTable{name: name, line: n + 1, array: true})
				continue
			}
			end := strings.IndexByte(t, ']')
			if end < 0 {
				return nil, Refuse("editor.mod.why.tomlheader", fmt.Errorf("line %d: unterminated table header", n+1), n+1)
			}
			name := strings.TrimSpace(t[1:end])
			if !validKey(name) {
				return nil, Refuse("editor.mod.why.tomltable", fmt.Errorf("line %d: %q is not a plain table name", n+1, name), n+1, name)
			}
			if err := onlyComment(t[end+1:]); err != nil {
				return nil, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", n+1, err), err, n+1)
			}
			if seenTable[name] {
				return nil, refuseWords("tomltabtwice", "line %d: table %s is given twice", n+1, name)
			}
			seenTable[name] = true
			tables = append(tables, tomlTable{name: name, line: n + 1})
			continue
		}
		var key, after string
		if o.quotedKeys && (t[0] == '"' || t[0] == '\'') {
			k, rest, err := readString(t)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", n+1, err), err, n+1)
			}
			rest = strings.TrimSpace(rest)
			if !strings.HasPrefix(rest, "=") {
				return nil, Refuse("editor.mod.why.tomlpair", fmt.Errorf("line %d: expected key = value", n+1), n+1)
			}
			if err := CheckTextKey(k); err != nil {
				return nil, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", n+1, err), err, n+1)
			}
			key, after = k, rest[1:]
		} else {
			eq := strings.IndexByte(t, '=')
			if eq <= 0 {
				return nil, Refuse("editor.mod.why.tomlpair", fmt.Errorf("line %d: expected key = value", n+1), n+1)
			}
			key = strings.TrimSpace(t[:eq])
			if !validKey(key) {
				return nil, Refuse("editor.mod.why.tomlkey", fmt.Errorf("line %d: %q is not a plain key", n+1, key), n+1, key)
			}
			after = t[eq+1:]
		}
		first := n
		// An array left open runs on over the lines after it, each read
		// without its comment, until its brackets close.
		if strings.HasPrefix(strings.TrimSpace(after), "[") {
			code, last, _, closed := continueList(after, lines, n)
			if !closed {
				return nil, refuseWords("tomlarrayopen", "line %d: %s: the array is not closed", first+1, key)
			}
			if last > n {
				after, n = code, last
			}
		}
		val, rest, err := parseTOMLValue(strings.TrimSpace(after), o.decimals)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.linekey", fmt.Errorf("line %d: %s: %w", first+1, key, err), err, first+1, key)
		}
		if err := onlyComment(rest); err != nil {
			return nil, refuseIn("editor.mod.wrap.linekey", fmt.Errorf("line %d: %s: %w", first+1, key, err), err, first+1, key)
		}
		cur := &tables[len(tables)-1]
		for _, p := range cur.pairs {
			if p.key == key {
				return nil, refuseWords("tomlkeytwice", "line %d: %s is given twice", first+1, key)
			}
		}
		cur.pairs = append(cur.pairs, tomlPair{key: key, val: val, line: first + 1, last: n + 1})
	}
	return tables, nil
}

// parseTOMLValue reads the value v begins with; decimals admits a fraction.
func parseTOMLValue(v string, decimals bool) (tomlValue, string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return tomlValue{}, "", Refuse("editor.mod.why.value.novalue", errors.New("no value"))
	}
	switch c := v[0]; {
	case c == '"' || c == '\'':
		s, rest, err := readString(v)
		return tomlValue{kind: tomlString, str: s}, rest, err
	case c == '[':
		rest := strings.TrimSpace(v[1:])
		var list []tomlValue
		for {
			if strings.HasPrefix(rest, "]") {
				return tomlValue{kind: tomlArray, list: list}, rest[1:], nil
			}
			item, after, err := parseTOMLValue(rest, decimals)
			if err != nil {
				return tomlValue{}, "", err
			}
			list = append(list, item)
			rest = strings.TrimSpace(after)
			if strings.HasPrefix(rest, ",") {
				rest = strings.TrimSpace(rest[1:])
			} else if !strings.HasPrefix(rest, "]") {
				return tomlValue{}, "", Refuse("editor.mod.why.tomlsep", errors.New("expected ',' or ']' in the array"))
			}
		}
	case c == '{':
		rest := strings.TrimSpace(v[1:])
		var pairs []tomlPair
		for {
			if strings.HasPrefix(rest, "}") {
				return tomlValue{kind: tomlInline, tbl: pairs}, rest[1:], nil
			}
			eq := strings.IndexByte(rest, '=')
			if eq <= 0 {
				return tomlValue{}, "", Refuse("editor.mod.why.tomlinpair", errors.New("expected key = value in the inline table"))
			}
			key := strings.TrimSpace(rest[:eq])
			if !validKey(key) {
				return tomlValue{}, "", refuseWords("tomlinkey", "%q is not a plain key", key)
			}
			for _, p := range pairs {
				if p.key == key {
					return tomlValue{}, "", refuseWords("tomlinlinetwice", "%s is given twice in the inline table", key)
				}
			}
			item, after, err := parseTOMLValue(rest[eq+1:], decimals)
			if err != nil {
				return tomlValue{}, "", err
			}
			pairs = append(pairs, tomlPair{key: key, val: item})
			rest = strings.TrimSpace(after)
			if strings.HasPrefix(rest, ",") {
				rest = strings.TrimSpace(rest[1:])
			} else if !strings.HasPrefix(rest, "}") {
				return tomlValue{}, "", Refuse("editor.mod.why.tomlinsep", errors.New("expected ',' or '}' in the inline table"))
			}
		}
	case strings.HasPrefix(v, "true") && wordEnd(v, 4):
		return tomlValue{kind: tomlBool, flag: true}, v[4:], nil
	case strings.HasPrefix(v, "false") && wordEnd(v, 5):
		return tomlValue{kind: tomlBool, flag: false}, v[5:], nil
	case c == '-' || c == '+' || c >= '0' && c <= '9':
		end := 1
		for end < len(v) && v[end] >= '0' && v[end] <= '9' {
			end++
		}
		whole := end
		if decimals && end+1 < len(v) && v[end] == '.' && v[end+1] >= '0' && v[end+1] <= '9' {
			for end++; end < len(v) && v[end] >= '0' && v[end] <= '9'; {
				end++
			}
		}
		if end < len(v) && (v[end] == '.' || v[end] == 'e' || v[end] == 'E' || v[end] == '_' || v[end] == ':' || v[end] == '-') {
			if decimals {
				return tomlValue{}, "", refuseWords("tomlvalue", "cannot read the value %q", v)
			}
			return tomlValue{}, "", Refuse("editor.mod.why.tomldecimal", errors.New("only decimal integers are supported"))
		}
		if end > whole {
			f, err := strconv.ParseFloat(v[:end], 64)
			if err != nil {
				return tomlValue{}, "", refuseWords("tomlvalue", "cannot read the value %q", v)
			}
			return tomlValue{kind: tomlDecimal, dec: f}, v[end:], nil
		}
		n, err := strconv.ParseInt(v[:end], 10, 64)
		if err != nil {
			return tomlValue{}, "", Refuse("editor.mod.why.value.notint", fmt.Errorf("%q is not an integer", v[:end]), v[:end])
		}
		return tomlValue{kind: tomlInt, num: n}, v[end:], nil
	}
	return tomlValue{}, "", refuseWords("tomlvalue", "cannot read the value %q", v)
}

// wordEnd reports whether v[i:] starts a new token rather than continuing a word.
func wordEnd(v string, i int) bool {
	if i >= len(v) {
		return true
	}
	c := v[i]
	return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-')
}

// sameTOMLValue reports whether a and b read as one value; a lone string is
// the list of it, as the manifest reads a list key.
func sameTOMLValue(a, b tomlValue) bool {
	one := func(v tomlValue) tomlValue {
		if v.kind == tomlString {
			return tomlValue{kind: tomlArray, list: []tomlValue{v}}
		}
		return v
	}
	return reflect.DeepEqual(one(a), one(b))
}

// rewritePair is the one pair writer of the manifest and the data files: the
// pair whose "=" is first at or after byte from of lines[n] takes value, and
// its value's lines after the first are emptied; last is the line the pair
// ended on. The value's own text is read strictly, a fraction admitted: which
// file may hold one its reader has judged; an old value equal to value
// leaves every line as it was, a comment after the value stays, and so does
// the text before the value.
func rewritePair(lines []string, n, from int, value string) (last int, err error) {
	line := lines[n]
	eq := strings.IndexByte(line[from:], '=')
	if eq < 0 {
		return n, Refuse("editor.mod.why.tomlassign", errors.New("missing assignment"))
	}
	start := from + eq + 1
	for start < len(line) && (line[start] == ' ' || line[start] == '\t') {
		start++
	}
	key := strings.TrimSpace(strings.TrimPrefix(line[:from+eq], string(utf8BOM)))
	code, last, tail, closed := continueList(line[start:], lines, n)
	if !closed {
		return n, refuseWords("tomlarrclosed", "%s: the array is not closed", key)
	}
	old, rest, err := parseTOMLValue(code, true)
	if err == nil {
		err = onlyComment(rest)
	}
	if err != nil {
		return n, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", key, err), err, key)
	}
	next, _, err := parseTOMLValue(value, true)
	if err != nil {
		return n, refuseIn("editor.mod.wrap.newvalue", fmt.Errorf("%s: new value: %w", key, err), err, key)
	}
	if last == n {
		tail = line[start+len(code):]
	}
	span := strings.Join(lines[n+1:last+1], "")
	if sameTOMLValue(old, next) {
		lines[n] = line + span
	} else {
		lines[n] = line[:start] + value + tail
	}
	for k := n + 1; k <= last; k++ {
		lines[k] = ""
	}
	return last, nil
}

// rewriteTokens rewrites values in place in the pair at lines[n], keeping
// every other byte: a raw value of the same shape has its integer tokens
// replaced by the matching integers of value (zeroDefault allows an absent
// zero-valued key); with listIndex at least 0, the string element listIndex
// of a list takes listValue, a quoted string. done is false when a raw value
// has another shape, leaving lines unchanged.
func rewriteTokens(lines []string, n int, value string, zeroDefault bool, listIndex int, listValue string) (done bool, err error) {
	line := lines[n]
	eq := strings.IndexByte(line, '=')
	if eq < 0 {
		return false, Refuse("editor.mod.why.tomlassign", errors.New("missing assignment"))
	}
	start := eq + 1
	for start < len(line) && (line[start] == ' ' || line[start] == '\t') {
		start++
	}
	key := strings.TrimSpace(strings.TrimPrefix(line[:eq], string(utf8BOM)))
	code, last, _, closed := continueList(line[start:], lines, n)
	if !closed {
		return false, refuseWords("tomlarrclosed", "%s: the array is not closed", key)
	}
	old, rest, err := parseTOMLValue(code, true)
	if err == nil {
		err = onlyComment(rest)
	}
	if err != nil {
		return false, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", key, err), err, key)
	}
	type intChange struct{ old, next int64 }
	var nums []intChange
	changed := false
	stringChanges := map[int]string{}
	if listIndex >= 0 {
		next, _, err := parseTOMLValue(listValue, true)
		if err != nil {
			return false, refuseIn("editor.mod.wrap.newvalue", fmt.Errorf("%s: new value: %w", key, err), err, key)
		}
		if next.kind != tomlString {
			return false, refuseIn("editor.mod.wrap.newvalue", fmt.Errorf("%s: new value is not a string", key), nil, key)
		}
		if old.kind != tomlArray || listIndex >= len(old.list) || old.list[listIndex].kind != tomlString {
			return false, refuseWords("tomlitem", "the list has no string element %d", listIndex+1)
		}
		ordinal := 0
		for _, el := range old.list[:listIndex] {
			ordinal += stringTokens(el)
		}
		stringChanges[ordinal] = listValue
		changed = true
	} else {
		next, _, err := parseTOMLValue(value, true)
		if err != nil {
			return false, refuseIn("editor.mod.wrap.newvalue", fmt.Errorf("%s: new value: %w", key, err), err, key)
		}
		var match func(a, b tomlValue) bool
		match = func(a, b tomlValue) bool {
			if a.kind != b.kind {
				return false
			}
			switch a.kind {
			case tomlInt:
				nums = append(nums, intChange{a.num, b.num})
				changed = changed || a.num != b.num
				return true
			case tomlString:
				return a.str == b.str
			case tomlBool:
				return a.flag == b.flag
			case tomlDecimal:
				return a.dec == b.dec
			case tomlArray:
				if len(a.list) != len(b.list) {
					return false
				}
				for i := range a.list {
					if !match(a.list[i], b.list[i]) {
						return false
					}
				}
				return true
			case tomlInline:
				byKey := make(map[string]tomlValue, len(b.tbl))
				for _, p := range b.tbl {
					byKey[p.key] = p.val
				}
				seen := make(map[string]bool, len(a.tbl))
				for _, p := range a.tbl {
					bv, ok := byKey[p.key]
					if !ok || !match(p.val, bv) {
						return false
					}
					seen[p.key] = true
				}
				for _, p := range b.tbl {
					if !seen[p.key] && !(zeroDefault && p.val.kind == tomlInt && p.val.num == 0) {
						return false
					}
				}
				return true
			}
			return false
		}
		if !match(old, next) {
			return false, nil
		}
		if !changed {
			return true, nil
		}
	}
	edited := append([]string(nil), lines[n:last+1]...)
	depth, idx, strIdx, strUsed := 0, 0, 0, 0
	for k := n; k <= last; k++ {
		offset := 0
		if k == n {
			offset = start
		}
		seg, nextDepth, _ := scanLine(lines[k][offset:], depth)
		depth = nextDepth
		var b strings.Builder
		copied := 0
		for i := 0; i < len(seg); {
			c := seg[i]
			switch {
			case c == '"' || c == '\'':
				_, rest, err := readString(seg[i:])
				if err != nil {
					return false, err
				}
				end := i + len(seg[i:]) - len(rest)
				if rep, ok := stringChanges[strIdx]; ok {
					b.WriteString(lines[k][copied : offset+i])
					b.WriteString(rep)
					copied = offset + end
					strUsed++
				}
				strIdx++
				i = end
			case c == '+' || c == '-' || c >= '0' && c <= '9':
				end := i + 1
				for end < len(seg) && seg[end] >= '0' && seg[end] <= '9' {
					end++
				}
				if (c == '+' || c == '-') && end == i+1 {
					for end < len(seg) && !wordEnd(seg, end) {
						end++
					}
					i = end
					continue
				}
				if end+1 < len(seg) && seg[end] == '.' && seg[end+1] >= '0' && seg[end+1] <= '9' {
					for end++; end < len(seg) && seg[end] >= '0' && seg[end] <= '9'; {
						end++
					}
					i = end
					continue
				}
				if !wordEnd(seg, end) {
					for end < len(seg) && !wordEnd(seg, end) {
						end++
					}
					i = end
					continue
				}
				after := end
				for after < len(seg) && (seg[after] == ' ' || seg[after] == '\t') {
					after++
				}
				if after < len(seg) && seg[after] == '=' {
					i = end
					continue
				}
				if idx >= len(nums) {
					return false, nil
				}
				if nums[idx].old != nums[idx].next {
					b.WriteString(lines[k][copied : offset+i])
					b.WriteString(strconv.FormatInt(nums[idx].next, 10))
					copied = offset + end
				}
				idx++
				i = end
			case !wordEnd(seg, i):
				for i < len(seg) && !wordEnd(seg, i) {
					i++
				}
			default:
				i++
			}
		}
		if copied > 0 {
			b.WriteString(lines[k][copied:])
			edited[k-n] = b.String()
		}
	}
	if idx != len(nums) {
		return false, nil
	}
	if strUsed != len(stringChanges) {
		return false, refuseWords("tomlitem", "the list element was not found")
	}
	copy(lines[n:last+1], edited)
	return true, nil
}

// stringTokens counts the string tokens in v in reading order.
func stringTokens(v tomlValue) int {
	switch v.kind {
	case tomlString:
		return 1
	case tomlArray:
		n := 0
		for _, e := range v.list {
			n += stringTokens(e)
		}
		return n
	case tomlInline:
		n := 0
		for _, p := range v.tbl {
			n += stringTokens(p.val)
		}
		return n
	}
	return 0
}

// lastOwnLine is the index right after the last line in lines[from:end] that
// is neither blank nor a comment.
func lastOwnLine(lines []string, from, end int) int {
	for end > from {
		s := strings.TrimSpace(lines[end-1])
		if s != "" && !strings.HasPrefix(s, "#") {
			break
		}
		end--
	}
	return end
}

func lineEnd(source []byte) string {
	if bytes.Contains(source, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}
