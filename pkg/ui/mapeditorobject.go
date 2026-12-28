package ui

import (
	"fmt"
	"image"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The object popup edits every field of the selected record at once. Its
// rows come from the host's field table (InspectionEdits.Fields) and its
// choices from the same table; Apply writes every changed field as one edit.

// InspectionFieldValue is one edit. Equal Step values form a batch;
// rising steps replay a draft within one history entry.
type InspectionFieldValue struct {
	Step      uint32
	Key       string
	Value     int64
	Text      bool
	TextValue string
	// New asks for a new script node of the key's kind, whose id the key
	// then takes: a trigger's condition or action slot.
	New bool
}

// InspectionFieldSet is implemented by edits that write several fields of
// one record as one history entry, through the same checks as SetField and
// SetTextField. A refused field refuses the whole set and changes nothing.
type InspectionFieldSet interface {
	SetFields(kind RecordKind, index int, values []InspectionFieldValue) (*InspectionDocument, error)
}

type InspectionObjectSet interface {
	SetObject(RecordKind, int, []InspectionFieldValue, *image.Point) (*InspectionDocument, error)
}

// objectEdit holds the popup's draft, fields, focus and open picker.
type objectEdit struct {
	pending []InspectionFieldValue
	section int
	detail  string
	move    *image.Point
	unit    unitSettingsView
	doc     *InspectionDocument
	record  int
	fields  []InspectionField
	buf     []string
	focus   int
	open    int
	choice  *Picker
	// table is the list a page's table field stands in, kept while its rows
	// are the same so its scroll holds; tableKeys are the keys of the
	// actions its rows run.
	table     *Picker
	tableKeys []string
	choices   choiceList
	search    string
	note      string
	first     int // the spec row of the first field
	cell      int // the spec row of the cell, -1 when it is not movable
	// rowField maps a spec row to the field it edits; rowField2 maps a
	// paired row to its second field; rowActs are the actions of a script
	// popup row's buttons.
	rowField  map[int]int
	rowField2 map[int]int
	rowActs   map[int][]string
	// modKeys holds the field keys of row buttons and rowActs their values.
	modKeys map[int][]string
	// listRows maps a choice row to the field and value it sets.
	listRows map[int]ModField
	rowOpen  map[int]int
	// rowBlock maps a spec row to the plain view block it opens and closes;
	// usesShown reports that the plain view listed the script nodes naming
	// the record; viewOffer marks a view switch offer.
	rowBlock  map[int]string
	usesShown bool
	viewOffer bool
	// usesFold is 1 + the spec row of the used-by fold, 0 for none;
	// usesTurned marks the fold opened or closed against its default.
	usesFold   int
	usesTurned bool
	// band stands the unit window's card in a band under its rows, scrolled
	// with them: the room is lower than the card held in its column.
	band bool
	// addedPair and addedAct mark a trigger's pairs and action slots shown
	// before a node is chosen for them; types are a node's slot types as
	// its chosen operation sets them; pickField is the field a cell pick
	// fills, -1 for none.
	addedPair, addedAct []bool
	types               [10]uint32
	pickField           int
	// signature is the operation and group command types was set for.
	signature [2]int64
	// messageGrid is 1 + the field of the message popup's open speaker grid;
	// 0 is closed.
	messageGrid int
	// names are the names typed here for variables, by number; Apply writes
	// them with the window's edit.
	names map[uint32]string
	// wiz is the trigger wizard's rows, nil when the popup is no wizard.
	wiz            *wizardState
	messageParts   []InspectionMessagePart
	messageChanged bool
	// madeSpeakers are the speakers the speaker pick made of units no record
	// showed, by number, each its placement unit: Apply writes their
	// records with the message.
	madeSpeakers map[int64]int
	// lines are the lines' drafts by card number, sel the number of the one
	// on show, extra the first field after the cards' and the dialog choice,
	// dialogAt 1 + the dialog choice's field (0 for none), shared the card
	// numbers whose cells have one speaker; rowSelect and rowReply map a spec
	// row to the line or the reply it shows.
	lines     map[int]*dlgLine
	sel       int
	extra     int
	dialogAt  int
	shared    map[int]bool
	rowSelect map[int]int
	rowReply  map[int]int
	// messageGone are the page numbers whose cards are struck until Apply.
	messageGone map[int]bool
	// textFirst is the first line a scrolled text field shows, by field; it
	// holds while the field's text is the one it was scrolled at.
	textFirst map[int]textScroll
	// fieldsTop is the first line the Dialog window's right column shows.
	fieldsTop int
}

// textScroll is a text field's first shown line and the text and caret it was
// set for.
type textScroll struct {
	first int
	of    string
	caret int
}

// loadObject reads the selected record's fields when the record or the
// document changed since they were read.
// dropObject makes loadObject read the object window's fields again, with
// no map open as with one.
func (e *MapEditor) dropObject() { e.obj.doc, e.obj.record = nil, -2 }

// modObjectRecord is the record the object window's fields are read for
// while it shows the mod: no record of the map, so a selection made on the
// map leaves the window's fields, focus and typed values as they are.
const modObjectRecord = -3

// A nil commitField keeps edits buffered until Apply. A zero notes limit
// leaves all notes visible. Only workspace records supply a field scope.
type objectWindowRules struct {
	record                         int
	scope                          func(*MapEditor) string
	rows                           func(*MapEditor) (popupSpec, []int, bool)
	commitField                    func(*MapEditor) error
	buttons                        func(*MapEditor) []modButtonRow
	action                         func(*MapEditor, string, string) error
	key                            func(*MapEditor, string) (bool, error)
	notes                          windowNotes
	fieldsTop                      *int
	gridTop                        *int
	chain, characterSuffix, source string
	toolbar                        []string
	searchChoices, keepOnSwitch    bool
	// modal marks the mod window's row; bind points a row's state columns
	// and its record at the editor's own.
	modal bool
	bind  func(*MapEditor, *objectWindowRules)
}

type windowNotes struct {
	lines     int
	top, last *int
}

func (e *MapEditor) windowRules() objectWindowRules {
	row := e.windowRow
	if row == nil {
		row = &objectWindowRow
	}
	w := *row
	w.bind(e, &w)
	return w
}

// selectWindow makes row the window the object window shows; an editor that
// selected none shows objectWindowRow. It is the only writer of the selection.
func (e *MapEditor) selectWindow(row *objectWindowRules) { e.windowRow = row }

// objectWindowRow is the object window's own row: the selected map record's
// fields, buffered until Apply, with no scope, buttons, notes or toolbar.
var objectWindowRow = objectWindowRules{
	record: -1, scope: nil, rows: nil, commitField: nil,
	buttons: nil, action: nil, key: nil,
	notes: windowNotes{}, fieldsTop: nil, gridTop: nil,
	chain: "", characterSuffix: "", source: "", toolbar: nil,
	searchChoices: false, keepOnSwitch: false, modal: false, bind: objectWindowBind,
}

// objectWindowBind points the object row's record at the selected one.
func objectWindowBind(e *MapEditor, w *objectWindowRules) { w.record = e.selected }

var modWindowRow objectWindowRules

func (e *MapEditor) modWindowRules() objectWindowRules {
	w := modWindowRow
	modWindowBind(e, &w)
	return w
}

// modWindowBind points the mod row's scroll columns at the editor's state.
func modWindowBind(e *MapEditor, w *objectWindowRules) {
	w.notes.top, w.notes.last = &e.modNotesTop, &e.modNotesMore
	w.fieldsTop, w.gridTop = &e.modFieldsTop, &e.modGridTop
}

func init() {
	modWindowRow = objectWindowRules{
		record: modObjectRecord, scope: (*MapEditor).modFieldScope,
		rows: (*MapEditor).modSpec, commitField: (*MapEditor).applyModField,
		buttons: (*MapEditor).activeModButtons,
		action:  (*MapEditor).modAction, key: (*MapEditor).modKey,
		notes: windowNotes{lines: modNotesShown},
		chain: ModChainKey, characterSuffix: ".character", source: "source",
		toolbar:       []string{"add", "up", "down", "remove"},
		searchChoices: true, keepOnSwitch: true, modal: true, bind: modWindowBind,
	}
}

func (w objectWindowRules) characterDetail(key string) (string, bool) {
	if w.characterSuffix != "" {
		if prefix, ok := strings.CutSuffix(key, w.characterSuffix); ok {
			return prefix + ".", true
		}
	}
	return "", false
}

// objectRecord is the record the object window shows now.
func (e *MapEditor) objectRecord() int {
	return e.windowRules().record
}

func (e *MapEditor) loadObject() {
	o := &e.obj
	if o.doc == e.doc && o.record == e.objectRecord() {
		return
	}
	e.objectLoads++
	*o = objectEdit{doc: e.doc, record: e.objectRecord(), focus: -1, open: -1, cell: -1, pickField: -1}
	if scope := e.windowRules().scope; scope != nil {
		if host, ok := e.workspace(); ok {
			o.fields = e.modPageView(host.WorkspaceFields(scope(e)))
			if e.pageRules().graph {
				page, _ := e.modGraph()
				if graphEditable(page) {
					// The page's buttons are rows of the selected box's fields:
					// the map's own first, the arrow and the new map after them.
					if i := slices.IndexFunc(page.Nodes, func(n CampaignGraphNode) bool { return n.Kind == GraphMission && n.Number == e.graphMission }); i >= 0 && !e.graphPicked && !e.graphAdd && (page.Nodes[i].Source != "" || page.Nodes[i].ModMission > 0) {
						o.fields = append([]InspectionField{{Key: "graph.open", Label: e.plainWord("editor.graph.open"), Action: true}}, o.fields...)
					}
					if !e.graphAdd {
						o.fields = append(o.fields, InspectionField{Key: "graph.add", Label: e.plainWord("editor.graph.addmap"), Action: true, Of: graphCaptionKey})
					}
					o.fields = append(o.fields, InspectionField{Key: "graph.legend", Label: e.plainWord("editor.graph.legend"), Action: true, Of: graphCaptionKey})
					if slices.ContainsFunc(o.fields, func(f InspectionField) bool { return f.Key == "AutoGetMission" }) {
						o.fields = append(o.fields, InspectionField{Key: "graph.link", Label: e.plainWord("editor.graph.link"), Action: true}, InspectionField{Key: "graph.unlink", Label: e.plainWord("editor.graph.unlink"), Action: true})
					}
				}
			}
			for _, f := range o.fields {
				o.buf = append(o.buf, fieldInput(f))
			}
		}
		return
	}
	if e.messagePage != 0 {
		if host, ok := Seam[InspectionMessages](e.doc.Edits); ok {
			if e.dialog != nil {
				o.lines = e.dialog.lines
				e.loadMessageFields(e.dialog.parts)
			} else {
				e.loadMessageFields(host.MessageParts(e.messagePage))
			}
		}
		return
	}
	kind, index := e.selectedRecord()
	if index < 0 || !e.editable() {
		return
	}
	if v, ok := e.scriptPopup(); ok {
		e.loadScriptObject(v)
		return
	}
	o.fields = e.doc.Edits.Fields(kind, index)
	for _, f := range o.fields {
		o.buf = append(o.buf, fieldInput(f))
	}
}

func (e *MapEditor) objectHasFields() bool {
	e.loadObject()
	return len(e.obj.fields) > 0
}

// modTableRows is the most rows a page's table shows before it scrolls.
const modTableRows = 12

// hostTable gives popup s a table's list box: its columns, with the heads and
// shares the host names, and a row of cells per row of t. No row is selected;
// a press on a row runs the action its key names.
func (e *MapEditor) hostTable(s *popupSpec, t *InspectionTable) {
	o := &e.obj
	rows := make([]PickerRow, len(t.Rows))
	o.tableKeys = o.tableKeys[:0]
	for i, r := range t.Rows {
		cells := make([]string, len(r.Cells))
		for k, c := range r.Cells {
			cells[k] = c
		}
		rows[i].Text, rows[i].Choosable = strings.Join(cells, "\t"), true
		o.tableKeys = append(o.tableKeys, r.Key)
	}
	switch {
	case o.table == nil || t.Chosen == 0 && !slices.EqualFunc(o.table.Rows(), rows, func(a, b PickerRow) bool { return a.Text == b.Text }), len(o.table.Rows()) != len(rows):
		o.table = NewPicker(rows).SetWindow(min(len(rows), modTableRows))
		o.table.sel = -1
	default:
		// An edit of a chosen row's text leaves the list where it stands.
		o.table.SetRows(rows)
	}
	if t.Chosen > 0 && o.table.sel != t.Chosen-1 {
		o.table.Select(t.Chosen - 1)
	}
	s.List, s.ListRows = o.table, min(max(1, len(rows)), modTableRows)
	for k, h := range t.Heads {
		share := 1
		if len(t.Shares) > 0 {
			share = t.Shares[min(k, len(t.Shares)-1)]
		}
		s.ListColumns = append(s.ListColumns, listColumn{Head: h, Share: share})
	}
}

// objectFieldRows adds the cell's pick row and a row per field to the object
// popup, and its Apply and Cancel buttons.
func (e *MapEditor) objectFieldRows(s *popupSpec, links *[]int) {
	e.loadObject()
	o := &e.obj
	w := e.windowRules()
	r := InspectionRecord{Kind: KindMod}
	if w.scope == nil {
		r = e.doc.Records[e.selected]
	}
	o.rowBlock, o.usesShown, o.viewOffer, o.cell, o.usesFold = nil, false, false, -1, 0
	ownPair := slices.ContainsFunc(o.fields, func(f InspectionField) bool { return f.CellPair != "" && f.CellOwn })
	if r.Spatial && e.editable() && r.Kind.Placed() && len(s.Rows) > 0 && !ownPair {
		s.Rows[len(s.Rows)-1].Kind = popupPick
		s.PickLabel = e.word("editor.object.pick")
		o.cell = len(s.Rows) - 1
	}
	if len(o.fields) == 0 {
		if !r.Kind.Fielded() {
			s.TitleHelp = e.word("editor.object.readonly")
		}
		return
	}
	plain, plainShown := e.plainTable()
	if plainShown && r.Spatial && len(s.Rows) > 0 {
		s.Rows[len(s.Rows)-1].Label = e.word("editor.plain.position")
	}
	// The plain view's words show whole: its labels are not cut to a
	// column, and the window fits them as a floating window
	// does, the label column widened to them or a label over its field.
	s.Fit = s.Fit || plainShown
	native := e.nativeUnitWindow()
	// The unit window's sections head its fields.
	if w.scope == nil && !plainShown && !native {
		s.Rows, *links = append(s.Rows, popupRow{Kind: popupHeading, Label: e.word("editor.object.fields")}), append(*links, 0)
	}
	o.first = len(s.Rows)
	o.rowField = map[int]int{}
	o.rowField2 = map[int]int{}
	paired := map[int]bool{}
	covered := map[string]bool{}
	for _, f := range o.fields {
		for _, k := range f.Covers {
			covered[k] = true
		}
		for _, sl := range f.Slots {
			covered[sl.Key] = true
		}
	}
	pairOf := map[int]int{}
	for i, f := range o.fields {
		if f.Pair == "" {
			continue
		}
		for j, other := range o.fields {
			if j != i && other.Key == f.Pair {
				paired[j] = true
				pairOf[i] = j
				break
			}
		}
	}
	card, fields := e.unitSettings()
	// The unit window shows each section its mode keeps in a column, as
	// many columns as the window's width holds; the card stands under the
	// identity section in a mode that shows it.
	mode := e.unitModeShown()
	if card != nil && (!native || mode.card) {
		// A unit with no name and no class text has no name line on its card;
		// a blank name keeps the line, so the name input stands on the card.
		if _, named := PanelSubjectName(*card); !named && slices.ContainsFunc(fields, func(f InspectionField) bool { return f.Key == "name" && !f.ReadOnly }) {
			blank := *card
			blank.Name = " "
			card = &blank
		}
		// A person's card states the spell book caption whatever his mana,
		// so the book can be set on a unit that has none yet.
		if card.Char.Band == CharacterBandPerson && slices.ContainsFunc(fields, func(f InspectionField) bool { return f.Book != nil }) {
			shown := *card
			word := "editor.unit.book.none"
			for _, b := range fields {
				if b.Book != nil && slices.ContainsFunc(b.Book.Cells, func(c SpellEntry) bool { return c.ID != 0 && !c.Dim }) {
					word = "editor.unit.book.uses"
				}
			}
			shown.SpellcasterCaption = e.word(word)
			card = &shown
		}
		s.Card = card
		s.CardFont = e.cardFont
	}
	var shown []string
	if native {
		if mode.small {
			// The small window is one column of essentials.
			s.Width = min(e.unitWindowWidth()-32, max(e.unitColumnWidth(*s), 420))
			s.ColumnWidth = s.Width - 2*popupPad
			s.Columns = 1
			s.CentreSize = image.Pt(min(e.popupBounds().Dx(), s.Width+widgetSpriteSize+2), e.popupRoom().Dy()-16)
			s.At = e.keptCorner(popObject)
		} else {
			shown = e.unitSectionsShown(mode, card)
			s.Width = e.unitWindowWidth() - 32
			column := e.unitColumnWidth(*s)
			s.ColumnWidth = column - 2*popupPad
			full := min(len(e.unitSectionsShown(unitModes[unitModeDetailed], card)), max(1, s.Width/column))
			s.CentreSize = image.Pt(min(e.popupBounds().Dx(), full*column+widgetSpriteSize+2), e.popupRoom().Dy()-16)
			s.Columns = max(1, min(len(shown), s.Width/column))
			if o.band {
				// One column over the band takes the window's whole width.
				s.Columns, s.ColumnWidth = 1, 0
			}
			// A window nobody resized is as wide as its columns need, not as
			// wide as the editor allows.
			if e.places[popObject].size.X == 0 {
				s.Width = min(s.Width, s.Columns*column)
			}
			s.At = e.keptCorner(popObject)
		}
	}
	textWidth := 378
	if native {
		textWidth = max(100, s.Width/max(1, s.Columns)-2*popupPad-20)
	}
	group := ""
	var pageNotes []pageNote
	// fieldRows adds field i's rows under label, its own when label is
	// empty, after its group's heading where heads is set and the group
	// changes. It reports the row that edits the field, -1 for none. Both
	// views build their field rows through it.
	fieldRows := func(i int, label string, heads bool) int {
		f := o.fields[i]
		start := len(s.Rows)
		deferColumn := func() {
			if !native && s.Columns > 1 {
				for k := start; k < len(s.Rows); k++ {
					s.Rows[k].Column = f.Column
				}
			}
			if native && s.Columns > 1 {
				column := unitColumn(f.Section, shown, s.Columns)
				for k := start; k < len(s.Rows); k++ {
					s.Rows[k].Column = column
				}
			}
		}
		if fields != nil && !slices.ContainsFunc(fields, func(current InspectionField) bool { return current.Key == f.Key }) {
			return -1
		}
		if hiddenField(r, f) || f.Grid || f.Book != nil || f.WorldMap != nil || paired[i] || covered[f.Key] {
			return -1
		}
		if f.ReadOnly && f.Note != NoteNone && w.notes.lines > 0 {
			pageNotes = append(pageNotes, e.fieldNotes(f)...)
			return -1
		}
		if heads && f.Group != group {
			group = f.Group
			s.Rows, *links = append(s.Rows, popupRow{Kind: popupHeading, Label: f.Group, Help: e.groupNote(f.Group)}), append(*links, 0)
		}
		body := len(s.Rows)
		if f.ReadOnly {
			for _, current := range fields {
				if current.Key == f.Key {
					f = current
					break
				}
			}
			if id := e.linkedRecord(f.Link); id >= 0 {
				if label == "" {
					label = f.Label
				}
				s.Rows, *links = append(s.Rows, popupRow{Kind: popupLink, Label: "> " + label}), append(*links, -(id+1))
			}
			if f.List {
				e.modChoiceRows(s, links, f)
				deferColumn()
				return -1
			}
			if w.chain != "" && f.Key == w.chain {
				e.modChainRow(s, links, f)
				deferColumn()
				return -1
			}
			lines := f.Lines
			if f.Path != "" {
				lines = []InspectionLine{{Text: e.pathLine(f, max(textWidth, s.Width/max(1, s.Columns)-2*popupPad-20))}}
			}
			if len(lines) == 0 && f.Text && f.TextValue != "" {
				// A read-only text field that gives no lines of its own
				// reads as its label and value.
				lines = []InspectionLine{{Text: strings.TrimPrefix(f.Label+": "+f.TextValue, ": ")}}
			}
			// A line that carries row buttons (a table row of a list page)
			// takes its column's width less its buttons.
			lineWidth := textWidth
			if w.action != nil && slices.ContainsFunc(o.fields, func(g InspectionField) bool { return g.Action && g.Of == f.Key }) {
				lineWidth = max(textWidth, max(s.Width, e.modWindowSize().X)/max(1, s.Columns)-2*popupPad-popupButtonW-60)
			} else if w.scope != nil && e.pageRules().missions {
				lineWidth = max(textWidth, e.modWindowSize().X/max(1, s.Columns)-2*popupPad-20)
			}
			if f.Table != nil && s.List == nil {
				e.hostTable(s, f.Table)
				s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Hosts: true}), append(*links, 0)
				lines = nil
			}
			for _, line := range lines {
				kind := popupText
				if line.Role == "heading" {
					kind = popupHeading
				}
				parts := []string{line.Text}
				if f.Path == "" {
					parts = editorTextLines(e.bodyFont(), line.Text, lineWidth)
				}
				for _, part := range parts {
					s.Rows, *links = append(s.Rows, popupRow{Kind: kind, Label: part}), append(*links, 0)
				}
			}
			if f.Picture != nil {
				s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Portrait: f.Picture, Lines: 4}), append(*links, 0)
			}
			if len(f.Slots) > 0 {
				cards := f.Slots
				s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Slots: cards, Lines: slotCardLines}), append(*links, 0)
			}
			if w.action != nil && len(s.Rows) > body {
				e.modRowButtons(&s.Rows[body], body, f.Key)
				if len(s.Rows[body].Buttons) > 0 && s.Rows[body].Tip == "" {
					s.Rows[body].Tip = s.Rows[body].Label
				}
			}
			deferColumn()
			return -1
		}
		if r.Kind == KindPlayer {
			// A player's own window reads its fields; the Players window
			// edits them.
			s.Rows, *links = append(s.Rows, e.playerFieldRow(f)), append(*links, 0)
			return -1
		}
		n := len(s.Rows)
		o.rowField[n] = i
		if label == "" {
			label = f.Label
		}
		// A text kept per language says which language this field edits;
		// a pair of fields tags each of its halves instead.
		if _, hasPair := pairOf[i]; f.Tag != "" && !hasPair && label != "" {
			label += " (" + f.Tag + ")"
		}
		// A window of several columns gives each label its column or a line
		// of its own (popupFlowOf), so its labels stay whole.
		if !native && !plainShown && s.Columns < 2 {
			label = editorClip(e.bodyFont(), label, 150)
		}
		row := popupRow{Kind: popupEdit, Label: label, Value: o.buf[i], Focus: i == o.focus}
		if len(f.Choices) > 0 {
			row.Kind, row.Value = popupChoice, choiceText(f, o.buf[i])
			row = row.withChoices(f.Choices, f.ChoicePad, o.buf[i])
			if f.Strip {
				row = e.stripRow(row, f, o.buf[i])
			}
		} else if f.Text {
			row.Value = o.buf[i]
		}
		if f.Wrap && row.Kind == popupEdit {
			row.Kind, row.Lines, row.Whole = popupMultiline, 1, true
		}
		if f.TextLines > 0 && (row.Kind == popupEdit || row.Kind == popupMultiline) {
			row.Kind, row.Lines, row.Whole = popupMultiline, f.TextLines, false
		}
		if row.Kind == popupMultiline {
			if scroll, ok := o.textFirst[i]; ok && scroll.of == o.buf[i] {
				row.First, row.Scrolled = scroll.first, true
			}
		}
		if f.Action {
			// An action field is its button alone: the caption is the
			// button's, and what the field means is the button's tip.
			row.Kind = popupText
			row.Label = ""
			row.Value = ""
			row.Buttons = []string{f.Label}
			row.Armed, row.Focus = []bool{row.Focus}, false
			if f.Meaning != "" {
				row.ButtonTips = []string{f.Meaning}
			}
			if f.Off != "" {
				row.Disabled, row.ButtonTips = []bool{true}, []string{f.Off}
			}
		}
		if f.CellPair != "" && e.editable() {
			row.Buttons = []string{e.word("editor.object.pick")}
			row.Armed = []bool{e.pick == pickScriptCell && o.pickField == i}
		}
		if detail, ok := w.characterDetail(f.Key); ok {
			// A per-character row opens its details and removes itself.
			row.Buttons = []string{e.word("editor.mod.details")}
			gone := detail + "remove"
			if slices.ContainsFunc(o.fields, func(g InspectionField) bool { return g.Key == gone && g.Action }) {
				row.Buttons = append(row.Buttons, e.word("editor.mod.remove"))
			}
		}
		// The field's meaning is its (?) help, never lines in the window.
		meaning := f.Meaning
		if fields == nil && w.commitField == nil && o.buf[i] != fieldInput(f) {
			// A map object's meaning describes its saved value; a mod field's
			// help is the same whatever is typed.
			meaning = ""
		}
		inherited := f.Inherited
		for _, current := range fields {
			if current.Key == f.Key {
				inherited, meaning = current.Inherited, current.Meaning
				break
			}
		}
		if native && slices.Contains(personQuiet, f.Key) {
			meaning = ""
		}
		if f.Inherit {
			if row.Value == "" {
				row.Hint = inherited
			} else {
				row.Ink, row.Buttons = editorGold, []string{e.word("editor.unit.clear")}
			}
		}
		if row.Focus && row.Kind == popupEdit {
			if b := e.bodyFont(); b != nil {
				row.Caret = b.Advance(row.Value)
			}
		}
		if j, hasPair := pairOf[i]; hasPair && row.Kind == popupEdit {
			f2 := o.fields[j]
			val2 := o.buf[j]
			caret2 := 0
			if j == o.focus {
				if b := e.bodyFont(); b != nil {
					caret2 = b.Advance(val2)
				}
			}
			row.Tag = f.Tag
			row.Pair = &popupRowPair{Value: val2, Tag: f2.Tag, Focus: j == o.focus, Caret: caret2}
			o.rowField2[n] = j
		}
		if meaning != "" && !f.Action {
			row.Help = meaning
		}
		if w.action != nil && !f.Action {
			e.modRowButtons(&row, n, f.Key)
		}
		s.Rows, *links = append(s.Rows, row), append(*links, 0)
		deferColumn()
		return n
	}
	switch {
	case plainShown:
		e.plainFieldRows(s, links, plain, fieldRows, textWidth)
	case native:
		if mode.small {
			e.unitSmallRows(s, links, fieldRows)
			break
		}
		// Each shown section under its heading, in its column: its fields,
		// the card after the identity section's, the figure as the doll's.
		// A group heading that repeats its section's heading is left out.
		order := fieldOrder(o.fields)
		sort.SliceStable(order, func(i, j int) bool {
			return o.fields[order[i]].Parent == "" && o.fields[order[j]].Parent != ""
		})
		for _, section := range unitSectionOrder(shown, s.Columns) {
			column := unitColumn(section, shown, s.Columns)
			heading := e.word("editor.person." + section)
			if section != "doll" {
				s.Rows, *links = append(s.Rows, popupRow{Kind: popupHeading, Label: heading, Column: column}), append(*links, 0)
				group = ""
			}
			for _, i := range order {
				f := o.fields[i]
				in := f.Section == section || section == "identity" && !slices.Contains(unitColumns, f.Section)
				if !in || f.Parent != "" && f.Parent != o.detail || s.Card != nil && e.onCard(i) || mode.leaves(f) {
					continue
				}
				fieldRows(i, "", f.Group != heading)
			}
			switch {
			case section == "identity" && s.Card != nil && !o.band:
				e.heldCardRows(s, links, fieldRows, textWidth, column)
			case section == "doll" && !o.band:
				pitch := fontHeight(e.bodyFont(), 15) + popupRowExtra
				s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Hold: holdFigure, Lines: max(1, (e.unitFigureSize().Y+pitch-1)/pitch), Column: column}), append(*links, 0)
			}
			if section == "doll" {
				for _, f := range fields {
					if f.Key == "speaker" && f.Picture != nil {
						pitch := fontHeight(e.bodyFont(), 15) + popupRowExtra
						s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Portrait: f.Picture, Lines: (f.Picture.Bounds().Dy() + pitch - 1) / pitch, Column: column}), append(*links, 0)
					}
				}
			}
		}
		if s.Card != nil && o.band {
			e.heldCardRows(s, links, fieldRows, textWidth, 0)
		}
	case r.Kind == KindPlayer:
		// The player's own fields, then its relation toward each other
		// player under the Relations heading; its relation to itself is
		// left out. The labels show whole, over their values where the
		// width is short; the data lines fold, closed at first.
		order := fieldOrder(o.fields)
		toward := func(f InspectionField) bool { return f.Toward > 0 && !f.Text }
		others := false
		for _, i := range order {
			if f := o.fields[i]; !toward(f) {
				fieldRows(i, "", false)
			} else if f.Toward-1 != r.Index {
				others = true
			}
		}
		if others {
			s.Rows, *links = append(s.Rows, popupRow{Kind: popupHeading, Label: e.word("editor.player.relations"), Help: e.word("editor.player.relations.help")}), append(*links, 0)
			for _, i := range order {
				if f := o.fields[i]; toward(f) && f.Toward-1 != r.Index {
					fieldRows(i, "", false)
				}
			}
		}
		s.Fit = true
		o.rowBlock = map[int]string{}
	case w.scope != nil && e.pageRules().emptyWord != "":
		e.modListRows(s, links, fieldRows)
	default:
		for _, i := range fieldOrder(o.fields) {
			f := o.fields[i]
			if w.action != nil && f.Action && (f.Of != "" || !e.pageRules().graph && !e.pageRules().missions && f.Column == 0 && slices.Contains(w.toolbar, f.Key)) {
				continue
			}
			if w.scope != nil && f.Parent != "" && f.Parent != o.detail {
				continue
			}
			fieldRows(i, "", true)
		}
	}
	e.addPageNotes(s, pageNotes)
	// A unit window mode without the edits has its switch as its one button.
	if !native || mode.edits {
		s.Buttons = []string{e.word("editor.button.apply"), e.word("editor.button.cancel")}
		s.Disabled = []bool{!e.objectDirty() || r.Kind == KindPlayer, false}
	}
	if native && mode.edits {
		s.Buttons = append(s.Buttons, e.word("editor.person.reset"))
	}
	if native && mode.backWord != "" {
		s.Buttons = append(s.Buttons, e.word(mode.backWord))
	}
	o.viewOffer = e.viewOffered()
	if o.note != "" && w.notes.lines == 0 {
		e.addNote(s, NoteWarning, e.noteHead(NoteWarning), o.note, 400+2*popupPad)
	}
}

