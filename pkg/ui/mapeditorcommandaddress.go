package ui

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/words"
)

func addressFieldsArg() map[string]any {
	scalar := map[string]any{"type": []string{"string", "integer"}}
	return map[string]any{"oneOf": []any{
		map[string]any{"type": "object", "minProperties": 1, "additionalProperties": scalar},
		map[string]any{"type": "array", "minItems": 1, "items": commandSchema([]commandArg{req("key", textArg("Field key")), req("value", scalar)})},
	}}
}

func addressRowsArg() map[string]any {
	return map[string]any{"type": "array", "minItems": 1, "items": commandSchema([]commandArg{
		opt("key", textArg("Current row key")), opt("add", textArg("Add field instead of key")), opt("value", textArg("Add value")),
		opt("fields", addressFieldsArg()), opt("remove", boolArg("Remove after editing")),
	})}
}

var escapePath = strings.NewReplacer("~", "~0", "/", "~1")
var unescapePath = strings.NewReplacer("~1", "/", "~0", "~")

func escapeSegment(key string) string { return escapePath.Replace(key) }

type editorAddress struct {
	at, path, page, scope, row, target string
	ref                                RecordRef
	view                               *MapEditor
}

func (e *MapEditor) modAddresses() []string {
	var paths []string
	host, ok := Seam[InspectionWorkspace](e.modEdits())
	for _, scope := range modWindowScopes() {
		if scope == "campaign.N" {
			if graph, ok := e.modGraph(); ok {
				for _, n := range graph.Nodes {
					if n.Kind == GraphMission && n.Number >= 0 {
						paths = append(paths, "mod/campaign."+strconv.Itoa(n.Number))
					}
				}
			}
			continue
		}
		if scope == "package" || scope == GraphAddScope || ok && (workspaceHolds(host, scope) || len(e.modScopeButtons(scope)) > 0) {
			paths = append(paths, "mod/"+(ModRowPage{Scope: scope}).Name())
		}
	}
	return paths
}

func nearAddress(at string, options []string) error {
	score := func(s string) int {
		i := 0
		for i < len(at) && i < len(s) && s[i] == at[i] {
			i++
		}
		j := 0
		for j < len(at)-i && j < len(s)-i && s[len(s)-1-j] == at[len(at)-1-j] {
			j++
		}
		return 3*i + 2*j - len(s)
	}
	slices.SortStableFunc(options, func(a, b string) int { return score(b) - score(a) })
	return words.Refuse("editor.refusal.unknown_address", at, strings.Join(options[:min(4, len(options))], ", "))
}

func missingRow(page, key string, rows []modPageRow) error {
	options := []string{page}
	for _, r := range rows {
		options = append(options, page+"/"+escapeSegment(r.key))
	}
	return nearAddress(page+"/"+escapeSegment(key), options)
}

func (e *MapEditor) addressView(at string) (*MapEditor, string, error) {
	rest := at
	tab := -1
	if tail, ok := strings.CutPrefix(rest, "tabs/"); ok {
		n, path, _ := strings.Cut(tail, "/")
		i, err := strconv.Atoi(n)
		if err != nil || i < 0 || i >= e.OpenMapCount() || strconv.Itoa(i) != n {
			var opts []string
			for j := 0; j < e.OpenMapCount(); j++ {
				opts = append(opts, "tabs/"+strconv.Itoa(j)+"/"+path)
			}
			return nil, "", nearAddress(at, opts)
		}
		tab, rest = i, path
	}

	if tab >= 0 && tab != e.ShownMap() {
		view := *e
		m := e.openMaps[tab]
		view.doc, view.shownMap, view.selected = m.doc, tab, m.selected
		view.selection = selectionState{}
		view.obj = objectEdit{focus: -1, record: -2}
		maps, _ := Seam[InspectionMapSet](m.doc.Edits)
		if host, ok := maps.(interface {
			AddressView(InspectionEdits) InspectionEdits
		}); ok {
			doc := *m.doc
			doc.Edits = host.AddressView(e.doc.Edits)
			view.doc = &doc
		}
		return &view, rest, nil
	}
	return nil, rest, nil
}

