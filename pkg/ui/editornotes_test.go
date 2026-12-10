package ui

import (
	"testing"
)

// A page with a warning and a hint draws one notes block: one frame with the
// heading the first line states, each line marked by its kind's word and
// ink; a page with no notes takes no height for the block.
func TestNotesBlockHoldsAWarningAndAHintInOneFrame(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			e, _, _ := panelsEditor(t, 1280, 800, lang)
			base := popupSpec{Title: "Page", Width: 420, Bounds: e.popupBounds()}
			bare := layoutPopup(base, e.font, e.bodyFont())
			if len(bare.NoteFrames) != 0 || (uiNotes{}).height(bare.Pitch) != 0 {
				t.Fatalf("a page with no notes has %d frames and notes height %d", len(bare.NoteFrames), (uiNotes{}).height(bare.Pitch))
			}

			s := base
			head := e.noteHead(NoteHint)
			e.addNote(&s, NoteWarning, head, "The map is not saved.", 0)
			e.addNote(&s, NoteHint, head, "Choose a row.", 0)
			l := layoutPopup(s, e.font, e.bodyFont())
			if len(l.NoteFrames) != 1 {
				t.Fatalf("a warning and a hint under one heading draw %d frames, want 1", len(l.NoteFrames))
			}
			notes := uiNotes{Lines: s.Notes, Meta: s.NoteMeta}
			groups := notes.groups()
			if len(groups) != 1 || !groups[0].Framed || groups[0].Head != head || head == "" {
				t.Fatalf("groups %+v, want one framed block headed %q", groups, head)
			}
			if got := notes.meta(0); got.Kind != NoteWarning || got.Tag != e.word(noteTagWord(NoteWarning)) || got.Tag == "" {
				t.Fatalf("first line is %+v, want a warning marked in words", got)
			}
			if got := notes.meta(1); got.Kind != NoteHint || got.Tag != e.word(noteTagWord(NoteHint)) || got.Tag == "" {
				t.Fatalf("second line is %+v, want a hint marked in words", got)
			}
			if notes.inkOf(NoteWarning) == notes.inkOf(NoteHint) {
				t.Fatal("a warning and a hint share one colour")
			}
			if grown, want := l.Rect.Dy()-bare.Rect.Dy(), notes.height(l.Pitch); grown != want {
				t.Fatalf("the notes grew the page by %d, want the block's height %d", grown, want)
			}
		})
	}
}
