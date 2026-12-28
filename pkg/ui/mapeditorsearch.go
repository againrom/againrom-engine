package ui

import (
	"fmt"
	"image"
	"strings"
)

// File's Search row and Ctrl+F open the same field below File. Its hits use
// the bar's drop-down and choose the same member as the tree.

// searchKey names the field's drop-down, key row and text input.
const searchKey = "search"

const searchFieldW = 220

func (e *MapEditor) searchEntry() barEntry {
	l := e.searchLayout()
	entry := barEntry{key: searchKey, menu: true, field: true}
	if len(l.Bar.Cells) > 0 {
		entry.rect = l.Bar.Cells[0].Rect
	}
	return entry
}

func (e *MapEditor) searchLayout() popupLayout {
	top := e.toolbarRect().Max.Y
	bounds := image.Rect(0, top, e.window.X, max(top, e.mapBottom(top)-mapLeastHeight))
	return barLayoutOf(e.stripSpecOf(&e.strips[stripSearch], bounds, e.search.text, "", func() popupSpec {
		bar := popupBar{Strip: true, Pad: popupPad, Height: fontHeight(e.bodyFont(), 15) + popupRowExtra}
		for _, cell := range e.topBarLayout().Bar.Cells {
			if barKeys[cell.Index].key == "file" {
				bar.Inset = cell.Rect.Min.X
				break
			}
		}
		row := e.searchFieldRow()
		bar.Groups = []popupBarGroup{{Entries: []popupBarEntry{{Edit: &row, PreferredWidth: searchFieldW}}}}
		return barSpec(bar, bounds)
	}))
}

func (e *MapEditor) chromeContentTop() int { return e.edgesOf().top }

func (e *MapEditor) contentTopLaid() int {
	if e.searchRowShown() {
		return e.searchLayout().Rect.Max.Y
	}
	return e.toolbarRect().Max.Y
}

func (e *MapEditor) drawSearchBar(pic *image.RGBA) {
	if !e.searchRowShown() {
		return
	}
	l := e.searchLayout()
	if len(l.Bar.Cells) > 0 {
		row := e.searchRow()
		l.Bar.Cells[0].Edit = &row
		e.noteWindow(l.Rect)
		e.drawBar(pic, l)
	}
}

// searchRows is the most hits the open list shows at once.
const searchRows = 16

type barSearch struct {
	text           string
	typing         bool
	closeOnRelease bool
}

func (e *MapEditor) searchRowShown() bool {
	return e.search.closeOnRelease || e.searchTyping()
}

func (e *MapEditor) searchTyping() bool {
	return e.search.typing && !e.search.closeOnRelease && e.doc != nil && !e.modMode() && !e.prompt.open() && !e.objectTyping() && e.pathDialog.pending == nil
}

// searchHits are the members the search text finds, category by category in
// the bar's order, each in its tree order; none for a blank text.
func (e *MapEditor) searchHits() []treeMember {
	return e.searchHitsOf(e.search.text)
}

// searchHitsOf are the members text finds, as the field finds them.
func (e *MapEditor) searchHitsOf(text string) []treeMember {
	if e.doc == nil || strings.TrimSpace(text) == "" {
		return nil
	}
	var out []treeMember
	for _, c := range editorCategories {
		for _, m := range e.treeMatches(c, text) {
			if m.row.member {
				out = append(out, m)
			}
		}
	}
	return out
}

// searchItems are the open list's rows: each hit's category word, then its
// tree row's text.
func (e *MapEditor) searchItems() []menuItem {
	var out []menuItem
	for _, m := range e.searchHits() {
		out = append(out, menuItem{key: searchKey, label: searchItemLabel(m.row.of, m.text, e.word)})
	}
	return out
}

func searchItemLabel(category, name string, word func(string) string) string {
	if c, ok := categoryByKey(category); ok {
		return fmt.Sprintf("%s: %s", word(c.word), name)
	}
	return name
}

// searchFollow keeps the field open while typing, with the first hit
// highlighted when there are hits.
func (e *MapEditor) searchFollow() {
	switch {
	case e.searchTyping():
		e.menu, e.menuModel = searchKey, nil
	case e.menu == searchKey:
		e.menu = ""
	}
}

// keySearch is Ctrl+F: the search field takes the typed text, its text
// selected so typing replaces it, and its hits listed again.
func (e *MapEditor) keySearch(string) error {
	if e.doc == nil {
		return nil
	}
	e.endFieldTyping()
	e.menu = ""
	e.tree.typing = false
	e.search.typing, e.search.closeOnRelease = true, false
	if m, _ := e.inputModel(); m != nil {
		m.SelectAll()
	}
	e.searchFollow()
	e.relayout()
	return nil
}

// searchLeave ends the field's typing and closes its list; clear also
// empties its text, as Esc does.
func (e *MapEditor) searchLeave(clear bool) {
	showing := e.searchRowShown()
	e.search.typing, e.search.closeOnRelease = false, false
	if clear {
		e.search.text = ""
	}
	if e.menu == searchKey {
		e.menu = ""
	}
	if showing {
		e.relayout()
	}
}

