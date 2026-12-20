package game

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// «Тексты внутри» on an extended second-game map: the switch is offered and
// turns on, the save writes the map's pages into the texts record, the
// record reads back, the map still loads as a second-game map, and it
// reopens with the switch on and unchanged (R2-ENGINE-2290, DIV-5751).
func TestSecondMapTextsInsideWritesAndReadsBackTheTextsRecord(t *testing.T) {
	model, err := mapedit.New(secondFixtureMap())
	if err != nil {
		t.Fatal(err)
	}
	if err := model.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	extended, err := model.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "second.almx")
	writeTestPlayInput(t, source, extended)
	pages := map[string][]byte{
		"en/event01.txt": []byte("<part=1>\r\nThey come.\r\n"),
		"ru/event01.txt": []byte("<part=1>\r\nОни идут.\r\n"),
	}
	for name, b := range pages {
		writeTestPlayInput(t, filepath.Join(dir, "second.text", filepath.FromSlash(name)), b)
	}
	x := secondTestInspector(t)
	host := insideHost(t, x, source)
	if !host.Offers(reflect.TypeFor[ui.InspectionTextsInside]()) || host.TextsInside() {
		t.Fatalf("the switch: offered %v, on %v", host.Offers(reflect.TypeFor[ui.InspectionTextsInside]()), host.TextsInside())
	}
	if err := host.SetTextsInside(true); err != nil || !host.TextsInside() {
		t.Fatalf("the switch on an extended second-game map: %v", err)
	}
	out := t.TempDir()
	inside := filepath.Join(out, "inside.almx")
	if _, err := host.SaveAs(inside); err != nil {
		t.Fatal(err)
	}
	if got := pagesOf(t, inside); !maps.EqualFunc(got, pages, bytes.Equal) {
		t.Fatalf("the record holds %q", got)
	}
	saved, err := os.ReadFile(inside)
	if err != nil {
		t.Fatal(err)
	}
	if m, err := alm.OpenFormat(saved, alm.SecondFormat); err != nil || !m.HasTextsRecord() || !m.HasScriptRecord() {
		t.Fatalf("the saved map does not load with both records: %v", err)
	}
	again := insideHost(t, x, inside)
	if !again.TextsInside() || again.Dirty() || again.model.Format() != alm.SecondFormat {
		t.Fatalf("the reopened map: switch %v dirty %v", again.TextsInside(), again.Dirty())
	}
}
