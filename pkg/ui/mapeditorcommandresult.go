package ui

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

type windowEdit struct {
	at, path string
	args     addressSet
	before   *InspectionDocument
	prior    map[string]any
}

func (w *windowEdit) capture(e *MapEditor) {
	view, path, err := e.addressView(w.at)
	if err != nil {
		return
	}
	w.path = path
	if view != nil {
		e, w.before = view, view.doc
	}
	w.prior = w.values(e, nil)
}

func (w *windowEdit) result(e *MapEditor, ch editorChange) map[string]any {
	out := map[string]any{"at": w.at, "message": e.Message(), "dirty": e.unsaved(),
		"prompt": e.mcpLines(e.PromptNotes()), "prompt_open": e.prompt.modal()}
	if e.mcp.closed != nil {
		out["closed_mod"] = e.mcp.closed
	}
	if w.path == "mod" {
		out["mod"] = mcpModState(e.currentModStatus())
	}
	if view, _, _ := e.addressView(w.at); view != nil {
		e = view
	}
	var refs []RecordRef
	if before, after := w.before, ch.doc; before != nil && after != nil && before.Viewer != nil && after.Viewer != nil {
		refs = changedRecords(before.Records, after.Records, storedMap(before).Records, storedMap(after).Records)
	}
	out["warnings"] = addressAnswer(e.editWarnings(refs, ch.record), tabOf(w.at))
	if ch.detail["asks"] != nil {
		return out
	}
	if _, ok := e.modPending(); ok {
		out["asks"] = e.modAsks("")
		return out
	}
	now := w.values(e, ch.detail)
	changed := map[string]any{}
	for key, v := range now {
		if !reflect.DeepEqual(w.prior[key], v) {
			changed[key] = v
		}
	}
	if strings.HasPrefix(w.path, "mod/missions/") {
		for key := range w.prior {
			if _, ok := now[key]; !ok {
				changed[key] = nil
			}
		}
	}
	out["changed_fields"] = changed
	return out
}

func (w *windowEdit) values(e *MapEditor, detail map[string]any) map[string]any {
	path, q := w.path, w.args
	switch {
	case strings.HasPrefix(path, "mod/missions/"):
		name := unescapePath.Replace(strings.TrimPrefix(path, "mod/missions/"))
		held, _ := w.prior["map"].(string)
		return e.missionValues(name, held, q.Fields)
	case path == "mod/missions":
		if rel, ok := detail["map"].(string); ok {
			return e.missionValues(rel, "", nil)
		}
		return nil
	case path == "popup":
		keys, _ := addressFields(q.Fields)
		for _, f := range e.windowFields() {
			if len(keys) == 1 && keys[0].Key == f.Key {
				return map[string]any{f.Key: f.Value}
			}
		}
		return nil
	case strings.HasPrefix(path, "mod/handout/") || path == "mod/handout":
		if detail == nil && path != "mod/handout" || q.Fields == nil {
			return nil
		}
		v, _ := e.modScope(graphPickScope)
		return e.writtenValues(q.Fields, v.fields)
	case q.Fields == nil && q.Rows == nil:
		return nil
	}
	a, err := e.resolveAddress(path, false)
	if err != nil {
		return nil
	}
	if a.ref.Kind != "" {
		if rec, err := e.recordOf(a.ref.Kind, a.ref.Index); err == nil {
			return e.writtenValues(q.Fields, e.recordReadFields(rec))
		}
		return nil
	}
	if a.row == "" && q.Rows == nil {
		v, _ := e.modScope(a.scope)
		return e.writtenValues(q.Fields, v.fields)
	}
	return e.writtenRows(a, q, detail)
}

func (e *MapEditor) writtenRows(a editorAddress, q addressSet, detail map[string]any) map[string]any {
	_, tree, _ := e.modPageRead(a.scope)
	rows := everyRow(tree)
	keys, _ := detail["rows"].([]string)
	values := map[string]any{}
	for i := range max(1, len(q.Rows)) {
		key, fields := a.row, q.Fields
		if i < len(q.Rows) {
			key, fields = q.Rows[i].Key, q.Rows[i].Fields
		}
		if i < len(keys) {
			key = keys[i]
		}
		n := slices.IndexFunc(rows, func(r modPageRow) bool { return r.key == key })
		if n < 0 {
			continue
		}
		written, _ := addressFields(fields)
		for _, k := range written {
			for _, f := range rows[n].fields {
				if f.key != k.Key {
					continue
				}
				name := k.Key
				if q.Rows != nil {
					name = key + "." + name
				}
				values[name] = e.fieldState(f.f, f.key, f.value, true).Value
				break
			}
		}
	}
	return values
}

func (e *MapEditor) missionValues(name, fallback string, raw json.RawMessage) map[string]any {
	host, ok := Seam[ModMissionPlacer](e.modEdits())
	if !ok {
		return nil
	}
	places := host.ModMissionPlaces()
	i := slices.IndexFunc(places, func(p ModMissionPlace) bool { return p.Key == name || p.Map == name })
	if i < 0 && fallback != "" {
		i = slices.IndexFunc(places, func(p ModMissionPlace) bool { return p.Map == fallback })
	}
	if i < 0 {
		return nil
	}
	p := places[i]
	values := e.modMissionRow(p, true)
	if p.Key != "" && raw != nil {
		for k, v := range e.writtenValues(raw, host.ModMissionFields(p.Key)) {
			if _, listed := values[k]; !listed {
				values[k] = v
			}
		}
	}
	return values
}

func (e *MapEditor) writtenValues(raw json.RawMessage, fields []InspectionField) map[string]any {
	values := map[string]any{}
	keys, _ := addressFields(raw)
	for _, k := range keys {
		for _, f := range fields {
			if k.Key == f.Key && !f.Action {
				values[k.Key] = e.fieldState(f, f.Key, modFieldValue(f), true).Value
				break
			}
		}
	}
	return values
}
