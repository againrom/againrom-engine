package ui

// savePageState is the one open save page: the page's data, its window and
// list, and the edit state its name field and file browser keep.
type savePageState struct {
	page  SavePage
	ui    loadWindow
	list  *Picker
	saves []SaveEntry
	pageEdit
}

func (s *savePageState) view() pageView {
	return listPageView(s.page, &s.ui, &s.list, &s.saves, &s.pageEdit)
}

// saveView is the open save page, and false while none is open.
func (f *flow) saveView() (pageView, bool) {
	if f.saveScreen == nil {
		return pageView{}, false
	}
	return f.saveScreen.view(), true
}

func (f *flow) openSaveDialog() {
	if !f.savePoint(saveMenuWindow).open() {
		return
	}
	page := firstSavePage()
	if f.pages.saveSet != nil {
		page = *f.pages.saveSet
	}
	s := &savePageState{page: page, pageEdit: pageEdit{request: SaveRequest{
		OnMap: f.menuBack == ScreenMap, Directory: f.saveDialogSeams.Directory, Format: SaveSAV,
	}}}
	f.saveScreen = s
	v := s.view()
	*v.nameField() = page.initialName
	f.clearMessage()
	f.setMenuUp(true)
	f.openListPage(ScreenGameMenu, saveListRole())
	s.view().setFocus(saveNameControl)
	s.selectedText = page.selectNameOnOpen
}

// target is the file the name field writes and its label: the file the field
// names, or the listed save whose label equals it, or the chosen row, or a new
// slot. Of several equal labels the first listed one is taken (R2-ENGINE-5351),
// or the chosen row where the page's row says so. The choice does not move.
func (v pageView) target() (SaveEntry, bool) {
	label := *v.nameField()
	if v.page.fileNames {
		return SaveEntry{Name: v.edit.request.Name, Label: label}, true
	}
	chosen, _, picked := v.selected()
	if picked && v.page.chosenTitleFirst && chosen.Label == label {
		return chosen, true
	}
	for _, e := range v.saves {
		if e.Label == label {
			return e, true
		}
	}
	if picked {
		return chosen, true
	}
	if v.page.Slot == nil {
		return SaveEntry{}, false
	}
	listed := make([]string, len(v.saves))
	for i, e := range v.saves {
		listed[i] = e.Name
	}
	name := v.page.Slot(v.edit.request.Directory, label, listed)
	return SaveEntry{Name: name, Label: label}, name != ""
}

// submitSavePage is Ok on the save page: it prepares the write, asks the
// overwrite question where the page has one, and commits.
func (f *flow) submitSavePage() {
	v, ok := f.saveView()
	if !ok || !v.page.fileNames && *v.nameField() == "" {
		return
	}
	e := v.edit
	f.clearMessage()
	if e.prepared != nil {
		f.commitSavePage(true)
		return
	}
	target, ok := v.target()
	if !ok || f.saveDialogSeams.Prepare == nil {
		f.sayPage(f.saveWords().Unavailable)
		return
	}
	request := e.request
	request.Name = target.Name
	prepared, err := f.saveDialogSeams.Prepare(request)
	if err != nil {
		f.sayEngine(err.Error())
		return
	}
	if prepared.Commit == nil || len(prepared.Paths) == 0 {
		f.sayPage(f.saveWords().Unavailable)
		return
	}
	e.prepared = &prepared
	if v.page.overwriteQuestion && len(prepared.Existing) != 0 {
		e.confirmTop = 0
		if v.page.keyboardFocus {
			v.setFocus(saveCancelControl)
		}
		if c := v.page.Overwrite; c.windowed() {
			v.ui.question = c.question(f.menuDisplayText(target.Label))
			v.ui.question.Default = 1 // Enter answers No (DIV-7174)
		}
		return
	}
	f.commitSavePage(len(prepared.Existing) != 0)
}

func (f *flow) commitSavePage(overwrite bool) {
	v, ok := f.saveView()
	if !ok || v.edit.prepared == nil || v.edit.prepared.Commit == nil {
		return
	}
	e := v.edit
	err := f.requestSave(saveRowPage, func() (string, error) {
		prepared := e.prepared
		_, err := prepared.Commit(overwrite)
		e.prepared = nil
		if err != nil {
			return "", err
		}
		f.saveDialogSeams.Directory = e.request.Directory
		return prepared.Notice, nil
	})
	if err != nil && v.page.keyboardFocus {
		v.setFocus(saveNameControl)
	}
}
