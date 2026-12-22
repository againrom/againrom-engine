package game

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// A new map on a second-game install is a second-game map of the size the
// author chose: the record set the original editor saves for a map with no
// placed element, version 0x640, a type-0 record of 660 bytes declaring
// 644, and the tile and height planes. It saves and loads back as a
// second-game map with no open note and one start point at its centre; the
// multiplayer choice sets the mode word (R2-ASSET-231, R2-ENGINE-2292,
// R2-ENGINE-2650, R2-ENGINE-2651, DIV-5750).
func TestSecondMapNewMapOfAChosenSizeSavesAndLoads(t *testing.T) {
	x := secondTestInspector(t)
	d, err := x.Open(NewMapSource("48x40"))
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	if host.model.Format() != alm.SecondFormat || d.OpenNote != "" {
		t.Fatalf("the new map is format %v with note %q", host.model.Format(), d.OpenNote)
	}
	target, err := host.SaveAs(filepath.Join(t.TempDir(), "new.alm"))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.OpenFormat(saved, alm.SecondFormat)
	if err != nil {
		t.Fatalf("the saved new map does not load as a second-game map: %v", err)
	}
	if m.Width != 48 || m.Height != 40 || m.FormatVersion != 0x640 || !m.Present(alm.TypeTiles) || !m.Present(alm.TypeAltitude) {
		t.Fatalf("saved map %dx%d version %#x, types 1 and 2 %v %v", m.Width, m.Height, m.FormatVersion, m.Present(alm.TypeTiles), m.Present(alm.TypeAltitude))
	}
	var order []uint32
	for _, r := range m.Records {
		order = append(order, r.TypeID)
	}
	if want := []uint32{0, 1, 2, 3, 5, 11, 9, 8, 7, 10, 12}; !slices.Equal(order, want) {
		t.Fatalf("record order %v, want %v", order, want)
	}
	if declared := binary.LittleEndian.Uint32(saved[alm.FileHeaderSize+alm.RecordPayloadSize:]); declared != 644 {
		t.Fatalf("the type-0 header declares %d, want 644", declared)
	}
	if len(m.Tiles) != 48*40 || !bytes.Equal(m.Altitudes, bytes.Repeat([]byte{64}, 48*40)) || m.Meta.Word70 != 1 || m.Meta.Word74 != 1 {
		t.Fatalf("planes %d cells; dwords 0x84 %d, 0x88 %d", len(m.Tiles), m.Meta.Word70, m.Meta.Word74)
	}
	again, err := x.inspect(saved, "new.alm")
	if err != nil || again.Edits.(*mapInspectionEdits).model.Format() != alm.SecondFormat {
		t.Fatalf("the saved new map does not reopen as a second-game map: %v", err)
	}
	if drops := mapload.DropCells(m); !slices.Equal(drops, []mapload.Cell{{X: 24, Y: 20}}) {
		t.Fatalf("start points %v, want the centre", drops)
	}
	d, err = x.Open(NewMapSource("48x40") + ui.NewMapMultiplayer)
	if err != nil {
		t.Fatal(err)
	}
	if f := d.Edits.(*mapInspectionEdits).MapFacts(); f.Mode != ui.MapModeMultiplayer || len(f.Drops) != 1 {
		t.Fatalf("a multiplayer map holds mode %d and starts %v", f.Mode, f.Drops)
	}
}