// fieldOrder is the order the popup shows fields in: the fields of no group
// first, then each group's fields together, groups in the order they first
// appear.
func fieldOrder(fields []InspectionField) []int {
	var order []int
	var groups []string
	for i, f := range fields {
		if f.Group == "" {
			order = append(order, i)
		} else if !slices.Contains(groups, f.Group) {
			groups = append(groups, f.Group)
		}
	}
	for _, g := range groups {
		for i, f := range fields {
			if f.Group == g {
				order = append(order, i)
			}
		}
	}
	return order
}

// groupNote says under a group's heading what an empty field and a 0 mean
// for its values.
func (e *MapEditor) groupNote(group string) string {
	note := ""
	for _, f := range e.obj.fields {
		if f.Group != group || !f.Inherit {
			continue
		}
		if f.Absent == 0 {
			return e.word("editor.unit.zero.refused")
		}
		note = e.word("editor.unit.zero.allowed")
	}
	return note
}

// choiceRows are the drop-down rows of f's choices: each label, its picture
// from f.Icons unless the tip shows it, and a shut choice listed in the hint
// ink and not choosable. When any row has a picture, a choice without one
// keeps an empty cell.
func choiceRows(f InspectionField) []PickerRow {
	rows := make([]PickerRow, len(f.Choices))
	icons := f.Icons
	if f.IconTip {
		icons = nil
	}
	for k, c := range f.Choices {
		rows[k] = PickerRow{Text: c.Label, Also: c.Also, Choosable: true, Icon: icons[c.Value], IconCell: len(icons) > 0}
		if slices.Contains(f.Shut, c.Value) {
			rows[k].Choosable, rows[k].Ink = false, popupHintInk
		}
	}
	return rows
}