func (e *MapEditor) resolveAddress(at string, add bool) (editorAddress, error) {
	if isTabAddress(at) && !add {
		return editorAddress{at: at, path: at, target: at}, nil
	}
	view, rest, err := e.addressView(at)
	a := editorAddress{view: view, at: at, path: rest}
	if err != nil {
		return a, err
	}
	if view != nil {
		e = view
	}
	prefix := strings.TrimSuffix(at, rest)
	if !add && readsAsTarget(rest) {
		a.target = rest
		return a, nil
	}
	parts := strings.SplitN(rest, "/", 4)
	a.at = at
	if parts[0] == "mod" && !add {
		if len(parts) > 1 {
			a.scope = parts[1]
			for _, p := range modScopePages {
				if modPageWords[p.page].name == parts[1] {
					a.scope = p.scope
					break
				}
			}
			if !modScopeKnown(a.scope) || len(parts) > 3 || parts[1] != (ModRowPage{Scope: a.scope}).Name() {
				options := e.modAddresses()
				for i := range options {
					options[i] = prefix + options[i]
				}
				return a, nearAddress(at, options)
			}
			a.page = prefix + "mod/" + (ModRowPage{Scope: a.scope}).Name()
			if len(parts) == 3 {
				a.row = unescapePath.Replace(parts[2])
				if _, ok := ModRowPageOf(a.scope); !ok || a.row == "" || escapeSegment(a.row) != parts[2] {
					return a, words.Refuse("editor.refusal.invalid_row_address", at, a.page)
				}
			}
		}
	} else {
		kind := RecordKind(parts[0])
		if add && len(parts) == 1 && slices.Contains(addCommandKinds(), kind) {
			a.ref.Kind = kind
		} else {
			doc := e.doc
			opts := []string{prefix + "mod", "tabs", "recent", "catalog", "popup"}
			for _, t := range mapTargets() {
				opts = append(opts, prefix+t)
			}
			if doc != nil {
				for _, r := range doc.Records {
					key := r.Kind.String() + "/" + strconv.Itoa(r.Index)
					if !add && key == rest {
						a.ref = RecordRef{Kind: r.Kind, Index: r.Index}
						break
					}
					opts = append(opts, prefix+key)
				}
			}
			if a.ref.Kind == "" {
				return a, nearAddress(at, opts)
			}
		}
	}
	return a, nil
}

type addressField struct {
	Key   string
	Value json.RawMessage
}

func addressFields(raw json.RawMessage) ([]addressField, error) {
	var fields []addressField
	if len(raw) == 0 {
		return nil, nil
	}
	if raw[0] == '{' {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, err
		}
		for _, k := range slices.Sorted(maps.Keys(m)) {
			fields = append(fields, addressField{k, m[k]})
		}
	} else {
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&fields); err != nil {
			return nil, err
		}
	}
	for _, f := range fields {
		if f.Key == "" || len(f.Value) == 0 {
			return nil, words.Refuse("editor.refusal.each_field_needs_key")
		}
	}
	return fields, nil
}

func (f addressField) scalar() (string, bool, error) {
	var v string
	if f.Value[0] == '"' {
		err := json.Unmarshal(f.Value, &v)
		return v, true, err
	}
	var n int64
	if err := json.Unmarshal(f.Value, &n); err != nil {
		return "", false, err
	}
	return strconv.FormatInt(n, 10), false, nil
}

func modValues(raw json.RawMessage) ([]ModField, error) {
	fields, err := addressFields(raw)
	if err != nil {
		return nil, err
	}
	out := make([]ModField, len(fields))
	for i, f := range fields {
		v, _, err := f.scalar()
		if err != nil {
			return nil, err
		}
		out[i] = ModField{Key: f.Key, Value: v}
	}
	return out, nil
}

