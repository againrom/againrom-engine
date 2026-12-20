package ui

import "testing"

// TestSavePageRowsCarryWheelAndSound holds each row's wheel, hover wheel and
// control sound, and that the constructor installs the row on the page.
func TestSavePageRowsCarryWheelAndSound(t *testing.T) {
	var noHoverWheel scrollSpec
	rows := []struct {
		name       string
		row        SavePageProfile
		wheel      scrollSpec
		hoverWheel scrollSpec
		sound      bool
	}{
		{"file browser", FileBrowserPageProfile(), saveListFocused, saveListHover, true},
		{"slot list", SlotListPageProfile(), pickerList, noHoverWheel, false},
		{"load window", loadWindowPageProfile(), pickerList, noHoverWheel, false},
	}
	for _, r := range rows {
		page := NewSavePage(r.row, SavePage{NameLimit: 7})
		if page.wheel != r.wheel || page.hoverWheel != r.hoverWheel || page.controlSound != r.sound {
			t.Errorf("%s: wheel %+v hover %+v sound %v, want %+v %+v %v",
				r.name, page.wheel, page.hoverWheel, page.controlSound, r.wheel, r.hoverWheel, r.sound)
		}
		if page.NameLimit != 7 {
			t.Errorf("%s: constructor dropped the page's own fields", r.name)
		}
	}
	if p := firstSavePage(); p.wheel != saveListFocused || !p.controlSound {
		t.Errorf("first save page lost its row values: %+v", p.wheel)
	}
	if p := firstLoadPage(LoadWindowWords{}); !p.emptyRowPicks || !p.emptyChoiceCloses {
		t.Errorf("first load page lost its empty row rules")
	}
	if p := mapChoicePage(MapChoiceWords{}); p.wheel != pickerList || p.controlSound {
		t.Errorf("map choice page lost its row values: %+v", p.wheel)
	}
}
