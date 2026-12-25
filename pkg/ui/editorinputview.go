package ui

import (
	"image"
	"image/color"
	"unicode/utf8"

	"againrom/pkg/render/textfit"
)

type editorTextSpan struct{ from, to int }

func (s editorTextSpan) lastCaret(r []rune) int {
	if s.to < len(r) && r[s.to] == '\r' {
		return s.to + 1
	}
	return s.to
}

type editorTextView struct {
	text          string
	caret, anchor int
	span          editorTextSpan
	multiline     bool
	first         int
	// scrolled keeps the view at first while the caret is elsewhere.
	scrolled bool
}

// editorTextSpans breaks s into the rune spans of its lines: a newline ends a
// line, a space is where a long line is cut when one fits, and the spans
// together cover everything but the newlines.
func editorTextSpans(s string, width int, measure func(string) int) []editorTextSpan {
	s = scrubUTF8(s)
	lines := textSpanRule.lines(lineBox{Measure: measure, Width: width}, inkRun{Text: s})
	spans := make([]editorTextSpan, len(lines))
	from, runes := 0, 0
	for i, l := range lines {
		runes += utf8.RuneCountInString(s[from:l.From])
		from = l.From
		to := runes + utf8.RuneCountInString(s[from:l.To])
		spans[i] = editorTextSpan{runes, to}
	}
	return spans
}

func (e *MapEditor) textMeasure(s string) int {
	if f := e.bodyFont(); f != nil {
		return f.Advance(s)
	}
	return 0
}

func (e *MapEditor) inputView(span editorTextSpan, multiline bool) *editorTextView {
	m, _ := e.inputModel()
	if m == nil {
		return nil
	}
	return &editorTextView{text: m.Text, caret: m.Caret, anchor: m.Anchor, span: span, multiline: multiline}
}

func (e *MapEditor) promptInputRows(width int) []popupRow {
	m, _ := e.inputModel()
	if m == nil {
		return nil
	}
	spans := editorTextSpans(m.Text, width, e.textMeasure)
	r := []rune(m.Text)
	caretLine := len(spans) - 1
	for i, span := range spans {
		if m.Caret <= span.lastCaret(r) {
			caretLine = i
			break
		}
	}
	start := max(0, caretLine-5)
	end := min(len(spans), start+6)
	var rows []popupRow
	for i := start; i < end; i++ {
		span := spans[i]
		value := string(r[span.from:span.to])
		row := popupRow{Kind: popupEdit, Value: value, Focus: i == caretLine, Edit: e.inputView(span, false)}
		row.Caret = e.textMeasure(string(r[span.from:max(span.from, min(span.to, m.Caret))]))
		rows = append(rows, row)
	}
	return rows
}

func (e *MapEditor) objectInputRows(s popupSpec) popupSpec {
	if !e.objectTyping() {
		return s
	}
	s = e.typedRows(s, func(i int) bool { f, ok := e.obj.rowField[i]; return ok && f == e.obj.focus })
	if m, _ := e.inputModel(); m != nil {
		for i := range s.Rows {
			row := &s.Rows[i]
			if f2, ok := e.obj.rowField2[i]; ok && f2 == e.obj.focus && row.Pair != nil && row.Kind == popupEdit {
				row.Pair.Edit = e.inputView(editorTextSpan{0, len([]rune(m.Text))}, false)
				row.Pair.Focus = true
			}
		}
	}
	return s
}

func (e *MapEditor) addInputRows(s popupSpec) popupSpec {
	// The variable window's rows come with their edit view.
	if e.prompt.typed == nil || e.prompt.variable != nil {
		return s
	}
	return e.typedRows(s, func(i int) bool { return s.Rows[i].Focus })
}