type addressRead struct {
	At                     string
	Verbose, Controls, New bool
	Filter                 *string
	Values                 json.RawMessage
	X, Y                   *int
	Area                   []int
	Preview                json.RawMessage
}

func (e *MapEditor) readAt(raw json.RawMessage) (any, error) {
	q, err := decodeArgs[addressRead](raw, editorCommandArgs("read"))
	if err != nil {
		return nil, err
	}
	at, err := e.resolveAddress(q.At, q.New)
	if err != nil {
		return nil, err
	}
	if at.view != nil {
		e = at.view
	}
	out := map[string]any{"at": at.at}
	form := verbForms{}
	active := at.view == nil && e.editable() && !e.catalog
	reads := []string{"at", "verbose"}
	switch {
	case at.target != "":
		if form, err = e.readMapTarget(at.target, q, out); err != nil {
			return nil, err
		}
		switch at.target {
		case "map":
			reads = append(reads, "x", "y")
		case "heights":
			reads = append(reads, "area")
		}
	case q.Area != nil || q.Preview != nil && (at.ref.Kind != KindUnit || q.New):
		return nil, words.Refuse("editor.refusal.area_or_preview")
	case q.New:
		if q.Filter != nil || q.Controls {
			return nil, words.Refuse("editor.refusal.add_takes_values")
		}
		args := map[string]any{"kind": at.ref.Kind}
		if q.Values != nil {
			args["values"] = q.Values
		}
		if q.X != nil {
			args["x"] = *q.X
		}
		if q.Y != nil {
			args["y"] = *q.Y
		}
		b, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		v, err := e.readAddSteps(b)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, v.(map[string]any))
		reads = append(reads, "new", "values", "x", "y")
		form["add"] = "?values ?x ?y"
		switch at.ref.Kind {
		case KindMessage:
			form["add"] = "parts"
		case KindEnchantment:
			form["add"] += " ?area"
		case KindTrigger:
			wizard, err := e.readTriggerItems(mapInput{}.put("verbose", q.Verbose).raw())
			if err != nil {
				return nil, err
			}
			maps.Copy(out, wizard.(map[string]any))
			form["add"] += " ?name ?once ?conditions ?actions"
		}
	case q.X != nil || q.Y != nil:
		return nil, words.Refuse("editor.refusal.x_y_require_new")
	case at.ref.Kind != "":
		if q.Values != nil || q.Filter != nil || q.Controls {
			return nil, words.Refuse("editor.refusal.record_read_takes")
		}
		r, err := e.recordForm(at.ref, q.Verbose, out)
		if err != nil {
			return nil, err
		}
		if q.Preview != nil {
			m := mapInput{"fields": q.Preview}
			m.put("index", r.Index)
			preview, err := e.readUnitSettings(m.raw())
			if err != nil {
				return nil, err
			}
			maps.Copy(out, preview.(map[string]any))
			out["preview"] = true
		}
		if at.ref.Kind == KindUnit {
			reads = append(reads, "preview")
		}
		if err := e.recordVerbs(r, q.Verbose, active, form, out); err != nil {
			return nil, err
		}
	case at.scope == "":
		if q.Filter != nil || q.Values != nil || q.Controls {
			return nil, words.Refuse("editor.refusal.choose_mod_page_first")
		}
		addresses := e.modAddresses()
		addresses = append(addresses, "mod/missions", "mod/assets", "mod/diff")
		for i := range addresses {
			addresses[i] = strings.TrimSuffix(at.at, "mod") + addresses[i]
		}
		out["pages"] = addresses
		form = e.formAt(at.path)
	default:
		keys, err := e.readAddressPage(at, q, out)
		if err != nil {
			return nil, err
		}
		if at.view == nil {
			form = e.formAt(at.path)
			if at.scope == ModScriptsScope {
				form["check"] = ""
			}
		}
		delete(form, "set")
		if len(keys) > 0 {
			form["set"] = setKeys(keys)
		}
		if at.row != "" {
			reads = append(reads, "values")
		} else {
			reads = append(reads, "controls")
			if p, ok := ModRowPageOf(at.scope); ok && p.Filter != "" {
				reads = append(reads, "filter")
			}
		}
	}
	if !active && at.ref.Kind == "" && at.scope == "" {
		maps.DeleteFunc(form, func(verb, _ string) bool { return verb != "find" && (at.view != nil || editsAt(at.path, verb)) })
	}
	out["verbs"] = form.verbs()
	if q.Verbose {
		out["schemas"] = form.schemas(at, reads)
	}
	return addressAnswer(out, tabOf(at.at)), nil
}

