package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"againrom/pkg/words"
)

// RecentEntry is one of the last maps or mods the editor had open, as its
// profile keeps it.
type RecentEntry struct {
	Mod  bool      `json:"-"`
	Path string    `json:"path"`           // what opens it: a host path or a map's key
	Name string    `json:"name,omitempty"` // its name when it was last open
	Dir  string    `json:"dir,omitempty"`  // the folder of the mod a map lay in
	Home string    `json:"home,omitempty"` // that mod's title
	Last time.Time `json:"at"`             // when it was last opened or saved
}

// RecentState is what the disk holds of a RecentEntry now: Home is where it
// belongs, or its path when it is gone. Gone says in one line why it does not
// open, empty when it does, and Note what else its opening should say. Path is
// shown after the time when the home alone does not say where it lies.
type RecentState struct{ Name, Home, Path, Gone, Note string }

// InspectionRecent is a host of the last maps and mods. OpenNow names the map
// and the mod open now, "" for none; RecentOpen is them as entries, those
// alone that can be opened again; RecentState reads one entry's state from the
// disk, on a goroutine of its own.
type InspectionRecent interface {
	OpenNow() (file, mod string)
	RecentOpen() []RecentEntry
	RecentState(RecentEntry) RecentState
}

// startPageKey is the File menu's row that shows the start page.
const startPageKey = "startpage"

// recentMost is how many maps, and how many mods, the profile keeps.
const recentMost = 12

// recentProfileEntry is the profile file's entry for the last maps and mods.
const recentProfileEntry = "recent"

// recentLists are the two lists of recentProfileEntry in the page's order.
type recentLists struct {
	Maps []RecentEntry `json:"maps"`
	Mods []RecentEntry `json:"mods"`
}

func (l *recentLists) of(mod bool) *[]RecentEntry {
	if mod {
		return &l.Mods
	}
	return &l.Maps
}

// clean drops what no list keeps: an entry with no path, a path's second
// entry and those past recentMost.
func (l recentLists) clean() recentLists {
	var out recentLists
	for _, mod := range []bool{false, true} {
		list := out.of(mod)
		for _, r := range *l.of(mod) {
			if r.Mod = mod; r.Path != "" && len(*list) < recentMost && recentAt(*list, r.Path) < 0 {
				*list = append(*list, r)
			}
		}
	}
	return out
}

func readRecent(data json.RawMessage) recentLists {
	var l recentLists
	if json.Unmarshal(data, &l) != nil {
		return recentLists{}
	}
	return l.clean()
}

func recentAt(list []RecentEntry, path string) int {
	return slices.IndexFunc(list, func(r RecentEntry) bool { return sameMapSource(r.Path, path) })
}

// recentOpen is what was open, and when it was saved, as last noted.
type recentOpen struct {
	file, mod string
	saved     time.Time
}

// noteRecent puts what the window has open at the head of its list when that
// changed or was saved.
func (e *MapEditor) noteRecent() {
	h, ok := Seam[InspectionRecent](e.modEdits())
	if !ok {
		return
	}
	now := recentOpen{saved: e.saveStatus.at}
	now.file, now.mod = h.OpenNow()
	if now == e.recentOpen {
		return
	}
	e.recentOpen = now
	next := e.recent
	for _, r := range h.RecentOpen() {
		r.Last = e.saveNow()
		delete(e.recentReads.states, keyOf(r))
		list := next.of(r.Mod)
		*list = append([]RecentEntry{r}, *list...)
	}
	e.setRecent(next)
}

func (e *MapEditor) setRecent(l recentLists) {
	e.recent = l.clean()
	e.savePanels()
}

// startPage is the start page's own state: the line of what went wrong on it.
type startPage struct{ wrong string }

// startRow is one line of the lists. It is known once the disk has answered.
type startRow struct {
	RecentEntry
	state RecentState
	known bool
}

type recentKey struct {
	mod  bool
	path string
}

func keyOf(r RecentEntry) recentKey { return recentKey{r.Mod, r.Path} }

type recentRead struct {
	key   recentKey
	state RecentState
}

// recentReads is what the disk answered of the entries, and the reads it has
// not answered yet. Each read has its own goroutine: a drive that does not
// answer holds its own lines and not the window, and is not asked twice.
type recentReads struct {
	states map[recentKey]RecentState
	asked  map[recentKey]bool
	done   chan recentRead
}

func (q *recentReads) take() {
	for {
		select {
		case r := <-q.done:
			q.put(r)
		default:
			return
		}
	}
}

func (q *recentReads) put(r recentRead) {
	delete(q.asked, r.key)
	if q.states == nil {
		q.states = map[recentKey]RecentState{}
	}
	q.states[r.key] = r.state
}

