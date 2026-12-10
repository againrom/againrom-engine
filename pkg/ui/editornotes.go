package ui

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"againrom/pkg/render/text"
)

// NoteKind is what a note line is: a warning (something blocks or breaks), a
// hint (how to use the page) or information (a computed fact about the chosen
// row). NoteNone is a line that is no note, such as a list's counter.
type NoteKind uint8

const (
	NoteNone NoteKind = iota
	NoteWarning
	NoteHint
	NoteInfo
)

// noteFramePad is the space inside a notes block's frame, around its lines.
const noteFramePad = 3

// noteMeta is what a note line carries besides its text: its kind and that
// kind's tag word, the heading of the block it opens (empty for a line that
// joins the block above), and whether it continues the line above (a wrapped
// entry draws its tag once).
type noteMeta struct {
	Kind NoteKind
	Tag  string
	Head string
	Cont bool
}

// noteGroup is the lines From to To of a notes area drawn together: a framed
// block with its heading, or lines that are no notes.
type noteGroup struct {
	Head     string
	From, To int
	Framed   bool
}

// meta is line i's meta; a line with none is no note.
func (n uiNotes) meta(i int) noteMeta {
	if i < len(n.Meta) {
		return n.Meta[i]
	}
	return noteMeta{}
}

// groups parts the lines into the framed blocks and the plain lines between.
func (n uiNotes) groups() []noteGroup {
	var out []noteGroup
	for i := range n.Lines {
		m := n.meta(i)
		if m.Kind == NoteNone {
			out = append(out, noteGroup{From: i, To: i + 1})
			continue
		}
		if last := len(out) - 1; last >= 0 && out[last].Framed && m.Head == "" {
			out[last].To = i + 1
			continue
		}
		out = append(out, noteGroup{Head: m.Head, From: i, To: i + 1, Framed: true})
	}
	return out
}

// noteGap is the space above a notes block and between two blocks: half a line.
func noteGap(pitch int) int { return pitch / 2 }

// height is the group's height; a framed block stands a gap below what is above.
func (g noteGroup) height(pitch int) int {
	h := (g.To - g.From) * pitch
	if !g.Framed {
		return h
	}
	h += noteGap(pitch) + 2*noteFramePad
	if g.Head != "" {
		h += pitch
	}
	return h
}

// height is the notes area's height; no lines take none.
func (n uiNotes) height(pitch int) int {
	h := 0
	for _, g := range n.groups() {
		h += g.height(pitch)
	}
	return h
}

// tagWidth is the column the kind tags take at the start of a framed line.
func (n uiNotes) tagWidth(body *text.Font) int {
	w := 0
	for _, m := range n.Meta {
		if m.Kind != NoteNone && m.Tag != "" && body != nil {
			w = max(w, body.Advance(m.Tag))
		}
	}
	if w > 0 {
		w += 12
	}
	return w
}

// foldMeta is the meta of the lines left when the first fold lines go to the
// title's help: the block the first left line belongs to keeps its heading
// and its tag.
func (n uiNotes) foldMeta(fold int) []noteMeta {
	if fold >= len(n.Meta) {
		return nil
	}
	head := ""
	for _, m := range n.Meta[:fold] {
		if m.Kind != NoteNone && m.Head != "" {
			head = m.Head
		}
	}
	rest := slices.Clone(n.Meta[fold:])
	if first := &rest[0]; first.Kind != NoteNone {
		first.Cont = false
		if first.Head == "" {
			first.Head = head
		}
	}
	return rest
}

// noteHeadBox is a block's heading band and its words.
type noteHeadBox struct {
	Band image.Rectangle
	Head string
}

// place adds the notes' boxes to l from y on, between left and right, and
// returns the y under them.
func (n uiNotes) place(l *popupLayout, left, right, y, pitch int) int {
	for _, g := range n.groups() {
		if !g.Framed {
			for i := g.From; i < g.To; i++ {
				l.Notes = append(l.Notes, image.Rect(left, y, right, y+pitch))
				y += pitch
			}
			continue
		}
		y += noteGap(pitch)
		top := y
		l.NoteFrames = append(l.NoteFrames, image.Rect(left, top, right, top+g.height(pitch)-noteGap(pitch)))
		if g.Head != "" {
			l.NoteHeads = append(l.NoteHeads, noteHeadBox{Band: image.Rect(left, top, right, top+pitch), Head: g.Head})
			y += pitch
		}
		y += noteFramePad
		for i := g.From; i < g.To; i++ {
			l.Notes = append(l.Notes, image.Rect(left+noteFramePad, y, right-noteFramePad, y+pitch))
			y += pitch
		}
		y += noteFramePad
	}
	return y
}

// inkOf is the colour of a line of kind k.
func (n uiNotes) inkOf(k NoteKind) color.RGBA {
	switch k {
	case NoteWarning:
		return editorWarning
	case NoteHint:
		return popupHintInk
	case NoteInfo:
		return editorPaper
	}
	return n.Ink
}

