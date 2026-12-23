package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
)

// The Map panel lists what a map needs to be played, one line per need, each
// stating the map's value and opening the place that sets it. It stands in the
// list popup when a map opens. Its two checks are rows of the host's rule
// table. The report, Save, Test play and mod load read the same findings.

// The rule IDs of the panel's two checks.
const (
	RuleDropCell = "drop-cell" // the start point: none, off the map or blocked
	RuleVictory  = "victory"   // no trigger reaches the action that wins the map
)

// RuleVariableCell is the rule whose findings the report's Move variables
// button answers.
const RuleVariableCell = "variable-cell"

// The type-0 +0x70 words a new map is given: single-player is the value every
// campaign map carries, multiplayer the original editor's new-map value.
const (
	MapModeSingle      uint32 = 1
	MapModeMultiplayer uint32 = 4
)

// NewMapMultiplayer ends a new-map source that asks for a multiplayer map.
const NewMapMultiplayer = "/multiplayer"

// InspectionMapFacts is what the Map panel states about a map. Strings are
// UTF-8.
type InspectionMapFacts struct {
	Name, Description string
	// Briefing is the text the game's Task window shows for the map, held as
	// page BriefingPage; HasBriefing is that the map has the task pages to
	// read and write (the briefing and sub-objective lines are off without
	// them). Objectives are the sub-objectives the window may show below
	// it, in number order, and NewObjective the page a new one takes, ""
	// when no more fit.
	Briefing     string
	BriefingPage string
	HasBriefing  bool
	// NoBriefing is the words the Briefing line shows for a map the game
	// gives no briefing and no sub-objectives; "" shows no line.
	NoBriefing     string
	Objectives     []InspectionObjective
	NewObjective   string
	Mode           uint32 // type-0 +0x70
	Players, Sides int
	Drops          []image.Point // the cells the drop actions name
	Wins, Losses   []string      // the names of the triggers that win or lose the map
	Protects       int           // the checks that lose the map when their unit dies
	// The lines the map's format has no field for are off: the mode word, the
	// start point and the metadata prompt the name and description open.
	NoMode, NoStart, NoMetadata bool
	// NoSides leaves the side count off the Players line.
	NoSides bool
	// WinNodes are the nodes that win the map where the format counts nodes,
	// not triggers; VictoryNone and DefeatNone are the words of the lines for
	// a map with no win and no lose rule; "": the first game's.
	WinNodes                            int
	VictoryNone, DefeatNone, DefeatSome string
	// Reads says what the game reads the name and description for; "": no line.
	Reads string
	// ModeNote, StartNote and SidesNote state what a claim leaves Unknown
	// about the line, as the format's row words it; "": no note.
	ModeNote, StartNote, SidesNote string
}

// InspectionObjective is one sub-objective of the map: the page that holds
// its text, and the text.
type InspectionObjective struct {
	Page, Text string
}

// InspectionMapPanel is implemented by edits whose host states the facts of
// the Map panel.
type InspectionMapPanel interface {
	MapFacts() InspectionMapFacts
}

func (e *MapEditor) mapPanel() (InspectionMapPanel, bool) {
	if !e.editable() {
		return nil, false
	}
	p, ok := Seam[InspectionMapPanel](e.doc.Edits)
	return p, ok
}

// panelLink is what a panel line opens.
type panelLink uint8

const (
	linkNone panelLink = iota
	linkName
	linkDescription
	linkPage
	linkPlayers
	linkMode
	linkStart
	linkGoals
	linkReport
	linkTestPlay
)

// mapLine is one line of the panel: its label, its value and its link, and
// the page a linkPage line opens. Warn marks a line a check finds wanting.
type mapLine struct {
	label, value string
	link         panelLink
	page         string
	warn         bool
}

// panelFindings are the report's findings, or none when the host has no
// report.
func (e *MapEditor) panelFindings() []InspectionFinding {
	if c, ok := e.checker(); ok {
		return c.Report()
	}
	return nil
}

// modeWord is the Mode value in player words: the two values a new map is
// given by name, any other value as itself with the mode it gives.
func (e *MapEditor) modeWord(v uint32) string {
	switch {
	case v == MapModeSingle:
		return e.word("editor.mode.single")
	case v == MapModeMultiplayer:
		return e.word("editor.mode.multi")
	case int32(v) > 1:
		return fmt.Sprintf(e.word("editor.mode.othermulti"), int32(v))
	}
	return fmt.Sprintf(e.word("editor.mode.othersingle"), int32(v))
}

