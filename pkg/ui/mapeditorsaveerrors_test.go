package ui

import (
	"strings"
	"testing"
)

// askingEdits is a host that saves a map with errors and answers its note.
type askingEdits struct {
	reportModEdits
	written []string
	note    string
}

func (p *askingEdits) SaveNote() string { return p.note }
func (p *askingEdits) SaveAs(path string) (string, error) {
	p.written = append(p.written, path)
	p.dirty = false
	return path, nil
}
func (p *askingEdits) SaveIntoMod() (string, error)  { return p.SaveMapInMod() }
func (p *askingEdits) SaveMapInMod() (string, error) { return p.SaveAs("mods/x/map.alm") }

func TestSaveWithErrorsWritesAtOnceAndReports(t *testing.T) {
	edits := &askingEdits{reportModEdits: reportModEdits{reportEdits{rows: reportRows, dirty: true}}, note: "Texts not written: x"}
	e := reportEditor(t, edits)
	_ = e.Key("saveas") // a mod is named, so Save goes to the mod
	if rows, open := e.ReportOpen(); !open || len(rows) != 4 || len(edits.written) != 1 || e.Dirty() || e.doc.Source != "mods/x/map.alm" {
		t.Fatalf("open %v rows %d written %v dirty %v source %q", open, len(rows), edits.written, e.Dirty(), e.doc.Source)
	}
	if !strings.HasPrefix(e.report.note, "Saved with 3 errors") {
		t.Fatalf("report note %q", e.report.note)
	}
	if line := e.StatusLine(); !strings.Contains(line, "Saved with 3 errors, R shows the report") || !strings.Contains(line, "Texts not written: x") {
		t.Fatalf("status %q", line)
	}
}

func TestSaveAsWithErrorsWritesAtOnce(t *testing.T) {
	edits := &askingEdits{reportModEdits: reportModEdits{reportEdits{rows: reportRows, dirty: true}}}
	e := reportEditor(t, edits)
	e.doc.Edits = struct {
		InspectionEdits
		InspectionChecker
		InspectionSaveNote
	}{edits, edits, edits}
	_ = e.Key("saveas")
	e.TextInput("out.alm")
	if err := e.Key("enter"); err != nil || len(edits.written) != 1 || edits.written[0] != "out.alm" || e.doc.Source != "out.alm" {
		t.Fatalf("Save As: %v written %v source %q", err, edits.written, e.doc.Source)
	}
}
