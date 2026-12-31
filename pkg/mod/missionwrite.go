package mod

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type missionPair struct{ key, value string }

// linkValue is the row's AutoGetMission value as a file states it: the
// number, or the list with one { mission, class, sex } table a variant;
// str quotes a word.
func (m Mission) linkValue(str func(key, value string) string) string {
	if len(m.Links) == 0 {
		if m.AutoGetMission == nil {
			return ""
		}
		return strconv.Itoa(*m.AutoGetMission)
	}
	variants := make([]string, len(m.Links))
	for i, l := range m.Links {
		fields := []string{"mission = " + strconv.Itoa(l.Mission)}
		for _, w := range []missionPair{{"class", l.Class}, {"sex", l.Sex}} {
			if w.value != "" {
				fields = append(fields, w.key+" = "+str(w.key, w.value))
			}
		}
		variants[i] = "{ " + strings.Join(fields, ", ") + " }"
	}
	return "[" + strings.Join(variants, ", ") + "]"
}

func missionPairs(m Mission) ([]missionPair, error) {
	var firstErr error
	str := func(key, value string) string {
		if firstErr != nil {
			return ""
		}
		q, err := writeString(value)
		if err != nil {
			firstErr = refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", key, err), err, key)
			return ""
		}
		return q
	}
	if m.Off {
		p := []missionPair{{"number", strconv.Itoa(m.Number)}, {"off", "true"}, {"kind", str("kind", m.Kind)}}
		return p, firstErr
	}
	p := []missionPair{{"key", str("key", m.Key)}, {"number", strconv.Itoa(m.Number)}, {"map", str("map", m.declared(m.Map, m.mapTemplate))}}
	if m.Kind == MissionReplace {
		p = append([]missionPair{{"kind", str("kind", m.Kind)}}, p...)
	}
	if m.Kind == MissionCampaign {
		p = append([]missionPair{{"kind", str("kind", m.Kind)}}, p...)
		if m.Map == "" {
			p = p[:len(p)-1]
		}
	}
	if m.SetsLink() {
		p = append(p, missionPair{"AutoGetMission", m.linkValue(str)})
	}
	if m.Payment != nil {
		p = append(p, missionPair{"Payment", strconv.Itoa(*m.Payment)})
	}
	for _, v := range []missionPair{{"texts", m.declared(m.Texts, m.textsTemplate)}, {"title", m.TitleKey}, {"briefing", m.BriefKey},
		{"report", m.Report}, {"report-place", m.ReportPlace}, {"passage", m.Passage},
		{"briefing-screen", m.BriefingScreen}} {
		if v.value != "" {
			p = append(p, missionPair{v.key, str(v.key, v.value)})
		}
	}
	if m.RoadFrom != 0 {
		p = append(p, missionPair{"road-from", strconv.Itoa(m.RoadFrom)})
	}
	if m.RouteColor != "" {
		p = append(p, missionPair{"route_color", str("route_color", m.RouteColor)})
	}
	if m.MapPoint != nil {
		if v, ok := writeTownMapPoint(*m.MapPoint); ok {
			p = append(p, missionPair{"map-point", v})
		}
	}
	if m.Kind == MissionReplace && !m.GuestParty() && !m.MainParty {
		for _, v := range []missionPair{{"class", m.Class}, {"sex", m.Sex}} {
			if v.value != "" {
				p = append(p, missionPair{v.key, str(v.key, v.value)})
			}
		}
	}
	if !m.Campaign() || m.GuestParty() || m.MainParty {
		if !m.Campaign() {
			p = append(p, missionPair{"after", strconv.Itoa(m.After)})
		}
		for _, v := range []missionPair{{"class", m.Class}, {"sex", m.Sex}} {
			if v.value != "" && (!m.Campaign() || m.Kind == MissionReplace) {
				p = append(p, missionPair{v.key, str(v.key, v.value)})
			}
		}
		if m.MainParty {
			p = append(p, missionPair{"party", str("party", PartyMain)})
		} else if keys, ok := plainPartyKeys(m.Party); ok {
			p = append(p, missionPair{"party", partyKeysValue(keys, str)})
		} else if len(m.Party) != 0 {
			var members []string
			for _, g := range m.Party {
				var fields []string
				if g.Hero {
					fields = []string{"hero = true"}
				} else {
					fields = []string{"character = " + str("party.character", g.Character)}
				}
				fields = append(fields, mainHeroFields(g.MainClass, g.MainSex)...)
				if g.Level != 0 {
					fields = append(fields, "level = "+strconv.Itoa(g.Level))
				}
				gear, err := g.RowGear.fields("party", str)
				if err != nil && firstErr == nil {
					firstErr = err
				}
				fields = append(fields, gear...)
				for _, r := range GuestRows {
					if r.Has(g) {
						fields = append(fields, r.Key+" = "+r.Text(g, str))
					}
				}
				members = append(members, "{ "+strings.Join(fields, ", ")+" }")
			}
			p = append(p, missionPair{"party", "[" + strings.Join(members, ", ") + "]"})
		} else {
			// A chapter has no place in party; only a row that sets one keeps
			// the older guest key.
			if m.Chapter != 0 {
				p = append(p, missionPair{"guest", strconv.Itoa(m.Guest)})
			} else {
				p = append(p, missionPair{"party", partyKeysValue([]string{InstallCharacterKey(int32(m.Guest))}, str)})
			}
			if m.Chapter != 0 {
				p = append(p, missionPair{"chapter", strconv.Itoa(m.Chapter)})
			}
			if m.Carry != "" && m.Carry != CarryJoin {
				p = append(p, missionPair{"carry", str("carry", m.Carry)})
			}
		}
		if m.Gold != 0 {
			p = append(p, missionPair{"gold", strconv.Itoa(m.Gold)})
		}
	}
	if len(m.Adjust) != 0 {
		v, err := adjustText(m.Adjust, str)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		p = append(p, missionPair{"adjust", v})
	}
	if m.OffLine != 0 {
		p = append(p, missionPair{OffField, "false"})
	}
	return p, firstErr
}