// editsAt reports a verb that needs an editable map at path.
func editsAt(path, verb string) bool {
	t, _, ok := targetOf(path)
	v, listed := t.verbs[verb]
	return !ok || !listed || v.mode == editVerb
}

// recordVerbs adds the verbs record r admits to form and, with verbose, the
// wizard's items to a trigger's reply.
func (e *MapEditor) recordVerbs(r InspectionRecord, verbose, active bool, form verbForms, out map[string]any) error {
	var set []string
	if slices.ContainsFunc(out["fields"].([]windowFieldState), func(f windowFieldState) bool { return f.Writable }) {
		set = append(set, "fields")
	}
	if e.editable() && !e.catalog {
		if _, ok := Seam[InspectionObjectSet](e.doc.Edits); ok {
			if len(set) > 0 {
				set = append(set, "apply")
			}
			if r.Spatial && r.Kind.Editable() {
				set = append(set, "cell")
			}
		}
	}
	if active {
		if r.Kind == KindTrigger && e.doc.Script != nil {
			form["check"] = "?ticks ?hold"
		}
		if r.Spatial {
			form["move"] = "x y"
			if r.Kind.Editable() {
				form["copy"] = "x y"
			}
		}
		// The first player stays.
		if r.Kind.Editable() || r.Kind.Scripted() || r.Kind == KindPlayer && r.Index > 0 || r.Kind == KindScenery {
			form["remove"] = ""
		}
		if r.Kind == KindTrigger && e.doc.Script != nil {
			if _, ok := Seam[InspectionTriggerCopy](e.doc.Edits); ok {
				form["copy"] = ""
			}
			if _, ok := Seam[InspectionTriggerWizard](e.doc.Edits); ok {
				set = append(set, "name", "once", "conditions", "actions")
				if verbose {
					wizard, err := e.readTriggerItems(mapInput{}.put("verbose", true).raw())
					if err != nil {
						return err
					}
					out["wizard"] = wizard
				}
			}
		}
		if _, ok := Seam[InspectionMessages](e.doc.Edits); ok && r.Kind == KindAction {
			set = append(set, "parts", "page")
		}
		if _, ok := Seam[InspectionRecords](e.doc.Edits); ok && recordKinds[r.Kind].recipes {
			form["add"] = "item"
		}
	}
	if len(set) > 0 {
		form["set"] = setKeys(set)
	}
	return nil
}