// choicePicture is the picture of the choice whose value the text holds, nil
// for none.
func choicePicture(f InspectionField, text string) *image.RGBA {
	if v, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil {
		return f.Icons[v]
	}
	return nil
}

// choiceNote is the hover line of the picture of the choice whose value the
// text holds, empty for none.
func choiceNote(f InspectionField, text string) string {
	if v, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil {
		return f.IconNotes[v]
	}
	return ""
}

// speakerNote is the remark of the speaker whose value the text holds, empty
// for none.
func speakerNote(f InspectionField, text string) string {
	if v, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil {
		return f.SpeakerNotes[v]
	}
	return ""
}

// choiceText is the label of the choice whose value the text holds.
func choiceText(f InspectionField, text string) string {
	if v, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil {
		for _, c := range f.Choices {
			if c.Value == v {
				return c.Label
			}
		}
	}
	return text
}

func (e *MapEditor) objectDirty() bool {
	if len(e.obj.pending) > 0 || len(e.obj.names) > 0 && len(e.renames()) > 0 {
		return true
	}
	if e.obj.messageChanged || e.messagePage != 0 && e.messageFor != nil && e.messagePage != e.messageFrom {
		return true
	}
	if e.obj.move != nil {
		return true
	}
	for i, f := range e.obj.fields {
		if f.ReadOnly {
			continue
		}
		if e.obj.buf[i] != fieldInput(f) {
			return true
		}
	}
	if v, ok := e.scriptPopup(); ok {
		return e.scriptDirty(v)
	}
	return false
}