// plainPartyKeys is the character keys of a party whose members are only
// characters, written as a string or a list; ok is false for a party with a
// hero, a level, gear or any other member field, which stays an array of
// tables.
func plainPartyKeys(party []GuestMember) (keys []string, ok bool) {
	if len(party) == 0 {
		return nil, false
	}
	for _, g := range party {
		if g.Hero && reflect.DeepEqual(g, GuestMember{Hero: true}) {
			keys = append(keys, PartyHero)
			continue
		}
		if g.Hero || !reflect.DeepEqual(g, GuestMember{Character: g.Character}) {
			return nil, false
		}
		keys = append(keys, g.Character)
	}
	return keys, true
}

// partyKeysValue is the party value that names keys: a string for one key,
// a list for several.
func partyKeysValue(keys []string, str func(field, value string) string) string {
	if len(keys) == 1 {
		return str("party", keys[0])
	}
	quoted := make([]string, len(keys))
	for i, k := range keys {
		quoted[i] = str("party.character", k)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// declared is the path a row writes for value: its declared template when
// the template still reads as value in the row's language, else value.
func (m Mission) declared(value, template string) string {
	if template != "" && path.Clean(missionPath(template, m.language)) == value {
		return template
	}
	return value
}

// DeclaredMap is the map path the row writes: its {lang} template while the
// template still reads as Map in the row's language, else Map.
func (m Mission) DeclaredMap() string { return m.declared(m.Map, m.mapTemplate) }

func missionIdentity(m Mission) string {
	if m.Off {
		return fmt.Sprintf("off:%d", m.Number)
	}
	return m.Key
}

// WriteMissions is the missions file source with the rows before made the
// rows after: a kept row keeps its lines but for the changed pairs, a new
// row is appended. A mission the file form declares is its map file and
// takes no row, so it is left out of both.
func WriteMissions(source []byte, before, after []Mission) ([]byte, error) {
	return writeMissionFile(source, MissionData{Missions: before}, MissionData{Missions: after})
}

// writeMissionFile is WriteMissions with the point tables of before made
// those of after as well.
func writeMissionFile(source []byte, before, after MissionData) ([]byte, error) {
	before.Missions, after.Missions = companionParty(missionRows(before.Missions)), companionParty(missionRows(after.Missions))
	id, file, lang := "", MissionsFile, ""
	if rows := append(slices.Clone(before.Missions), after.Missions...); len(rows) != 0 {
		id, file, lang = rows[0].Mod, rows[0].File, rows[0].language
	}
	return writeRowFile(source, after, rowFile[MissionData]{
		parse: func(data []byte) (MissionData, error) {
			d, err := ParseMissions(id, file, data, func(key string) (string, bool) { return key, true }, lang)
			d.Missions = companionParty(missionRows(d.Missions))
			return d, err
		},
		rows: missionFileRows,
		file: MissionsFile,
		pad: func(key string) string {
			if strings.Contains("|key|number|map|texts|after|guest|chapter|", "|"+key+"|") {
				key += strings.Repeat(" ", 7-len(key))
			}
			return key
		},
		plan: func(source []byte) ([]sourceRow, []sourceRow, error) { return missionFilePlan(source, before, after) },
	})
}

// companionParty is list with each row of the older guest form that has no
// chapter made the party of one installed character the row writes it as,
// so a row and its rewrite compare equal.
func companionParty(list []Mission) []Mission {
	out := slices.Clone(list)
	for i, m := range out {
		if m.Guest != 0 && m.Chapter == 0 && len(m.Party) == 0 && !m.MainParty {
			out[i].Party, out[i].Guest, out[i].Carry = []GuestMember{{Character: InstallCharacterKey(int32(m.Guest))}}, 0, ""
		}
	}
	return out
}

// missionSourceRows is the missions as the row writer sees them: a table
// [[mission]] each, named by the mission's identity.
func missionSourceRows(list []Mission) ([]sourceRow, error) {
	out := make([]sourceRow, len(list))
	for i, m := range list {
		pairs, err := missionPairs(m)
		if err != nil {
			return nil, err
		}
		out[i] = sourceRow{table: "mission", identity: missionIdentity(m), pairs: pairs}
	}
	return out, nil
}

// sourceRow is one table of a row file as the row writer sees it: its
// table name, the identity that names it across an edit and the pairs it
// writes, in order. A plain row is a table of its own, [name], not a row of
// the array [[name]].
type sourceRow struct {
	table, identity string
	plain           bool
	pairs           []missionPair
}

// canonicalKeys are rewritten in a kept row when the source holds table members.
var canonicalKeys = map[string]bool{"party": true}

// olderForm: p holds table members the written value does not.
func olderForm(p tomlPair, value string) bool {
	if !canonicalKeys[p.key] || value == "" || strings.Contains(value, "{") {
		return false
	}
	return slices.ContainsFunc(p.val.list, func(v tomlValue) bool { return v.kind == tomlInline })
}

// writeRows is the one row writer of the data files: source with the rows
// before made the rows after. A kept row keeps its lines but for the
// changed pairs, a row after does not hold leaves with its own lines, and a new
// row is appended with its keys as pad writes them. Every table of source
// is a row of before, in order.
func writeRows(source []byte, before, after []sourceRow, pad func(string) string) ([]byte, error) {
	tables, err := parseTOMLWith(source, tomlOptions{arrays: true, decimals: true})
	if err != nil {
		return nil, err
	}
	var records []tomlTable
	for _, t := range tables {
		if t.name != "" {
			records = append(records, t)
		}
	}
	if len(records) != len(before) {
		return nil, fmt.Errorf("row source has %d records, expected %d", len(records), len(before))
	}
	var bom []byte
	if bytes.HasPrefix(source, utf8BOM) {
		bom, source = utf8BOM, bytes.TrimPrefix(source, utf8BOM)
	}
	nl := lineEnd(source)
	lines := strings.SplitAfter(string(source), "\n")
	prefix := string(source)
	if len(records) != 0 {
		prefix = strings.Join(lines[:records[0].line-1], "")
	}
	// A record owns its header to its last line that is neither blank nor
	// a comment; the blank and comment lines after it head the next record
	// and stay when the record leaves.
	own, tails := make([]int, len(records)), make([]string, len(records))
	for i, t := range records {
		end := len(lines)
		if i+1 < len(records) {
			end = records[i+1].line - 1
		}
		own[i] = lastOwnLine(lines, t.line, end)
		tails[i] = strings.Join(lines[own[i]:end], "")
	}
	var eofTail string
	if n := len(tails); n > 0 && strings.Contains(tails[n-1], "#") {
		eofTail, tails[n-1] = tails[n-1], ""
	}
	kept, lastKept := make([]bool, len(before)), -1
	for j, m := range after {
		if i := slices.IndexFunc(before, func(old sourceRow) bool { return old.identity == m.identity }); i >= 0 {
			kept[i], lastKept = true, j
		}
	}
	var out strings.Builder
	out.Write(bom)
	out.WriteString(prefix)
	tailed := make([]bool, len(before))
	var pendingTail string
	flushPending := func() {
		if pendingTail != "" {
			out.WriteString(pendingTail)
			pendingTail = ""
		}
	}
	leftTails := func(upTo int) {
		for i := 0; i < upTo; i++ {
			if !kept[i] && !tailed[i] {
				tailed[i] = true
				out.WriteString(tails[i])
			}
		}
	}
	endLine := func() {
		if out.Len() > len(bom) && !strings.HasSuffix(out.String(), "\n") {
			out.WriteString(nl)
		}
	}
	for j, m := range after {
		index := -1
		for i, old := range before {
			if old.identity == m.identity {
				index = i
				break
			}
		}
		if index < 0 {
			if j > lastKept {
				flushPending()
				leftTails(len(before))
			}
			endLine()
			header := "[[%s]]" + nl
			if m.plain {
				header = "[%s]" + nl
			}
			fmt.Fprintf(&out, header, m.table)
			for _, p := range m.pairs {
				fmt.Fprintf(&out, "%s = %s%s", pad(p.key), p.value, nl)
			}
			continue
		}
		flushPending()
		leftTails(index)
		endLine()
		t := records[index]
		tailed[index] = true
		block := append([]string(nil), lines[t.line-1:own[index]]...)
		oldPairs, newPairs := before[index].pairs, m.pairs
		oldValues, newValues := map[string]string{}, map[string]string{}
		for _, p := range oldPairs {
			oldValues[p.key] = p.value
		}
		for _, p := range newPairs {
			newValues[p.key] = p.value
		}
		seen := map[string]bool{}
		for _, p := range t.pairs {
			// A guest key of the source is the older spelling of the party
			// pair: it stays while the party is unchanged and is removed when
			// the party pair is written in its place. A row with a chapter
			// keeps the guest pair itself.
			pairKey := p.key
			_, oldGuest := oldValues["guest"]
			if _, newGuest := newValues["guest"]; pairKey == "guest" && !oldGuest && !newGuest {
				pairKey = "party"
			}
			seen[p.key] = true
			if oldValues[pairKey] == newValues[pairKey] && !olderForm(p, newValues[p.key]) {
				continue
			}
			// A pair owns the lines its value spans, a wrapped list as
			// a whole: they are replaced by one line or all removed.
			line, last := p.line-t.line, p.last-t.line
			if value, ok := newValues[p.key]; ok {
				var done bool
				if done, err = rewriteTokens(block, line, value, false, -1, ""); err == nil && !done {
					_, err = rewritePair(block, line, 0, value)
				}
			} else {
				for k := line; k <= last; k++ {
					block[k] = ""
				}
			}
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", p.line, err), err, p.line)
			}
		}
		text := strings.Join(block, "")
		for _, p := range newPairs {
			if !seen[p.key] && oldValues[p.key] != p.value {
				if !strings.HasSuffix(text, "\n") {
					text += nl
				}
				text += p.key + " = " + p.value + nl
			}
		}
		out.WriteString(text)
		pendingTail = tails[index]
	}
	flushPending()
	leftTails(len(before))
	if eofTail != "" {
		endLine()
		out.WriteString(eofTail)
	}
	return []byte(out.String()), nil
}

// ValueEdit is the value the pair at Line of a row file takes: a string,
// the string element Index of a list when List, or a raw TOML value when Raw.
type ValueEdit struct {
	Line  int
	List  bool
	Index int
	Value string
	Raw   bool
}

// RewriteValues is source with each edit applied in place by the row writer's
// own rewrite: a string value, one list element, or a raw value that keeps
// its shape; every other byte stays. The result is read back as a row file.
func RewriteValues(source []byte, edits []ValueEdit) ([]byte, error) {
	lines := strings.SplitAfter(string(source), "\n")
	for _, e := range edits {
		if e.Line < 1 || e.Line > len(lines) {
			return nil, refuseWords("linegone", "line %d is not in the file", e.Line)
		}
		if err := rewriteEdit(lines, e); err != nil {
			return nil, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", e.Line, err), err, e.Line)
		}
	}
	out := []byte(strings.Join(lines, ""))
	if _, err := parseTOMLWith(out, tomlOptions{arrays: true, quotedKeys: true, decimals: true}); err != nil {
		return nil, err
	}
	return out, nil
}

// rewriteEdit applies e to lines by the one token or pair writer its kind
// needs.
func rewriteEdit(lines []string, e ValueEdit) error {
	n := e.Line - 1
	if e.Raw {
		done, err := rewriteTokens(lines, n, e.Value, true, -1, "")
		if err != nil || done {
			return err
		}
		_, err = rewritePair(lines, n, 0, e.Value)
		return err
	}
	q, err := writeString(e.Value)
	if err != nil {
		return err
	}
	if e.List {
		done, err := rewriteTokens(lines, n, "", false, e.Index, q)
		if err != nil {
			return err
		}
		if !done {
			return refuseWords("tomlitem", "the list element was not found")
		}
		return nil
	}
	_, err = rewritePair(lines, n, 0, q)
	return err
}

func WriteManifestTitle(source []byte, title string) ([]byte, error) {
	out, err := WriteManifest(source, map[string]any{"title": title})
	if err == nil {
		_, err = ParseManifest(out)
	}
	return out, err
}

func CloneMission(m Mission) Mission {
	if m.AutoGetMission != nil {
		v := *m.AutoGetMission
		m.AutoGetMission = &v
	}
	m.Links = slices.Clone(m.Links)
	if m.Payment != nil {
		v := *m.Payment
		m.Payment = &v
	}
	if m.MapPoint != nil {
		v := *m.MapPoint
		v.Point, v.Rect = slices.Clone(v.Point), slices.Clone(v.Rect)
		m.MapPoint = &v
	}
	if m.Party != nil {
		m.Party = append([]GuestMember{}, m.Party...)
		for i := range m.Party {
			m.Party[i].RowGear = m.Party[i].RowGear.Clone()
		}
	}
	m.Adjust = CloneAdjust(m.Adjust)
	m.MapBytes = bytes.Clone(m.MapBytes)
	if m.TextFiles != nil {
		files := map[string][]byte{}
		for k, v := range m.TextFiles {
			files[k] = bytes.Clone(v)
		}
		m.TextFiles = files
	}
	return m
}

// numberRows completes the identity of rows whose records may repeat: a row
// that came from a source line is named by that line, so a delete of an
// earlier repeat leaves the later one its own; a new row (line 0) takes the
// next repeat number of its identity.
func numberRows(rows []sourceRow, lines []int) {
	seen := map[string]int{}
	for i := range rows {
		if lines[i] > 0 {
			rows[i].identity += "\x00@" + strconv.Itoa(lines[i])
			continue
		}
		seen[rows[i].identity]++
		rows[i].identity += "\x00" + strconv.Itoa(seen[rows[i].identity])
	}
}

func pairMap(r sourceRow) map[string]string {
	m := map[string]string{}
	for _, p := range r.pairs {
		m[p.key] = p.value
	}
	return m
}

// rowFile is what one row file's writer passes the shared write shell: how the
// file is read into its records of type T, how those records become rows, and
// file, its name for the error when it does not read back as given.
// wrap, when set, is applied to every error of the shell: the file's own
// context. pad, when set, is the key column of a new row. plan, when set,
// gives the rows the file holds and the rows it is to hold in place of the
// source read and the rows given, for a file whose rows are not all the
// source's; the rows read back are checked against the second. write, when
// set, is the file's own layout of those rows over the source in place of
// writeRows; pad does not apply to it.
type rowFile[T any] struct {
	parse func([]byte) (T, error)
	rows  func(T) ([]sourceRow, error)
	file  string
	wrap  func(error) error
	pad   func(string) string
	plan  func(source []byte) (was, after []sourceRow, err error)
	write func(source []byte, was, after []sourceRow) ([]byte, error)
}

// writeRowFile is the one shell of the row files' writers: source read, made
// to hold given by writeRows, read again, and the rows read back checked
// against the rows given.
func writeRowFile[T any](source []byte, given T, f rowFile[T]) ([]byte, error) {
	fail := func(err error) error {
		if f.wrap != nil {
			return f.wrap(err)
		}
		return err
	}
	var was, after []sourceRow
	if f.plan != nil {
		var err error
		if was, after, err = f.plan(source); err != nil {
			return nil, fail(err)
		}
	} else {
		before, err := f.parse(source)
		if err != nil {
			return nil, fail(err)
		}
		if was, err = f.rows(before); err != nil {
			return nil, fail(err)
		}
		if after, err = f.rows(given); err != nil {
			return nil, fail(err)
		}
	}
	pad := f.pad
	if pad == nil {
		pad = func(key string) string { return key }
	}
	write := func(source []byte, was, after []sourceRow) ([]byte, error) {
		return writeRows(source, was, after, pad)
	}
	if f.write != nil {
		write = f.write
	}
	out, err := write(source, was, after)
	if err != nil {
		return nil, fail(err)
	}
	back, err := f.parse(out)
	if err != nil {
		return nil, &RowsRefused{Out: out, Err: fail(err)}
	}
	again, err := f.rows(back)
	if err != nil {
		return nil, fail(err)
	}
	if !sameRows(again, after) {
		err := errors.New("the written rows do not read back as the rows given")
		if f.file != "" {
			err = fmt.Errorf("%s: %w", f.file, err)
		}
		return nil, fail(err)
	}
	return out, nil
}

// RowsRefused is a row file whose rows, once written, the game's reader
// refuses: Out is the file they would be.
type RowsRefused struct {
	Out []byte
	Err error
}

func (r *RowsRefused) Error() string { return r.Err.Error() }
func (r *RowsRefused) Unwrap() error { return r.Err }

// sameRows reports whether a and b are the same rows in the same order by
// table and pairs; the identity is of one reading of the source and is left out.
func sameRows(a, b []sourceRow) bool {
	return slices.EqualFunc(a, b, func(x, y sourceRow) bool {
		return x.table == y.table && maps.Equal(pairMap(x), pairMap(y))
	})
}

// DataBefore is the records a writer diffs its after records against: the
// missions and the offer rows the file held when it was opened.
type DataBefore struct {
	Missions []Mission
	Points   []MissionPoint
	Offers   []OfferRecord
	Towns    []TownRecord
}

// writeMissionRows is the missions kind's writer over d.Before.
func writeMissionRows(_ string, source []byte, d Data) ([]byte, error) {
	return writeMissionFile(source, MissionData{Missions: d.Before.Missions, Points: d.Before.Points}, d.Missions)
}

// writeTownRows is the towns kind's writer over d.Before.
func writeTownRows(_ string, source []byte, d Data) ([]byte, error) {
	return WriteTownData(source, TownData{Records: d.Before.Towns, Offers: d.Before.Offers}, d.Towns)
}