func (e *MapEditor) readAddressPage(at editorAddress, q addressRead, out map[string]any) ([]string, error) {
	p, batch := ModRowPageOf(at.scope)
	if q.Controls && at.row != "" {
		return nil, words.Refuse("editor.refusal.controls_needs_page")
	}
	if q.Filter != nil {
		if err := e.checkModInput(); err != nil {
			return nil, err
		}
		if p.Filter == "" || at.row != "" || q.Values != nil {
			return nil, words.Refuse("editor.refusal.filter_needs_files_page")
		}
		if _, err := e.modScope(at.scope); err != nil {
			return nil, err
		}
		if _, err := e.commandSetMapField(mapField{Scope: at.scope, Key: p.Filter, Value: *q.Filter}); err != nil {
			return nil, err
		}
	}
	v, err := e.modScope(at.scope)
	if err != nil {
		return nil, err
	}
	out["scope"] = at.scope
	if _, ok := e.modPending(); ok {
		out["asks"] = e.modAsks(at.scope)
	}
	args := []string{"fields"}
	if at.view != nil && at.row == "" {
		out["controls_require_open"] = "tabs/" + strconv.Itoa(e.ShownMap())
	}
	if q.Values != nil && at.row == "" {
		return nil, words.Refuse("editor.refusal.values_needs_row_address")
	}
	if len(v.buttons) > 0 && at.row == "" {
		for i, b := range v.buttons {
			if b.Key == "select" && at.path == "mod/handout" {
				v.buttons[i].Address, out["under"] = at.at+"/"+escapeSegment(b.Value), at.at+"/PICK"
			}
		}
		out["buttons"] = v.buttons
	}
	if !batch || q.Controls || q.Verbose && at.row == "" {
		fields, omitted := e.fieldStates(v.fields, q.Verbose)
		if at.view != nil {
			for i := range fields {
				fields[i].Writable = false
			}
		}
		if !batch || q.Controls {
			if at.view != nil {
				args = nil
			}
			out["fields"] = fields
			if len(omitted) > 0 {
				out["choices_omitted"] = omitted
			}
			if len(v.buttons) == 0 && !slices.ContainsFunc(fields, func(f windowFieldState) bool { return f.Writable }) {
				args = nil
			}
			return args, nil
		}
		out["controls"] = fields
	}
	host, ok := Seam[ModPageRows](e.modEdits())
	if !ok {
		return nil, errNoEditHost
	}
	var fields []InspectionField
	var kinds []ModRowKind
	base := at.page
	if q.Values == nil {
		fields, kinds = host.ModPageFields(p.Scope)
	} else {
		proposed, err := modValues(q.Values)
		if err != nil {
			return nil, err
		}
		if len(proposed) == 0 {
			return nil, words.Refuse("editor.refusal.fields_must_name_least")
		}
		edit, err := e.decodeWritePage(p, modPageWrite{base: at.page, rows: []ModPageRow{{Key: at.row, Fields: proposed}}})
		if err != nil {
			return nil, err
		}
		preview, ok := host.(interface {
			PreviewModRow(string, ModPageRow) ([]InspectionField, []ModRowKind, string, error)
		})
		if !ok {
			return nil, errNoEditHost
		}
		fields, kinds, at.row, err = preview.PreviewModRow(p.Scope, edit.rows[0])
		if err != nil {
			return nil, err
		}
		out["preview"] = true
		if at.row == "" {
			out["removed"] = true
			return nil, nil
		}
	}
	page, rows := modPageRows(fields, kinds)
	if at.row != "" {
		flat := everyRow(rows)
		i := slices.IndexFunc(flat, func(r modPageRow) bool { return r.key == at.row })
		if i < 0 {
			return nil, missingRow(base, at.row, flat)
		}
		r := flat[i]
		page, rows = r.fields, r.rows
		out["key"], out["group"] = r.key, e.mcpDisplay(r.group)
	} else {
		if at.view != nil {
			args = nil
		}
		args = append(args, "rows")
		if q.Verbose {
			out["help"] = p.Rows
			adds := map[string]string{}
			for _, a := range p.Adds {
				adds[a.Name()] = a.Help
			}
			out["adds"] = adds
		}
	}
	omitted := map[string]int{}
	state := func(prefix string, list []modPageField) []windowFieldState {
		result := make([]windowFieldState, 0, len(list))
		for _, f := range list {
			s := e.fieldState(f.f, f.key, f.value, true)
			s.Group = ""
			if prefix == "" {
				s.Writable = at.view == nil && slices.ContainsFunc(v.fields, func(field InspectionField) bool { return field.Key == s.Key && writableField(field) })
			}
			if prefix != "" && s.Key == "remove" {
				s.Writable = false
			}
			if n := cutChoices(&s.Choices, q.Verbose); n > 0 {
				omitted[prefix+f.key] = n
			}
			result = append(result, s)
		}
		return result
	}
	var data func([]modPageRow) []map[string]any
	data = func(rows []modPageRow) []map[string]any {
		result := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			row := map[string]any{"at": base + "/" + escapeSegment(r.key), "key": r.key, "group": e.mcpDisplay(r.group), "fields": state(r.key+".", r.fields)}
			if len(r.rows) > 0 {
				row["rows"] = data(r.rows)
			}
			result = append(result, row)
		}
		return result
	}
	prefix := ""
	if at.row != "" {
		prefix = at.row + "."
	}
	own := state(prefix, page)
	out["page"], out["fields"], out["rows"] = p.Name(), own, data(rows)
	if len(omitted) > 0 {
		out["choices_omitted"] = omitted
	}
	writable := slices.ContainsFunc(own, func(f windowFieldState) bool { return f.Writable })
	if at.row != "" && !writable {
		return nil, nil
	}
	if at.row == "" && len(rows) == 0 && len(p.Adds) == 0 {
		if at.view != nil || !writable && len(v.buttons) == 0 && !slices.ContainsFunc(v.fields, func(f InspectionField) bool { return !f.ReadOnly }) {
			return nil, nil
		}
		return []string{"fields"}, nil
	}
	return append(args, "confirmed"), nil
}