// fieldRow is the spec row of field i, -1 when no row shows it.
func (e *MapEditor) fieldRow(i int) int {
	for r, f := range e.obj.rowField {
		if f == i {
			return r
		}
	}
	for r, f := range e.obj.rowField2 {
		if f == i {
			return r
		}
	}
	return -1
}

// nextObjectField is the field after i, in the order the rows show them,
// that a row shows.
func (e *MapEditor) nextObjectField(i int) int {
	var rows []int
	for row := range e.obj.rowField {
		rows = append(rows, row)
	}
	sort.Ints(rows)
	var ordered []int
	for _, row := range rows {
		ordered = append(ordered, e.obj.rowField[row])
		if f2, ok := e.obj.rowField2[row]; ok {
			ordered = append(ordered, f2)
		}
	}
	if len(ordered) == 0 {
		return -1
	}
	for at, f := range ordered {
		if f == i {
			return ordered[(at+1)%len(ordered)]
		}
	}
	return ordered[0]
}

func (e *MapEditor) focusObjectField(i int) {
	e.obj.focus, e.obj.open = i, -1
	if i >= 0 && i < len(e.obj.fields) && e.nativeUnitWindow() {
		f := e.obj.fields[i]
		e.obj.detail = f.Key
		if f.Parent != "" {
			e.obj.detail = f.Parent
		}
	}
	s, _, ok := e.objectSpec()
	if !ok {
		return
	}
	row := e.fieldRow(e.obj.focus)
	if row >= 0 && row < len(s.Rows) && s.Rows[row].placed() && bandLines(specWindow(s)) > 0 && s.MaxRows > 0 {
		// A card cell in a scrolling band brings its lines into view.
		pitch := fontHeight(e.bodyFont(), 15) + popupRowExtra
		start := popupRowCount(specWindow(s)) - bandLines(specWindow(s))
		first, last := start+(s.Rows[row].Place.Min.Y+popupPad)/pitch, start+(s.Rows[row].Place.Max.Y+popupPad)/pitch
		if first < s.Top {
			e.objectTop = first
		} else if last >= s.Top+s.MaxRows {
			e.objectTop = last - s.MaxRows + 1
		}
		return
	}
	if row < 0 || row >= len(s.Rows) || s.Rows[row].placed() {
		return // a row on the card never scrolls
	}
	column, line := popupRowPosition(specWindow(s), row)
	top, at := &e.objectTop, s.Top
	if column == 1 && len(s.ColumnTops) > 1 {
		// A right column scrolls apart from its list.
		top, at = e.fieldsTopRef(), s.ColumnTops[1]
	}
	fixed := 0
	if column < len(s.ColumnFixed) {
		fixed = s.ColumnFixed[column]
	}
	if line < fixed {
		return // a line at a column's head stays in place
	}
	if line-at < fixed {
		*top = line - fixed
	} else if s.MaxRows > 0 && line-at >= s.MaxRows {
		*top = line - s.MaxRows + 1
	}
}

