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
	s.view().focusOn(saveNameControl)
	_, s.selectedText = page.rules().fill(SaveEntry{})
}

// slotTarget is the file the typed label writes: the listed save whose label
// equals it, or the chosen row, or a new slot. Of several equal labels the
// first listed one is taken (R2-ENGINE-5351), or the chosen row where the
// page's row says so. The choice does not move.
func (v pageView) slotTarget() (entry SaveEntry, newSlot, ok bool) {
	label := *v.nameField()
	chosen, _, picked := v.selected()
	if picked && v.page.overwriteQuestion && chosen.Label == label {
		return chosen, false, true
	}
	key := label
	if v.page.MatchBytes {
		key = v.labelBytes(label)
	}
	for _, e := range v.saves {
		row := e.Label
		if v.page.MatchBytes {
			row = e.LabelBytes
		}
		if key != "" && row == key {
			return e, false, true
		}
	}
	if picked {
		return chosen, false, true
	}
	if v.page.Slot == nil {
		return SaveEntry{}, false, false
	}
	listed := make([]string, len(v.saves))
	for i, e := range v.saves {
		listed[i] = e.Name
	}
	name := v.page.Slot(v.edit.request.Directory, label, listed)
	return SaveEntry{Name: name, Label: label}, true, name != ""
}

// labelBytes is label in the bytes a save stores, empty where a character has
// none.
func (v pageView) labelBytes(label string) string {
	b := make([]byte, 0, len(label))
	for _, r := range label {
		c, ok := v.encode(r)
		if !ok {
			return ""
		}
		b = append(b, c)
	}
	return string(b)
}

// submitSavePage is Ok on the save page: it prepares the write, asks the
// overwrite question where the page has one, and commits.
func (f *flow) submitSavePage() {
	v, ok := f.saveView()
	if !ok || v.lacksName() {
		return
	}
	e := v.edit
	f.clearMessage()
	if e.prepared != nil {
		f.commitSavePage(true)
		return
	}
	v.encode = f.menuEncoder()
	target, newSlot, ok := v.page.rules().target(v)
	if !ok || f.saveDialogSeams.Prepare == nil {
		f.sayEngine(f.saveWords().Unavailable)
		return
	}
	request := e.request
	request.NewSlot = newSlot && !v.page.overwriteQuestion
	request.Name = target.Name
	prepared, err := f.saveDialogSeams.Prepare(request)
	if err != nil {
		f.sayEngine(err.Error())
		return
	}
	if prepared.Commit == nil || len(prepared.Paths) == 0 {
		f.sayEngine(f.saveWords().Unavailable)
		return
	}
	e.prepared = &prepared
	if v.page.overwriteQuestion && len(prepared.Existing) != 0 {
		e.confirmTop = 0
		v.setFocus(saveCancelControl)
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
	if err != nil {
		v.setFocus(saveNameControl)
	}
}