// panelLines are the panel's lines for the facts and findings.
func (e *MapEditor) panelLines(f InspectionMapFacts, findings []InspectionFinding) []mapLine {
	ruled := map[string][]InspectionFinding{}
	for _, x := range findings {
		ruled[x.Rule] = append(ruled[x.Rule], x)
	}
	text := func(s string) string {
		if strings.TrimSpace(s) == "" {
			return e.word("editor.panel.none")
		}
		return s
	}
	link := func(l panelLink) panelLink {
		if f.NoMetadata {
			return linkNone
		}
		return l
	}
	lines := []mapLine{
		{label: e.word("editor.panel.size"), value: fmt.Sprintf("%d x %d", e.doc.Width, e.doc.Height)},
		{label: e.word("editor.panel.name"), value: text(f.Name), link: link(linkName)},
		{label: e.word("editor.panel.description"), value: text(f.Description), link: link(linkDescription)},
	}
	if f.HasBriefing {
		first := func(s string) string { line, _, _ := strings.Cut(strings.TrimSpace(s), "\n"); return text(line) }
		lines = append(lines, mapLine{label: e.word("editor.panel.briefing"), value: first(f.Briefing), link: linkPage, page: f.BriefingPage})
		for i, o := range f.Objectives {
			lines = append(lines, mapLine{label: fmt.Sprintf(e.word("editor.panel.objective"), i+1), value: first(o.Text), link: linkPage, page: o.Page})
		}
		if f.NewObjective != "" {
			lines = append(lines, mapLine{label: e.word("editor.panel.objectivenew"), value: e.word("editor.panel.objectiveadd"), link: linkPage, page: f.NewObjective})
		}
	} else if f.NoBriefing != "" {
		lines = append(lines, mapLine{label: e.word("editor.panel.briefing"), value: f.NoBriefing})
	}
	if f.Reads != "" {
		lines = append(lines, mapLine{label: e.word("editor.panel.reads"), value: f.Reads})
	}
	players := mapLine{label: e.word("editor.panel.players"), value: fmt.Sprintf(e.word("editor.panel.playersvalue"), f.Players, f.Sides), link: linkPlayers}
	if f.NoSides {
		players.value = fmt.Sprintf(e.word("editor.panel.playersonly"), f.Players)
	}
	players.value = noted(players.value, f.SidesNote)
	lines = append(lines, players)
	if !f.NoMode {
		lines = append(lines, mapLine{label: e.word("editor.panel.mode"), value: noted(e.modeWord(f.Mode), f.ModeNote), link: link(linkMode)})
	}
	if !f.NoStart {
		start := e.startLine(f.Drops, ruled[RuleDropCell])
		start.value = noted(start.value, f.StartNote)
		lines = append(lines, start)
	}
	lines = append(lines, e.victoryLine(f, ruled[RuleVictory]), e.defeatLine(f))
	errs, warnings := CountFindings(findings)
	if len(ruled["message-overlap"]) > 0 {
		lines = append(lines, mapLine{label: e.word("editor.message.parameter"), value: e.word("editor.message.overlap"), link: linkReport, warn: true})
	}
	lines = append(lines,
		mapLine{label: e.word("editor.panel.report"), value: fmt.Sprintf(e.word("editor.panel.reportvalue"), errs, warnings), link: linkReport, warn: errs > 0},
		mapLine{label: e.word("editor.panel.testplay"), value: e.word("editor.panel.testplayvalue"), link: linkTestPlay})
	return lines
}

// noted is a line's value followed by the note that states what a claim
// leaves Unknown; the popup keeps the whole text as the row's tip.
func noted(value, note string) string {
	if note == "" {
		return value
	}
	return value + "\n" + note
}

// startLine is the start point: the drop cell, or the random cell the party
// lands on without one; a drop-cell finding marks it.
func (e *MapEditor) startLine(drops []image.Point, found []InspectionFinding) mapLine {
	l := mapLine{label: e.word("editor.panel.start"), link: linkStart, warn: len(found) > 0}
	switch len(drops) {
	case 0:
		l.value = e.word("editor.panel.start.none")
		return l
	case 1:
		l.value = fmt.Sprintf(e.word("editor.panel.start.cell"), drops[0].X, drops[0].Y)
	default:
		l.value = fmt.Sprintf(e.word("editor.panel.start.cells"), len(drops))
	}
	for _, x := range found {
		if x.HasCell {
			l.value = fmt.Sprintf(e.word("editor.panel.start.bad"), x.Cell.X, x.Cell.Y)
			return l
		}
	}
	if len(found) > 0 {
		l.value += "; " + e.word("editor.panel.start.random")
	}
	return l
}

