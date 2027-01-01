package game

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/render/textfit"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// messageStore is where a format keeps a map's pages and the messages among
// them in the workspace: a page file of its own per page, or the #key
// sections of one install text file the map's mission reads (R2-ENGINE-049,
// R2-ENGINE-050). The pages window, the message targets, the text check and
// the save read it; what differs between the formats is this data.
type messageStore struct {
	files missionTextFiles
	// message is the page name of message n and label its target's name,
	// formats of n; least is the lowest number a message takes.
	message, label string
	least          uint32
	// reserved are the numbers a new message skips: the game shows no
	// message for them.
	reserved []uint32
	// fresh is a new message's text; markup: a message's lines drop the
	// dialogue markup of the message window.
	fresh  string
	markup bool
	// firstPage is the page the window opens on, "": the first it lists.
	firstPage string
	// name is the page a typed name that the workspace lacks may become.
	name func(string) (string, error)
	// task is the page the mission's briefing is and objective the page
	// name form of sub-objective n, the pages the Task window reads
	// (missionTextPages); taskFile is the text file whose sections they
	// are, nil where they are page files.
	task, objective string
	taskFile        *textSource
}

// The names of a mission's own page files.
const (
	titlePage    = "title.txt"
	briefingPage = "briefing.txt"
	briefMapPage = "briefmap.txt"
	// unitNamesPage is the page naming placed units: one line
	// "<unit id>=<name>" per named unit, the unit id the type-6 record's
	// +0x40 word. The editor holds it in UTF-8 in the map's texts folder, a
	// mod serves it in the install's text bytes, and the game reads it there
	// by mission number. structureNamesPage names placed structures the same
	// way, by the type-4 record's +0x12 word.
	unitNamesPage      = "units.txt"
	structureNamesPage = "structures.txt"
	eventPagePrefix    = "event"
	// messagePageForm is the first game's message page name.
	messagePageForm = eventPagePrefix + "%02d.txt"
)

// missionPageFiles are the fixed names of a mission's own page files; the numbered
// pages are the prefixes missionPageName reads beside them.
var missionPageFiles = []string{titlePage, briefingPage, briefMapPage, unitNamesPage, structureNamesPage}

// missionPageNamed is a typed name as a mission page file.
func missionPageNamed(value string) (string, error) {
	name := strings.ToLower(value)
	if !missionPageName(name) {
		return "", wordErr("editor.err.pagename", unitNamesPage, structureNamesPage)
	}
	return name, nil
}

// sectionKeyNamed is a typed name as a new section key: the lower-case
// letters, digits and underscores the game's lower-cased lookup finds.
func sectionKeyNamed(key string) (string, error) {
	for i, r := range key {
		if !(r >= 'a' && r <= 'z' || i > 0 && (r >= '0' && r <= '9' || r == '_')) {
			return "", wordErr("editor.err.sectionkey", key)
		}
	}
	if key == "" {
		return "", wordErr("editor.err.sectionkey", key)
	}
	return key, nil
}

// number is the message a page name holds, and whether it holds one.
func (st messageStore) number(name string) (uint32, bool) {
	verb := strings.IndexByte(st.message, '%')
	end := strings.IndexByte(st.message[verb:], 'd') + verb
	digits, prefixed := strings.CutPrefix(name, st.message[:verb])
	digits, suffixed := strings.CutSuffix(digits, st.message[end+1:])
	n, err := strconv.ParseUint(digits, 10, 32)
	return uint32(n), prefixed && suffixed && err == nil && uint32(n) >= st.least && fmt.Sprintf(st.message, n) == name
}

// eventTextAddress is the event text file of the map opened from source.
func (x *MapInspector) eventTextAddress(source string, st messageStore) textAddress {
	n := sourceMission(source)
	if n == 0 && x.mod != nil {
		if e, ok := x.mod.entryFor(source); ok {
			n = e.Number
		}
	}
	return st.files.at(n)
}

// outsideCampaign reports that the game reads the map's texts from the file
// that holds no briefing and no sub-objective (R2-ENGINE-5588).
func (x *MapInspector) outsideCampaign(source string, st messageStore) bool {
	return st.taskFile != nil && x.eventTextAddress(source, st).row != st.taskFile
}

// eventTextReads are the files of the open mod the open of the map at file
// reads its event text from, by namefold.ModTree: the language folder's, and
// the common one where that is missing. A file another open map read at its
// own open is not among them.
func (x *MapInspector) eventTextReads(tree mod.Tree, source, file string, store messageStore) map[string]bool {
	out := map[string]bool{}
	folder, ok := modFolderOf(file)
	if len(store.files) == 0 || !ok || !sameSaveName(folder, x.mod.dir) {
		return out
	}
	at := x.eventTextAddress(source, store).path
	if slices.ContainsFunc(x.openMaps, func(t *mapInspectionEdits) bool {
		return t.source != source && t.workspace != nil && t.workspace.Sections == at
	}) {
		return out
	}
	own := path.Join(mod.FilesDir, x.pageLanguage(), at)
	out[namefold.ModTree(own)] = true
	if _, err := tree.Stat(own); err != nil {
		out[namefold.ModTree(path.Join(mod.FilesDir, mod.CommonFiles, at))] = true
	}
	return out
}