// objectActs gives s the presses of a record's window. row is a press on a
// row that opens nothing, button one on a row's button and act one on a button
// of the button row without an act; nil does nothing.
func (e *MapEditor) objectActs(s *popupSpec, links []int, row, button func(popupPress), act func(int)) {
	line := func(c popupPress) {
		link := 0
		if c.n < len(links) {
			link = links[c.n]
		}
		f, opens := e.obj.rowOpen[c.n]
		switch {
		case opens && c.s.Rows[c.n].Kind == popupLink:
			e.openParameter(f)
		case link > 0:
			e.followReference(link)
		case link < 0 && e.hasUsedBy() && e.doc.Records[-link-1].Kind.Scripted():
			e.openObjectUse(-link - 1)
		case link < 0:
			e.openObjectRecord(-link-1, true)
		case row != nil:
			row(c)
		}
	}
	s.Acts.Close, s.Acts.Switch, s.Acts.Button = e.closeWindow, e.switchView, act
	s.Acts.Tab = func(n int) { e.obj.section, e.obj.open, e.obj.focus, e.objectTop = n, -1, -1, 0 }
	s.Acts.Parts = popupParts{popupRowLine: line, popupRowControl: line, popupRowButton: button}
}

func (e *MapEditor) objectFieldPress(c popupPress) { e.objectRowPress(c.part, c.n) }

func (e *MapEditor) objectRowButton(c popupPress) {
	e.objectRowPress(c.part, c.n)
	if c.s.Rows[c.n].Kind == popupDirection {
		e.chooseObjectChoice(c.button)
	}
}

// messageActs: a press beside the open speaker grid and its field closes it.
func (e *MapEditor) messageActs(s *popupSpec) {
	e.objectActs(s, nil, func(c popupPress) {
		if _, ok := e.scriptVariableRow(e.selected); !ok {
			e.objectRowPress(c.part, c.n)
		}
	}, func(c popupPress) { e.messageRowButton(c.n, c.button) }, e.objectButton)
	s.Acts.First = func(c popupPress) bool {
		o := &e.obj
		if o.messageGrid == 0 || c.part == popupGridPart || c.part == popupGridBar {
			return false
		}
		f, ok := o.rowField[c.n]
		ok = ok && (c.part == popupRowControl || c.part == popupRowLine || c.part == popupRowButton)
		if !ok || f < 0 || f >= len(o.fields) || !o.fields[f].Grid {
			o.messageGrid = 0
		}
		return false
	}
	s.Acts.Parts[popupGridPart] = func(c popupPress) { e.messageGridPress(c.n) }
	s.Acts.Parts[popupRowGrip] = func(c popupPress) {
		e.obj.open = -1
		e.drag, e.dragFrom, e.dragEdge, e.dragCard = popObject, c.at, 0, c.n+1
	}
}