// ask answers the state of r when it was read, and has it read when not.
func (q *recentReads) ask(host InspectionRecent, r RecentEntry) (RecentState, bool) {
	k := keyOf(r)
	if state, ok := q.states[k]; ok {
		return state, true
	}
	if !q.asked[k] {
		if q.asked == nil {
			q.asked, q.done = map[recentKey]bool{}, make(chan recentRead, 4*recentMost)
		}
		q.asked[k] = true
		done := q.done
		go func() { done <- recentRead{k, host.RecentState(r)} }()
	}
	return RecentState{Name: r.Name, Path: r.Path}, false
}

// ShowStartPage shows the start page. What is open stays open under it, with
// its unsaved work, and Esc returns to an open map, in the Map mode.
func (e *MapEditor) ShowStartPage() {
	if e.applyWindowDraft() != nil {
		return // the window stays with the reason
	}
	e.noteRecent()
	if e.modOverCatalog() {
		e.leave(leaveObject)
	} else if e.modMode() && e.showMapMode() != nil {
		return
	}
	e.leave(leaveDrag | leavePick | leaveReport)
	e.message = ""
	e.enterStart()
	e.startPage, e.recentReads.states = startPage{}, nil
}

// StartPageReading reports that the disk has not answered for some line of the
// start page yet.
func (e *MapEditor) StartPageReading() bool {
	return slices.ContainsFunc(e.startRows(), func(r startRow) bool { return !r.known })
}

// StartPageOpen reports whether the start page is what the list popup shows.
func (e *MapEditor) StartPageOpen() bool { return e.listKind() == "start" }

func (e *MapEditor) startRows() []startRow {
	e.recentReads.take()
	host, ok := Seam[InspectionRecent](e.modEdits())
	rows := []startRow{}
	for _, r := range slices.Concat(e.recent.Maps, e.recent.Mods) {
		row := startRow{RecentEntry: r, state: RecentState{Name: r.Name, Path: r.Path}}
		if ok {
			row.state, row.known = e.recentReads.ask(host, r)
		}
		rows = append(rows, row)
	}
	// Two copies of one mod, or of one map, read apart by their paths.
	alike := func(a, b startRow) bool {
		return a.Mod == b.Mod && a.state.Name == b.state.Name && (a.Mod || a.state.Home == b.state.Home)
	}
	read := slices.Clone(rows)
	for i, r := range read {
		if r.state.Gone == "" && slices.ContainsFunc(read, func(b startRow) bool { return b.Path != r.Path && alike(r, b) }) {
			rows[i].state.Path = r.Path
		}
	}
	return rows
}

// recentTime is the day and, for today and yesterday, the hour of at.
func (e *MapEditor) recentTime(at time.Time) string {
	now := e.saveNow().Local()
	at = at.Local()
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	switch day(now).Sub(day(at)) / (24 * time.Hour) {
	case 0:
		return fmt.Sprintf(e.word("editor.start.today"), at.Format("15:04"))
	case 1:
		return fmt.Sprintf(e.word("editor.start.yesterday"), at.Format("15:04"))
	}
	months := lineWords(e.word("editor.start.months"))
	text := fmt.Sprintf("%d %s", at.Day(), months[int(at.Month()-1)%len(months)])
	if at.Year() != now.Year() {
		text = fmt.Sprintf("%s %d", text, at.Year())
	}
	return text
}

var startDesc = embeddedPopupDesc("start")

// startActs are the page's buttons by the action its description names.
var startActs = map[string]func(*MapEditor){
	"newmap":  func(e *MapEditor) { _ = e.keyNew("") },
	"openmap": func(e *MapEditor) { _ = e.keyOpen("") },
	"game":    (*MapEditor).enterCatalog,
	"newmod":  (*MapEditor).startNewMod,
	"openmod": (*MapEditor).askOpenMod,
}

