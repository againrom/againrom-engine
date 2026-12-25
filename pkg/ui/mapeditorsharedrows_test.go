package ui

import "testing"

// TestMapRowsWithOneTextAreToldApart holds two maps of one label apart, so
// open_catalog_map can take either by its text.
func TestMapRowsWithOneTextAreToldApart(t *testing.T) {
	e := NewMapEditor(nil, []EditorMap{
		{Key: MapSourceKey(SourceLoose, "1.alm"), Label: "1.alm"},
		{Key: MapSourceKey(SourceScenario, "1.alm"), Label: "1.alm"},
	}, nil)
	first, second := e.catalogRow("1.alm"), e.catalogRow("1.alm (scenario)")
	if first < 0 || second < 0 || first == second {
		t.Fatalf("rows %d and %d", first, second)
	}
}