// openSectionFile reads the store's text file into the pages of a workspace:
// the file of the mod holding the map when it carries one for this install's
// language, else the install's own. A file the editor cannot hold leaves
// eventNote.
func (s *mapInspectionEdits) openSectionFile(w *editorWorkspaceState) {
	x := s.inspector
	s.eventNote = ""
	a := x.eventTextAddress(s.source, s.row().messages)
	w.Sections = a.path
	s.eventBase, _ = x.installEventText(a)
	text, err := x.eventTextFile(a, s.source)
	if err != nil {
		s.eventNote = fmt.Sprintf(x.word("editor.text.unread"), a.path, err)
		return
	}
	w.Pages[a.path] = text
}

// eventTextFile is the event text at a as a UTF-8 file: the one of the mod
// holding source, else the install's. The install must hold the file: a mod's
// file only replaces one it holds.
func (x *MapInspector) eventTextFile(a textAddress, source string) ([]byte, error) {
	installed, err := x.installEventText(a)
	if err != nil {
		return nil, err
	}
	if ui.ParseMapSource(source).Kind == ui.SourceHost {
		if folder, ok := modFolderOf(source); ok {
			files, err := mod.ReadInstallFiles(filepath.Base(folder), mod.Load(folder).Manifest.Density(), folder, x.pageLanguage())
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				if mod.FoldAddress(f.Address) == mod.FoldAddress(a.path) {
					return f.Bytes, nil
				}
			}
		}
	}
	return installed, nil
}

// installEventText is the install's own event text at a as a UTF-8 file: what
// the game serves when no mod holds the file. The row is read under the
// empty code, which keeps the stored bytes. The town text decodes also with a
// byte a mod's text file cannot write back: the game serves the lines the
// author left alone as installed. Every other text needs the round trip.
func (x *MapInspector) installEventText(a textAddress) ([]byte, error) {
	if x.archives == nil || x.archives.Containers == nil {
		return nil, errNoTextArchive
	}
	src := x.archives.Containers
	raw := installText(src, a, TextCode{})
	if !raw.present() {
		return nil, raw.err()
	}
	code := InstallTextCode(src, x.archives.Game().Edition())
	selector := x.textSelector()
	text, ok := code.modTextOf(raw.bytes(), selector)
	if !ok && mod.FoldAddress(a.path) == mod.FoldAddress(secondTownText) {
		text, ok = code.modTextDecoded(raw.bytes(), selector)
	}
	if !ok {
		return nil, errors.New(x.word("editor.text.codec"))
	}
	return text, nil
}

// eventSectionKeys are the text's section keys in order.
func eventSectionKeys(text string) []string {
	return installText(nil, heldSectionSource.holding([]byte(text)), TextCode{}).sectionKeys()
}

// eventSection is the section the game reads for key, its CR LF line ends as
// LF, and whether the text has one.
func eventSection(text, key string) (string, bool) {
	s := installText(nil, heldSectionSource.holding([]byte(text)), TextCode{}).editedSection(key)
	return s, s != ""
}

// missionTextPage reports that page name of w is the title or briefing of
// the mission row the workspace's map is, and the row field key that holds
// it. The text of such a page is the row's text keys in the strings files,
// not a page file. A map no row names, a disabled row and a map whose pages
// are sections of an install text file have no such page.
func (w *editorWorkspaceState) missionTextPage(name string) (string, bool) {
	d := w.Project
	if w.Sections != "" || d == nil || d.Selected < 0 || d.Selected >= len(d.Missions) || d.Missions[d.Selected].Off {
		return "", false
	}
	switch name {
	case titlePage:
		return missionTitleKey, true
	case briefingPage:
		return missionBriefKey, true
	}
	return "", false
}