// startSpec is the start page as data. Its notices list stands above the two
// columns, a line of the first column each with its pair in the second.
func (e *MapEditor) startSpec() popupSpec {
	d := startDesc()
	width := e.popupWide(popList, min(d.Width, e.window.X-16))
	column := width/2 - 3*popupPad
	sc := &popupScope{Lists: map[string][]popupScope{"notices": nil, "maps": nil, "mods": nil}}
	if e.startPage.wrong != "" {
		for _, line := range editorTextLines(e.bodyFont(), e.startPage.wrong, column) {
			sc.Lists["notices"] = append(sc.Lists["notices"], popupScope{Values: map[string]string{"text": line}})
		}
	}
	rows := e.startRows()
	for _, r := range rows {
		item := popupScope{Values: map[string]string{"name": r.state.Name, "home": r.state.Home}}
		if r.state.Gone != "" {
			item.flag("gone")
		} else {
			// The path is last: a narrow line cuts it and keeps the time.
			item.Values["home"] = strings.TrimSpace(r.state.Home + "   " + e.recentTime(r.Last) + "   " + r.state.Path)
		}
		list := "maps"
		if r.Mod {
			list = "mods"
		}
		sc.Lists[list] = append(sc.Lists[list], item)
	}
	for _, list := range []string{"maps", "mods"} {
		if len(sc.Lists[list]) == 0 {
			sc.flag("no" + list)
		}
	}
	s, made := d.build(sc, e.word)
	s.Rows, made = madeRowLines(s.Rows, made, lineBox{Measure: advanceOf(e.bodyFont()), Width: column})
	next := 0
	for i := range s.Rows {
		row, acts := &s.Rows[i], made[i].Acts
		if row.Kind != popupLink {
			row.LabelInk = row.Ink
			row.Button = func(k int) { startActs[acts[k]](e) }
			continue
		}
		r := rows[next]
		next++
		row.Tip = row.Value
		row.Press = func() { _, _ = e.openRecent(r.RecentEntry) }
		row.Button = func(int) { e.forgetRecent(r.RecentEntry) }
		if r.state.Gone != "" {
			row.Ink, row.LabelInk = popupHintInk, popupHintInk
		}
	}
	s.Width, s.At, s.Bounds = width, e.keptCorner(popList), e.popupBounds()
	return s
}

// StartPageLines are the shown page's rows, labels and values.
func (e *MapEditor) StartPageLines() []string {
	if !e.StartPageOpen() {
		return nil
	}
	s, _ := e.listSpec()
	var out []string
	for _, r := range s.Rows {
		out = append(out, strings.TrimSpace(r.Label+" "+r.Value))
	}
	return out
}

// startNewMod shows the mod window's form of a new mod. An open mod is closed
// first, by the open route's empty path, which asks about its unsaved work.
func (e *MapEditor) startNewMod() {
	if e.doc != nil {
		e.leave(leaveCatalog)
	}
	err := e.openModWindow()
	if err == nil && e.currentModStatus().Open {
		err = e.modAction("folder-open", "")
	}
	if err != nil {
		e.message = e.refusalText(err)
	}
}

// askOpenMod is the File... question for a mod alone.
func (e *MapEditor) askOpenMod() {
	e.rememberCancel()
	q := e.openAnyQuestion()
	q.Title = e.plainWord("editor.start.mod.open.title")
	q.Filters[0].Name, q.Filters[0].Extensions = e.plainWord("editor.start.mod.filter"), []string{"toml", "res"}
	e.askPathQuestion(q)
}

// OpenPath opens what path names: a map, a mod's folder, its manifest or a
// packed mod.
func (e *MapEditor) OpenPath(path string) { e.openChosenPath(path) }

// openRecent opens an entry of the lists through the open route of its kind,
// which deals with unsaved work. What is open already is gone back to. What
// does not open is said on the page; note is what an opening should say, and
// neither it nor the error names a path.
func (e *MapEditor) openRecent(r RecentEntry) (note string, err error) {
	host, ok := Seam[InspectionRecent](e.modEdits())
	if !ok {
		return "", errNoEditHost
	}
	e.startPage = startPage{}
	file, mod := host.OpenNow()
	if r.Mod && mod != "" && sameMapSource(mod, r.Path) {
		if e.doc != nil {
			e.leave(leaveCatalog)
		}
		if err := e.openModWindow(); err != nil {
			return "", e.recentFailed(r.Name, err)
		}
		return "", nil
	}
	if tab := e.openMapOf(r.Path); !r.Mod && e.doc != nil && (tab >= 0 || sameMapSource(file, r.Path)) {
		e.leave(leaveCatalog)
		if tab >= 0 {
			e.ShowOpenMap(tab)
		}
		return "", nil
	}
	state := host.RecentState(r)
	e.recentReads.put(recentRead{keyOf(r), state})
	if state.Gone != "" {
		e.startPage.wrong = state.Gone
		return "", words.Refuse("editor.refusal.recent_gone", r.Name)
	}
	if r.Mod {
		if e.doc != nil {
			e.leave(leaveCatalog)
		}
		if err := e.openMod(r.Path); err != nil {
			return "", e.recentFailed(state.Name, err)
		}
		return "", nil
	}
	if err := e.Open(r.Path); err != nil {
		return "", e.recentFailed(state.Name, err)
	}
	if e.prompt.open() || !sameMapSource(e.mapSource(), r.Path) {
		return "", nil
	}
	e.leave(leaveCatalog)
	if state.Note != "" && e.message == "" {
		e.message = state.Note
	}
	return state.Note, nil
}

