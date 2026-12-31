package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The window commands work the shown popup and the mod package window (W)
// through their own controls: a press is a click on the control's place, a
// field is set by a click on it and its drop-down row or typed text, a page
// by its tab's route, a mod and its missions by W's field and button
// routes. State lists the fields and buttons each command takes by key.

// windowControl is one pressable control of the shown popup: its key, the
// field its row edits, the value a W row button carries, its caption.
type windowControl struct {
	Key      string `json:"key"`
	Field    string `json:"field,omitempty"`
	Value    string `json:"value,omitempty"`
	Caption  string `json:"caption,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	rect     image.Rectangle
}

// windowFieldState is one field as state and read report it. The
// read command also reports the row (group) the field stands
// in, the row whose button it is (of), its help, the file extensions a value
// names (pick), and its choices.
type windowFieldState struct {
	MinBytes   int                 `json:"min_bytes,omitempty"`
	MaxBytes   int                 `json:"max_bytes,omitempty"`
	WindowOnly bool                `json:"window_only,omitempty"`
	Writable   bool                `json:"writable"`
	Min        *int64              `json:"min,omitempty"`
	Max        *int64              `json:"max,omitempty"`
	Inherit    bool                `json:"inherit,omitempty"`
	Default    *string             `json:"default,omitempty"`
	Absent     *int64              `json:"absent,omitempty"`
	Key        string              `json:"key"`
	Label      string              `json:"label,omitempty"`
	Kind       string              `json:"kind"`
	Value      string              `json:"value"`
	Choice     string              `json:"choice,omitempty"`
	Enabled    bool                `json:"enabled"`
	Focus      bool                `json:"focus,omitempty"`
	Group      string              `json:"group,omitempty"`
	Of         string              `json:"of,omitempty"`
	Help       string              `json:"help,omitempty"`
	Pick       []string            `json:"pick,omitempty"`
	Choices    []windowChoiceState `json:"choices,omitempty"`
}

// windowChoiceState is one choice of a field: the value set takes,
// its label, its name in the game's files, and whether the field shows it but refuses it.
type windowChoiceState struct {
	Value int64  `json:"value"`
	Label string `json:"label"`
	Also  string `json:"also,omitempty"`
	Shut  bool   `json:"shut,omitempty"`
}

func writableField(f InspectionField) bool {
	return !f.ReadOnly && !f.WindowOnly && !(f.Action && f.Of != "" && f.Key == f.Of+modChoose)
}

// fieldState is field f, named key, as state and read report it, its
// input holding value; page adds what read reports of a page's field.
func (e *MapEditor) fieldState(f InspectionField, key, value string, page bool) windowFieldState {
	s := windowFieldState{Key: key, Label: e.mcpDisplay(f.Label), Kind: fieldKind(f), Value: e.mcpDisplay(value), Enabled: !f.ReadOnly}
	dialogue := f.Action && f.Dialogue.Name != ""
	s.WindowOnly = f.WindowOnly || dialogue
	s.Writable = writableField(f) && (!dialogue || e.shownDialogue(e.modFieldScope(), f.Key) >= 0)
	if f.Bounds != nil {
		s.Min, s.Max = &f.Bounds[0], &f.Bounds[1]
		if s.Kind == "text" {
			s.Kind = "number"
		}
	}
	if f.ByteBounds != nil {
		s.MinBytes, s.MaxBytes = f.ByteBounds[0], f.ByteBounds[1]
	}
	if f.Inherit || f.Text && f.Inherited != "" {
		value := e.mcpDisplay(f.Inherited)
		s.Inherit, s.Default = true, &value
		if !f.Text {
			s.Absent = &f.Absent
		}
	}
	if s.Kind == "choice" {
		for _, c := range f.Choices {
			if strconv.FormatInt(c.Value, 10) == strings.TrimSpace(s.Value) {
				s.Choice = e.mcpDisplay(c.Label)
			}
		}
	}
	if !page {
		return s
	}
	s.Group, s.Of, s.Help, s.Pick = e.mcpDisplay(f.Group), f.Of, e.mcpDisplay(f.Meaning), f.Pick
	if f.ReadOnly && len(f.Lines) > 0 {
		var lines []string
		for _, l := range f.Lines {
			lines = append(lines, e.mcpDisplay(l.Text))
		}
		s.Value = strings.Join(lines, "\n")
	}
	for _, c := range f.Choices {
		s.Choices = append(s.Choices, windowChoiceState{Value: c.Value, Label: e.mcpDisplay(c.Label), Also: e.mcpDisplay(c.Also), Shut: slices.Contains(f.Shut, c.Value)})
	}
	return s
}

// windowFieldIDs are the keys the window commands name the popup's fields
// by: the field's key, with #n for its n-th field of that key from the second.
func (e *MapEditor) windowFieldIDs() []string {
	seen := map[string]int{}
	ids := make([]string, len(e.obj.fields))
	for i, f := range e.obj.fields {
		seen[f.Key]++
		ids[i] = f.Key
		if n := seen[f.Key]; n > 1 {
			ids[i] = f.Key + "#" + strconv.Itoa(n)
		}
	}
	return ids
}

// windowField is the field of id, -1 for none; the dialogue window also
// answers line.text and line.speaker for the line on show.
func (e *MapEditor) windowField(id string) int {
	if _, _, ok := e.objectSpec(); !ok {
		return -1
	}
	if e.messagePage != 0 && (id == DialogueLineText || id == DialogueLineSpeaker) {
		return e.DialogueField(id)
	}
	return slices.Index(e.windowFieldIDs(), id)
}

func fieldKind(f InspectionField) string {
	switch {
	case f.Action:
		return "action"
	case len(f.Choices) > 0 && !f.Text:
		return "choice"
	case f.Text:
		return "text"
	case f.ReadOnly:
		return "line"
	}
	return "number"
}

// windowFields are the popup's shown fields.
func (e *MapEditor) windowFields() []windowFieldState {
	out := []windowFieldState{}
	if _, _, ok := e.objectSpec(); !ok || e.objectHidden {
		return out
	}
	ids := e.windowFieldIDs()
	for i, f := range e.obj.fields {
		if !e.messageFieldShown(i) || !e.shownUnitField(i) {
			continue
		}
		value := ""
		if i < len(e.obj.buf) {
			value = e.obj.buf[i]
		}
		s := e.fieldState(f, ids[i], value, false)
		s.Focus = e.obj.focus == i
		out = append(out, s)
	}
	return out
}

// popupButtonKey is the key of button n of the popup's button row.
func (e *MapEditor) popupButtonKey(n int) string {
	w := e.windowRules()
	switch {
	case w.buttons != nil && e.modConfirm != "":
		return []string{"confirm", "back"}[min(n, 1)]
	case w.buttons != nil:
		if b := w.buttons(e); n < len(b) {
			return b[n].action
		}
	case n == 0:
		return "apply"
	case n == 1:
		return "cancel"
	case n == 2 && e.unitWindowShown():
		return "reset"
	case n == 2 && e.messagePage != 0 && e.dialog != nil && !e.dialog.fresh:
		return "delete"
	}
	return "button." + strconv.Itoa(n)
}

// windowControls are the shown popup's pressable controls: its button row,
// each row button by the action it does (in W by the host key it sends,
// with its value) and each action field.
func (e *MapEditor) windowControls() []windowControl {
	s, _, ok := e.objectSpec()
	if !ok || e.objectHidden {
		return nil
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	ids := e.windowFieldIDs()
	var out []windowControl
	if e.unitWindowShown() && !l.SwitchButton.Empty() {
		key := "compact"
		if e.unitSummaryOpen {
			key = "details"
		}
		out = append(out, windowControl{Key: key, Caption: e.mcpDisplay(s.SwitchButton), rect: l.SwitchButton})
	}
	for n, r := range l.Buttons {
		c := windowControl{Key: e.popupButtonKey(n), rect: r}
		if n < len(s.Disabled) {
			c.Disabled = s.Disabled[n]
		}
		if n < len(s.Buttons) {
			c.Caption = e.mcpDisplay(s.Buttons[n])
		}
		out = append(out, c)
	}
	for _, rr := range l.Rows {
		row := s.Rows[rr.Index]
		field, hasField := e.obj.rowField[rr.Index]
		if hasField && field >= 0 && field < len(e.obj.fields) && e.obj.fields[field].Action {
			continue
		}
		acts := e.obj.rowActs[rr.Index]
		for k, r := range rr.Buttons {
			if k >= len(acts) {
				continue
			}
			c := windowControl{Key: acts[k], rect: r}
			if hasField && field >= 0 && field < len(ids) {
				c.Field = ids[field]
			}
			if w := e.windowRules(); w.source != "" {
				c.Key, c.Value = w.source, acts[k]
				if keys := e.obj.modKeys[rr.Index]; k < len(keys) && keys[k] != "" {
					c.Key = keys[k]
				}
				if c.Field == w.source {
					c.Key, c.Value = "remove", ""
				}
			}
			if k < len(row.Buttons) {
				c.Caption = e.mcpDisplay(row.Buttons[k])
			}
			if k < len(row.Disabled) {
				c.Disabled = row.Disabled[k]
			}
			out = append(out, c)
		}
	}
	for i, f := range e.obj.fields {
		if !f.Action || !e.messageFieldShown(i) {
			continue
		}
		if r, shown := e.FindControl(ControlQuery{Role: ControlField, N: i}); shown {
			out = append(out, windowControl{Key: ids[i], Caption: e.mcpDisplay(f.Label), Disabled: f.ReadOnly, rect: r})
		}
	}
	return out
}

// windowClick is a left click at the centre of r, as the pointer tool's
// click makes it, run at once.
func (e *MapEditor) windowClick(r image.Rectangle) {
	in := e.mcp.input
	in.CursorX, in.CursorY, in.WheelY = (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2, 0
	in.PrimaryDown, in.SecondaryDown, in.MiddleDown = true, false, false
	now := time.Now()
	e.Pointer(in, now)
	in.PrimaryDown = false
	e.Pointer(in, now)
	e.mcp.input, e.mcp.cursor = in, true
}

type pressArgs struct {
	Key   string
	Field string
	Value string
}

// commandPress clicks the shown control of key, of field and value where
// given.
func (e *MapEditor) commandPress(a pressArgs) (editorChange, error) {
	controls := e.windowControls()
	if len(controls) == 0 {
		return editorChange{}, words.Refuse("editor.refusal.no_popup_open")
	}
	var keys []string
	for _, c := range controls {
		if c.Key != a.Key || a.Field != "" && c.Field != a.Field || a.Value != "" && c.Value != a.Value {
			if !slices.Contains(keys, c.Key) {
				keys = append(keys, c.Key)
			}
			continue
		}
		if c.Disabled {
			return editorChange{}, words.Refuse("editor.refusal.control_disabled", a.Key)
		}
		before := e.doc
		e.windowClick(c.rect)
		return editorChange{doc: changedDoc(before, e.doc)}, nil
	}
	if ch, ok, err := e.pressModField(a); ok {
		return ch, err
	}
	return editorChange{}, words.Refuse("editor.refusal.popup_shows_no_control", a.Key, strings.Join(keys, ", "))
}

// pressModField presses a mod window action field or row button that is not
// laid out, as a click on its button does.
func (e *MapEditor) pressModField(a pressArgs) (editorChange, bool, error) {
	if e.windowRules().action == nil || e.objectHidden {
		return editorChange{}, false, nil
	}
	before := e.doc
	for i, f := range e.obj.fields {
		if f.Key != a.Key || !f.Action || f.ReadOnly || a.Field != "" && a.Field != f.Of || a.Value != "" && a.Value != f.TextValue {
			continue
		}
		if err := e.applyModField(); err != nil {
			return editorChange{}, true, err
		}
		if len(f.Pick) > 0 {
			e.obj.focus = i
			e.askPathQuestion(e.modPickQuestion(f))
			return editorChange{doc: changedDoc(before, e.doc)}, true, nil
		}
		if err := e.modAction(f.Key, f.TextValue); err != nil {
			return editorChange{}, true, err
		}
		return editorChange{doc: changedDoc(before, e.doc)}, true, nil
	}
	return editorChange{}, false, nil
}

// changedDoc is after when a control replaced the document, else nil.
func changedDoc(before, after *InspectionDocument) *InspectionDocument {
	if after != before {
		return after
	}
	return nil
}

type popupFieldArgs struct {
	Key   string
	Value string
}

func (e *MapEditor) decodeSetPopupField(raw json.RawMessage) (popupFieldArgs, error) {
	return decodeArgs[popupFieldArgs](raw, mapKeys("key value"))
}

// commandSetPopupField sets a field of the shown popup as the person does: a
// choice by a click on the field and on its drop-down row (through the
// groups that hold it), a text or number by a click on the field and typed
// text over its whole content. W applies the field as its Enter does; any
// other popup keeps it as a draft its Apply writes.
func (e *MapEditor) commandSetPopupField(a popupFieldArgs) (change editorChange, err error) {
	i := e.windowField(a.Key)
	if i < 0 {
		var ids []string
		for _, f := range e.windowFields() {
			ids = append(ids, f.Key)
		}
		return editorChange{}, words.Refuse("editor.refusal.popup_shows_no_field", a.Key, strings.Join(ids, ", "))
	}
	f := e.obj.fields[i]
	if f.ReadOnly || f.Action {
		return editorChange{}, words.Refuse("editor.refusal.field_takes_no_value", a.Key)
	}
	r, shown := e.FindControl(ControlQuery{Role: ControlField, N: i})
	if !shown {
		return editorChange{}, words.Refuse("editor.refusal.field_shown", a.Key)
	}
	if e.windowRules().commitField != nil {
		buf := &e.obj.buf[i]
		value, focus, input := *buf, e.obj.focus, e.input
		defer func() {
			if err != nil && i < len(e.obj.buf) && buf == &e.obj.buf[i] {
				*buf, e.obj.focus, e.input = value, focus, input
			}
		}()
	}
	before := e.doc
	if fieldKind(f) == "choice" {
		if err := e.chooseFieldValue(i, r, a.Value); err != nil {
			return editorChange{}, err
		}
		return editorChange{doc: changedDoc(before, e.doc)}, nil
	}
	r.Min.X = max(r.Min.X, r.Max.X-4)
	e.windowClick(r)
	if !e.objectTyping() || e.obj.focus != i {
		return editorChange{}, words.Refuse("editor.refusal.field_takes_no_typing", a.Key)
	}
	_ = e.Key("selectall")
	if a.Value == "" {
		_ = e.Key("backspace")
	} else {
		e.TextInput(a.Value)
	}
	if commit := e.windowRules().commitField; commit != nil {
		if err := commit(e); err != nil {
			return editorChange{}, err
		}
	}
	return editorChange{doc: changedDoc(before, e.doc)}, nil
}

// chooseFieldValue opens field i's drop-down by a click on r and chooses the
// choice whose number or label is value.
func (e *MapEditor) chooseFieldValue(i int, r image.Rectangle, value string) error {
	f := e.obj.fields[i]
	k, err := e.fieldChoice(f, value)
	if err != nil {
		return err
	}
	if k < 0 {
		var names []string
		for n, c := range f.Choices {
			if n == 32 {
				names = append(names, "...")
				break
			}
			names = append(names, fmt.Sprintf("%d %s", c.Value, e.mcpDisplay(c.Label)))
		}
		return words.Refuse("editor.refusal.field_has_no_choice", f.Key, value, strings.Join(names, ", "))
	}
	v := f.Choices[k].Value
	if e.obj.open != i {
		e.windowClick(r)
	}
	if e.obj.open != i {
		return words.Refuse("editor.refusal.field_opened_no_drop", f.Key)
	}
	for range 4 {
		l := &e.obj.choices
		if row := slices.IndexFunc(l.entries, func(en choiceListEntry) bool { return en.index == k }); row >= 0 {
			return e.chooseFieldChoice(i, k, row)
		}
		row := slices.IndexFunc(l.entries, func(en choiceListEntry) bool {
			return en.index < 0 && len(en.path) > len(l.path) && choicePathHolds(f, en.path, v)
		})
		if row < 0 {
			break
		}
		e.chooseObjectChoice(row)
	}
	e.obj.open = -1
	return words.Refuse("editor.refusal.drop_down_field_does", f.Key, value)
}

// choicePathHolds reports that the group list path leads to choice value:
// a group of its own, a block's head groups, or a block and head.
func choicePathHolds(f InspectionField, path []int, value int64) bool {
	g := f.Groups[path[len(path)-1]]
	for n, o := range f.Groups {
		lead := n == path[0]
		if len(path) == 1 && g.Head != "" {
			lead = o.Block == g.Block
		}
		if len(path) == 2 {
			lead = o.Block == g.Block && o.Head == g.Head
		}
		if lead && slices.Contains(o.Values, value) {
			return true
		}
	}
	return false
}

// openModWindow opens W as its key does, when it is not shown.
func (e *MapEditor) openModWindow() error {
	if e.ModWindowOpen() && !e.objectHidden {
		return nil
	}
	e.message = ""
	if err := e.keyWorkspace("package"); err != nil {
		return err
	}
	if !e.ModWindowOpen() {
		return words.Refuse("editor.refusal.mod_window_does_open", e.mcpDisplay(e.message))
	}
	return nil
}

// NextModPage opens W, and turns an open one to its next page: how a driver
// walks the pages, which the person shows by their tabs.
func (e *MapEditor) NextModPage() error {
	if !e.ModWindowOpen() {
		return e.openModWindow()
	}
	e.turnModPage(-1)
	return nil
}

func (e *MapEditor) decodeModPage(raw json.RawMessage) (string, error) {
	a, err := decodeArgs[struct{ Name string }](raw, mapKeys("name"))
	return a.Name, err
}

// modPageNames are the names of W's pages shown, in tab order.
func (e *MapEditor) modPageNames() []string {
	var out []string
	for _, p := range e.modPages() {
		out = append(out, modPageWords[p].name)
	}
	return out
}

// modPageAliases are other names of W's pages.
var modPageAliases = map[string]string{"companions": "characters", "world map": "worldmap"}

// commandModPage shows W's page name as a click on its tab does.
func (e *MapEditor) commandModPage(name string) (editorChange, error) {
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	names := e.modPageNames()
	at := slices.Index(names, name)
	if at < 0 {
		if alias, ok := modPageAliases[name]; ok {
			at = slices.Index(names, alias)
		}
	}
	if at < 0 {
		return editorChange{}, words.Refuse("editor.refusal.mod_window_shows_no", name, strings.Join(names, ", "))
	}
	if e.modPage != e.modPages()[at] {
		e.turnModPage(at)
	}
	if e.modPage != e.modPages()[at] {
		return editorChange{}, words.Refuse("editor.refusal.page_stays", e.mcpDisplay(e.obj.note))
	}
	return editorChange{}, nil
}

type newModArgs struct {
	ID    string
	Title string
	Game  string
}

func (e *MapEditor) decodeNewMod(raw json.RawMessage) (newModArgs, error) {
	a, err := decodeArgs[newModArgs](raw, mapKeys("id title ?game"))
	if err == nil {
		a.Game, err = e.takeNewGame(a.Game)
	}
	return a, err
}

// commandNewMod creates a mod as W's start page does: its game, its id and title
// fields, then Create. Unsaved work of the game left refuses the call.
func (e *MapEditor) commandNewMod(a newModArgs) (editorChange, error) {
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	if e.currentModStatus().Open {
		return editorChange{}, words.Refuse("editor.refusal.mod_open_mod_window")
	}
	before := e.doc
	if a.Game != e.gameNow() {
		if e.unsaved() {
			return editorChange{}, words.Refuse("editor.refusal.game_unsaved", e.gameHost.GameName(a.Game))
		}
		if err := e.modAction("folder-open", newModOfGame(a.Game)); err != nil {
			return editorChange{}, err
		}
	}
	values := [][2]string{{"id", a.ID}}
	if a.Title != "" {
		values = append(values, [2]string{"title", a.Title})
	}
	for _, v := range append(values, [2]string{"newmod", ""}) {
		if err := e.modAction(v[0], v[1]); err != nil {
			return editorChange{}, err
		}
	}
	if !e.currentModStatus().Open && e.modConfirm == "" {
		return editorChange{}, words.Refuse("editor.refusal.no_mod_was_created", e.mcpDisplay(e.obj.note+e.message))
	}
	return editorChange{doc: changedDoc(before, e.doc)}, nil
}

type addMapArgs struct {
	Path string
	missionPlaceArgs
}

func (e *MapEditor) decodeAddMapToMod(raw json.RawMessage) (addMapArgs, error) {
	a, err := decodeArgs[addMapArgs](raw, mapKeys("path kind ?number ?after ?class ?sex"))
	if err != nil {
		return a, err
	}
	switch {
	case !slices.Contains([]string{"guest", "replace", "draft"}, a.Kind):
		return a, words.Refuse("editor.refusal.kind_guest_replace_draft")
	case a.Kind == "replace" && a.Number <= 0:
		return a, words.Refuse("editor.refusal.replacement_names_mission_number")
	case a.Kind != "replace" && a.Number != 0:
		return a, words.Refuse("editor.refusal.number_goes_kind_replace")
	}
	return a, a.checkPlace()
}

// modMapPaths are the mod paths of the maps W's Maps page offers to
// make missions of.
func (e *MapEditor) modMapPaths() []string {
	host, ok := Seam[InspectionModMapActions](e.modEdits())
	if !ok {
		return nil
	}
	actions, _ := host.ModMapActions()
	var out []string
	for _, a := range actions {
		for _, b := range a.Buttons {
			if !slices.Contains(out, b.Value) {
				out = append(out, b.Value)
			}
		}
	}
	return out
}

// commandAddMapToMod adds a map to the open mod as W's Maps page does: a
// map file of the computer through Add maps, then the map's make button.
// path names a map the page offers, or a map file to add first.
func (e *MapEditor) commandAddMapToMod(a addMapArgs) (editorChange, error) {
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	if !e.currentModStatus().Open {
		return editorChange{}, words.Refuse("editor.refusal.no_mod_open_new")
	}
	if !e.pageRules().missions {
		e.turnModPage(slices.Index(e.modPages(), modPageFields))
	}
	before := e.doc
	rel := a.Path
	known := e.modMapPaths()
	if !slices.Contains(known, rel) {
		if err := e.modAction("addmaps", a.Path); err != nil {
			return editorChange{}, err
		}
		added := slices.DeleteFunc(e.modMapPaths(), func(p string) bool { return slices.Contains(known, p) })
		if len(added) != 1 {
			return editorChange{}, words.Refuse("editor.refusal.added_no_map_mod", a.Path)
		}
		rel = added[0]
	}
	var ch editorChange
	var err error
	switch {
	case a.Kind == "guest" && a.After != 0:
		a.Mission = rel
		ch, err = e.commandPlaceMission(a.missionPlaceArgs)
	case a.Kind == "guest":
		err = e.modAction("makemission", rel)
	case a.Kind == "replace":
		err = e.modAction("makemission", strconv.Itoa(a.Number)+"|"+rel)
	}
	if err != nil {
		return editorChange{}, err
	}
	if ch.detail == nil {
		ch.detail = map[string]any{}
	}
	ch.doc, ch.detail["map"] = changedDoc(before, e.doc), rel
	return ch, nil
}

// ModMissionDraft is the kind of a map of the mod that no mission row names.
const ModMissionDraft = "draft"

// ModMissionCampaign is the kind of a mission the campaign chain plays at
// once after the win of the mission it is placed after.
const ModMissionCampaign = "campaign"

// ModMissionPlace is a map of the open mod as a mission: its row's key, its
// map, its kind (draft, guest, replace or campaign), the number it runs as or
// replaces, and for a guest the mission whose win starts it.
// The rest is the row's route as its fields hold it: Successor the mission
// its win leads to (-1 none; nil keeps the install's), Landing the landing
// field's choice, Guest, Chapter and Gold a guest companion's, Party a guest
// party's members, Title its title in the page's language.
type ModMissionPlace struct {
	Key, Map, Kind string
	Number, After  int
	Class, Sex     string
	Fields         []ModField
	Successor      *int
	// Links are its successors by the starting hero, in place of Successor;
	// Heroes, of a place to take, the heroes whose link from After it stands
	// on (0 every hero's).
	Links                []ModHeroLink
	Heroes               HeroAudience
	Title                string
	Landing              int
	Guest, Chapter, Gold int
	Party                []ModPartyMember
	Adjust               []ModAdjustment
	// Passage and MapPoint are the row's passage and world-map point as it
	// states them; empty and nil for none. BriefingScreen is the screen the
	// passage draws first.
	Passage        string
	BriefingScreen string
	MapPoint       *ModMapPoint
	// RoadFrom is the mission the row's road starts from, 0 for none.
	RoadFrom int
}

// ModHeroLink is the mission a win leads the starting heroes of Class and Sex
// to, in the mission row's words; no word is every other hero.
type ModHeroLink struct {
	Mission    int
	Class, Sex string
}

// ModMapPoint is a row's map-point: a registry object counted from 1, the
// description's record, or a stated point and rectangle.
type ModMapPoint struct {
	Object      int
	Record      bool
	Point, Rect []int
}

// ModMissionPoint is a table of the open mod that moves mission Number to a
// world-map point and holds no mission.
type ModMissionPoint struct {
	Number   int
	MapPoint ModMapPoint
}

// data is p as a read of the missions gives it.
func (p ModMapPoint) data() map[string]any {
	point := map[string]any{}
	if p.Object != 0 {
		point["object"] = p.Object
	}
	if p.Record {
		point["record"] = true
	}
	if p.Point != nil {
		point["point"], point["rect"] = p.Point, p.Rect
	}
	return point
}

// ModPartyMember is a member of a guest party: its character key, whether it
// is the waiting party's own hero, and its level (0 the character's own).
type ModPartyMember struct {
	MainClass, MainSex string
	Character          string
	Hero               bool
	Level              int
}

// ModAdjustment is one character a row's adjust changes: his catalog key, or
// Hero; each number it changes by its key, as the page shows it ("45" sets,
// "+10" adds); and the items he wears and takes into his pack.
type ModAdjustment struct {
	MainClass, MainSex string
	Character          string
	Hero               bool
	Numbers            []ModAdjustNumber
	Wear, Pack         []string
}

// ModAdjustNumber is one number of an adjustment: its key and value.
type ModAdjustNumber struct{ Key, Value string }

// ModField is one field a write sets: its key and value as the page's field
// takes them.
type ModField struct{ Key, Value string }

// ModMissionPlacer is the optional host seam of the mission tools and of
// state's missions: the open mod's maps as missions, the change of one's
// kind and place as the Maps page makes it, and the write of several
// fields of one mission row as one edit.
type ModMissionPlacer interface {
	ModMissionPlaces() []ModMissionPlace
	ModMissionPoints() []ModMissionPoint
	ModMissionFields(mission string) []InspectionField
	PlaceModMission(mission string, to ModMissionPlace) (*InspectionDocument, error)
	WriteModMission(mission string, fields []ModField) (*InspectionDocument, error)
}

// modMissionState is state's missions: each map of the open mod with its
// key, kind and place.
func (e *MapEditor) modMissionState() []map[string]any {
	host, ok := Seam[ModMissionPlacer](e.modEdits())
	if !ok {
		return nil
	}
	out := []map[string]any{}
	for _, p := range host.ModMissionPlaces() {
		out = append(out, e.modMissionRow(p, false))
	}
	return out
}

// modMissionRow is mission p as state's missions list it: its map, kind,
// key, number and after; route adds the row's route as a read of the missions gives
// it.
func (e *MapEditor) modMissionRow(p ModMissionPlace, route bool) map[string]any {
	row := map[string]any{"map": p.Map, "kind": p.Kind}
	if p.Key != "" {
		row["key"] = p.Key
	}
	if p.Number != 0 {
		row["number"] = p.Number
	}
	if p.After != 0 {
		row["after"] = p.After
	}
	if p.Class != "" {
		row["class"] = p.Class
	}
	if p.Sex != "" {
		row["sex"] = p.Sex
	}
	if !route || p.Kind == ModMissionDraft {
		return row
	}
	if p.Successor != nil {
		row["successor"] = *p.Successor
	}
	if len(p.Links) > 0 {
		links := []map[string]any{}
		for _, l := range p.Links {
			link := map[string]any{"mission": l.Mission}
			for k, v := range map[string]string{"class": l.Class, "sex": l.Sex} {
				if v != "" {
					link[k] = v
				}
			}
			links = append(links, link)
		}
		row["links"] = links
	}
	if p.Title != "" {
		row["title"] = e.mcpDisplay(p.Title)
	}
	row["landing"] = p.Landing
	for k, v := range map[string]int{"guest": p.Guest, "chapter": p.Chapter, "gold": p.Gold} {
		if v != 0 {
			row[k] = v
		}
	}
	mainHero := func(m map[string]any, class, sex string) {
		if class != "" {
			m["main_class"] = class
		}
		if sex != "" {
			m["main_sex"] = sex
		}
	}
	if len(p.Party) > 0 {
		party := []map[string]any{}
		for _, g := range p.Party {
			m := map[string]any{"character": g.Character}
			if g.Hero {
				m["hero"] = true
			}
			if g.Level != 0 {
				m["level"] = g.Level
			}
			mainHero(m, g.MainClass, g.MainSex)
			party = append(party, m)
		}
		row["party"] = party
	}
	if len(p.Adjust) > 0 {
		adjust := []map[string]any{}
		for _, a := range p.Adjust {
			m := map[string]any{"character": a.Character}
			if a.Hero {
				m = map[string]any{"hero": true}
			}
			for _, n := range a.Numbers {
				m[n.Key] = n.Value
			}
			for k, items := range map[string][]string{"wear": a.Wear, "pack": a.Pack} {
				if len(items) > 0 {
					m[k] = items
				}
			}
			mainHero(m, a.MainClass, a.MainSex)
			adjust = append(adjust, m)
		}
		row["adjust"] = adjust
	}
	if p.Passage != "" {
		row["passage"] = p.Passage
	}
	if p.BriefingScreen != "" {
		row["briefing-screen"] = p.BriefingScreen
	}
	if p.RoadFrom != 0 {
		row["road-from"] = p.RoadFrom
	}
	if mp := p.MapPoint; mp != nil {
		row["map_point"] = mp.data()
	}
	return row
}

type missionPlaceArgs struct {
	Mission string
	Kind    string
	Number  int
	After   int
	Fields  []ModField
	linkWords
}

func (e *MapEditor) decodePlaceMission(raw json.RawMessage) (missionPlaceArgs, error) {
	a, err := decodeArgs[missionPlaceArgs](raw, mapKeys("mission kind ?number ?after ?class ?sex ?fields"))
	if err != nil {
		return a, err
	}
	return a, a.checkPlace()
}

func (a missionPlaceArgs) checkPlace() error {
	switch {
	case !slices.Contains([]string{ModMissionDraft, "guest", "replace", ModMissionCampaign}, a.Kind):
		return words.Refuse("editor.refusal.kind_draft_guest_replace_campaign")
	case a.Kind == "replace" && a.Number <= 0:
		return words.Refuse("editor.refusal.replacement_names_campaign_mission")
	case a.Kind == ModMissionDraft && (a.Number != 0 || a.After != 0 || len(a.Fields) > 0):
		return words.Refuse("editor.refusal.draft_has_no_number")
	case a.Kind == "replace" && a.After != 0:
		return words.Refuse("editor.refusal.after_goes_kind_guest")
	case a.Number < 0 || a.After < 0:
		return words.Refuse("editor.refusal.number_after_mission_numbers")
	case a.Kind == ModMissionCampaign && a.After == 0:
		return words.Refuse("editor.refusal.campaign_takes_after")
	}
	heroes, err := a.heroes()
	if err != nil {
		return err
	}
	if heroes != 0 && a.Kind != ModMissionCampaign && !(a.Kind == "guest" && a.After > 0) {
		return words.Refuse("editor.refusal.heroes_take_mission_place")
	}
	return missionFieldKeys(a.Fields)
}

// commandPlaceMission changes a map's kind and place in the open mod as W's
// Maps page does on that mission, and shows W's page again.
func (e *MapEditor) commandPlaceMission(a missionPlaceArgs) (editorChange, error) {
	heroes, err := a.heroes()
	if err != nil {
		return editorChange{}, err
	}
	return e.modMissionEdit(func(host ModMissionPlacer) (*InspectionDocument, error) {
		return host.PlaceModMission(a.Mission, ModMissionPlace{Kind: a.Kind, Number: a.Number, After: a.After,
			Heroes: heroes, Class: a.Class, Sex: a.Sex, Fields: a.Fields})
	}, a.Mission)
}

// modMissionEdit runs edit on the open mod's mission seam as one edit of W
// and shows W again; W opens when it is not shown. A question the host asks
// first becomes W's question about mission, and the result's asks.
func (e *MapEditor) modMissionEdit(edit func(ModMissionPlacer) (*InspectionDocument, error), mission string) (editorChange, error) {
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	if !e.currentModStatus().Open {
		return editorChange{}, words.Refuse("editor.refusal.no_mod_open_new")
	}
	host, ok := Seam[ModMissionPlacer](e.modEdits())
	if !ok {
		return editorChange{}, errNoEditHost
	}
	before := e.doc
	next, err := edit(host)
	var ask *WorkspaceConfirmation
	if errors.As(err, &ask) {
		e.askModQuestion(ask, mission)
		e.obj.focus = len(e.obj.fields)
		return editorChange{detail: map[string]any{"asks": e.modAsks("")}}, nil
	}
	if err != nil {
		return editorChange{}, err
	}
	e.modConfirm, e.modStatus = "", ""
	if next != nil && e.doc != nil {
		_ = e.adoptEdit(next, nil)
	}
	e.dropObject()
	e.loadObject()
	e.objectSpec()
	return editorChange{doc: changedDoc(before, e.doc)}, nil
}