// typedRows is the editor's one edit field in a window: the row typed
// marks, when it is an edit, pick or multiline field, or a choice whose
// text is selected, carries the keyboard's text view and the focus.
func (e *MapEditor) typedRows(s popupSpec, typed func(int) bool) popupSpec {
	m, _ := e.inputModel()
	if m == nil {
		return s
	}
	for i := range s.Rows {
		row := &s.Rows[i]
		if !typed(i) {
			continue
		}
		if row.Kind == popupEdit || row.Kind == popupPick || row.Kind == popupMultiline || row.Kind == popupChoice && m.Caret != m.Anchor {
			row.Edit = e.inputView(editorTextSpan{0, len([]rune(m.Text))}, row.Kind == popupMultiline)
			row.Edit.first, row.Edit.scrolled = row.First, row.Scrolled
			row.Focus = true
		}
	}
	return s
}

func (v *editorTextView) spans(box image.Rectangle, f *editorFace) ([]editorTextSpan, int) {
	if !v.multiline {
		return []editorTextSpan{v.span}, 0
	}
	spans := editorTextSpans(v.text, box.Dx()-8, func(s string) int { return f.Advance(s) })
	r := []rune(v.text)
	visible := max(1, (box.Dy()-8)/fontHeight(f, 15))
	line := len(spans) - 1
	for i, span := range spans {
		if v.caret <= span.lastCaret(r) {
			line = i
			break
		}
	}
	start := max(0, min(v.first, len(spans)-visible))
	if v.scrolled {
		return spans[start:min(len(spans), start+visible)], start
	}
	if line < start {
		start = line
	}
	if line >= start+visible {
		start = line - visible + 1
	}
	return spans[start:min(len(spans), start+visible)], start
}

func (v *editorTextView) lineOffsets(span editorTextSpan, box image.Rectangle, f *editorFace) (string, int, int, int, int) {
	r := []rune(v.text)
	lo, hi := min(v.caret, v.anchor), max(v.caret, v.anchor)
	measure := func(at int) int { return f.Advance(string(r[span.from:max(span.from, min(span.to, at))])) }
	caret := measure(v.caret)
	shift := 0
	if !v.multiline {
		shift = max(0, caret-(box.Dx()-12))
	}
	return string(r[span.from:span.to]), caret - shift, measure(lo) - shift, measure(hi) - shift, shift
}

// shownRun is the part of span a one-line field shows with its text moved
// left by shift: the characters that lie wholly between left and right, x
// being where the first starts. The field draws only these, so it cuts no
// character at its edges, where a cut one may show no pixel at all.
func (v *editorTextView) shownRun(span editorTextSpan, f *editorFace, shift, left, right int) (string, int) {
	r := []rune(v.text)
	at := func(i int) int { return f.Advance(string(r[span.from:i])) - shift }
	from := span.from
	for from < span.to && at(from) < left {
		from++
	}
	to := from
	for to < span.to && at(to+1) <= right {
		to++
	}
	return string(r[from:to]), at(from)
}

// drawEditRow is the editor's one text field painter: the typed input
// while row carries its text view, else the field's well with its value, or
// its hint while empty, a value longer than the field ending in an ellipsis
// at the room rowFull measures.
func drawEditRow(dst *image.RGBA, body *editorFace, row popupRow, box image.Rectangle, ink popupInk, value color.RGBA) {
	if row.Focus && dst != nil {
		// A focused field is framed in the caret's white, a mark a hovered
		// control does not carry.
		defer drawFrame(dst, frameSpec{Kind: frameOutline, Rect: box, Border: editCaret})
	}
	if row.Edit != nil {
		drawEditorInput(dst, body, row, box, ink, value)
		return
	}
	drawEditField(dst, editField{Rect: box, TextH: fontHeight(body, 15), Focus: row.Focus, Phase: true, Caret: row.Caret}, func(at image.Point) {
		if body == nil {
			return
		}
		shown, hint := editFieldText(body, row, box)
		if hint {
			value = ink.Hint
		}
		body.Draw(dst.SubImage(box.Inset(2)).(*image.RGBA), shown, at.X, at.Y, value)
	})
}

func editFieldText(body *editorFace, row popupRow, box image.Rectangle) (string, bool) {
	room := box.Dx() - 2 - editTextX
	if row.Value == "" {
		return editorClip(body, row.Hint, room), true
	}
	if body == nil {
		return row.Value, false
	}
	if row.FitEdit {
		return editorClip(body, row.Value, room), false
	}
	// A value too long for its field keeps its start and its end.
	return textfit.Spec{Measure: body.Advance, Unit: textfit.Rune, Side: textfit.Middle}.Fit(row.Value, room), false
}

