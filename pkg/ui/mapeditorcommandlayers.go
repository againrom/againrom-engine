package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/words"
)

// The command table's view layers, unit group recall and catalogue open.

// layerSwitchKeys are the keys of the toolbar's switches, the rows set at
// layers/KEY sets, in the toolbar's order.
func layerSwitchKeys() []string {
	var keys []string
	for _, b := range toolButtons {
		if b.kind == toolSwitch {
			keys = append(keys, b.key)
		}
	}
	return keys
}

// layerSwitch is a toolbar switch and its new state.
type layerSwitch struct {
	Layer string
	On    bool
}

func (e *MapEditor) decodeSetLayer(raw json.RawMessage) (layerSwitch, error) {
	a, err := decodeArgs[struct {
		Layer string
		On    bool
	}](raw, mapKeys("layer on"))
	if err != nil {
		return layerSwitch{}, err
	}
	keys := layerSwitchKeys()
	if !slices.Contains(keys, a.Layer) {
		return layerSwitch{}, words.Refuse("editor.refusal.layer_must_one", strings.Join(keys, ", "))
	}
	_, closed, ok := e.ToolbarState(a.Layer)
	if !ok {
		return layerSwitch{}, words.Refuse("editor.refusal.layer_must_one", strings.Join(keys, ", "))
	}
	if closed {
		return layerSwitch{}, words.Refuse("editor.refusal.layer_closed", a.Layer)
	}
	return layerSwitch{Layer: a.Layer, On: a.On}, nil
}

// commandSetLayer switches a layer as its toolbar button or menu row does,
// only when the state differs from the one asked for, and answers the state
// the layer has after the call.
func (e *MapEditor) commandSetLayer(l layerSwitch) (editorChange, error) {
	on, closed, ok := e.ToolbarState(l.Layer)
	if !ok {
		return editorChange{}, words.Refuse("editor.refusal.layer_must_one", strings.Join(layerSwitchKeys(), ", "))
	}
	if closed {
		return editorChange{}, words.Refuse("editor.refusal.layer_closed", l.Layer)
	}
	if on != l.On {
		e.menuAct(l.Layer)
	}
	now, _, _ := e.ToolbarState(l.Layer)
	return editorChange{detail: map[string]any{"layer": l.Layer, "on": now}}, nil
}

func (e *MapEditor) decodeSelectGroup(raw json.RawMessage) (int, error) {
	a, err := decodeArgs[struct{ Group int }](raw, mapKeys("group"))
	if err != nil {
		return 0, err
	}
	if a.Group < 1 || a.Group > 9 {
		return 0, words.Refuse("editor.refusal.group_number_1_9")
	}
	return a.Group, nil
}

// commandSelectGroup recalls a group and frames it as its number key does, and
// answers what the selection holds after it in the shape of a group edit.
func (e *MapEditor) commandSelectGroup(group int) (editorChange, error) {
	if err := e.groupKey(fmt.Sprintf("group%d", group)); err != nil {
		return editorChange{}, err
	}
	r := SelectionEdit{Selected: slices.Clone(e.selection.refs), Note: e.selection.note, Refusals: slices.Clone(e.selection.refusals)}
	return e.adoptedGroup(r, nil)
}

// catalogOpen is a catalogue open: the row's text when named, and whether the
// call drops unsaved changes.
type catalogOpen struct {
	name    string
	named   bool
	discard bool
}

// catalogRow is the first choosable catalogue row whose text is name, or -1.
func (e *MapEditor) catalogRow(name string) int {
	rows, _ := e.catalogRows()
	return slices.IndexFunc(rows, func(r PickerRow) bool { return r.Choosable && strings.TrimSpace(r.Text) == name })
}

func (e *MapEditor) decodeOpenCatalogMap(raw json.RawMessage) (catalogOpen, error) {
	a, err := decodeArgs[struct {
		Name    *string
		Discard bool
		Game    string
	}](raw, mapKeys("?name ?discard ?game"))
	if err != nil {
		return catalogOpen{}, err
	}
	// The mods on the disk now, not those of the last look.
	e.catalogMods.held = false
	e.mcp.game = a.Game
	o := catalogOpen{discard: a.Discard}
	if a.Name == nil {
		return o, nil
	}
	o.name, o.named = strings.TrimSpace(*a.Name), true
	e.readOtherMaps()
	if e.catalogRow(o.name) < 0 {
		return catalogOpen{}, words.Refuse("editor.refusal.no_catalog_map", o.name)
	}
	return o, nil
}

// commandOpenCatalogMap lists the choosable catalogue rows, or enters the
// catalogue and opens the named row as Enter on it does, honouring unsaved
// changes as add does.
func (e *MapEditor) commandOpenCatalogMap(o catalogOpen) (editorChange, error) {
	if !o.named {
		if !e.catalog {
			e.readOtherMaps()
		}
		rows, _ := e.catalogRows()
		names := []string{}
		for _, r := range rows {
			if r.Choosable {
				names = append(names, strings.TrimSpace(r.Text))
			}
		}
		return editorChange{detail: map[string]any{"maps": names}}, nil
	}
	if !e.catalog || e.recentShown || e.modMode() {
		if err := e.showCatalog(); err != nil {
			return editorChange{}, err
		}
	}
	before := e.doc
	e.listSpec()
	// Showing the catalogue may have moved the rows.
	row := e.catalogRow(o.name)
	if row < 0 {
		return editorChange{}, words.Refuse("editor.refusal.no_catalog_map", o.name)
	}
	e.listChoose(row, true)
	if err := e.mcp.refused; err != nil {
		return editorChange{}, err
	}
	if o.discard {
		if err := e.discardLeave(); err != nil {
			return editorChange{}, err
		}
	}
	ch := editorChange{detail: map[string]any{"map": o.name}}
	if e.doc != before {
		ch.doc = e.doc
	}
	return ch, nil
}
