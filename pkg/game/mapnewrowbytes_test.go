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
// words and drop cell follow the format's row, and a format whose row keeps
// the mode off refuses a multiplayer map.
func TestNewAuthorMapBytesFollowTheRow(t *testing.T) {
	cases := []struct {
		format alm.Format
		mode   uint32
		hash   string
	}{
		{alm.FirstFormat, ui.MapModeSingle, "bf14c609e37c597e93a468719679b0c2da5afb491704f262f1bf5922ca88fd29"},
		{alm.FirstFormat, ui.MapModeMultiplayer, "ff7ae160511976582921b6f51d9527f7a7930393fbad66112e4b487f07e6b05b"},
		{alm.SecondFormat, ui.MapModeSingle, "f73e536bb49169ad8860c1b1d9387feef9738374a5fc538172d641072251c2b8"},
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
	spec := alm.DefaultNewMap()
	spec.Format = alm.SecondFormat
	if _, err := newAuthorMap(spec, ui.MapModeMultiplayer); err == nil {
		t.Error("a multiplayer map of the second format was built")
	}
}

// The first game's brush lists the installed classes; the second game's lists
// the clear row and its one blocking row.
func TestBrushObjectsFollowTheRow(t *testing.T) {
	rows := []ui.BrushObject{{Code: 0}, {Code: 3, Name: "Oak"}, {Code: 7, Name: "Stone"}}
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
	name := x.inspectionUTF8(x.word("editor.second.scenery"))
	got := second.BrushObjects()
	if len(got) != 2 || got[0].Code != 0 || got[0].Name != "" || got[1].Code == 0 || got[1].Name != name {
		t.Errorf("second game brush rows %+v, want the clear row and %q", got, name)
	}
}