// objectRowPress is a press on a field row or the cell's pick button.
func (e *MapEditor) objectRowPress(part popupPart, n int) {
	o := &e.obj
	if e.messagePage != 0 && e.dialogRowPress(n) {
		return
	}
	if e.messagePage != 0 && o.messageGrid != 0 {
		i, ok := o.rowField[n]
		if part == popupRowControl2 {
			i, ok = o.rowField2[n]
		}
		if !ok || i < 0 || i >= len(o.fields) || !o.fields[i].Grid {
			o.messageGrid = 0
		}
	}
	if id, ok := o.rowBlock[n]; ok {
		e.toggleBlock(id)
		return
	}
	if o.usesFold > 0 && n == o.usesFold-1 {
		o.usesTurned = !o.usesTurned
		return
	}
	if n == o.cell && part == popupRowButton {
		e.leave(leaveDrag)
		e.armPick(pickMove)
		return
	}
	i, ok := o.rowField[n]
	if part == popupRowControl2 {
		i, ok = o.rowField2[n]
	}
	if len(o.fields) == 0 || !ok || i < 0 || i >= len(o.fields) {
		return
	}
	w := e.windowRules()
	if o.fields[i].Book != nil && w.scope == nil {
		e.openUnitBook(i)
		return
	}
	if part == popupRowButton && o.fields[i].CellPair != "" {
		o.focus, o.pickField = i, i
		e.leave(leaveDrag)
		e.armPick(pickScriptCell)
		return
	}
	if part == popupRowButton && o.fields[i].Inherit {
		o.buf[i], o.focus, o.note = "", -1, ""
		return
	}
	o.focus = i
	if e.messagePage != 0 && o.fields[i].Grid && len(o.fields[i].Choices) > 0 {
		if o.messageGrid == i+1 {
			o.messageGrid = 0
		} else {
			o.messageGrid, o.open, o.search, e.msgGridTop = i+1, -1, "", 0
		}
		return
	}
	if w.action != nil && o.fields[i].Action && len(o.fields[i].Pick) == 0 {
		_ = w.action(e, o.fields[i].Key, "")
		return
	}
	if ask := e.modPathShown(); ask != nil {
		e.askPathQuestion(ask(e))
		return
	}
	if detail, ok := w.characterDetail(o.fields[i].Key); part == popupRowButton && ok {
		o.detail = detail
		e.focusObjectField(min(i+1, len(o.fields)-1))
		return
	}
	if o.fields[i].Section != "" {
		o.detail = o.fields[i].Key
		if o.fields[i].Parent != "" {
			o.detail = o.fields[i].Parent
		}
	}
	if _, script := e.scriptPopup(); script && i == trigOnce && o.fields[i].Key == "once" {
		if strings.TrimSpace(o.buf[i]) == "0" {
			o.buf[i] = "1"
		} else {
			o.buf[i] = "0"
		}
		return
	}
	if len(o.fields[i].Choices) > 0 {
		if len(o.fields[i].ChoicePad) > 0 && part != popupRowButton {
			return
		}
		if o.open == i {
			o.open = -1
			return
		}
		o.open = i
		o.search = ""
		o.choices, o.choice = e.openChoiceList(o.fields[i], o.buf[i], func(n int) int { return e.choiceWindow(i, n) })
	}
}

func (e *MapEditor) choiceWindow(i, n int) int {
	if i >= 0 && i < len(e.obj.fields) && e.obj.fields[i].ListAll {
		return n
	}
	return min(10, n)
}

// openDropdown is the object popup's open drop-down, placed on its row.
func (e *MapEditor) openDropdown() (dropdown, bool) {
	o := &e.obj
	if o.open < 0 || o.choice == nil {
		return dropdown{}, false
	}
	s, _, ok := e.objectSpec()
	if !ok {
		return dropdown{}, false
	}
	for _, rr := range layoutPopup(s, e.font, e.bodyFont()).Rows {
		if rr.Index == e.fieldRow(o.open) {
			d := e.rowDropdown(rr.Control, s.Rows[rr.Index].Value, o.choice, e.choiceWindow(o.open, o.choice.Len()), true, o.fields[o.open].ListAll)
			if o.search != "" {
				d.Text = o.search
			}
			return d, true
		}
	}
	return dropdown{}, false
}

// rowDropdown is the editor's one drop-down of a choice row: the closed box
// on the row's control showing value, and while open the list's rows below
// it, risen to end inside the window.
func (e *MapEditor) rowDropdown(control image.Rectangle, value string, list *Picker, rows int, open, allRows bool) dropdown {
	d := dropdown{Rect: control, Text: value, Open: open, List: list, allRows: allRows, Focus: true, Fill: editorPanel, Ink: editorLight}
	return d.fitList(image.Rectangle{Max: e.window}, e.bodyFont(), 0, rows)
}

// rowListWindows are the windows with a choice row whose list opens over
// every window (openList), front to back.
var rowListWindows = [...]editorPopupID{popPrompt, popObject, popList}

// openList is the open list of a choice row of window id and what a press on
// it does; false while none is open.
func (e *MapEditor) openList(id editorPopupID) (d dropdown, act dropdownActs, ok bool) {
	switch id {
	case popObject:
		shut := func() { e.obj.open = -1 }
		d, ok = e.openDropdown()
		act = dropdownActs{Choose: e.chooseObjectChoice, Toggle: shut, Off: shut}
	case popPrompt:
		d, ok = e.promptDropdown()
		act = e.promptList().acts
	case popList:
		shut := func() { e.place.ownerList = nil }
		d, ok = e.placeOwnerDropdown()
		act = dropdownActs{Choose: func(row int) { e.placeOwnerTo(row); shut() }, Toggle: shut, Off: shut}
	}
	return d, act, ok && d.Open
}

// overOpenList reports that p lies on window id's open list or its box.
func (e *MapEditor) overOpenList(id editorPopupID, p image.Point) bool {
	d, _, ok := e.openList(id)
	return ok && d.over(e.bodyFont(), p)
}

// openListPress is a press while a list of window id is open: a row chooses,
// the box closes it, the bar scrolls it, and a press elsewhere closes it and
// goes on to what lies under it.
func (e *MapEditor) openListPress(id editorPopupID, p image.Point) bool {
	d, act, ok := e.openList(id)
	return ok && d.press(e.bodyFont(), p, act)
}

// frontOpenList is the first open list of rowListWindows.
func (e *MapEditor) frontOpenList() (dropdown, bool) {
	for _, id := range rowListWindows {
		if d, _, ok := e.openList(id); ok {
			return d, true
		}
	}
	return dropdown{}, false
}

// drawRowDropdowns paints the open lists of choice rows over everything but
// an open menu.
func (e *MapEditor) drawRowDropdowns(pic *image.RGBA) {
	for _, d := range e.rowDropdowns() {
		d.Press = &e.buttonPress
		e.drawEditorDropdown(pic, e.bodyFont(), d)
	}
}

// drawEditorDropdown paints drop-down d and notes its open list as a chrome window.
func (e *MapEditor) drawEditorDropdown(pic *image.RGBA, f *editorFace, d dropdown) {
	e.noteDropdown(d, f)
	if d.Open && !d.Button && !d.ListOnly && d.Icon == nil && d.Edit == nil {
		// The closed box stands here already: its arrow is another glyph.
		drawFrame(pic, frameSpec{Kind: frameFill, Rect: d.Rect, Fill: d.Fill})
	}
	drawDropdown(pic, f, nil, d, nil, e.pointer, e.pointerOK)
}

