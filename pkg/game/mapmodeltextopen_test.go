package game

import (
	"bytes"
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

func TestExtendedTriggerNameKeepsFontTable(t *testing.T) {
	model, err := mapedit.NewMap(alm.DefaultNewMapOf(alm.SecondFormat))
	if err != nil {
		t.Fatal(err)
	}
	model.SetTextCodec(fontTextCodec{selector: 1})
	if err := model.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	rec, err := model.NewTrigger(alm.ScriptTrigger{Name: "Тревога"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Place(mapedit.KindTrigger, rec); err != nil {
		t.Fatal(err)
	}
	saved, err := mapedit.New(model.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	saved.SetTextCodec(fontTextCodec{selector: 1})
	got, err := saved.TextFieldValue(mapedit.KindTrigger, 0, "name")
	if err != nil || got != "Тревога" {
		t.Fatalf("the saved map reads the trigger name %q (%v), want %q", got, err, "Тревога")
	}
	view, err := saved.View()
	if err != nil {
		t.Fatal(err)
	}
	sc, err := view.Script()
	if err != nil || len(sc.Triggers) != 1 || sc.Triggers[0].Name != "Тревога" {
		t.Fatalf("the script decoder reads the trigger name %+v (%v), want %q", sc.Triggers, err, "Тревога")
	}
}

func TestTriggerNameSurvivesExtendAndSlotsWrite(t *testing.T) {
	const name = "Тревога"
	model, err := mapedit.NewMap(alm.DefaultNewMapOf(alm.SecondFormat))
	if err != nil {
		t.Fatal(err)
	}
	model.SetTextCodec(fontTextCodec{selector: 1})
	rec, err := model.NewTrigger(alm.ScriptTrigger{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Place(mapedit.KindTrigger, rec); err != nil {
		t.Fatal(err)
	}
	read := func(step string) {
		t.Helper()
		saved, err := mapedit.New(model.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		saved.SetTextCodec(fontTextCodec{selector: 1})
		got, err := saved.TextFieldValue(mapedit.KindTrigger, 0, "name")
		if err != nil || got != name {
			t.Fatalf("after %s the trigger name reads %q (%v), want %q", step, got, err, name)
		}
		raw, err := saved.Record(mapedit.KindTrigger, 0)
		if err != nil {
			t.Fatal(err)
		}
		want, err := saved.TextField(alm.ScriptLabelText).Encode(name)
		if err != nil || !bytes.HasPrefix(raw, want) {
			t.Fatalf("after %s the name bytes % x differ from the table's % x (%v)", step, raw[:len(want)], want, err)
		}
	}
	read("place")
	if err := model.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	read("ExtendScript")
	if err := model.SetTriggerSlots(0, alm.ScriptTrigger{Once: 1}); err != nil {
		t.Fatal(err)
	}
	read("SetTriggerSlots")
}
