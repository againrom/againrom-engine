package ui

import (
	"againrom/pkg/ui/widgetkit"
	"testing"
)

// reportCopied sends the copy key with a fresh memory clipboard and answers
// what the clipboard then holds.
func reportCopied(t *testing.T, e *MapEditor) string {
	t.Helper()
	widgetkit.UseMemoryTextClipboard()
	if err := widgetkit.TextClipboard.Write("untouched"); err != nil {
		t.Fatal(err)
	}
	if err := e.Key("copy"); err != nil {
		t.Fatal(err)
	}
	got, err := widgetkit.ReadTextClipboard()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMCPConnectionPanelCopiesTheSelectedRowValue(t *testing.T) {
	const url, token, file = "http://127.0.0.1:41999/mcp", "0123456789abcdef0123456789abcdef", `C:\profile\mcp-token.txt`
	for _, withMap := range []bool{false, true} {
		var e *MapEditor
		if withMap {
			e = newMapEditorFixture(t)
		} else {
			e = NewMapEditor(panelFont(), nil, nil)
		}
		e.Layout(1280, 800)
		e.SetMCPConnection("MCP "+url,
			MCPDetail{Value: url},
			MCPDetail{Label: "Bearer token: ", Value: token},
			MCPDetail{Label: "Token file: ", Value: file})
		if _, open := e.ReportOpen(); open {
			t.Fatalf("withMap=%v: the connection window opened by itself", withMap)
		}
		if err := e.Key(mcpConnectionKey); err != nil {
			t.Fatal(err)
		}
		rows, open := e.ReportOpen()
		if !open || len(rows) != 3 || rows[1].Text != "Bearer token: "+token {
			t.Fatalf("withMap=%v: the connection panel shows %v", withMap, rows)
		}
		spec, ok := e.serverSpec()
		if !ok {
			t.Fatalf("withMap=%v: the connection window does not show", withMap)
		}
		l := layoutPopup(spec, e.font, e.bodyFont())
		if list, ok := e.listSpec(); ok && l.Rect.Overlaps(layoutPopup(list, e.font, e.bodyFont()).Rect) {
			t.Fatalf("withMap=%v: the connection window %v covers the Map window", withMap, l.Rect)
		}
		// A press on a row chooses it, and Ctrl+C copies the value alone.
		for i, want := range []string{url, token, file} {
			spec, _ = e.serverSpec()
			l = layoutPopup(spec, e.font, e.bodyFont())
			if i >= len(l.Rows) {
				t.Fatalf("withMap=%v: the connection window shows no row %d", withMap, i)
			}
			chromeClick(e, center(l.Rows[i].Rect))
			if e.ReportSelected() != i {
				t.Fatalf("withMap=%v: a press on row %d left row %d selected", withMap, i, e.ReportSelected())
			}
			if got := reportCopied(t, e); got != want {
				t.Fatalf("withMap=%v row %d: the clipboard holds %q, want %q", withMap, i, got, want)
			}
		}
		spec, _ = e.serverSpec()
		hint := e.word("editor.report.copyhint")
		if spec.TitleHelp != hint || len(spec.Rows) != 3 || !spec.Rows[2].Focus {
			t.Fatalf("withMap=%v: the panel does not show the copy hint or the chosen row: help %q", withMap, spec.TitleHelp)
		}
	}
}

func TestReportPanelsCopyTheirSelectedRow(t *testing.T) {
	e := newMapEditorFixture(t)
	rows := []InspectionFinding{
		{Error: true, Rule: "rule-a", Kind: "Unit", Index: 3, Text: "first problem"},
		{Rule: "rule-b", Text: "second problem"},
	}
	e.openReport(rows, "Report", nil)
	if err := e.Key("down"); err != nil {
		t.Fatal(err)
	}
	if got, want := reportCopied(t, e), rows[1].Line(); got != want {
		t.Fatalf("a finding copies %q, want its line %q", got, want)
	}
	e.openReport([]InspectionFinding{{Rule: keyListRule, Text: "Ctrl+C: copy"}}, "Keys", nil)
	if got := reportCopied(t, e); got != "Ctrl+C: copy" {
		t.Fatalf("a key list row copies %q", got)
	}
	e.closeReport()
	if got := reportCopied(t, e); got != "untouched" {
		t.Fatalf("with no panel open and nothing selected the clipboard holds %q", got)
	}
}
