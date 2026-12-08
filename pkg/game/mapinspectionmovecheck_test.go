package game

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

func TestMapEditorMoveSetPastTheEdgeMovesNothingAndNamesTheRecord(t *testing.T) {
	raw := overlapMap(t, image.Point{})
	s := overlapHost(t, raw)
	set := []ui.RecordRef{{Kind: "Unit", Index: 0}, {Kind: "Structure", Index: 3}, {Kind: "Structure", Index: 4}}
	before := s.model.Bytes()
	r, err := s.MoveRecords(set, image.Pt(16, 0))
	if err != nil || r.Doc != nil || len(r.Refused) != 1 || r.Refused[0].Ref != set[2] || len(r.Refusals) != 1 {
		t.Fatalf("the set with one record past the edge: %v, %+v", err, r)
	}
	const verdict = "structure 4: cell 40,9 is outside the map"
	if r.Refusals[0] != verdict || !strings.Contains(r.Note, "Moved 0 of 3") {
		t.Fatalf("the set refusal is %q, note %q; want %q", r.Refusals[0], r.Note, verdict)
	}
	if !bytes.Equal(s.model.Bytes(), before) {
		t.Fatal("the refused set moved a record")
	}
}

func TestMapEditorMoveSinglePastTheEdgeRefusesWithTheSetVerdict(t *testing.T) {
	s := overlapHost(t, overlapMap(t, image.Point{}))
	before := s.model.Bytes()
	_, err := s.Move("Structure", 4, image.Pt(40, 9))
	if want := "structure 4: cell 40,9 is outside the map"; err == nil || err.Error() != want {
		t.Fatalf("the single move past the edge: %v; want %q", err, want)
	}
	if !bytes.Equal(s.model.Bytes(), before) {
		t.Fatal("the refused single move moved the record")
	}
}

func TestMapEditorMoveSetIsOneUndoStep(t *testing.T) {
	raw := overlapMap(t, image.Point{})
	s := overlapHost(t, raw)
	set := []ui.RecordRef{{Kind: "Unit", Index: 0}, {Kind: "Structure", Index: 3}}
	before := s.model.Bytes()
	r, err := s.MoveRecords(set, image.Pt(5, 0))
	if err != nil || r.Doc == nil || len(r.Refusals) != 0 {
		t.Fatalf("the set moved: %v, %+v", err, r)
	}
	if _, err := s.Undo(); err != nil || !bytes.Equal(s.model.Bytes(), before) {
		t.Fatalf("one undo did not give the set back: %v", err)
	}
	d, err := s.Move("Structure", 3, image.Pt(19, 9))
	if err != nil || d == nil {
		t.Fatalf("the single move: %v, %v", err, d)
	}
	if _, err := s.Undo(); err != nil || !bytes.Equal(s.model.Bytes(), before) {
		t.Fatalf("one undo did not give the move back: %v", err)
	}
}