type addressSet struct {
	At     string
	Fields json.RawMessage
	Rows   []struct {
		Key, Add, Value string
		Fields          json.RawMessage
		Remove          bool
	}
	Confirmed, Apply bool
	Cell             []int
}

type addressEdit struct {
	view    *MapEditor
	control mapField
	page    modPageWrite
	record  recordFields
	apply   bool
}

func samePageRow(a, b ModPageRow) bool {
	return a.Key == b.Key && a.Add == b.Add && a.Value == b.Value && a.Remove == b.Remove && slices.Equal(a.Fields, b.Fields) && slices.Equal(a.Picks, b.Picks)
}

func (e *MapEditor) decodeSetAt(raw json.RawMessage) (edit addressEdit, err error) {
	q, err := decodeArgs[addressSet](raw, editorCommandArgs("set"))
	if err != nil {
		return edit, err
	}
	if q.Rows != nil && (q.Fields != nil || len(q.Rows) == 0) {
		return edit, words.Refuse("editor.refusal.supply_fields_or_rows")
	}
	at, err := e.resolveAddress(q.At, false)
	if err != nil {
		return edit, err
	}
	if at.view != nil {
		if err := e.checkModInput(); err != nil {
			return edit, err
		}
		e = at.view
	}
	if at.ref.Kind != "" {
		edit.view = at.view
		if q.Rows != nil || q.Confirmed {
			return edit, words.Refuse("editor.refusal.records_take_fields")
		}
		edit.apply = q.Apply || q.Cell != nil
		edit.record, err = e.addressRecord(at.ref, q, edit.apply)
		return edit, err
	}
	if at.target != "" || at.scope == "" || q.Cell != nil || q.Apply {
		return edit, words.Refuse("editor.refusal.choose_page_supply_fields")
	}
	if q.Rows == nil && q.Fields == nil {
		return edit, words.Refuse("editor.refusal.fields_must_name_least")
	}
	if q.Rows == nil {
		fields, err := modValues(q.Fields)
		if err != nil {
			return edit, err
		}
		if len(fields) == 0 {
			return edit, words.Refuse("editor.refusal.fields_must_name_least")
		}
		if at.row == "" {
			fields = e.takeGameField(fields)
			if len(fields) != 1 || q.Confirmed {
				return edit, words.Refuse("editor.refusal.window_field_one_value")
			}
			if at.view != nil {
				return edit, words.Refuse("editor.refusal.use_show_map_tab", e.ShownMap())
			}
			edit.control, err = e.admitControl(mapField{Scope: at.scope, Key: fields[0].Key, Value: fields[0].Value})
			return edit, err
		}
		edit.page.rows = []ModPageRow{{Key: at.row, Fields: fields}}
	} else {
		if at.row != "" {
			return edit, words.Refuse("editor.refusal.rows_needs_page_address")
		}
		for _, r := range q.Rows {
			fields, err := modValues(r.Fields)
			if err != nil {
				return edit, err
			}
			edit.page.rows = append(edit.page.rows, ModPageRow{Key: r.Key, Add: r.Add, Value: r.Value, Fields: fields, Remove: r.Remove})
		}
	}
	if e.modLeavePending() {
		return edit, e.mcpBusy()
	}
	p, ok := ModRowPageOf(at.scope)
	if !ok {
		return edit, words.Refuse("editor.refusal.has_no_row_transaction", at.at)
	}
	edit.page.confirmed = q.Confirmed
	edit.page.base = at.page
	edit.page, err = e.decodeWritePage(p, edit.page)
	return edit, err
}

