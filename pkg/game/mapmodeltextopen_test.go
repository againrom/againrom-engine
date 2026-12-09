package game

import (
	"image"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/render/text"
)

func TestAreaCopyModelReadsPlayerNameInFontTable(t *testing.T) {
	x := &MapInspector{font: &text.Font{Selector: 1}}
	model, err := mapedit.NewMap(alm.DefaultNewMapOf(alm.SecondFormat))
	if err != nil {
		t.Fatal(err)
	}
	model.SetTextCodec(fontTextCodec{selector: 1})
	rec, err := model.NewPlayerRecord()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Place(mapedit.KindPlayer, rec); err != nil {
		t.Fatal(err)
	}
	const name = "Карта"
	if err := model.SetTextField(mapedit.KindPlayer, 0, "name", name); err != nil {
		t.Fatal(err)
	}
	var box image.Rectangle
	box.Max.X, box.Max.Y = 2, 2
	s := &mapInspectionEdits{inspector: x, model: model}
	clip, _, err := s.CopyArea(nil, box)
	if err != nil {
		t.Fatal(err)
	}
	got, err := clip.(*selectionClip).source.TextFieldValue(mapedit.KindPlayer, 0, "name")
	if err != nil || got != name {
		t.Fatalf("the clip's model reads the player name %q (%v), want %q", got, err, name)
	}
}