// victoryLine is the triggers that win the map, or the endless map the
// victory check finds.
func (e *MapEditor) victoryLine(f InspectionMapFacts, found []InspectionFinding) mapLine {
	wins := f.Wins
	l := mapLine{label: e.word("editor.panel.victory"), link: linkGoals, warn: len(found) > 0}
	switch {
	case len(found) == 0 && len(wins) == 0 && f.WinNodes > 0:
		l.value = fmt.Sprintf(e.word("editor.panel.victory.nodes"), f.WinNodes)
	case len(found) > 0 || len(wins) == 0:
		word := "editor.panel.victory.none"
		if f.VictoryNone != "" {
			word = f.VictoryNone
		}
		l.value = e.word(word)
	case len(wins) == 1:
		l.value = fmt.Sprintf(e.word("editor.panel.victory.one"), wins[0])
	default:
		l.value = fmt.Sprintf(e.word("editor.panel.victory.many"), len(wins))
	}
	return l
}

// defeatLine is the rules that lose the map; the hero's fall loses it with or
// without them.
func (e *MapEditor) defeatLine(f InspectionMapFacts) mapLine {
	l := mapLine{label: e.word("editor.panel.defeat"), link: linkGoals}
	if n := len(f.Losses) + f.Protects; n > 0 {
		word := "editor.panel.defeat.some"
		if f.DefeatSome != "" {
			word = f.DefeatSome
		}
		l.value = fmt.Sprintf(e.word(word), n)
	} else {
		word := "editor.panel.defeat.none"
		if f.DefeatNone != "" {
			word = f.DefeatNone
		}
		l.value = e.word(word)
	}
	return l
}

func (e *MapEditor) panelSpec() (popupSpec, []mapLine) {
	s := popupSpec{Title: e.word("editor.panel.title"), TitleHelp: e.word("editor.panel.hint"), At: e.keptCorner(popList), Bounds: e.popupBounds(), Room: e.mapArea(), Fit: true}
	p, ok := e.mapPanel()
	if !ok {
		return s, nil
	}
	lines := e.panelLines(p.MapFacts(), e.panelFindings())
	for _, l := range lines {
		kind := popupText
		if l.link != linkNone {
			kind = popupLink
		}
		ink := editorLight
		if l.warn {
			ink = editorWarning
		}
		r := popupRow{Kind: kind, Label: l.label, Value: l.value, Ink: ink}
		if strings.ContainsAny(r.Value, "\r\n") {
			r.Value, r.Tip = collapseGaps(r.Value), r.Value
		}
		s.Rows = append(s.Rows, r)
	}
	s.Width = naturalWidth(&s, e.font, e.bodyFont(), 0)
	return s, lines
}

// PanelOpen reports whether the Map panel is what the list popup shows.
func (e *MapEditor) PanelOpen() bool { return e.listKind() == "panel" }

// PanelLines are the shown panel's labels and values.
func (e *MapEditor) PanelLines() []string {
	if !e.PanelOpen() {
		return nil
	}
	s, _ := e.listSpec()
	var out []string
	for _, r := range s.Rows {
		out = append(out, collapseGaps(r.Label+" "+r.Value))
	}
	return out
}

// controlPanelRowRect is the rectangle of visible map row n.
func (e *MapEditor) controlPanelRowRect(n int) (image.Rectangle, bool) {
	if !e.PanelOpen() {
		return image.Rectangle{}, false
	}
	s, _ := e.listSpec()
	for _, r := range layoutPopup(s, e.font, e.bodyFont()).Rows {
		if r.Index == n {
			return r.Rect, true
		}
	}
	return image.Rectangle{}, false
}

// panelPress is a press on the panel.
func (e *MapEditor) panelPress(p image.Point) {
	s, _ := e.listSpec()
	switch part, n := layoutPopup(s, e.font, e.bodyFont()).hit(p); part {
	case popupClose:
		e.cancelPopup(popList)
	case popupRowLine, popupRowControl:
		if links := e.listKeep.links; n < len(links) {
			e.panelFollowLine(links[n])
		}
	}
}

// panelFollowLine opens the place a panel line names: its page, or its link.
func (e *MapEditor) panelFollowLine(l mapLine) {
	if l.link == linkPage {
		e.openPage(l.page)
		return
	}
	e.panelFollow(l.link)
}