func drawEditorInput(dst *image.RGBA, f *editorFace, row popupRow, box image.Rectangle, ink popupInk, value color.RGBA) {
	v := row.Edit
	if f == nil {
		if v.multiline {
			drawFrame(dst, panelFrame(box, ink.Ground, ink.Edge))
		} else {
			drawEditField(dst, editField{Rect: box, TextH: 15, Focus: row.Focus, Phase: true, Caret: row.Caret}, nil)
		}
		return
	}
	spans, _ := v.spans(box, f)
	if !v.multiline {
		label, caret, lo, hi, shift := v.lineOffsets(spans[0], box, f)
		drawEditField(dst, editField{Rect: box, TextH: fontHeight(f, 15), Focus: row.Focus, Phase: true, Caret: caret, SelFrom: lo, SelTo: hi}, func(at image.Point) {
			clip := dst.SubImage(box.Inset(2)).(*image.RGBA)
			if label == "" && row.Hint != "" {
				shown, _ := editFieldText(f, row, box)
				f.Draw(clip, shown, at.X, at.Y, ink.Hint)
				return
			}
			if row.FitEdit && shift == 0 && max(caret, hi) <= box.Dx()-2-editTextX-f.Advance(textfit.Mark) {
				shown, _ := editFieldText(f, row, box)
				f.Draw(clip, shown, at.X, at.Y, value)
				return
			}
			left := 2 - editTextX
			if row.FitEdit && shift > 0 {
				f.Draw(clip, textfit.Mark, at.X, at.Y, value)
				left = f.Advance(textfit.Mark)
			}
			shown, x := v.shownRun(spans[0], f, shift, left, box.Dx()-2-editTextX)
			f.Draw(clip, shown, at.X+x, at.Y, value)
		})
		return
	}
	clip := box.Inset(3)
	panel := panelFrame(box, ink.Ground, ink.Edge)
	look := &editLook{Plain: true, Panel: &panel, Clip: clip, CaretInk: value}
	y := box.Min.Y + 4
	lo, hi := min(v.caret, v.anchor), max(v.caret, v.anchor)
	runes := []rune(v.text)
	type line struct {
		label string
		y     int
	}
	var lines []line
	for _, span := range spans {
		label, caret, from, to, _ := v.lineOffsets(span, box, f)
		if lo != hi && hi > span.to && lo <= span.to {
			to += 5
		}
		var s editSpan
		if to > from {
			s.Sel = image.Rect(box.Min.X+4+from, y, box.Min.X+4+to, y+fontHeight(f, 15))
		}
		if row.Focus && v.caret >= span.from && v.caret <= span.lastCaret(runes) {
			s.Caret = image.Rect(box.Min.X+4+caret, y, box.Min.X+5+caret, y+fontHeight(f, 15))
		}
		look.Spans = append(look.Spans, s)
		lines = append(lines, line{label, y})
		y += fontHeight(f, 15)
	}
	drawEditField(dst, editField{Rect: box, Look: look}, func(image.Point) {
		pic := dst.SubImage(clip).(*image.RGBA)
		for _, l := range lines {
			f.Draw(pic, l.label, box.Min.X+4, l.y, value)
		}
	})
}

func (v *editorTextView) hit(p image.Point, box image.Rectangle, f *editorFace) int {
	if f == nil {
		return v.span.to
	}
	spans, _ := v.spans(box, f)
	line := 0
	if v.multiline {
		line = max(0, min(len(spans)-1, (p.Y-box.Min.Y-4)/fontHeight(f, 15)))
	}
	span := spans[line]
	_, _, _, _, shift := v.lineOffsets(span, box, f)
	x := p.X - box.Min.X - 4 + shift
	r, used := []rune(v.text), 0
	for at := span.from; at < span.to; at++ {
		w := f.Advance(string(r[at]))
		if x < used+w/2 {
			return at
		}
		used += w
	}
	return span.to
}