// recentFailed says on the start page why the entry name did not open, and
// answers the refusal without the reason: that can name a path.
func (e *MapEditor) recentFailed(name string, err error) error {
	why := e.message
	if why == "" {
		why = e.refusalText(err)
	}
	if e.windowRules().rows != nil {
		e.leave(leaveObject)
	}
	if !e.StartPageOpen() {
		e.enterStart()
	}
	e.startPage.wrong, e.message = name+": "+why, ""
	return words.Refuse("editor.refusal.recent_failed", name)
}

// forgetRecent takes an entry off its list; its file stays.
func (e *MapEditor) forgetRecent(r RecentEntry) {
	next := e.recent
	list := next.of(r.Mod)
	if i := recentAt(*list, r.Path); i >= 0 {
		*list = slices.Delete(slices.Clone(*list), i, i+1)
	}
	e.startPage.wrong = ""
	e.setRecent(next)
}

// recentPick is an MCP call's entry of the lists: row n of its list, from 1;
// 0 lists them.
type recentPick struct {
	entry   RecentEntry
	n       int
	discard bool
}

func (e *MapEditor) decodeRecent(raw json.RawMessage, command string) (recentPick, error) {
	a, err := decodeArgs[struct {
		Kind    string
		N       int
		Discard bool
	}](raw, editorCommandArgs(command))
	if err != nil || a.N == 0 && command == "open_recent" {
		return recentPick{}, err
	}
	list := *e.recent.of(a.Kind == "mod")
	if a.Kind != "map" && a.Kind != "mod" || a.N < 1 || a.N > len(list) {
		return recentPick{}, words.Refuse("editor.refusal.no_recent", a.Kind, a.N)
	}
	return recentPick{entry: list[a.N-1], n: a.N, discard: a.Discard}, nil
}

// recentReport is the lists for an MCP call. It names no path: the answer
// leaves the machine.
func (e *MapEditor) recentReport() editorChange {
	// The window's message is not of this call, and can name a path.
	detail := map[string]any{"maps": []map[string]any{}, "mods": []map[string]any{}, "message": ""}
	counts := map[string]int{}
	for _, r := range e.startRows() {
		list := "maps"
		if r.Mod {
			list = "mods"
		}
		counts[list]++
		row := map[string]any{"n": counts[list], "name": e.mcpDisplay(r.state.Name), "mod": e.mcpDisplay(r.Home), "gone": r.state.Gone != ""}
		if !r.known {
			row["reading"] = true
		}
		detail[list] = append(detail[list].([]map[string]any), row)
	}
	return editorChange{detail: detail}
}

func (e *MapEditor) commandOpenRecent(p recentPick) (editorChange, error) {
	if p.n == 0 {
		return e.recentReport(), nil
	}
	before := e.doc
	note, err := e.openRecent(p.entry)
	if err != nil {
		return editorChange{}, err
	}
	if p.discard {
		if err := e.discardLeave(); err != nil {
			return editorChange{}, e.recentFailed(p.entry.Name, err)
		}
	}
	ch := editorChange{detail: map[string]any{"name": e.mcpDisplay(p.entry.Name), "message": e.mcpDisplay(note)}}
	if e.doc != before {
		ch.doc = e.doc
	}
	return ch, nil
}

func (e *MapEditor) commandForgetRecent(p recentPick) (editorChange, error) {
	e.forgetRecent(p.entry)
	return e.recentReport(), nil
}

// recentCommands are the MCP calls of the start page's lists.
func recentCommands() []editorCommand {
	kind := func(help string) map[string]any { return textArg(help, "map", "mod") }
	open := typedCommand("open_recent", "Open entry n of the start page's last maps or last mods; without n list both and change nothing. A name stands for its file; no path is told",
		[]commandArg{opt("kind", kind("Which list")), opt("n", intArg("Row of the list, from 1; omit to list")),
			opt("discard", boolArg("Drop unsaved changes; default false"))},
		func(e *MapEditor, raw json.RawMessage) (recentPick, error) { return e.decodeRecent(raw, "open_recent") }, (*MapEditor).commandOpenRecent)
	forget := typedCommand("forget_recent", "Take entry n off the start page's last maps or last mods; its file stays. Answers both lists",
		[]commandArg{req("kind", kind("Which list")), req("n", intArg("Row of the list, from 1"))},
		func(e *MapEditor, raw json.RawMessage) (recentPick, error) {
			return e.decodeRecent(raw, "forget_recent")
		}, (*MapEditor).commandForgetRecent)
	open.opens, forget.opens = true, true
	return []editorCommand{open, forget}
}
