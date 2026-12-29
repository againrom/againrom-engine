package game

import (
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/ui"
)

// Drafts of one edit share the warnings until the whole edit stands.
type referenceNotes struct {
	speakers, messages []string
}

func (s *mapInspectionEdits) warnReferences(lines *[]string, format string, unread []error) {
	x := s.inspector
	for _, err := range unread {
		line := fmt.Sprintf(format, x.inLanguage(err))
		if !slices.Contains(*lines, line) {
			*lines = append(*lines, line)
		}
	}
}

func (s *mapInspectionEdits) clearReferenceNote() {
	if s.warningLines != nil {
		s.saveNote, s.warningLines = "", nil
	}
}

func (s *mapInspectionEdits) referenceEdit(err *error) func() {
	if s.pendingRefs != nil {
		return func() {}
	}
	s.clearReferenceNote()
	n := &referenceNotes{}
	s.pendingRefs = n
	before := s.saveNote
	return func() {
		s.pendingRefs = nil
		if *err != nil || len(n.speakers)+len(n.messages) == 0 {
			return
		}
		lines := append(n.speakers, n.messages...)
		for i, line := range lines {
			lines[i] = strings.ReplaceAll(line, "\n", " ")
		}
		s.warningLines = &ui.SaveWarningLines{Speakers: len(n.speakers), Messages: len(n.messages)}
		if s.saveNote != "" && s.saveNote != before {
			lines = append(lines, s.saveNote)
		}
		s.saveNote = strings.Join(lines, "\n")
	}
}

func (s *mapInspectionEdits) WarningLines() *ui.SaveWarningLines { return s.warningLines }