// heldPageNames are the pages of w in order: the sections of its text file, else
// its page files by name.
func heldPageNames(w *editorWorkspaceState) []string {
	if w.Sections != "" {
		return eventSectionKeys(string(w.Pages[w.Sections]))
	}
	names := slices.Collect(maps.Keys(w.Pages))
	for _, name := range []string{titlePage, briefingPage} {
		if _, ok := w.missionTextPage(name); ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// pageText is page name of w as the pages window shows it, UTF-8, and
// whether w holds it.
func (x *MapInspector) pageText(w *editorWorkspaceState, name string) (string, bool) {
	if w.Sections != "" {
		return eventSection(string(w.Pages[w.Sections]), name)
	}
	if field, ok := w.missionTextPage(name); ok {
		if text, held := x.missionPageText(w, field); held {
			return text, true
		}
	}
	b, ok := w.Pages[name]
	return installText(nil, editorPageSource.holding(b), x.pageCode()).text(), ok
}

// pageFields are the pages scope's fields: the page, chosen from the pages
// the workspace holds or typed, each named with the actions that show it,
// and its text.
func (s *mapInspectionEdits) pageFields() []ui.InspectionField {
	x := s.inspector
	if s.eventNote != "" {
		return []ui.InspectionField{x.pageLine(ui.NoteInfo, "file", "", s.eventNote)}
	}
	names := heldPageNames(s.workspace)
	if s.page == "" {
		s.page = s.row().messages.firstPage
		if s.page == "" && len(names) > 0 {
			s.page = names[0]
		}
	}
	page := workspaceText("page", x.word("editor.pages.file"), s.page)
	readers := s.pageReaders()
	for i, name := range names {
		page.Choices = append(page.Choices, x.namedChoice(int64(i+1), s.pageTitle(name)+": "+readers(name), name))
	}
	body, _ := x.pageText(s.workspace, s.page)
	label := x.word("editor.pages.body")
	if s.page != "" {
		label = s.pageTitle(s.page)
	}
	fields := []ui.InspectionField{page, workspaceText("body", label, body)}
	st := s.row().messages
	if n, ok := st.objectiveNumber(s.page); ok && n <= len(x.objectiveTexts(s.workspace, st)) {
		fields = append(fields, workspaceText("order", x.word("editor.pages.objectiveorder"), strconv.Itoa(n)))
	}
	if s.objectiveNote != "" {
		fields = append(fields, x.pageLine(ui.NoteWarning, "objectivelost", "", s.objectiveNote))
	}
	return fields
}

// pageTitle says in words what page name holds: the briefing, a sub-objective
// or a message by its number, else its file name after the page's word.
func (s *mapInspectionEdits) pageTitle(name string) string {
	x, st := s.inspector, s.row().messages
	switch name {
	case titlePage:
		return x.word("editor.pages.of.title")
	case st.task, briefingPage:
		return x.word("editor.pages.of.briefing")
	case unitNamesPage:
		return x.word("editor.pages.of.units")
	case structureNamesPage:
		return x.word("editor.pages.of.structures")
	}
	if n, ok := st.objectiveNumber(name); ok {
		return fmt.Sprintf(x.word("editor.panel.objective"), n)
	}
	if n, ok := st.number(name); ok {
		return fmt.Sprintf(x.word("editor.pages.of.message"), n)
	}
	return fmt.Sprintf(x.word("editor.pages.bodyof"), name)
}

func (s *mapInspectionEdits) pageReaders() func(name string) string {
	x, st := s.inspector, s.row().messages
	byMessage := map[uint32][]string{}
	err := s.messageMap().eachMessage(func(i int, page uint32) {
		byMessage[page] = append(byMessage[page], fmt.Sprintf(x.word("editor.node.action"), i+1))
	})
	if err != nil {
		note := x.inLanguage(err).Error()
		return func(string) string { return note }
	}
	return func(name string) string {
		if n, ok := st.number(name); ok && len(byMessage[n]) > 0 {
			return strings.Join(byMessage[n], ", ")
		}
		return x.word("editor.text.unnamed")
	}
}

// setPageField chooses the page, by its number in the list, its name or a
// name the store admits, or edits its text.
func (s *mapInspectionEdits) setPageField(key, value string) (*ui.InspectionDocument, error) {
	if s.eventNote != "" {
		return nil, errors.New(s.eventNote)
	}
	switch key {
	case "page":
		names := heldPageNames(s.workspace)
		value = strings.TrimSpace(value)
		if n, err := strconv.Atoi(value); err == nil && n >= 1 && n <= len(names) {
			value = names[n-1]
		} else if !slices.Contains(names, value) {
			name, err := s.row().messages.name(value)
			if err != nil {
				return nil, err
			}
			value = name
		}
		s.page = value
		return nil, nil
	case "body":
		if n, ok := s.row().messages.objectiveNumber(s.page); ok {
			return s.editObjective(n, value, 0)
		}
		return s.changeWorkspace(func(w *editorWorkspaceState) error {
			if field, ok := w.missionTextPage(s.page); ok {
				return s.putMissionPage(w, field, value)
			}
			return s.withPage(w, s.page, value)
		})
	case "order":
		st := s.row().messages
		n, ok := st.objectiveNumber(s.page)
		order, err := strconv.Atoi(strings.TrimSpace(value))
		if !ok || err != nil {
			return nil, wordErr("editor.err.objectiveorder", len(s.inspector.objectiveTexts(s.workspace, st)))
		}
		doc, err := s.editObjective(n, "", order)
		if err == nil {
			s.page = st.objectivePage(order)
		}
		return doc, err
	}
	return nil, fmt.Errorf("unknown page field %q", key)
}

// textSelector is the selector the game shows this install's text under:
// the editor font's, which the install's language sets. Every editor text
// check and code reads it.
func (x *MapInspector) textSelector() int {
	return FontSelector(x.font, x.selectorKeep.language(x.archives, x.mod))
}

// checkPageText refuses text the game would not show as written: not UTF-8
// or holding a NUL, a '#' that would end a section there, a letter the font
// cannot show, or a letter the text file's serve and read-back shows as
// another.
func (x *MapInspector) checkPageText(text string, sections bool) error {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return wordErr("editor.err.pagetext")
	}
	if sections && strings.Contains(text, "#") {
		return wordErr("editor.err.sectionmark")
	}
	selector := x.textSelector()
	if r, dropped := ModTextDropped([]byte(text), selector); dropped {
		return wordErr("editor.err.pagechar", r)
	}
	if x.archives != nil && x.archives.Containers != nil {
		code := InstallTextCode(x.archives.Containers, x.archives.Game().Edition())
		if lost := code.ModTextUnserved([]byte(text), selector); len(lost) > 0 {
			names := make([]string, len(lost))
			for i, r := range lost {
				names[i] = fmt.Sprintf("%c (%U)", r, r)
			}
			return wordErr("editor.err.pageserve", strings.Join(names, ", "))
		}
	}
	return nil
}

// withPage puts text as page name of w after checkPageText. A page file is
// held as typed, within the page and page count bounds. A section is the
// one the game reads for name, else a new one at the end, CR LF ended; a
// name whose lookup finds another key's section is refused, and so is a
// file over the install file bound.
func (s *mapInspectionEdits) withPage(w *editorWorkspaceState, name, text string) error {
	return s.putPage(w, name, text, true)
}

// putPage is withPage, with the text check only when check: a copy of a page
// the workspace holds keeps that page's bytes.
func (s *mapInspectionEdits) putPage(w *editorWorkspaceState, name, text string, check bool) error {
	if check {
		if err := s.inspector.checkPageText(text, w.Sections != ""); err != nil {
			return err
		}
	}
	src := pageSources[w.Sections != ""]
	key, value, err := src.entry(w, name, text)
	if err != nil {
		return err
	}
	if len(value) > src.limit {
		return wordErr("editor.err.pagesize", src.limit)
	}
	if _, exists := w.Pages[key]; src.counted && !exists && len(w.Pages) >= mod.MaxMissionTexts {
		return wordErr("editor.err.pagecount", mod.MaxMissionTexts)
	}
	w.Pages[key] = value
	return nil
}

// pageSource is where a store keeps a page the workspace writes: entry gives
// the workspace file the page text goes into and that file's new bytes, limit
// the bytes it may hold, and counted whether each such file is one of the
// mission's page files, which the mission holds only so many of.
type pageSource struct {
	entry   func(w *editorWorkspaceState, name, text string) (key string, value []byte, err error)
	limit   int
	counted bool
}

// pageSources are the page sources by whether the store keeps the pages as
// sections of one install text file: a page file of its own per page, or a
// #key section of the file the workspace names.
var pageSources = map[bool]pageSource{
	false: {limit: mod.MaxFileBytes, counted: true, entry: func(_ *editorWorkspaceState, name, text string) (string, []byte, error) {
		return name, []byte(text), nil
	}},
	true: {limit: mod.MaxInstallFileBytes, entry: func(w *editorWorkspaceState, name, text string) (string, []byte, error) {
		lines := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
		if !strings.HasSuffix(lines, "\r\n") {
			lines += "\r\n"
		}
		next, err := withTextSection(string(w.Pages[w.Sections]), name, lines)
		if errors.Is(err, errTextSectionTrailing) {
			return "", nil, wordErr("editor.err.sectiontrailing", name)
		}
		if err != nil {
			return "", nil, wordErr("editor.err.sectionshadow", name)
		}
		return w.Sections, []byte(next), nil
	}},
}

// A missing page belongs to its readers. Only a direct edit of its sole
// action can fill it. A wizard can leave the old action in another trigger.
func (s *mapInspectionEdits) freeMessage(w *editorWorkspaceState, owner ...ui.InspectionMessageOwner) (_ uint32, said error) {
	defer s.referenceEdit(&said)()
	if s.eventNote != "" {
		return 0, errors.New(s.eventNote)
	}
	st := s.row().messages
	taken, unread := s.references(w).forChange().messageNumbers(owner...)
	if len(unread) != 0 {
		s.warnReferences(&s.pendingRefs.messages, s.inspector.word("editor.refs.addmessage"), unread)
	}
	var keys []string
	var text lineText
	if w.Sections != "" {
		text = installText(nil, heldSectionSource.holding(w.Pages[w.Sections]), TextCode{})
		keys = text.sectionKeys()
	}
candidate:
	for n := max(st.least, 1); n <= math.MaxInt32; n++ {
		if taken[n] || slices.Contains(st.reserved, n) {
			continue
		}
		if w.Sections != "" {
			// A new #event10 would also answer a missing #event1.
			for p, scale := n/10, uint32(10); p != 0; p, scale = p/10, scale*10 {
				if taken[p] && !text.hasSectionPrefix(fmt.Sprintf(st.message, p)) {
					n = (p+1)*scale - 1
					continue candidate
				}
			}
		}
		name := fmt.Sprintf(st.message, n)
		shadowed := slices.ContainsFunc(keys, func(key string) bool { return strings.HasPrefix(key, name) })
		if _, used := w.Pages[name]; !used && !shadowed {
			return n, nil
		}
	}
	return 0, wordErr("editor.err.nomessagenumber")
}

// Copied pages keep their bytes. Only newly typed text needs checking.
func (s *mapInspectionEdits) addMessageChecked(w *editorWorkspaceState, text string, check bool, owner ...ui.InspectionMessageOwner) (_ uint32, said error) {
	defer s.referenceEdit(&said)()
	n, err := s.freeMessage(w, owner...)
	if err != nil {
		return 0, err
	}
	err = s.putPage(w, fmt.Sprintf(s.row().messages.message, n), text, check)
	return n, err
}

// messageTargets are the message targets of workspace w: one per message
// page, by number, with its first line, its lines and the page that holds
// it, then the choice that makes a new message.
func (x *MapInspector) messageTargets(targets map[uint32][]ui.InspectionScriptTarget, w *editorWorkspaceState, st messageStore) {
	type message struct {
		n          uint32
		name, text string
	}
	var held []message
	if w != nil {
		seen := map[uint32]bool{}
		for _, name := range heldPageNames(w) {
			n, ok := st.number(name)
			text, found := x.pageText(w, name)
			if ok && found && !seen[n] {
				seen[n] = true
				held = append(held, message{n, name, text})
			}
		}
	}
	slices.SortStableFunc(held, func(a, b message) int { return cmp.Compare(a.n, b.n) })
	rows := make([]ui.InspectionScriptTarget, 0, len(held)+1)
	for _, m := range held {
		var lines []string
		if st.markup {
			body, _ := splitMessage(m.text)
			lines = messageLines(body)
		} else {
			for _, line := range strings.Split(strings.TrimSpace(m.text), "\n") {
				lines = append(lines, strings.TrimSpace(line))
			}
		}
		line := ""
		if len(lines) > 0 {
			line = lines[0]
		}
		if len(lines) > 1 {
			line += textfit.Mark
		}
		label := fmt.Sprintf(st.label+": %s", m.n, line)
		rows = append(rows, ui.InspectionScriptTarget{Value: m.n, Record: -1, Name: label, Choice: label, Text: strings.Join(lines, "\n"), Page: m.name})
	}
	rows = append(rows, ui.InspectionScriptTarget{Record: -1, Name: x.word("editor.message.new"), NewChoice: ui.NewMessageChoice})
	targets[ui.ScriptMessageParameter] = rows
	x.objectiveTargets(targets, w, st)
}

// objectiveTargets are action 36's choices: each sub-objective of w by its
// number with its first line, and the modes that open it, complete it and
// fail it (R2-ENGINE-046).
func (x *MapInspector) objectiveTargets(targets map[uint32][]ui.InspectionScriptTarget, w *editorWorkspaceState, st messageStore) {
	var rows []ui.InspectionScriptTarget
	if w != nil {
		for i, text := range x.objectiveTexts(w, st) {
			line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
			label := fmt.Sprintf("%d: %s", i+1, line)
			rows = append(rows, ui.InspectionScriptTarget{Value: uint32(i + 1), Record: -1, Name: label, Choice: label})
		}
	}
	targets[ui.ScriptObjectiveParameter] = rows
	states := []ui.InspectionScriptTarget{
		{Value: 1, Name: x.word("editor.param.objective.open")},
		{Value: 2, Name: x.word("editor.param.objective.done")},
		{Value: 4, Name: x.word("editor.param.objective.failed")},
	}
	for i := range states {
		states[i].Record = -1
		states[i].Choice = states[i].Name
	}
	targets[ui.ScriptObjectiveStateParameter] = states
}

// sectionsForSave is the edited text file a mod would hold for the map, in
// this install's language folder; none when the store keeps page files, or
// the text is what the install gives and was not edited since the last save.
// A map of no mod has no place for a text that differs from the install's.
func (s *mapInspectionEdits) sectionsForSave() modTexts {
	w := s.workspace
	if w == nil || w.Sections == "" {
		return modTexts{}
	}
	text := w.Pages[w.Sections]
	if sameWorkspace(s.savedWorkspace, s.workspaceImage) && bytes.Equal(text, s.eventBase) {
		return modTexts{}
	}
	rel := s.sectionFile(w)
	return modTexts{files: map[string][]byte{rel: bytes.Clone(text)}, base: map[string][]byte{rel: s.eventBase}}
}

// sectionFile is the mod file the edited text file of w goes into.
func (s *mapInspectionEdits) sectionFile(w *editorWorkspaceState) string {
	return s.modTextFile(w.Sections)
}

func (w *editorWorkspaceState) sharesSections(st messageStore, number int) bool {
	return w.hasSections() && st.files.at(number).path == w.Sections
}

func (w *editorWorkspaceState) hasSections() bool { return w.Sections != "" }

func (p *textPass) sectionPages(tab *mapInspectionEdits) {
	w := tab.workspace
	if !w.hasSections() || !(p.wants("files") || p.wants("messages")) {
		return
	}
	src := tab.sectionFile(w)
	data := w.Pages[w.Sections]
	if d := p.w.Project; d != nil {
		if file, ok := talkFile(d, tab.inspector.pageLanguage(), w.Sections); ok {
			src, data = file, d.Files[file]
		} else if file, ok := talkFile(d, mod.CommonFiles, w.Sections); ok {
			src, data = file, d.Files[file]
		}
	}
	if !p.selected(src) {
		return
	}
	if tab.eventNote != "" {
		p.unread(src, errors.New(tab.eventNote))
		return
	}
	w.Pages[w.Sections] = p.installText(tab, src, data)
}

// modTextFile is the mod file the install text file at place goes into.
func (s *mapInspectionEdits) modTextFile(place string) string {
	return path.Join(mod.FilesDir, s.inspector.pageLanguage(), place)
}

// sectionDraft is the mod file the text file of this map's own sections goes
// into, "" for a map whose pages are files of its own.
func (s *mapInspectionEdits) sectionDraft() string {
	if s.model == nil || s.row().pageFiles() {
		return ""
	}
	if s.workspace != nil && s.workspace.Sections != "" {
		// The file read at the open: the map may lie elsewhere since.
		return s.sectionFile(s.workspace)
	}
	return s.modTextFile(s.inspector.eventTextAddress(s.source, s.row().messages).path)
}

// ownPages are the map's page files: Pages without the text file whose
// sections are the map's pages, which goes into the mod as an install file.
func (w *editorWorkspaceState) ownPages() map[string][]byte {
	if w.Sections == "" {
		return w.Pages
	}
	out := make(map[string][]byte, len(w.Pages))
	for name, b := range w.Pages {
		if name != w.Sections {
			out[name] = b
		}
	}
	return out
}

// sectionPage is the mod file page name of w is written into when the store
// holds it as the install text file; false for a page file of the map.
func (s *mapInspectionEdits) sectionPage(w *editorWorkspaceState, name string) (string, bool) {
	if w.Sections == "" || name != w.Sections {
		return "", false
	}
	return s.sectionFile(w), true
}

// takePages makes the pages and the text file of w those of next.
func (w *editorWorkspaceState) takePages(next *editorWorkspaceState) {
	w.Pages, w.Sections, w.RecordPages = next.Pages, next.Sections, next.RecordPages
}

// restoreSection puts the text file the project drafts back into the pages.
func (s *mapInspectionEdits) restoreSection(w *editorWorkspaceState) {
	if w.Sections == "" {
		return
	}
	if b := w.Project.Files[s.sectionFile(w)]; b != nil {
		w.Pages[w.Sections] = bytes.Clone(b)
	}
}

// editedSection is the mod file and text of the text file when it differs
// from the install's; false for page files or an unedited text.
func (s *mapInspectionEdits) editedSection(w *editorWorkspaceState) (string, []byte, bool) {
	if w.Sections == "" || bytes.Equal(w.Pages[w.Sections], s.eventBase) {
		return "", nil, false
	}
	return s.sectionFile(w), bytes.Clone(w.Pages[w.Sections]), true
}

// pageSource is text read through the store, or the bytes of page name when
// the pages are files of the map.
func (w *editorWorkspaceState) pageSource(name, text string) string {
	if w.Sections == "" {
		return string(w.Pages[name])
	}
	return text
}

// messagePageName is the name message page n has in the row's store.
func (s *mapInspectionEdits) messagePageName(n uint32) string {
	return fmt.Sprintf(s.row().messages.message, n)
}

// messagePageFile names the file that holds message n, including a shared section file.
func (s *mapInspectionEdits) messagePageFile(n uint32) string {
	return cmp.Or(s.workspace.Sections, s.messagePageName(n))
}

// messagePage is message page n of the workspace as the pages window reads
// it, UTF-8, and whether the workspace holds it.
func (s *mapInspectionEdits) messagePage(n uint32) (string, bool) {
	return s.inspector.pageText(s.workspace, s.messagePageName(n))
}

// withBriefing adds to f the briefing and the sub-objectives the Task window
// shows, as pageText reads them, where the workspace holds the mission's
// task pages: page files, or the sections of the mission's own text file.
// A map played outside the campaign has neither text, which NoBriefing says.
func (s *mapInspectionEdits) withBriefing(f ui.InspectionMapFacts) ui.InspectionMapFacts {
	if s.model == nil || !s.row().offersScope("pages") || s.prepareWorkspace() != nil || s.workspace == nil {
		return f
	}
	st, w := s.row().messages, s.workspace
	if w.Sections != "" && s.inspector.outsideCampaign(s.source, st) {
		f.NoBriefing = s.inspector.word("editor.panel.nobriefing")
		return f
	}
	if w.Sections != "" && st.taskFile == nil {
		return f
	}
	f.HasBriefing, f.BriefingPage = true, st.task
	f.Briefing, _ = s.inspector.pageText(w, st.task)
	texts := s.inspector.objectiveTexts(w, st)
	for i, text := range texts {
		f.Objectives = append(f.Objectives, ui.InspectionObjective{Page: st.objectivePage(i + 1), Text: text})
	}
	if len(texts)+1 < sim.ObjectiveSlots {
		f.NewObjective = st.objectivePage(len(texts) + 1)
	}
	return f
}

// objectivePage is the page name of sub-objective n in the store.
func (st messageStore) objectivePage(n int) string { return fmt.Sprintf(st.objective, n) }

// objectiveNumber is the sub-objective page name holds past row 0, and
// whether it holds one.
func (st messageStore) objectiveNumber(name string) (int, bool) {
	for n := 1; st.objective != "" && n < sim.ObjectiveSlots; n++ {
		if st.objectivePage(n) == name {
			return n, true
		}
	}
	return 0, false
}

// objectiveTexts are the texts of sub-objectives 1, 2, ... of w up to the
// first absent or empty one, where the game's reader stops (R2-ENGINE-890).
// Row 0 is the line break the installed texts hold there; a trigger names
// sub-objective n by n.
func (x *MapInspector) objectiveTexts(w *editorWorkspaceState, st messageStore) []string {
	var out []string
	for n := 1; st.objective != "" && n < sim.ObjectiveSlots; n++ {
		text, ok := x.pageText(w, st.objectivePage(n))
		if !ok || text == "" {
			break
		}
		out = append(out, text)
	}
	return out
}

// putObjectives makes texts sub-objectives 1, 2, ... of w after the text
// check: row 0 a line break when w lacks it, and the page after the last
// left empty where w held one, so the game's reader stops there.
func (s *mapInspectionEdits) putObjectives(w *editorWorkspaceState, texts []string) error {
	st := s.row().messages
	held := len(s.inspector.objectiveTexts(w, st))
	if text, ok := s.inspector.pageText(w, st.objectivePage(0)); !ok || text == "" {
		if err := s.putPage(w, st.objectivePage(0), "\r\n", false); err != nil {
			return err
		}
	}
	for i, text := range texts {
		if err := s.withPage(w, st.objectivePage(i+1), text); err != nil {
			return err
		}
	}
	if held <= len(texts) {
		return nil
	}
	name := st.objectivePage(len(texts) + 1)
	if w.Sections == "" {
		w.Pages[name] = []byte{}
		return nil
	}
	next, err := withTextSection(string(w.Pages[w.Sections]), name, "")
	if err != nil {
		return wordErr("editor.err.sectionshadow", name)
	}
	w.Pages[w.Sections] = []byte(next)
	return nil
}

// setObjective edits sub-objective n of w, one past the last adding one: a
// blank text removes it and the later ones move up; order moves it to
// that place among the others.
func (s *mapInspectionEdits) setObjective(w *editorWorkspaceState, n int, text string, order int) error {
	texts := s.inspector.objectiveTexts(w, s.row().messages)
	from, err := objectiveOrder(len(texts), n, text, order)
	if err != nil {
		return err
	}
	if from == nil {
		return s.withPage(w, s.row().messages.objectivePage(n), text)
	}
	next := make([]string, len(from))
	for i, f := range from {
		if f == 0 || f == n && order == 0 {
			next[i] = text
		} else {
			next[i] = texts[f-1]
		}
	}
	return s.putObjectives(w, next)
}

// objectiveOrder is the edit setObjective makes of sub-objectives 1..count:
// for each place after it, the number that place held before, 0 for a new
// one. A number missing from it was removed. Nil is a page past the add
// line, which moves none.
func objectiveOrder(count, n int, text string, order int) ([]int, error) {
	from := make([]int, count)
	for i := range from {
		from[i] = i + 1
	}
	switch {
	case order != 0:
		if n > count || order < 1 || order > count {
			return nil, wordErr("editor.err.objectiveorder", count)
		}
		return slices.Insert(slices.Delete(from, n-1, n), order-1, n), nil
	case n > count+1:
		return nil, nil
	case strings.TrimSpace(text) == "":
		if n <= count {
			from = slices.Delete(from, n-1, n)
		}
	case n == count+1:
		from = append(from, 0)
	}
	return from, nil
}

// editObjective is setObjective with the map's action-36 nodes following
// their sub-objective to its new number, one Undo step. A node whose
// sub-objective the edit removes keeps its number, and the pages window
// names its trigger.
func (s *mapInspectionEdits) editObjective(n int, text string, order int) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	count := len(s.inspector.objectiveTexts(s.workspace, s.row().messages))
	from, err := objectiveOrder(count, n, text, order)
	if err != nil {
		return nil, err
	}
	moves, lost := s.objectiveNodes(count, from)
	saved := *s
	saved.undoWorkspace = slices.Clone(s.undoWorkspace)
	steps := s.undoMark()
	if len(moves) > 0 {
		if _, err := s.change(func(m *mapedit.Editor) (bool, error) {
			mark := m.Mark()
			for _, mv := range moves {
				if _, err := s.setFieldOn(m, ui.KindAction, mapedit.KindAction, mv.index, "value0", int64(mv.to)); err != nil {
					return false, err
				}
			}
			m.Squash(mark)
			return true, nil
		}); err != nil {
			return nil, err
		}
	}
	doc, err := s.changeWorkspace(func(w *editorWorkspaceState) error { return s.setObjective(w, n, text, order) })
	if err != nil {
		*s = saved
		return nil, err
	}
	s.joinUndo(steps, steps+1)
	s.objectiveNote = ""
	if len(lost) > 0 {
		s.objectiveNote = fmt.Sprintf(s.inspector.word("editor.pages.objectivelost"), strings.Join(lost, ", "))
	}
	return doc, nil
}

