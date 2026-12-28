package ui

import (
	"againrom/pkg/words"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// read and set use the fields of a scope of the mod
// window (W) through the seam W itself works through: WorkspaceFields gives a
// scope's fields, and a set goes W's field route (modSetField, then the
// command table's set of a workspace field). A scope's buttons are its
// controls that are no field: W's button row, a map's make buttons on the
// Maps page, the folder a leave drops changes for, the graph's picks.

// modButtonState is a control of a scope that is no field: the key and value
// set takes, its caption, the row it stands on and its help. A
// button with choices asks one first: its value is the chosen number, a bar
// and value, as "N|value".
type modButtonState struct {
	Key     string              `json:"key"`
	Value   string              `json:"value,omitempty"`
	Caption string              `json:"caption,omitempty"`
	Row     string              `json:"row,omitempty"`
	Help    string              `json:"help,omitempty"`
	Choices []windowChoiceState `json:"choices,omitempty"`
	Address string              `json:"at,omitempty"`
}

// modScopeView is a scope's fields as the host gives them and its buttons.
type modScopeView struct {
	fields  []InspectionField
	buttons []modButtonState
}

// modWindowScopes are the scopes of W's pages of a scope of their own, in tab
// order, then the graph's and the package's; "campaign.N" stands for the
// graph's mission N.
func modWindowScopes() []string {
	var out []string
	for _, p := range modScopePages {
		out = append(out, p.scope)
	}
	return append(out, "campaign.N", graphPickScope, GraphAddScope, "package")
}

// modScopeKnown reports scope one of modWindowScopes.
func modScopeKnown(scope string) bool {
	if n, ok := strings.CutPrefix(scope, "campaign."); ok {
		v, err := strconv.Atoi(n)
		return err == nil && v >= 0
	}
	return scope != "campaign.N" && slices.Contains(modWindowScopes(), scope)
}

// modScope is scope's fields and buttons; a scope W shows nothing of is
// refused.
func (e *MapEditor) modScope(scope string) (modScopeView, error) {
	if !modScopeKnown(scope) {
		return modScopeView{}, words.Refuse("editor.refusal.scope_one", strings.Join(modWindowScopes(), ", "))
	}
	host, ok := Seam[InspectionWorkspace](e.modEdits())
	if !ok {
		return modScopeView{}, words.Refuse("editor.refusal.no_mod_window_works")
	}
	v := modScopeView{fields: host.WorkspaceFields(scope)}
	for _, b := range e.modScopeButtons(scope) {
		if !slices.ContainsFunc(v.fields, func(f InspectionField) bool { return f.Key == b.Key }) {
			v.buttons = append(v.buttons, b)
		}
	}
	if len(v.fields) == 0 && len(v.buttons) == 0 && !e.modScopePageShown(scope) && !workspaceHolds(host, scope) {
		return v, words.Refuse("editor.refusal.mod_window_shows_nothing", scope)
	}
	return v, nil
}

// modScopePageShown reports that W shows the page of scope.
func (e *MapEditor) modScopePageShown(scope string) bool {
	for _, p := range modScopePages {
		if p.scope == scope {
			return slices.Contains(e.modPages(), p.page)
		}
	}
	return false
}

// modScopeButtons are scope's buttons.
func (e *MapEditor) modScopeButtons(scope string) []modButtonState {
	var out []modButtonState
	switch scope {
	case "package":
		for _, b := range e.activeModButtons() {
			if b.action != "close" && b.action != "open" {
				out = append(out, modButtonState{Key: b.action, Caption: e.mcpDisplay(e.plainWord(b.word))})
			}
		}
		if host, ok := Seam[InspectionModMapActions](e.modEdits()); ok && e.currentModStatus().Open {
			if actions, open := host.ModMapActions(); open {
				for _, a := range actions {
					for _, b := range a.Buttons {
						s := modButtonState{Key: b.Key, Value: b.Value, Caption: e.mcpDisplay(b.Caption), Row: e.mcpDisplay(a.Label), Help: e.mcpDisplay(b.Tip)}
						if b.Pick != nil {
							s.Choices = e.fieldState(*b.Pick, b.Pick.Key, "", true).Choices
						}
						out = append(out, s)
					}
				}
				out = append(out, modButtonState{Key: "addmaps", Caption: e.mcpDisplay(e.plainWord("editor.mod.addmaps")), Row: e.mcpDisplay(e.plainWord("editor.mod.addmaps.label")), Help: "value: a map file of the computer, or a folder of maps"})
			}
		}
		if f, ok := e.modMapList(); ok {
			out = append(out, modButtonState{Key: f.Key, Caption: e.mcpDisplay(f.Label), Help: "value: the number of a map of the mod; its map opens beside the open maps",
				Choices: e.fieldState(f, f.Key, "", true).Choices})
		}
		out = append(out, modButtonState{Key: "folder", Help: "value: a mod folder, mod.toml or packed mod to open, or a new folder to make a mod in, as W's Open does; an existing folder asks the leave question over unsaved changes; a second field game (rom1, rom2) names the game a mod for both opens in"},
			modButtonState{Key: "folder-open", Help: "value: a mod folder, mod.toml or packed mod to open; empty closes the mod; unsaved changes ask the leave question, which confirmed answers by dropping them; a second field game (rom1, rom2) names the game a mod for both opens in"})
	case graphPickScope:
		if page, ok := e.modGraph(); ok {
			for _, n := range page.Nodes {
				if n.Pick != "" {
					out = append(out, modButtonState{Key: "select", Value: n.Pick, Caption: e.mcpDisplay(n.Title), Help: "selects the town or hand-out whose fields the scope then gives"})
				}
			}
		}
	case GraphAddScope:
		out = append(out, modButtonState{Key: GraphAddOpen, Caption: e.mcpDisplay(e.plainWord("editor.graph.addmap")), Help: "opens the Add map form; value: a map of the mod to start from, or empty"})
	}
	return out
}

// modFieldValue is the value a field's input holds before an edit; an action
// field's is the value its press sends.
func modFieldValue(f InspectionField) string {
	if f.Action {
		return f.TextValue
	}
	return fieldInput(f)
}

// fieldStates are fields through fieldState, the one encoder of the MCP
// reads, with choices cut unless verbose and the count cut by field key.
func (e *MapEditor) fieldStates(fields []InspectionField, verbose bool) ([]windowFieldState, map[string]int) {
	out := []windowFieldState{}
	omitted := map[string]int{}
	for _, f := range fields {
		s := e.fieldState(f, f.Key, modFieldValue(f), true)
		if n := cutChoices(&s.Choices, verbose); n > 0 {
			omitted[f.Key] = n
		}
		out = append(out, s)
	}
	return out, omitted
}

type modQuestion struct{ text, key, caption string }

func (e *MapEditor) modDirty() bool {
	host, ok := e.modEdits().(interface{ Dirty() bool })
	return ok && host.Dirty()
}

func (e *MapEditor) modLeavePending() bool {
	return e.prompt.open() && e.prompt.kind == promptLeave && e.prompt.then.workspace
}

func (e *MapEditor) modPending() (modQuestion, bool) {
	switch {
	case e.modConfirm != "":
		return modQuestion{e.modStatus, e.modConfirm, e.modConfirmLabel}, true
	case e.modLeavePending():
		return modQuestion{e.word("editor.leave.title.open") + ": " + fmt.Sprintf(e.word("editor.leave.text"), e.leaveSubject()), "folder-open", e.word("editor.leave.open")}, true
	}
	return modQuestion{}, false
}

// modAsks is the question W asks before an edit: its text, and the key and
// value set answers it with in scope; Back is any other call. A
// question of the mission tools names its mission, which the tool's
// confirmed answers.
func (e *MapEditor) modAsks(scope string) map[string]any {
	q, _ := e.modPending()
	out := map[string]any{"question": e.mcpDisplay(q.text), "key": q.key, "value": "confirmed", "caption": e.mcpDisplay(q.caption)}
	if e.modConfirm != "" && len(e.modConfirmRows) > 0 {
		delete(out, "key")
		delete(out, "value")
		if e.modConfirmScope != "" {
			out["at"], out["confirmed"] = e.modConfirmScope, true
		} else {
			out["tool"], out["replace"] = "copy", true
		}
	} else if scope != "" {
		out["scope"] = scope
	}
	if e.modConfirm != "" && e.modConfirmMission != "" {
		out["mission"] = e.modConfirmMission
	}
	return out
}

// modAnswer is the question keys a call answers (none: the key the call
// names) and whether it names the mission asked about.
type modAnswer struct {
	keys    []string
	mission bool
}

var modAnswers = map[string]modAnswer{
	"set":     {},
	"mission": {keys: []string{"remove"}, mission: true},
	"publish": {keys: []string{"publish-save", "publish-replace"}},
	"asset":   {keys: []string{ModAssetReplaceKey}},
}

// confirmedFor reports that W asks a question tool answers; the leave
// question is answered in the package scope only.
func (e *MapEditor) confirmedFor(tool, scope, key, mission string, rows ...ModPageRow) bool {
	q, ok := e.modPending()
	if !ok {
		return false
	}
	if len(rows) > 0 || e.modConfirm != "" && len(e.modConfirmRows) > 0 {
		return tool == "set" && len(rows) > 0 && e.modConfirm == ModAssetReplaceKey &&
			scope != "" && e.modConfirmScope == scope && slices.EqualFunc(rows, e.modConfirmRows, samePageRow)
	}
	a := modAnswers[tool]
	if a.keys == nil && key != q.key || a.keys != nil && !slices.Contains(a.keys, q.key) {
		return false
	}
	if a.mission && e.modConfirmMission != mission {
		return false
	}
	return e.modConfirm != "" || scope == "package"
}

func (e *MapEditor) admitControl(a mapField) (mapField, error) {
	v, err := e.modScope(a.Scope)
	if err != nil {
		return a, err
	}
	answer := a.Value == "confirmed"
	noQuestion := words.Refuse("editor.mod.noquestion")
	if answer {
		if e.confirmedFor("set", a.Scope, a.Key, "") {
			return a, nil
		}
		if e.modConfirm != "" && a.Key == e.modConfirm {
			return a, noQuestion
		}
	}
	if i := slices.IndexFunc(v.fields, func(f InspectionField) bool { return f.Key == a.Key }); i >= 0 {
		a.Value, err = e.admitModField(v.fields[i], a.Scope, a.Key, a.Value)
		return a, err
	}
	if slices.ContainsFunc(v.buttons, func(b modButtonState) bool { return b.Key == a.Key }) {
		if answer {
			return a, noQuestion
		}
		return a, nil
	}
	switch a.Key {
	case "open":
		return a, words.Refuse("editor.refusal.open_asks_file_window")
	case "close":
		return a, words.Refuse("editor.refusal.close_closes_mod_window")
	}
	return a, words.Refuse("editor.refusal.has_no_field_button", a.Scope, a.Key)
}

// admitModField is the one check of a value an MCP call gives field f of W,
// for both controls and rows. A line takes no
// value, an action answered confirmed has no question to answer, the folder
// window's action needs a person, and a choice is given by its number or
// label (modChoiceValue). An empty value in a file pick goes to the page as
// the window gives it: the page clears the picture or refuses in its words.
// It answers the value the page takes.
func (e *MapEditor) admitModField(f InspectionField, scope, key, value string) (string, error) {
	switch {
	case f.WindowOnly || f.Action && f.Dialogue.Name != "" && e.shownDialogue(scope, key) < 0:
		return value, words.Refuse("editor.refusal.show_scope_use_control", scope, key)
	case f.ReadOnly:
		return value, words.Refuse("editor.refusal.field_line_page_shows", scope, key)
	case f.Action && value == "confirmed":
		return value, words.Refuse("editor.mod.noquestion")
	case f.Action && f.Of != "" && f.Key == f.Of+modChoose:
		return value, words.Refuse("editor.refusal.asks_system_folder_window", key, f.Of)
	case fieldKind(f) == "choice":
		return e.modChoiceValue(f, value)
	}
	return value, nil
}

// modChoiceValue is the choice value of a choice field f given by its label
// or number; a value of neither goes to the page as typed, which refuses it
// in its words, and a choice the field shuts is refused with its label.
func (e *MapEditor) modChoiceValue(f InspectionField, value string) (string, error) {
	k, err := e.fieldChoice(f, value)
	if k < 0 || err != nil {
		return value, err
	}
	return strconv.FormatInt(f.Choices[k].Value, 10), nil
}

// fieldChoice is the place of the choice of field f value names by its
// label, or by its number when no label is that text, -1 for none; a choice
// the field shuts is refused with its label.
func (e *MapEditor) fieldChoice(f InspectionField, value string) (int, error) {
	k := slices.IndexFunc(f.Choices, func(c InspectionChoice) bool {
		return c.Label == value || e.mcpDisplay(c.Label) == value || c.Also != "" && c.Also == value
	})
	if k < 0 {
		k = slices.IndexFunc(f.Choices, func(c InspectionChoice) bool { return strconv.FormatInt(c.Value, 10) == strings.TrimSpace(value) })
	}
	if k >= 0 && slices.Contains(f.Shut, f.Choices[k].Value) {
		return k, words.Refuse("editor.refusal.choice_field_shut", value, f.Key, e.mcpDisplay(f.Choices[k].Label))
	}
	return k, nil
}

// cutChoices drops the choices of a field over recordChoicesShown unless
// verbose, answering how many it dropped: the one cut of the MCP reads
// (record, read, read).
func cutChoices[T any](choices *[]T, verbose bool) int {
	n := len(*choices)
	if verbose || n <= recordChoicesShown {
		return 0
	}
	*choices = nil
	return n
}

func (e *MapEditor) checkModInput() error {
	if e.toolDraft() {
		return words.Refuse("editor.refusal.finish_current_field")
	}
	return nil
}

// commandSetModField sets a field of a scope of W, or presses its action
// field or button, through W's field route; W opens when it is not shown. A
// question W asks, the leave question included, is the result's asks.
func (e *MapEditor) commandSetModField(f mapField) (editorChange, error) {
	typing := e.objectTyping()
	if e.modLeavePending() && !(f.Scope == "package" && f.Key == "folder-open" && f.Value == "confirmed") {
		return editorChange{}, e.mcpBusy()
	}
	if err := e.checkModInput(); err != nil {
		return editorChange{}, err
	}
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	before := e.doc
	var err error
	if e.modLeavePending() {
		err = e.discardLeave()
	} else {
		err = e.modSetField(f.Scope, f.Key, f.Value)
	}
	if !typing && e.modConfirm == "" {
		// The call types into no field: W keeps no field holding the
		// keyboard, so the next tool finds the window free.
		e.obj.focus = -1
	}
	if err != nil {
		return editorChange{}, err
	}
	ch := editorChange{doc: changedDoc(before, e.doc), detail: map[string]any{"scope": f.Scope, "key": f.Key}}
	if _, ok := e.modPending(); ok {
		ch.detail["asks"] = e.modAsks(f.Scope)
	}
	if f.Scope == ModScriptsScope && e.obj.scripts != nil {
		ch.detail["scripts"] = e.obj.scripts
	}
	return ch, nil
}