func (e *MapEditor) inputPointer(in Input) bool {
	p := image.Pt(in.CursorX, in.CursorY)
	if e.input.drag {
		if !in.PrimaryDown {
			e.input.drag = false
			e.down, e.uiDown = false, false
			return true
		}
		if v, box := e.inputAt(p, false); v != nil {
			at := v.hit(p, box, e.bodyFont())
			if e.input.fresh && at != e.input.freshAt {
				e.input.model.Drag(e.input.freshAt, false)
				e.input.fresh = false
			}
			if !e.input.fresh {
				e.input.model.Drag(at, true)
			}
		}
		e.down = true
		return true
	}
	if !in.PrimaryDown || e.down || e.menu != "" && e.menu != searchKey || e.dropdownOpen() {
		return false
	}
	at := e.inputAt
	if e.menu == searchKey {
		// The open hit list takes every press but the field's own.
		at = func(p image.Point, press bool) (*editorTextView, image.Rectangle) {
			v, box, _ := e.searchInputAt(p, press)
			return v, box
		}
	}
	was := e.input.key
	if v, box := at(p, true); v != nil && e.modPathShown() == nil {
		press := v.hit(p, box, e.bodyFont())
		e.input.fresh, e.input.freshAt = e.input.key != was && e.input.model.Caret != e.input.model.Anchor, press
		if !e.input.fresh {
			e.input.model.Drag(press, in.Shift)
		}
		e.input.drag = true
		e.down, e.uiDown = true, false
		return true
	}
	return false
}

func (e *MapEditor) inputAt(p image.Point, press bool) (*editorTextView, image.Rectangle) {
	if e.prompt.open() {
		s, ok := e.promptSpec()
		if !ok {
			return nil, image.Rectangle{}
		}
		l := layoutPopup(s, e.font, e.bodyFont())
		var nearest *editorTextView
		var nearestBox image.Rectangle
		distance := int(^uint(0) >> 1)
		for _, rr := range l.Rows {
			row := s.Rows[rr.Index]
			if row.Edit == nil {
				continue
			}
			if p.In(rr.Control) {
				return row.Edit, rr.Control
			}
			if d := max(rr.Control.Min.Y-p.Y, p.Y-rr.Control.Max.Y); d < distance {
				distance, nearest, nearestBox = d, row.Edit, rr.Control
			}
		}
		if !press {
			return nearest, nearestBox
		}
	} else if v, box, ok := e.treeInputAt(p, press); ok {
		return v, box
	} else if v, box, ok := e.searchInputAt(p, press); ok {
		return v, box
	} else if s, _, ok := e.objectSpec(); ok && (!press || e.chromeHit(p) == popObject) {
		// A press takes an object field only where the object window is the
		// foremost window: a menu or the notice may stand over it.
		l := layoutPopup(s, e.font, e.bodyFont())
		for _, rr := range l.Rows {
			row := s.Rows[rr.Index]
			if row.Kind != popupEdit && row.Kind != popupMultiline && row.Kind != popupPick {
				continue
			}
			if field, exists := e.obj.rowField[rr.Index]; exists {
				if p.In(rr.Control) || !press && field == e.obj.focus {
					if press && field != e.obj.focus {
						if !e.leaveModField() {
							return nil, image.Rectangle{}
						}
						e.obj.focus, e.obj.open = field, -1
						row.Edit = e.inputView(editorTextSpan{0, len([]rune(e.obj.buf[field]))}, row.Kind == popupMultiline)
					}
					if row.Edit != nil {
						return row.Edit, rr.Control
					}
				}
			}
			if field2, exists := e.obj.rowField2[rr.Index]; exists && row.Pair != nil && !rr.Control2.Empty() {
				if p.In(rr.Control2) || !press && field2 == e.obj.focus {
					if press && field2 != e.obj.focus {
						if !e.leaveModField() {
							return nil, image.Rectangle{}
						}
						e.obj.focus, e.obj.open = field2, -1
						row.Pair.Edit = e.inputView(editorTextSpan{0, len([]rune(e.obj.buf[field2]))}, false)
					}
					if row.Pair.Edit != nil {
						return row.Pair.Edit, rr.Control2
					}
				}
			}
		}
	}
	return nil, image.Rectangle{}
}
