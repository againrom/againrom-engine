package game

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/ui"
)

// The editor's new map of each format is the one builder's bytes: the map's
// words follow the format's row, and either mode holds one drop cell at the
// centre.
func TestNewAuthorMapBytesFollowTheRow(t *testing.T) {
	cases := []struct {
		format alm.Format
		mode   uint32
		hash   string
	}{
		{alm.FirstFormat, ui.MapModeSingle, "bf14c609e37c597e93a468719679b0c2da5afb491704f262f1bf5922ca88fd29"},
		{alm.FirstFormat, ui.MapModeMultiplayer, "ff7ae160511976582921b6f51d9527f7a7930393fbad66112e4b487f07e6b05b"},
		{alm.SecondFormat, ui.MapModeSingle, "0b0216c4f282fde4c29703d262305a7ba4e2491d0be5f96b3a24ab5125db7647"},
	}
	for _, c := range cases {
		spec := alm.DefaultNewMap()
		spec.Format = c.format
		spec.Width, spec.Height = 48, 40
		m, err := newAuthorMap(spec, c.mode)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(m.Bytes())
		if got := hex.EncodeToString(sum[:]); got != c.hash {
			t.Errorf("format %d mode %d: new map hash %s, want %s", c.format, c.mode, got, c.hash)
		}
	}
}

// The first game's brush lists the installed classes as they are; the second
// game's lists them without a class that has no name.
func TestBrushObjectsFollowTheRow(t *testing.T) {
	rows := []ui.BrushObject{{Code: 0}, {Code: 2}, {Code: 3, Name: "Oak"}, {Code: 7, Name: "Stone"}}
	spec := alm.DefaultNewMap()
	m, err := newAuthorMap(spec, ui.MapModeSingle)
	if err != nil {
		t.Fatal(err)
	}
	first := &mapInspectionEdits{inspector: &MapInspector{objectRows: rows}, model: m}
	if got := first.BrushObjects(); !slices.Equal(got, rows) {
		t.Errorf("first game brush rows %+v, want %+v", got, rows)
	}
	spec.Format = alm.SecondFormat
	if m, err = newAuthorMap(spec, ui.MapModeSingle); err != nil {
		t.Fatal(err)
	}
	x := secondTestInspector(t)
	x.objectRows = rows
	second := &mapInspectionEdits{inspector: x, model: m}
	want := []ui.BrushObject{rows[0], rows[2], rows[3]}
	if got := second.BrushObjects(); !slices.Equal(got, want) {
		t.Errorf("second game brush rows %+v, want %+v", got, want)
	}
}