// panelFollow opens the place a panel link names.
func (e *MapEditor) panelFollow(link panelLink) {
	switch link {
	case linkName:
		e.openMetadata("name")
	case linkDescription:
		e.openMetadata("description")
	case linkMode:
		e.openMetadata(ModeFieldKey)
	case linkPlayers:
		e.showRecords(editorPlayersFilter)
	case linkStart:
		e.scriptKey("drop")
		if e.pick == pickDrop {
			e.listRestore = nil
		}
	case linkGoals:
		if len(e.report.goals) == 0 {
			e.scriptKey("goals")
		}
	case linkReport:
		if !e.checkShown() {
			e.reportKey()
		}
	case linkTestPlay:
		_ = e.keyTestPlay("")
	}
}

// ModeFieldKey is the key of the map metadata field that holds the mode.
const ModeFieldKey = "70"

// openMetadata opens the map metadata prompt on the field key.
func (e *MapEditor) openMetadata(key string) {
	host, ok := e.workspace()
	if !ok {
		return
	}
	fields := host.WorkspaceFields("metadata")
	for n, f := range fields {
		if f.Key == key {
			e.leave(leaveDrag | leavePick)
			e.openWorkspacePrompt(host, "metadata", fields, n)
			return
		}
	}
}

// noticeStep is what the notice continues to.
type noticeStep uint8

const (
	noticeNone noticeStep = iota
	noticeTestPlay
	noticeModSave
)

// The notice's buttons, in order.
const (
	noticeGo = iota
	noticeStay
)

// panelWarnings are the panel's lines the checks find wanting, as the notice
// lists them; none while the report holds an error, which refuses the step on
// its own.
func (e *MapEditor) panelWarnings() []mapLine {
	p, ok := e.mapPanel()
	if !ok {
		return nil
	}
	findings := e.panelFindings()
	if errs, _ := CountFindings(findings); errs > 0 {
		return nil
	}
	var out []mapLine
	for _, l := range e.panelLines(p.MapFacts(), findings) {
		if l.warn && (l.link == linkStart || l.link == linkGoals) {
			out = append(out, l)
		}
	}
	return out
}

// noticeNeeded reports whether the panel's warnings call for the notice
// before step. Test play starts at once when the endless-map line is the only
// warning, since a map nothing wins plays; the notice still lists that line
// beside any other warning, and a save into the mod asks for every warning.
func (e *MapEditor) noticeNeeded(step noticeStep) bool {
	for _, l := range e.panelWarnings() {
		if step != noticeTestPlay || l.link != linkGoals {
			return true
		}
	}
	return false
}

// askNotice opens the notice before step when the panel's checks find the
// map wanting, and reports whether it did.
func (e *MapEditor) askNotice(step noticeStep) bool {
	if !e.noticeNeeded(step) {
		return false
	}
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptNotice, notice: step})
	return true
}