// chooseObjectChoice sets the open drop-down's field to choice row and
// closes it.
func (e *MapEditor) chooseObjectChoice(row int) {
	o := &e.obj
	if o.open < 0 || o.open >= len(o.fields) {
		return
	}
	index, navigate := o.choices.take(row)
	if navigate {
		o.search = ""
		rows := o.choices.rows()
		o.choice = NewPicker(rows).SetWindow(e.choiceWindow(o.open, len(rows)))
		return
	}
	if index < 0 {
		return
	}
	e.chooseFieldChoice(o.open, index, row)
}

// chooseFieldChoice sets field to its choice row and closes the open picker.
func (e *MapEditor) chooseFieldChoice(field, row, selected int) error {
	o := &e.obj
	if field < 0 || field >= len(o.fields) || row < 0 || row >= len(o.fields[field].Choices) {
		return nil
	}
	if slices.Contains(o.fields[field].Shut, o.fields[field].Choices[row].Value) {
		return nil
	}
	if f := e.dialogChoiceField(); f >= 0 && field == f {
		e.chooseDialog(o.fields[f].Choices[row].Value)
		return nil
	}
	if r := newRecordRowOf(o.fields[field].Choices[row].Value); r != nil && r.fits(e, field) {
		o.open = -1
		_ = r.create(e, field)
		return nil
	}
	value := o.fields[field].Choices[row].Value
	commit := e.messageChoiceAlone(field, value)
	o.buf[field] = strconv.FormatInt(value, 10)
	if o.choice != nil {
		o.choice.Select(selected)
	}
	o.open = -1
	e.retypeNode()
	if commit {
		e.applyObject()
	}
	if commit := e.windowRules().commitField; commit != nil {
		return commit(e)
	}
	return nil
}

// messageGridPress picks choice n of the message popup's open speaker grid.
func (e *MapEditor) messageGridPress(n int) {
	o := &e.obj
	field := o.messageGrid - 1
	if e.messagePage == 0 || field < 0 || field >= len(o.fields) || field >= len(o.buf) {
		o.messageGrid = 0
		return
	}
	if n < 0 || n >= len(o.fields[field].Choices) {
		return
	}
	o.messageGrid, e.msgGridTop = 0, 0
	o.open = field
	e.chooseFieldChoice(field, n, n)
}

// messageGridField is the message popup's open speaker grid field, with its
// value read from the typed text.
func (e *MapEditor) messageGridField() (InspectionField, bool) {
	o := &e.obj
	f := o.messageGrid - 1
	if e.messagePage == 0 || f < 0 || f >= len(o.fields) || f >= len(o.buf) || !o.fields[f].Grid || len(o.fields[f].Choices) == 0 {
		return InspectionField{}, false
	}
	field := o.fields[f]
	field.Value = 0
	if n, err := strconv.ParseInt(strings.TrimSpace(o.buf[f]), 10, 64); err == nil {
		field.Value = n
	}
	return field, true
}

// chooseObjectChoiceKeep sets the open drop-down's field to its highlighted
// choice and leaves it open: the arrow keys over an open list.
func (e *MapEditor) chooseObjectChoiceKeep() {
	o := &e.obj
	if o.open >= 0 && o.open < len(o.fields) && o.choice != nil {
		if k := o.choices.index(o.choice.Selection()); k >= 0 && k < len(o.fields[o.open].Choices) {
			if !slices.Contains(o.fields[o.open].Shut, o.fields[o.open].Choices[k].Value) {
				o.buf[o.open] = strconv.FormatInt(o.fields[o.open].Choices[k].Value, 10)
			}
		}
	}
	e.retypeNode()
}

// objectStep moves the focused choice field by delta, clamping: the
// drop-down's keyboard path.
func (e *MapEditor) objectStep(delta int) bool {
	o := &e.obj
	if o.focus < 0 || o.focus >= len(o.fields) || len(o.fields[o.focus].Choices) == 0 {
		return false
	}
	f := o.fields[o.focus]
	if len(f.Groups) > 0 {
		e.objectRowPress(popupRowControl, e.fieldRow(o.focus))
		return true
	}
	rows := choiceRows(f)
	at := -1
	for k, c := range f.Choices {
		if strconv.FormatInt(c.Value, 10) == strings.TrimSpace(o.buf[o.focus]) {
			at = k
		}
	}
	m := o.choice
	if o.open != o.focus || m == nil {
		m = NewPicker(rows)
	}
	if at < 0 {
		m.Select(0)
	} else {
		m.Select(at)
		m.MoveChoice(delta)
	}
	o.buf[o.focus] = strconv.FormatInt(f.Choices[m.Selection()].Value, 10)
	e.retypeNode()
	return true
}

// dropdownOpen reports that a drop-down of the shown object popup is open.
func (e *MapEditor) dropdownOpen() bool {
	return e.obj.open >= 0 && e.obj.doc == e.doc && e.obj.record == e.objectRecord()
}

func (e *MapEditor) searchableObjectChoices() bool {
	return e.windowRules().searchChoices || e.nativeUnitWindow()
}

// objectTyping reports that the keyboard edits an object popup field.
func (e *MapEditor) objectTyping() bool {
	return !e.prompt.open() && e.obj.focus >= 0 && e.obj.focus < len(e.obj.fields) && e.messageFieldShown(e.obj.focus) && e.obj.doc == e.doc && e.obj.record == e.objectRecord()
}

// ObjectNote is the reason the object window shows for a refused value.
func (e *MapEditor) ObjectNote() string { return e.obj.note }

// FieldFocus is the record popup field the keyboard edits, -1 for none,
// and the rune span its text selection covers, caret to caret when nothing
// is selected, for a headless driver.
func (e *MapEditor) FieldFocus() (field, from, to int) {
	if !e.objectTyping() {
		return -1, 0, 0
	}
	m, _ := e.inputModel()
	if m == nil {
		return e.obj.focus, 0, 0
	}
	from, to = m.Selection()
	return e.obj.focus, from, to
}

// endFieldTyping ends field typing as Esc does, without applying the typed
// value. A click on the bar or a menu row calls it before acting.
func (e *MapEditor) endFieldTyping() {
	if e.objectTyping() {
		e.obj.focus = -1
	}
}

// objectButton is Apply (0) or Cancel (1).
func (e *MapEditor) objectButton(n int) {
	if n == 3 && e.unitWindowShown() && e.unitModeShown().backWord != "" {
		e.unitSummaryBack()
		return
	}
	if n == 2 && e.messagePage != 0 && e.dialog != nil && !e.dialog.fresh {
		e.deleteDialogue()
		return
	}
	if n == 2 && e.nativeUnitWindow() {
		for i, f := range e.obj.fields {
			if f.Inherit {
				e.obj.buf[i] = ""
			}
		}
		return
	}
	if n == 1 {
		e.cancelPopup()
		return
	}
	e.applyObject()
}