func (e *MapEditor) addressRecord(ref RecordRef, q addressSet, apply bool) (recordFields, error) {
	var zero recordFields
	if !e.editable() || e.catalog {
		return zero, words.Refuse("editor.refusal.no_editable_map_open")
	}
	if err := e.mcpBusy(); err != nil {
		return zero, err
	}
	values, err := e.recordValues(ref, q.Fields)
	if err != nil {
		return zero, err
	}
	if apply {
		if _, ok := Seam[InspectionObjectSet](e.doc.Edits); !ok {
			return zero, errNoEditHost
		}
		return e.objectEdit(ref.Kind, ref.Index, values, q.Cell)
	}
	if len(values) == 0 {
		return zero, words.Refuse("editor.refusal.fields_must_name_least")
	}
	if _, ok := Seam[InspectionFieldSet](e.doc.Edits); len(values) > 1 && !ok {
		return zero, errNoEditHost
	}
	return e.objectValues(ref.Kind, ref.Index, values)
}

func (e *MapEditor) commandSetAt(edit addressEdit) (editorChange, error) {
	switch {
	case edit.control.Scope != "":
		return e.commandSetModField(edit.control)
	case edit.page.scope != "":
		return e.commandWritePage(edit.page)
	}
	if view := edit.view; view != nil {
		m := e.openMaps[view.shownMap]
		view.doc = m.doc
		ch, err := view.setAddressRecord(edit)
		if err == nil {
			m.doc, m.selected = view.doc, view.selected
		}
		return ch, err
	}
	return e.setAddressRecord(edit)
}

func (e *MapEditor) setAddressRecord(edit addressEdit) (editorChange, error) {
	switch {
	case edit.apply:
		return e.commandSetObject(edit.record)
	case len(edit.record.Values) == 1:
		return e.commandSetField(fieldEdit{Kind: edit.record.Kind, Index: edit.record.Index, Value: edit.record.Values[0]})
	default:
		return e.commandSetFields(edit.record)
	}
}

func (e *MapEditor) recordValues(ref RecordRef, raw json.RawMessage) ([]fieldArgs, error) {
	fields, err := addressFields(raw)
	if err != nil {
		return nil, err
	}
	values := []fieldArgs{}
	for _, f := range fields {
		v, text, err := f.scalar()
		if err != nil {
			return nil, err
		}
		field := fieldArgs{Key: f.Key}
		if text {
			field.Text = &v
			for _, offer := range e.doc.Edits.Fields(ref.Kind, ref.Index) {
				if offer.Key != f.Key || offer.Text {
					continue
				}
				if v == "" && offer.Inherit {
					field.Text = nil
					break
				}
				if len(offer.Choices) > 0 {
					v, err = e.modChoiceValue(offer, v)
					if err != nil {
						return nil, err
					}
				}
				if n, err := strconv.ParseInt(v, 10, 64); err == nil {
					field.Text = nil
					field.Value = &n
				}
				break
			}
		} else {
			n, _ := strconv.ParseInt(v, 10, 64)
			field.Value = &n
		}
		values = append(values, field)
	}
	return values, nil
}
