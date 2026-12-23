package mapedit_test

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
)

// A save after an edit states the count of checks, actions and triggers,
// whatever the word held in the file that was opened.
func TestSaveWritesTheScriptCount(t *testing.T) {
	blank, err := mapedit.NewMap(alm.NewMapSpec{Width: 64, Height: 64})
	if err != nil {
		t.Fatal(err)
	}
	data := blank.Bytes()
	binary.LittleEndian.PutUint32(data[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord28:], 77)
	e, err := mapedit.New(data)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := e.NewTrigger(alm.ScriptTrigger{Name: "One"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Place(mapedit.KindTrigger, rec); err != nil {
		t.Fatal(err)
	}
	saved, err := e.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.Open(saved)
	if err != nil {
		t.Fatal(err)
	}
	want := e.Count(mapedit.KindCondition) + e.Count(mapedit.KindAction) + e.Count(mapedit.KindTrigger)
	if m.Meta.Word28 != uint32(want) || want < 1 {
		t.Fatalf("script count word = %d, want %d", m.Meta.Word28, want)
	}
}
