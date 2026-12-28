package ui

import (
	"againrom/pkg/ui/widgetkit"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type editorInputPolicy struct {
	multiline bool
	tabs      bool
	limit     int
	bytes     func(rune) int
}

type InspectionInputRules interface {
	InputRule(scope string, kind RecordKind, key string) (int, func(rune) int)
}

func editorNumericBytes(r rune) int {
	if strings.ContainsRune("0123456789-+", r) {
		return 1
	}
	return 0
}

func editorCoordinateBytes(r rune) int {
	if r == ',' || r == ' ' {
		return 1
	}
	return editorNumericBytes(r)
}

func editorHexBytes(r rune) int {
	if strings.ContainsRune("abcdefABCDEFxX", r) {
		return 1
	}
	return editorNumericBytes(r)
}

type editorInputState struct {
	model  TextInputState
	target *string
	key    string
	drag   bool
	// fresh marks a press that gave the field its focus: the whole text stays
	// selected unless the pointer moves on from the caret place freshAt.
	fresh   bool
	freshAt int
	// before is the model as the last editing call found it; undo and redo
	// hold the steps this input has taken, and end with the input's focus.
	before     typingStep
	undo, redo []typingStep
}

// typingStep is the text and selection an input held between two edits.
type typingStep struct {
	text          string
	caret, anchor int
}

// typingHistoryLimit bounds the steps one input remembers.
const typingHistoryLimit = 256

func stepOf(m *TextInputState) typingStep { return typingStep{m.Text, m.Caret, m.Anchor} }

// edited records the step that just changed the text, and forgets the redo
// steps it cuts off.
func (s *editorInputState) edited() {
	if s.model.Text == s.before.text {
		return
	}
	s.undo = append(s.undo, s.before)
	if len(s.undo) > typingHistoryLimit {
		s.undo = s.undo[1:]
	}
	s.redo = nil
	s.before = stepOf(&s.model)
}

// typingHistory undoes or redoes the focused input's last typing step.
func (e *MapEditor) typingHistory(redo bool) {
	m, _ := e.inputModel()
	if m == nil {
		return
	}
	from, to := &e.input.undo, &e.input.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return
	}
	step := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, stepOf(m))
	m.Text, m.Caret, m.Anchor, m.SelectedAll = step.text, step.caret, step.anchor, false
	e.input.before = step
	e.inputPropagate()
}

func (e *MapEditor) inputTarget() (*string, editorInputPolicy, string) {
	p := editorInputPolicy{limit: 1 << 20, bytes: func(r rune) int {
		if unicode.IsControl(r) {
			return 0
		}
		return utf8.RuneLen(r)
	}}
	var field *InspectionField
	scope, name := "", ""
	var kind RecordKind
	key := ""
	var target *string
	if e.pathDialog.pending != nil {
		return nil, p, key
	}
	if e.prompt.open() {
		if !e.prompt.types() {
			return nil, p, key
		}
		target = &e.prompt.path
		key = fmt.Sprintf("%d/%s/%d", e.prompt.kind, e.prompt.scope, e.prompt.field)
		rule := promptTable[e.prompt.kind].bytes
		if e.prompt.typed != nil && e.prompt.typed.fields[e.prompt.field].number {
			rule = editorNumericBytes
		}
		if rule != nil {
			p.limit, p.bytes = 64, rule
		}
		var fields []InspectionField
		if e.doc != nil {
			fields = e.promptFields()
		}
		if e.prompt.field < len(fields) {
			field = &fields[e.prompt.field]
		}
		p.multiline = e.multilinePrompt()
		scope = e.prompt.scope
	} else if e.objectTyping() {
		if e.modChosenOnly(e.obj.focus) {
			return nil, p, key
		}
		target, field = &e.obj.buf[e.obj.focus], &e.obj.fields[e.obj.focus]
		p.multiline = e.multilineField(e.obj.focus)
		p.tabs = p.multiline && e.modWindowSelected() && e.modPage == modPageScripts
		key = fmt.Sprintf("object/%d/%d/%d/%d/%d/%s", e.obj.record, e.messagePage, e.modPage, e.modChosen[e.modPage], e.obj.focus, field.Key)
		kind, _ = e.selectedRecord()
		if e.messagePage != 0 {
			scope = "pages"
		}
	} else if e.searchTyping() {
		// The bar's search field: the tree search's plain text.
		p.limit = 64
		return &e.search.text, p, searchKey
	} else if e.treeTyping() {
		// The tree's search field: plain text, no record field's rule.
		p.limit = 64
		return &e.tree.search, p, "tree"
	} else {
		return nil, p, key
	}
	if field != nil {
		if field.Action {
			return nil, p, key
		}
		name = field.Key
		if kind == "" {
			kind, _ = e.selectedRecord()
		}
		if !field.Text {
			p.limit = 64
			p.bytes = editorNumericBytes
			if scope == "metadata" || scope == "package" && name != "source" && e.windowRules().scope == nil {
				p.bytes = editorHexBytes
			}
		}
	}
	if e.doc != nil {
		if host, ok := Seam[InspectionInputRules](e.doc.Edits); ok {
			limit, bytes := host.InputRule(scope, kind, name)
			if limit > 0 {
				p.limit = limit
			}
			if bytes != nil {
				p.bytes = bytes
			}
		}
	}
	return target, p, key
}

func (p editorInputPolicy) modifiedKey(key string, ctrl, shift bool) string {
	if key == "up" || key == "down" {
		ctrl = ctrl && p.multiline
	}
	if shift {
		key = "shift+" + key
	}
	if ctrl {
		key = "ctrl+" + key
	}
	return key
}

