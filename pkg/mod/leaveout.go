package mod

import (
	"slices"
	"strings"
)

// LeaveOut is the row file src with the table that holds line made a
// comment, or with the pair at line alone when alone names its key. Every
// line keeps its number, so a refusal of what is left names the lines of
// src. left is the text left out; ok is false when no table holds line.
func LeaveOut(src []byte, line int, alone ...string) (out []byte, left string, ok bool) {
	tables, err := parseTOMLWith(src, tomlOptions{arrays: true, decimals: true})
	if err != nil {
		return nil, "", false
	}
	at := -1
	for i, t := range tables {
		if t.name != "" && t.line <= line {
			at = i
		}
	}
	lines := strings.SplitAfter(string(src), "\n")
	if at < 0 || line > len(lines) {
		return nil, "", false
	}
	first, last := tables[at].line, len(lines)
	if at+1 < len(tables) {
		last = tables[at+1].line - 1
	}
	for _, p := range tables[at].pairs {
		if p.line <= line && line <= p.last && slices.Contains(alone, p.key) {
			first, last = p.line, p.last
		}
	}
	for i := first - 1; i < last; i++ {
		if s := strings.TrimSpace(lines[i]); s != "" && s[0] != '#' {
			left += lines[i]
			lines[i] = "#" + lines[i]
		}
	}
	return []byte(strings.Join(lines, "")), left, true
}

// AsRow is m as a row of the missions file under key. A mission its map file
// declares becomes the row that declares the same.
func (m Mission) AsRow(key string) Mission {
	m = CloneMission(m)
	m.byName = false
	m.File, m.Key, m.Line = MissionsFile, key, 0
	return m
}
