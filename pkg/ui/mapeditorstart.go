package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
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

// recentList is the recent list's own state: the line of what went wrong on it.
type recentList struct {
	wrong string
	mods  bool
}

// recentRow is one line of the lists. It is known once the disk has answered.
type recentRow struct {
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
	return RecentState{Name: r.Name, Path: PlainMapSource(r.Path)}, false
}

// ShowRecentList shows the recent list. What is open stays open under it, with
// its unsaved work, and Esc returns to an open map, in the Map mode.
func (e *MapEditor) ShowRecentList(mods bool) {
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
	e.enterRecent()
	e.recentList, e.recentReads.states = recentList{mods: mods}, nil
}

// RecentListReading reports that the disk has not answered for some line of the
// recent list yet.
func (e *MapEditor) RecentListReading() bool {
	return slices.ContainsFunc(e.recentRows(), func(r recentRow) bool { return !r.known })
}

// RecentListOpen reports whether the recent list is what the list popup shows.
func (e *MapEditor) RecentListOpen() bool { return e.listKind() == "recent" }

func (e *MapEditor) recentRows() []recentRow {
	e.recentReads.take()
	host, ok := Seam[InspectionRecent](e.modEdits())
	rows := []recentRow{}
	for _, r := range slices.Concat(e.recent.Maps, e.recent.Mods) {
		row := recentRow{RecentEntry: r, state: RecentState{Name: r.Name, Path: PlainMapSource(r.Path)}}
		if ok {
			row.state, row.known = e.recentReads.ask(host, r)
		}
		rows = append(rows, row)
	}
	// Two copies of one mod, or of one map, read apart by their paths.
	alike := func(a, b recentRow) bool {
		return a.Mod == b.Mod && a.state.Name == b.state.Name && (a.Mod || a.state.Home == b.state.Home)
	}
	read := slices.Clone(rows)
	for i, r := range read {
		if r.state.Gone == "" && slices.ContainsFunc(read, func(b recentRow) bool { return b.Path != r.Path && alike(r, b) }) {
			rows[i].state.Path = PlainMapSource(r.Path)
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

var recentDesc = embeddedPopupDesc("recent")

func (e *MapEditor) recentSpec() popupSpec {
	d := recentDesc()
	width := e.popupWide(popList, min(d.Width, e.window.X-16))
	column := width - 3*popupPad
	sc := &popupScope{Lists: map[string][]popupScope{"notices": nil, "entries": nil}}
	if e.recentList.wrong != "" {
		for _, line := range editorTextLines(e.bodyFont(), e.recentList.wrong, column) {
			sc.Lists["notices"] = append(sc.Lists["notices"], popupScope{Values: map[string]string{"text": line}})
		}
	}
	rows := slices.DeleteFunc(e.recentRows(), func(r recentRow) bool { return r.Mod != e.recentList.mods })
	for _, r := range rows {
		item := popupScope{Values: map[string]string{"name": r.state.Name, "home": r.state.Home}}
		if r.state.Gone != "" {
			item.flag("gone")
		} else {
			// The path is last: a narrow line cuts it and keeps the time.
			item.Values["home"] = strings.TrimSpace(r.state.Home + "   " + e.recentTime(r.Last) + "   " + r.state.Path)
		}
		sc.Lists["entries"] = append(sc.Lists["entries"], item)
	}
	if len(rows) == 0 {
		sc.flag("empty")
	}
	s, made := d.build(sc, e.word)
	if e.recentList.mods {
		s.Title = e.word("editor.start.mod.last")
	}
	s.Rows, _ = madeRowLines(s.Rows, made, lineBox{Measure: advanceOf(e.bodyFont()), Width: column})
	next := 0
	for i := range s.Rows {
		row := &s.Rows[i]
		if row.Kind != popupLink {
			row.LabelInk = row.Ink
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

// RecentListLines are the shown page's rows, labels and values.
func (e *MapEditor) RecentListLines() []string {
	if !e.RecentListOpen() {
		return nil
	}
	s, _ := e.listSpec()
	var out []string
	for _, r := range s.Rows {
		out = append(out, strings.TrimSpace(r.Label+" "+r.Value))
	}
	return out
}

// showNewMod shows the mod window's form of a new mod of the game shown. An open
// mod is closed first, by the open route's empty path, which asks about its
// unsaved work.
func (e *MapEditor) showNewMod() {
	err := e.cancelsBefore(func() error {
		if e.doc != nil {
			e.leave(leaveCatalog)
		}
		err := e.openModWindow()
		if err == nil && e.currentModStatus().Open {
			err = e.modAction("folder-open", "")
		}
		return err
	})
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
	e.recentList.wrong = ""
	file, mod := host.OpenNow()
	if r.Mod && mod != "" && sameMapSource(mod, r.Path) {
		if err := e.openModWindow(); err != nil {
			return "", e.recentFailed(r.Name, err)
		}
		e.leave(leaveCatalog)
		return "", nil
	}
	if tab := e.openMapOf(e.ownSource(r.Path)); !r.Mod && e.doc != nil && (tab >= 0 || sameMapSource(file, r.Path)) {
		e.leave(leaveCatalog)
		if tab >= 0 {
			e.ShowOpenMap(tab)
		}
		return "", nil
	}
	state := host.RecentState(r)
	e.recentReads.put(recentRead{keyOf(r), state})
	if state.Gone != "" {
		e.recentList.wrong = state.Gone
		return "", words.Refuse("editor.refusal.recent_gone", r.Name)
	}
	if r.Mod {
		if err := e.openMod(r.Path); err != nil {
			return "", e.recentFailed(state.Name, err)
		}
		if !e.gameAsked() {
			e.leave(leaveCatalog)
		}
		return "", nil
	}
	if err := e.Open(r.Path); err != nil {
		return "", e.recentFailed(state.Name, err)
	}
	if e.prompt.open() || !sameMapSource(e.mapSource(), e.ownSource(r.Path)) {
		return "", nil
	}
	e.leave(leaveCatalog)
	if state.Note != "" && e.message == "" {
		e.message = state.Note
	}
	return state.Note, nil
}

// recentFailed says on the recent list why the entry name did not open, and
// answers the refusal without the reason: that can name a path.
func (e *MapEditor) recentFailed(name string, err error) error {
	why := e.message
	if why == "" {
		why = e.refusalText(err)
	}
	if e.windowRules().rows != nil {
		e.leave(leaveObject)
	}
	if e.RecentListOpen() {
		e.recentList.wrong, e.message = name+": "+why, ""
	} else {
		e.message = name + ": " + why
	}
	return words.Refuse("editor.refusal.recent_failed", name)
}

// forgetRecent takes an entry off its list; its file stays.
func (e *MapEditor) forgetRecent(r RecentEntry) {
	next := e.recent
	list := next.of(r.Mod)
	if i := recentAt(*list, r.Path); i >= 0 {
		*list = slices.Delete(slices.Clone(*list), i, i+1)
	}
	e.recentList.wrong = ""
	e.setRecent(next)
}

// recentPick is an MCP call's entry of the lists: row n of its list, from 1;
// 0 lists them.
type recentPick struct {
	entry   RecentEntry
	n       int
	discard bool
}

func (e *MapEditor) decodeRecent(raw json.RawMessage) (recentPick, error) {
	a, err := decodeArgs[struct {
		Kind    string
		N       int
		Discard bool
		Game    string
	}](raw, mapKeys("kind n ?discard ?game"))
	if err != nil {
		return recentPick{}, err
	}
	list := *e.recent.of(a.Kind == "mod")
	if a.Kind != "map" && a.Kind != "mod" || a.N < 1 || a.N > len(list) {
		return recentPick{}, words.Refuse("editor.refusal.no_recent", a.Kind, a.N)
	}
	e.mcp.game = a.Game
	return recentPick{entry: list[a.N-1], n: a.N, discard: a.Discard}, nil
}

// recentReport is the lists for an MCP call. It names no path: the answer
// leaves the machine.
func (e *MapEditor) recentReport() editorChange {
	// The window's message is not of this call, and can name a path.
	detail := map[string]any{"maps": []map[string]any{}, "mods": []map[string]any{}, "message": ""}
	counts := map[string]int{}
	for _, r := range e.recentRows() {
		list := "maps"
		if r.Mod {
			list = "mods"
		}
		counts[list]++
		row := map[string]any{"at": "recent/" + list + "/" + strconv.Itoa(counts[list]), "n": counts[list], "name": e.mcpDisplay(r.state.Name), "mod": e.mcpDisplay(r.Home), "gone": r.state.Gone != ""}
		if !r.known {
			row["reading"] = true
		}
		detail[list] = append(detail[list].([]map[string]any), row)
	}
	return editorChange{detail: detail}
}

func (e *MapEditor) commandOpenRecent(p recentPick) (editorChange, error) {
	before := e.doc
	note, err := e.openRecent(p.entry)
	if e.mcp.refused != nil {
		err = e.mcp.refused // what the call lacks, which openRecent leaves out
	}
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