// inputModel is the one focus of a text field: a field that gets the keyboard
// has its whole text selected, so typing replaces what it was filled with. A
// text of several lines and a field with a list keep the caret at the end. A
// window that reads its fields again leaves the caret where it was.
func (e *MapEditor) inputModel() (*TextInputState, editorInputPolicy) {
	target, p, key := e.inputTarget()
	if target == nil {
		e.input = editorInputState{}
		return nil, p
	}
	if e.input.target == nil || e.input.key != key {
		e.input = editorInputState{target: target, key: key}
		e.input.model.Reset(*target)
		if !p.multiline && !e.inputListed() {
			e.input.model.SelectAll()
		}
	} else if e.input.target = target; e.input.model.Text != *target {
		repeating := e.input.model.Repeating
		e.input.model.Reset(*target)
		e.input.model.Repeating = repeating
		e.input.undo, e.input.redo = nil, nil
	}
	e.input.before = stepOf(&e.input.model)
	e.input.model.Rules = TextInputRules{Accept: func(rune) bool { return true }}
	if e.objectTyping() && len(e.obj.fields[e.obj.focus].Choices) > 0 {
		e.input.model.Rules.AcceptBatch = func(s string) bool { return strings.TrimLeft(s, "-0123456789") == "" }
	}
	return &e.input.model, p
}

// inputListed reports that the focused field takes one of a list's values.
func (e *MapEditor) inputListed() bool {
	if e.prompt.open() {
		if e.doc == nil {
			return false
		}
		_, ok := e.promptChoiceField()
		return ok
	}
	return e.objectTyping() && len(e.obj.fields[e.obj.focus].Choices) > 0
}

func (e *MapEditor) inputChanged() {
	e.input.edited()
	e.inputPropagate()
}

func (e *MapEditor) inputPropagate() {
	*e.input.target = e.input.model.Text
	if e.obj.scripts != nil && e.objectTyping() {
		e.obj.scripts = nil
	}
	if e.input.key == searchKey {
		e.searchFollow()
	}
}

func (e *MapEditor) insertText(s string) {
	if !e.prompt.open() && !e.objectHidden && e.searchableObjectChoices() && e.dropdownOpen() && s != "" {
		e.obj.search += s
		e.obj.choice.Find(e.obj.search, e.editorSearchText)
		return
	}
	if m, _ := e.inputModel(); m != nil && s != "" {
		if m.TypeText(s) {
			e.inputChanged()
		}
	}
}

func editorPaste(m *TextInputState, p editorInputPolicy, s string) string {
	lo, hi := m.Selection()
	r := []rune(m.Text)
	used := 0
	for i, c := range r {
		if i < lo || i >= hi {
			n := p.bytes(c)
			if n <= 0 {
				n = utf8.RuneLen(c)
			}
			used += n
		}
	}
	var out strings.Builder
	for _, c := range editorSingleLine(s, p.multiline) {
		special := c == '\n' && p.multiline || c == '\t' && p.tabs
		if unicode.IsControl(c) && !special {
			continue
		}
		n := p.bytes(c)
		if special {
			n = 1
		}
		if n <= 0 {
			continue
		}
		if used+n > p.limit {
			break
		}
		out.WriteRune(c)
		used += n
	}
	return out.String()
}

func (e *MapEditor) textKey(key string) bool {
	ctrl, shift := strings.Contains(key, "ctrl+"), strings.Contains(key, "shift+")
	key = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(key, "ctrl+"), "shift+"), "ctrl+")
	if !ctrl && !shift && (key == "left" || key == "right") && e.searchableObjectChoices() && e.objectTyping() && len(e.obj.fields[e.obj.focus].Choices) > 0 {
		delta := 1
		if key == "left" {
			delta = -1
		}
		e.objectStep(delta)
		return true
	}
	switch key {
	case "left", "right", "home", "end", "up", "down", "backspace", "delete", "selectall", "copy", "cut", "paste", "textundo", "textredo":
	default:
		return false
	}
	m, policy := e.inputModel()
	if m == nil {
		return false
	}
	if key == "textundo" || key == "textredo" {
		e.typingHistory(key == "textredo")
		return true
	}
	if key == "up" || key == "down" {
		if !policy.multiline && !shift {
			return false
		}
	}
	var err error
	switch key {
	case "left", "right", "home", "end", "up", "down":
		m.Move(key, ctrl, shift)
	case "selectall":
		m.SelectAll()
	case "backspace", "delete":
		if lo, hi := m.Selection(); ctrl && lo == hi {
			m.Anchor = m.DeleteWordEdge(key == "backspace")
		}
		m.Erase(key == "backspace")
		e.inputChanged()
	case "copy", "cut":
		if m.Caret != m.Anchor {
			err = widgetkit.TextClipboard.Write(m.Selected())
			if err == nil && key == "cut" {
				m.Replace("")
				e.inputChanged()
			}
		}
	case "paste":
		var s string
		s, err = widgetkit.TextClipboard.Read()
		if err == nil {
			filtered := editorPaste(m, policy, s)
			if filtered != "" {
				m.Replace(filtered)
				e.inputChanged()
			}
		}
	}
	if err != nil {
		if e.objectTyping() {
			e.obj.note = err.Error()
		} else {
			e.message = err.Error()
		}
	}
	return true
}

func (e *MapEditor) keyText(key string) error { e.textKey(key); return nil }
