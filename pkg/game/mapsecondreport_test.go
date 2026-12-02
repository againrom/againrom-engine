package game

import (
	"encoding/binary"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// The second game's map report runs the script-reference rule as a warning
// that says the game does not refuse the map, and the structure-overlap rule
// with the game's bridge outcome; a script that names a group a unit holds,
// and structures that share no cell, give no finding.
func TestSecondMapReportReadsScriptReferencesAndStructureOverlap(t *testing.T) {
	x := secondTestInspector(t)
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	if _, err := host.AddScript(ui.KindAction); err != nil {
		t.Fatal(err)
	}
	at := host.model.Count(mapedit.KindAction) - 1
	setGroup := func(group int64) {
		t.Helper()
		for _, f := range []mapedit.FieldSet{{Key: "type0", Value: 2}, {Key: "value0", Value: group}} {
			if err := host.model.SetField(mapedit.KindAction, at, f.Key, f.Value); err != nil {
				t.Fatal(err)
			}
		}
	}
	setGroup(5)
	if rows := ofRule(findings(t, x, host.model, "second.alm"), "script-reference"); len(rows) != 0 {
		t.Fatalf("a group a unit holds is reported: %+v", rows)
	}
	// A late reference is left for the session table, not read as a literal.
	setGroup(8001)
	if rows := ofRule(findings(t, x, host.model, "second.alm"), "script-reference"); len(rows) != 0 {
		t.Fatalf("a late group reference is reported: %+v", rows)
	}
	setGroup(99)
	rows := ofRule(findings(t, x, host.model, "second.alm"), "script-reference")
	if len(rows) != 1 || rows[0].Error || !strings.Contains(rows[0].Text, "names group 99") || !strings.Contains(rows[0].Text, "does not refuse the map") {
		t.Fatalf("script-reference findings %+v, want one warning that the game does not refuse the map", rows)
	}
	if rows := ofRule(findings(t, x, host.model, "second.alm"), "structure-overlap"); len(rows) != 0 {
		t.Fatalf("two apart structures overlap: %+v", rows)
	}
	b := host.model.Bytes()
	le := binary.LittleEndian
	second := secondPayloads(b)(4) + alm.ObjectSize
	le.PutUint32(b[second+alm.ObjectX:], 13<<8|0x80)
	le.PutUint32(b[second+alm.ObjectY:], 13<<8|0x80)
	over, err := mapedit.New(b)
	if err != nil {
		t.Fatal(err)
	}
	rows = ofRule(findings(t, x, over, "second.alm"), "structure-overlap")
	if len(rows) != 1 || rows[0].Error || rows[0].Kind != ui.KindStructure || !strings.Contains(rows[0].Text, "A bridge (kind 33) keeps the cells before the first held cell") {
		t.Fatalf("structure-overlap findings %+v, want one warning with the game's bridge outcome", rows)
	}
}