// searchModel is the open hit list's model, nil while the list is closed.
func (e *MapEditor) searchModel() *Picker {
	if b, ok := e.openMenuEntry(); ok && b.key == searchKey {
		e.menuDropdown(b, true)
		return e.menuModel
	}
	return nil
}

// chooseHit chooses hit n: the field leaves typing, its text kept, and the
// member is chosen as a press on its tree row chooses it, a group by
// chooseGroup and any other member by chooseListed.
func (e *MapEditor) chooseHit(n int) {
	hits := e.searchHits()
	if n == len(hits) && e.canSearchTexts() {
		e.searchLeave(false)
		e.openPrompt(editorPrompt{kind: promptTextReplace, field: 1, typed: &typedFields{clears: true,
			fields: []typedField{
				{label: "editor.texts.find"}, {label: "editor.texts.with"},
				{label: "editor.texts.language", values: append([]string{e.word("editor.texts.all")}, textLanguageCodes()...)},
				{label: "editor.texts.mode", values: []string{e.word("editor.texts.literal"), e.word("editor.texts.regex")}},
			},
			text: []string{e.search.text, "", "", ""}}})
		return
	}
	if n < 0 || n >= len(hits) {
		return
	}
	e.searchLeave(false)
	if r := hits[n].row; r.group.set {
		e.chooseGroup(r.group, true)
	} else {
		e.chooseListed(r.record)
	}
}

func (e *MapEditor) canSearchTexts() bool {
	if _, ok := Seam[ModTexts](e.modEdits()); !ok {
		return false
	}
	return e.searchTyping() && e.search.text != "" && e.currentModStatus().Open
}

func (e *MapEditor) acceptTextReplace() error {
	lang := append([]string{""}, textLanguageCodes()...)[e.prompt.typed.value("editor.texts.language")]
	a := textReplace{Find: e.typedText(0), Replace: e.typedText(1), Lang: lang, Regex: e.prompt.typed.value("editor.texts.mode") == 1, Dry: true}
	preview, err := e.commandReplaceText(a)
	if err != nil {
		e.prompt.previewText = ""
		e.message = e.refusalText(err)
		return nil
	}
	report := preview.detail
	n := report["count"].(int)
	summary := fmt.Sprintf(e.word("editor.texts.preview"), n)
	if missing := report["no_hit"].([]string); len(missing) > 0 {
		summary += " " + fmt.Sprintf(e.word("editor.texts.missing"), strings.Join(missing, ", "))
	}
	if lang != "" {
		summary += " " + e.word("editor.texts.tagged")
	}
	blocked := report["blocked"].(bool)
	if blocked {
		summary = e.word("editor.texts.blocked") + " " + summary
	} else if n > 0 {
		summary += " " + e.word("editor.texts.apply")
	}
	details := textPreview(report)
	if n == 0 || blocked || e.message != summary || e.prompt.previewText != details {
		e.message = summary
		e.prompt.previewText = details
		e.prompt.preview = nil
		return nil
	}
	a.Dry = false
	if _, err = e.commandReplaceText(a); err != nil {
		e.prompt.previewText = ""
		e.message = e.refusalText(err)
		return nil
	}
	e.leave(leavePrompt)
	e.message = fmt.Sprintf(e.word("editor.texts.done"), n)
	return nil
}

// searchRow is the search field as a text field row: its text, its hint
// while empty and, while it takes the typed text, its text view.
func (e *MapEditor) searchRow() popupRow {
	row := e.searchFieldRow()
	if e.searchTyping() {
		row.Focus = true
		row.Edit = e.inputView(editorTextSpan{0, len([]rune(e.search.text))}, false)
	}
	return row
}

func (e *MapEditor) searchFieldRow() popupRow {
	return popupRow{Kind: popupEdit, Value: e.search.text, Hint: e.word("editor.bar.search"), FitEdit: true}
}

// searchInputAt is the search field's text view under p: a press there makes
// the field take the typed text; while it does, a drag keeps it.
func (e *MapEditor) searchInputAt(p image.Point, press bool) (*editorTextView, image.Rectangle, bool) {
	if !e.searchTyping() {
		return nil, image.Rectangle{}, false
	}
	l := e.searchLayout()
	if len(l.Bar.Cells) == 0 {
		return nil, image.Rectangle{}, false
	}
	box := l.Bar.Cells[0].Rect
	if press {
		if part, _ := l.hit(p); part != popupRowControl || e.chromeHit(p) != popMenu {
			return nil, image.Rectangle{}, false
		}
	}
	v := e.inputView(editorTextSpan{0, len([]rune(e.search.text))}, false)
	return v, box, v != nil
}

// searchPressOff yields input while the row holds its space through release.
func (e *MapEditor) searchPressOff(target editorPopupID) {
	if !e.search.typing || target == popMenu && e.menu == searchKey {
		return
	}
	if !e.searchTyping() {
		e.searchLeave(false)
		return
	}
	e.search.closeOnRelease = true
	if e.menu == searchKey {
		e.menu = ""
	}
}

// SearchLines are the bar search's hit rows as text, as TreeLines writes the
// tree's, for a headless driver.
func (e *MapEditor) SearchLines() []string {
	var out []string
	for _, it := range e.searchItems() {
		out = append(out, it.label)
	}
	return out
}