// draw paints the notes' frames, headings and lines; line draws one text in
// its box.
func (n uiNotes) draw(dst *image.RGBA, l popupLayout, title, body *text.Font, ink popupInk, line func(image.Rectangle, string, color.RGBA)) {
	for _, r := range l.NoteFrames {
		outline(dst, r.Intersect(l.Rect), ink.Edge)
	}
	for _, h := range l.NoteHeads {
		band := h.Band.Intersect(l.Rect)
		drawFrame(dst, panelFrame(band, ink.TitleGround, ink.Edge))
		if f := sectionFont(title, body); f != nil {
			f.Draw(dst.SubImage(band).(*image.RGBA), h.Head, h.Band.Min.X+4, h.Band.Min.Y+popupRowExtra/2, ink.Title)
		}
	}
	tagW := n.tagWidth(body)
	for i, r := range l.Notes {
		m := n.meta(i)
		c := n.inkOf(m.Kind)
		if m.Kind == NoteNone {
			line(r, n.Lines[i], c)
			continue
		}
		if !m.Cont {
			line(r, m.Tag, c)
		}
		r.Min.X += tagW
		line(r, n.Lines[i], c)
	}
}

// pageNote is one note a page's fields carry.
type pageNote struct {
	Kind NoteKind
	Text string
}

// fieldNotes are the notes of a read-only note field f: its lines, or its
// label and value where it gives none.
func (e *MapEditor) fieldNotes(f InspectionField) []pageNote {
	var out []pageNote
	for _, line := range f.Lines {
		out = append(out, pageNote{f.Note, line.Text})
	}
	if len(out) == 0 && f.Text && f.TextValue != "" {
		out = append(out, pageNote{f.Note, e.editorHostText(strings.TrimPrefix(f.Label+": "+f.TextValue, ": "))})
	}
	return out
}

// addPageNotes puts a page's notes into one block under s's rows, headed by
// the weightiest kind it holds.
func (e *MapEditor) addPageNotes(s *popupSpec, notes []pageNote) {
	if len(notes) == 0 {
		return
	}
	word := "editor.notes.info"
	for _, n := range notes {
		switch {
		case n.Kind == NoteWarning:
			word = "editor.notes.warning"
		case n.Kind == NoteHint && word != "editor.notes.warning":
			word = "editor.notes.hint"
		}
	}
	head := e.word(word)
	for _, n := range notes {
		e.addNote(s, n.Kind, head, n.Text, s.Width-2*popupPad)
	}
}

// noteTagWord is the word id of the tag that starts a line of kind k.
func noteTagWord(k NoteKind) string { return noteTagWords[max(k, NoteWarning)] }

// noteTagWords is the tag word of each kind of note line.
var noteTagWords = map[NoteKind]string{
	NoteWarning: "editor.note.warning",
	NoteHint:    "editor.note.hint",
	NoteInfo:    "editor.note.info",
}

// noteTag is the word that starts a line of kind k.
func (e *MapEditor) noteTag(k NoteKind) string {
	if k == NoteNone {
		return ""
	}
	return e.word(noteTagWord(k))
}

// noteHead is the heading of a block that holds lines of kind k alone.
func (e *MapEditor) noteHead(k NoteKind) string {
	switch k {
	case NoteWarning:
		return e.word("editor.notes.warning")
	case NoteHint:
		return e.word("editor.notes.hint")
	}
	return e.word("editor.notes.info")
}

// noteTextWidth is the width a note's text has inside a notes block of
// width w: the block's frame and the tag column are taken off.
func (e *MapEditor) noteTextWidth(w int) int {
	tag := 0
	for _, k := range []NoteKind{NoteWarning, NoteHint, NoteInfo} {
		tag = max(tag, e.bodyFont().Advance(e.noteTag(k)))
	}
	return w - tag - 2*popupTextInset - 2*noteFramePad
}

// addNote is the one way a window gets a note: it appends text to s's notes
// as one entry of kind, in the block headed head (a block's heading is set
// by its first line; a later line with the same heading joins it), broken
// into lines of at most width pixels counting the frame and the tag column.
func (e *MapEditor) addNote(s *popupSpec, kind NoteKind, head, text string, width int) {
	lines := []string{text}
	if width > 0 {
		lines = e.modLines(text, e.noteTextWidth(width))
	}
	e.insertNoteLines(s, len(s.Notes), kind, head, lines)
}

// insertNoteLines puts lines, the broken lines of one note, into s's notes at
// at. They join the block the line above belongs to, else open one headed head.
func (e *MapEditor) insertNoteLines(s *popupSpec, at int, kind NoteKind, head string, lines []string) {
	for len(s.NoteMeta) < len(s.Notes) {
		s.NoteMeta = append(s.NoteMeta, noteMeta{})
	}
	cur, framed := "", false
	for i := min(at, len(s.NoteMeta)) - 1; i >= 0 && s.NoteMeta[i].Kind != NoteNone; i-- {
		framed = true
		if cur = s.NoteMeta[i].Head; cur != "" {
			break
		}
	}
	joins := framed && cur == head
	meta := make([]noteMeta, len(lines))
	for i := range lines {
		meta[i] = noteMeta{Kind: kind, Tag: e.noteTag(kind), Cont: i > 0}
		if i == 0 && !joins {
			meta[i].Head = head
		}
	}
	s.Notes, s.NoteMeta = slices.Insert(s.Notes, at, lines...), slices.Insert(s.NoteMeta, at, meta...)
}
