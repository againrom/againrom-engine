package mapedit

import (
	"fmt"

	"againrom/pkg/formats/alm"
)

// NewMap starts an edit session on a new map. The map is built by the one
// constructor in pkg/formats/alm and opened through New like any other
// stream, so the session has no state of its own beyond the bytes.
func NewMap(spec alm.NewMapSpec) (*Editor, error) {
	doc, err := alm.NewMap(spec)
	if err != nil {
		return nil, fmt.Errorf("mapedit: %w", err)
	}
	return New(doc.Write())
}