// controlPromptButtonRect is the window rectangle of button n of the open prompt or
// question.
func (e *MapEditor) controlPromptButtonRect(n int) (image.Rectangle, bool) {
	s, ok := e.promptSpec()
	if !ok {
		return image.Rectangle{}, false
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	if n < 0 || n >= len(l.Buttons) {
		return image.Rectangle{}, false
	}
	return l.Buttons[n], true
}

// PromptRect is the window rectangle of the open prompt or question.
func (e *MapEditor) PromptRect() (image.Rectangle, bool) {
	s, ok := e.promptSpec()
	if !ok {
		return image.Rectangle{}, false
	}
	return layoutPopup(s, e.font, e.bodyFont()).Rect, true
}

// PromptNotes are the note lines of the open prompt or question.
func (e *MapEditor) PromptNotes() []string {
	s, ok := e.promptSpec()
	if !ok {
		return nil
	}
	return s.Notes
}

// PromptTitle is the title of the open prompt or question.
func (e *MapEditor) PromptTitle() string {
	s, _ := e.promptSpec()
	return e.mcpDisplay(s.Title)
}

// NoticeOpen reports whether the notice before test play or a save into the
// mod is open.
func (e *MapEditor) NoticeOpen() bool { return e.prompt.kind == promptNotice }

// noticeContinue leaves the notice and runs the step it held.
func (e *MapEditor) noticeContinue() error {
	step := e.prompt.notice
	e.leave(leavePrompt)
	switch step {
	case noticeTestPlay:
		return e.testPlay()
	case noticeModSave:
		if m, ok := e.modSave(); ok {
			return e.saveIntoMod(m)
		}
	}
	return nil
}

// noticeSpec is the notice as a popup description.
func (e *MapEditor) noticeSpec() popupSpec {
	title, help := e.word("editor.notice.testplay"), e.word("editor.notice.testplay.help")
	if e.prompt.notice == noticeModSave {
		title, help = e.word("editor.notice.modsave"), e.word("editor.notice.modsave.help")
	}
	return e.questionSpec(question{title: title, help: help, notes: e.noticeNotes(),
		buttons: []string{e.word("editor.notice.continue"), e.word("editor.button.cancel")}})
}

// noticeNotes are the notice's lines: each warning the Map panel's checks
// found. What they mean stands behind the title's (?).
func (e *MapEditor) noticeNotes() []string {
	var notes []string
	for _, l := range e.panelWarnings() {
		notes = append(notes, l.label+": "+l.value)
	}
	return notes
}

// noticePress is a press on the notice.
func (e *MapEditor) noticePress(p image.Point) {
	s, _ := e.promptSpec()
	part, n := layoutPopup(s, e.font, e.bodyFont()).hit(p)
	switch {
	case part == popupClose || part == popupButton && n == noticeStay:
		e.cancelPopup()
	case part == popupButton && n == noticeGo:
		_ = e.noticeContinue()
	}
}

// The new-map question's buttons, in order.
const (
	newModeSingle = iota
	newModeMulti
	newModeStay
)

// askNewMode asks whether the new map of source is single-player or
// multiplayer before it opens.
func (e *MapEditor) askNewMode(source string) {
	e.leave(leaveDrag | leavePick)
	land := max(0, slices.IndexFunc(e.newLands(), func(l EditorLand) bool { return l.Default }))
	e.openPrompt(editorPrompt{kind: promptNewMode, path: strconv.Itoa(NewMapDefaultAltitude), land: land, then: leaveStep{open: true, source: source}})
}

// newModeOpen leaves the question and opens its new map in mode at the typed
// starting height; a height outside 0..126 keeps the question open and says
// why.
func (e *MapEditor) newModeOpen(multi bool) error {
	h, ok := newAltitude(e.prompt.path)
	if !ok {
		e.message = fmt.Sprintf(e.plainWord("editor.newmap.badheight"), strings.TrimSpace(e.prompt.path))
		return nil
	}
	source := newMapAltitudeSource(e.prompt.then.source, h)
	if lands := e.newLands(); len(lands) != 0 && !lands[e.prompt.land].Default {
		source += NewMapLand + strconv.Itoa(int(lands[e.prompt.land].Tile))
	}
	step := leaveStep{open: true}
	if e.prompt.randomAlts {
		// The settings the random heights window keeps; the zero value is
		// the host's defaults.
		step.heights = &Relief{}
		if e.brush.reliefSet {
			*step.heights = e.brush.relief
		}
	}
	e.leave(leavePrompt)
	if multi {
		source += NewMapMultiplayer
	}
	step.source = source
	return e.request(step)
}

// newModeSpec is the new-map question as a popup description: what the
// mode means behind the title's (?), the starting height the keyboard
// types, and the refusal of a height outside 0..126.
func (e *MapEditor) newModeSpec() popupSpec {
	var notes []string
	if e.message != "" {
		notes = append(notes, e.message)
	}
	row := popupRow{Kind: popupEdit, Label: e.word("editor.newmap.height"), Value: e.prompt.path, Focus: true}
	if f := e.bodyFont(); f != nil {
		row.Caret = f.Advance(row.Value)
	}
	rows := []popupRow{row}
	if lands := e.newLands(); len(lands) != 0 {
		alts := e.word("editor.newmap.alts.off")
		if e.prompt.randomAlts {
			alts = e.word("editor.newmap.alts.on")
		}
		rows = append(rows, popupRow{Kind: popupSwitch, Label: e.word("editor.newmap.land"), Value: e.terrainWord(lands[e.prompt.land].Name)},
			popupRow{Kind: popupSwitch, Label: e.word("editor.newmap.alts"), Value: alts})
	}
	return e.questionSpec(question{title: e.word("editor.newmap.title"), help: e.word("editor.newmap.title.help"),
		rows: rows, notes: notes,
		buttons: []string{e.word("editor.mode.single"), e.word("editor.mode.multi"), e.word("editor.button.cancel")}})
}

// newModePress is a press on the new-map question.
func (e *MapEditor) newModePress(p image.Point) {
	s, _ := e.promptSpec()
	part, n := layoutPopup(s, e.font, e.bodyFont()).hit(p)
	switch {
	case part == popupClose || part == popupButton && n == newModeStay:
		e.cancelPopup()
	case part == popupRowControl && n == 1:
		e.prompt.land = (e.prompt.land + 1) % len(e.newLands())
	case part == popupRowControl && n == 2:
		e.prompt.randomAlts = !e.prompt.randomAlts
	case part == popupButton && (n == newModeSingle || n == newModeMulti):
		_ = e.newModeOpen(n == newModeMulti)
	}
}