// applyObject writes every changed field as one edit. A value that does not
// parse, or a field the host refuses, shows its reason in the popup and
// changes nothing.
func (e *MapEditor) applyObject() {
	if commit := e.windowRules().commitField; commit != nil {
		_ = commit(e)
		return
	}
	if e.messagePage != 0 {
		e.applyMessage()
		return
	}
	for i := range e.obj.fields {
		for _, r := range newRecordRows {
			if e.obj.buf[i] == strconv.FormatInt(r.choice, 10) && r.fits(e, i) {
				_ = r.create(e, i)
				return
			}
		}
	}
	o := &e.obj
	kind, index := e.selectedRecord()
	if index < 0 || len(o.fields) == 0 {
		return
	}
	if v, ok := e.scriptPopup(); ok && v.trigger != nil && o.wiz != nil {
		e.applyWizard(v)
		return
	}
	if v, ok := e.scriptPopup(); ok {
		into := e.triggerRowPlacing(v)
		values, err := e.scriptValues(v)
		names, renames := o.names, e.renames()
		write := func() error {
			if len(values) == 0 {
				return e.writeRenames(renames)
			}
			return e.withNames(names, func() error {
				_, err := e.commandSetFields(recordFields{Kind: kind, Index: index, Values: values})
				return err
			})
		}
		if err == nil && len(values)+len(renames) == 0 {
			into()
			return
		}
		if err == nil {
			err = write()
		}
		again := func() {
			if err := write(); err != nil {
				e.message = err.Error()
				return
			}
			into()
		}
		if e.askScriptForm(err, again) {
			return
		}
		if err != nil {
			o.note = err.Error()
			return
		}
		o.open, o.note = -1, ""
		into()
		return
	}
	var values []InspectionFieldValue
	values = append(values, o.pending...)
	for i, f := range o.fields {
		if f.ReadOnly {
			continue
		}
		if o.buf[i] == fieldInput(f) {
			continue
		}
		v := InspectionFieldValue{Key: f.Key, Text: f.Text, TextValue: o.buf[i]}
		if e.nativeUnitWindow() {
			v.Step = uint32(len(o.pending) + 1)
		}
		if !f.Text {
			n, err := fieldNumber(f, o.buf[i])
			if err != nil {
				o.note = e.fieldNumberNote(f, err)
				return
			}
			v.Value = n
		}
		values = append(values, v)
	}
	if len(values) == 0 && o.move == nil {
		return
	}
	section, detail, native := o.section, o.detail, e.nativeUnitWindow()
	if _, err := e.commandSetObject(recordFields{Kind: kind, Index: index, Values: values, Move: o.move}); err != nil {
		o.note = err.Error()
		return
	}
	o.open, o.note = -1, ""
	o.move = nil
	if native {
		e.obj.doc = nil
		e.loadObject()
		e.obj.section, e.obj.detail = section, detail
	}
}

func (e *MapEditor) ObjectFields() []InspectionField {
	e.objectSpec()
	return slices.Clone(e.obj.fields)
}

// closeObject closes the object popup; the selection stays.
func (e *MapEditor) closeObject() {
	if e.windowRules().scope != nil {
		e.obj.doc = nil
	}
	if e.modConfirm != "" {
		e.dismissModQuestion()
	}
	e.selectWindow(&objectWindowRow)
	e.graphLink = false
	e.messagePage, e.dialog = 0, nil
	e.objectHidden, e.unitSummaryOpen = true, false
	e.obj.open, e.obj.focus, e.obj.messageGrid = -1, -1, 0
	e.groupSel = editorGroup{}
	e.objectBack = nil
	e.selection.hidden = true
	e.releaseBarWindow()
}

// followReference frames reference n and, when it names one record's cell,
// selects that record and opens its popup.
func (e *MapEditor) followReference(n int) {
	if !e.FocusReference(n) {
		return
	}
	targets := e.doc.Records[e.selected].References[n-1].Targets
	if len(targets) != 1 {
		return
	}
	for i, r := range e.doc.Records {
		if i != e.selected && r.Spatial && r.Cell == targets[0].Cell && r.Kind.Placed() {
			e.openObjectRecord(i, false)
			return
		}
	}
}

// editorGroupsFilter lists the units' groups.
const editorGroupsFilter = 10

// editorGroup is one group of units: a player's group number and its
// members' records.
type editorGroup struct {
	player, group int
	members       []int
	set           bool
}

// groups are the map's unit groups, by player then group number. A unit
// with group 0 is in no group.
func (e *MapEditor) groups() []editorGroup {
	if e.doc == nil {
		return nil
	}
	at := map[[2]int]int{}
	var out []editorGroup
	for i, r := range e.doc.Records {
		if r.Kind != KindUnit || r.Group == 0 {
			continue
		}
		k := [2]int{r.Player, r.Group}
		n, ok := at[k]
		if !ok {
			n = len(out)
			at[k] = n
			out = append(out, editorGroup{player: r.Player, group: r.Group, set: true})
		}
		out[n].members = append(out[n].members, i)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].player != out[b].player {
			return out[a].player < out[b].player
		}
		return out[a].group < out[b].group
	})
	return out
}

func (e *MapEditor) groupLabel(g editorGroup) string {
	return fmt.Sprintf("%s %d  P%d  %d %s", e.word("editor.group.group"), g.group, g.player, len(g.members), e.word("editor.group.units"))
}

// chooseGroup selects a group's members, highlights them and opens the
// group popup; with frame set the view centres on the members' middle.
func (e *MapEditor) chooseGroup(g editorGroup, frame bool) {
	if e.windowDraft() {
		if !e.draftMayLeave() {
			return
		}
		// The members are record numbers, which the apply may have moved.
		for _, now := range e.groups() {
			if now.player == g.player && now.group == g.group {
				g = now
			}
		}
	}
	e.messagePage, e.dialog = 0, nil
	e.selected, e.focusedReference = -1, 0
	e.objectBack, e.obj.usesTurned = nil, false
	e.groupSel, e.objectHidden, e.objectTop = g, false, 0
	e.raisePopup(popObject)
	e.selection.refs, e.selection.marquee, e.selection.hidden, e.selection.box = nil, nil, false, image.Rectangle{}
	var box image.Rectangle
	for k, id := range g.members {
		r := e.doc.Records[id]
		e.selection.refs = append(e.selection.refs, RecordRef{r.Kind, r.Index})
		if cell := (image.Rectangle{Min: r.Cell, Max: r.Cell.Add(image.Pt(1, 1))}); k == 0 {
			box = cell
		} else {
			box = box.Union(cell)
		}
	}
	if frame && len(g.members) > 0 {
		e.centerOn(image.Pt((box.Min.X+box.Max.X-1)/2, (box.Min.Y+box.Max.Y-1)/2))
	}
}

// groupSpec is the chosen group's popup: a row per member that opens it.
func (e *MapEditor) groupSpec() (popupSpec, []int, bool) {
	g := e.groupSel
	if !g.set || e.doc == nil || e.objectBlocked() || e.selected >= 0 {
		return popupSpec{}, nil, false
	}
	e.loadObject()
	e.obj.usesFold = 0
	s := popupSpec{Title: e.groupLabel(g), At: e.keptCorner(popObject), Width: e.popupWide(popObject, 420), Bounds: e.popupBounds()}
	// The member pictures and Delete group stand here, as the Groups list
	// showed them on the group's row: the members' count and pictures, then
	// a link to each member under it.
	links := []int{0, 0}
	s.Rows = []popupRow{
		{Kind: popupText, Label: e.word("editor.group.player"), Value: strconv.Itoa(g.player)},
		{Kind: popupText, Label: e.word("editor.group.members"), Value: strconv.Itoa(len(g.members)), Icons: e.memberIcons(g)},
	}
	s.button(e.word("editor.group.delete"), false, func() { e.removeGroupOf(g) })
	fitButtons(&s, e.bodyFont())
	for _, id := range g.members {
		if id < len(e.doc.Records) {
			e.scriptPopupLink(&s, &links, scriptPopupLink{record: id, title: e.recordSummary(id), indent: memberIndent})
		}
	}
	e.usedBySection(&s, &links, e.usedByRows())
	s.MaxRows = e.objectRowsShown(len(e.objectBack) > 0)
	e.objectTop = max(0, min(e.objectTop, len(s.Rows)-e.sizedRows(s.MaxRows)))
	s.Top = e.objectTop
	return s, links, true
}

// groupMarkerLines mark the chosen group's members.
func (e *MapEditor) groupMarkerLines() []editorLine {
	if !e.groupSel.set || e.selected >= 0 {
		return nil
	}
	v := e.doc.Viewer
	var out []editorLine
	for _, id := range e.groupSel.members {
		if id >= len(e.doc.Records) {
			continue
		}
		wx, wy := e.cellCenter(e.doc.Records[id].Cell)
		x, y := v.cam.WorldToScreen(wx, wy)
		for _, d := range [][4]float32{{-7, -7, 7, -7}, {7, -7, 7, 7}, {7, 7, -7, 7}, {-7, 7, -7, -7}} {
			out = append(out, editorLine{float32(x) + d[0], float32(y) + d[1], float32(x) + d[2], float32(y) + d[3], editorCondition})
		}
	}
	return out
}

// GroupMembers are the records the chosen group highlights.
func (e *MapEditor) GroupMembers() []int {
	if !e.groupSel.set {
		return nil
	}
	return append([]int(nil), e.groupSel.members...)
}