// objectiveMove is an action node of the map and the sub-objective number
// it is to name.
type objectiveMove struct{ index, to int }

// objectiveNodes are the moves of the map's action-36 nodes the order from
// of count sub-objectives makes, and the triggers, by name or number, of
// the nodes whose sub-objective it removes.
func (s *mapInspectionEdits) objectiveNodes(count int, from []int) (moves []objectiveMove, lost []string) {
	_, sc, err := wizardScript(s.model)
	if err != nil || from == nil {
		return nil, nil
	}
	removed := map[uint32]bool{}
	for i, node := range sc.Actions {
		v := int(node.Value[0])
		if node.Opcode != scriptprofile.ObjectiveOp || v < 1 || v > count {
			continue
		}
		at := slices.Index(from, v)
		if at < 0 {
			removed[node.ID] = true
		} else if at+1 != v {
			moves = append(moves, objectiveMove{i, at + 1})
		}
	}
	for i, t := range sc.Triggers {
		if slices.ContainsFunc(t.Acts, func(id uint32) bool { return id != 0 && removed[id] }) {
			lost = append(lost, cmp.Or(t.Name, "#"+strconv.Itoa(i+1)))
		}
	}
	return moves, lost
}

// mapTexts is the state w as its bytes in two parts: the texts of the open
// map, and all else, which is the mod's.
func (s *mapInspectionEdits) mapTexts(w *editorWorkspaceState) (texts, rest []byte) {
	texts = workspaceBytes(&editorWorkspaceState{Pages: w.Pages, Sections: w.Sections, Variables: w.Variables, Dialogues: w.Dialogues, RecordPages: w.RecordPages})
	w = cloneWorkspace(w)
	w.Pages, w.Sections, w.Variables, w.Dialogues, w.RecordPages = nil, "", nil, nil, nil
	if w.Project != nil {
		for _, name := range s.ownDraftNames(w.Project) {
			delete(w.Project.Files, name)
		}
	}
	return texts, workspaceBytes(w)
}

// ownPage is the open map's page name where each page is a file of its own;
// a map whose texts are the sections of one file has none.
func (w *editorWorkspaceState) ownPage(name string) ([]byte, bool) {
	b, ok := w.Pages[name]
	return b, ok && w.Sections == ""
}
