package ui

import "testing"

// TestSavePageRowsCarryWheelAndSound holds each row's wheel and hover wheel,
// that no row names a press sound of its own, and that the constructor installs the row on the page.
func TestSavePageRowsCarryWheelAndSound(t *testing.T) {
	var noHoverWheel scrollSpec
	rows := []struct {
		name       string
		row        SavePageProfile
		wheel      scrollSpec
		hoverWheel scrollSpec
	}{
		{"file browser", FileBrowserPageProfile(), saveListFocused, saveListHover},
		{"slot list", SlotListPageProfile(), pickerList, noHoverWheel},
		{"load window", loadWindowPageProfile(), pickerList, noHoverWheel},
	}
	for _, r := range rows {
		page := NewSavePage(r.row, SavePage{NameLimit: 7})
		if page.wheel != r.wheel || page.hoverWheel != r.hoverWheel || len(page.pressSounds) != 0 {
			t.Errorf("%s: wheel %+v hover %+v sounds %v, want %+v %+v and none",
				r.name, page.wheel, page.hoverWheel, page.pressSounds, r.wheel, r.hoverWheel)
		}
		if page.NameLimit != 7 {
			t.Errorf("%s: constructor dropped the page's own fields", r.name)
		}
	}
	if p := firstSavePage(); p.wheel != saveListFocused {
		t.Errorf("first save page lost its row values: %+v", p.wheel)
	}
	if p := firstLoadPage(LoadWindowWords{}); p.rules().emptyChoice == nil {
		t.Errorf("first load page lost its empty choice rule")
	}
	if p := mapChoicePage(MapChoiceWords{}); p.wheel != pickerList {
		t.Errorf("map choice page lost its row values: %+v", p.wheel)
	}
}
