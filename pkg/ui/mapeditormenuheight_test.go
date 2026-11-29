package ui

import "testing"

// The Tools menu holds more rows than the old fixed cap, and the window has
// room for all of them: its drop-down shows every row with no scroll.
func TestMapEditorToolsMenuShowsEveryRowWithoutScroll(t *testing.T) {
	for _, lang := range []string{"", "russian"} {
		t.Run(lang, func(t *testing.T) {
			e, _, _ := menuEditor(t, lang)
			for _, menu := range tableMenus {
				chromeClick(e, barPoint(t, e, menu))
				b, ok := e.openMenuEntry()
				if !ok || b.key != menu {
					t.Fatalf("the %s entry opened %q", menu, e.menu)
				}
				d := e.menuDropdown(b, true)
				if !d.Open || d.Rows != d.List.Len() || d.List.visibleRows() != d.List.Len() {
					t.Errorf("%s menu shows %d of %d rows (window %d)", menu, d.Rows, d.List.Len(), d.List.visibleRows())
				}
				chromeClick(e, barPoint(t, e, menu))
			}
		})
	}
}
