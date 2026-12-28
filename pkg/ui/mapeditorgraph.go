package ui

import (
	"fmt"
	"image"
	"image/color"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"againrom/pkg/words"
)

// GraphNodeKind is what a node of the campaign graph stands for.
type GraphNodeKind uint8

const (
	// GraphStart is the hero generator a new campaign begins at.
	GraphStart GraphNodeKind = iota
	// GraphMission is a mission; Number is its number.
	GraphMission
	// GraphTown is the town of a chapter; Number is the chapter's mission.
	// It is drawn as the caption of the area that holds its Region.
	GraphTown
	// GraphHandout is a building's offer of a mission; Place is the
	// building and Number the tavern's visitor.
	GraphHandout
	// GraphFilm is a film the game plays; Number is the mission whose win
	// plays it, zero for the start, and Title names its files.
	GraphFilm
)

// GraphPlace is the building of a hand-out.
type GraphPlace uint8

const (
	GraphInn GraphPlace = iota
	GraphShop
	GraphSchool
)

// CampaignGraphNode is one node of the campaign graph. Column and Row place
// it on the graph's grid. The marks say what the open mod changes: MapMark
// a replaced map, FlowMark an overridden successor, AddedMark a mission the
// mod adds, PartyMark a guest party. Source is the install map a mission
// node opens. ModMission is the row of a mod map. ModHeroes names
// the starting heroes admitted by a partial replacement.
type CampaignGraphNode struct {
	Kind   GraphNodeKind
	Place  GraphPlace
	Number int
	Title  string
	// Name is the name of a town, or of a tavern's visitor, when the
	// game gives one; the box shows it where it has no name to show.
	Name        string
	MissionKey  string
	GuestAfter  int
	ReachedBy   HeroAudience // union of incoming routes before shared labels are hidden
	Column, Row int
	// Dropped marks a film that stands a third of its own height below its
	// row, so it reads as after the node of its row.
	Dropped   bool
	MapMark   bool
	FlowMark  bool
	AddedMark bool
	PartyMark bool
	// Empty marks a hand-out with nothing to give; Side a mission that is
	// not one of the campaign's main missions.
	Destination bool
	Empty       bool
	Side        bool
	Source      string
	ModMission  int
	ModHeroes   HeroAudience
	// Payment is the gold a hand-out's mission of the mod pays, beside its
	// Title; zero shows no reward.
	Payment int
	// Pick, when set, is what the host selects a town or a hand-out by
	// while missions are edited; Selected marks the one it holds selected.
	Pick     string
	Selected bool
	// Region is a town's hand-out nodes, in order, then the missions they
	// give: its area holds them.
	Region []int
}

// CampaignGraphEdge is an arrow from node From to node To, by their indices.
// Marked says the open mod set it. Heroes, when not zero, is the starting
// heroes the arrow holds for; zero is every hero that reaches From.
type CampaignGraphEdge struct {
	From, To int
	Marked   bool
	Heroes   HeroAudience
}

// CampaignGraphPage is the campaign as a graph. Mod says a mod is open and
// the graph holds its changes; Refused that the game refuses the open mod's
// missions, and Unbuilt that the mod's campaign was not built for another
// reason, so the graph is the install's; Unread that this install's campaign
// is not one the graph reads, so it has no nodes.
type CampaignGraphPage struct {
	Nodes   []CampaignGraphNode
	Edges   []CampaignGraphEdge
	Routes  []CampaignGraphEdge // Includes links the enclosing town region shows without a line.
	Mod     bool
	Refused bool
	Unbuilt bool
	Unread  bool
}

// ModCampaignGraph is the optional host seam of W's campaign graph page.
type ModCampaignGraph interface {
	CampaignGraph() CampaignGraphPage
}

const (
	// graphPad is the sheet's margin, graphGapX and graphGapY the room
	// between two columns and two rows of boxes.
	graphPad  = 14
	graphGapX = 34
	graphGapY = 28
	// graphNarrow and graphWide bound a column's width.
	graphNarrow = 56
	graphWide   = 230
	// graphLane is the room one upright lane takes right of the columns.
	graphLane = 10
	// graphRunBase is how far over its row the lowest run of lines runs,
	// graphRunStep the room between two runs over one row, and graphRuns
	// how many levels a row's runs take before they begin again.
	graphRunBase = 4
	graphRunStep = 5
	graphRuns    = 4
	// graphRegionPadX and graphRegionPadY are the room a town's area leaves
	// round the boxes and the runs it holds.
	graphRegionPadX = 6
	graphRegionPadY = 4
)

// The inks of the four mod marks, on a node and in the legend.
var (
	graphMapInk   = editorCondition
	graphFlowInk  = editorWarning
	graphAddedInk = editorLight
	graphPartyInk = editorGold
)

// graphKind is a kind of node the graph tells apart by colour.
type graphKind uint8

const (
	graphKindStart graphKind = iota
	graphKindMain
	graphKindSide
	graphKindTown
	graphKindTalk
	graphKindHandout
	graphKindFilm
)

// graphKinds is the one table of a kind's colour and its legend's word-book
// key, in the legend's order. The node painter and the legend read it.
var graphKinds = [...]struct {
	key string
	ink color.RGBA
}{
	graphKindStart:   {"start", editorLight},
	graphKindMain:    {"main", graphMainInk},
	graphKindSide:    {"side", graphSideInk},
	graphKindTown:    {"town", editorGold},
	graphKindTalk:    {"talk", graphTalkInk},
	graphKindHandout: {"handout", graphHandoutInk},
	graphKindFilm:    {"film", graphFilmInk},
}

// GraphInk is the colour of node n's kind, from the one table.
func GraphInk(n CampaignGraphNode) color.RGBA { return graphKinds[graphKindOf(n)].ink }

// graphKindOf is the colour kind of node n.
func graphKindOf(n CampaignGraphNode) graphKind {
	switch {
	case n.Kind == GraphMission && n.Side:
		return graphKindSide
	case n.Kind == GraphMission:
		return graphKindMain
	case n.Kind == GraphTown:
		return graphKindTown
	case n.Kind == GraphHandout && n.Place == GraphInn:
		return graphKindTalk
	case n.Kind == GraphHandout:
		return graphKindHandout
	case n.Kind == GraphFilm:
		return graphKindFilm
	}
	return graphKindStart
}

// graphLegend is the legend of the kinds page shows, in the table's order:
// each kind's name after a swatch of its colour, then the marks a mod puts
// on nodes, each with what it says.
func (e *MapEditor) graphLegend(page CampaignGraphPage) (kinds, marks []canvasMark) {
	shown := map[graphKind]bool{}
	for _, n := range page.Nodes {
		shown[graphKindOf(n)] = true
	}
	for k, kind := range graphKinds {
		if shown[graphKind(k)] {
			kinds = append(kinds, canvasMark{Text: e.word("editor.graph.kind." + kind.key), Ink: kind.ink})
		}
	}
	if page.Mod {
		for _, m := range e.graphMarks(CampaignGraphNode{MapMark: true, FlowMark: true, AddedMark: true, PartyMark: true}) {
			marks = append(marks, canvasMark{Text: m.Text + ": " + e.word("editor.graph.legend."+m.key), Ink: m.Ink})
		}
	}
	return kinds, marks
}

// graphLegendRows is the legend as rows of the page's side column: a
// heading, then each group under its own sub-heading, one item a line.
func (e *MapEditor) graphLegendRows(page CampaignGraphPage) []popupRow {
	kinds, marks := e.graphLegend(page)
	if len(kinds)+len(marks) == 0 {
		return nil
	}
	out := []popupRow{{Kind: popupHeading, Label: e.word("editor.graph.legend")}}
	for _, group := range []struct {
		head  string
		items []canvasMark
	}{{"editor.graph.legend.kinds", kinds}, {"editor.graph.legend.marks", marks}} {
		if len(group.items) == 0 {
			continue
		}
		out = append(out, popupRow{Kind: popupText, Label: e.word(group.head), Ink: editorGold})
		for _, m := range group.items {
			out = append(out, popupRow{Kind: popupText, Label: m.Text, Swatch: &popupSwatch{color: m.Ink}})
		}
	}
	return out
}

// graphEditing reports the graph page open on a mod it can edit: a click
// on a box selects it and shows its fields.
func (e *MapEditor) graphEditing() bool {
	if e.windowRules().scope == nil || !e.pageRules().graph {
		return false
	}
	page, _ := e.modGraph()
	return graphEditable(page)
}

// graphEditable reports a page of an open mod the game reads and builds.
func graphEditable(page CampaignGraphPage) bool {
	return page.Mod && !page.Unread && !page.Refused && !page.Unbuilt
}

// modGraph is the campaign graph the host draws, and whether W has the page.
func (e *MapEditor) modGraph() (CampaignGraphPage, bool) {
	host, ok := Seam[ModCampaignGraph](e.modEdits())
	if !ok {
		return CampaignGraphPage{}, false
	}
	p := host.CampaignGraph()
	return p, len(p.Nodes) > 0 || p.Unread
}

// graphCaptionKey is the key of the page's own button, the new map's: it
// stands on a row of its own under the help line.
const graphCaptionKey = "graph.caption"

// graphLegendState is the player's choice for the legend of an editable
// page: none yet, shown or hidden. Without a choice the legend is shown while
// no box is selected and hidden under a selected box's fields.
type graphLegendState uint8

const (
	graphLegendAuto graphLegendState = iota
	graphLegendOpen
	graphLegendShut
)

// graphLegendShown reports the legend shown beside the graph.
func (e *MapEditor) graphLegendShown(page CampaignGraphPage) bool {
	if !graphEditable(page) {
		return true
	}
	switch e.graphLegendChoice {
	case graphLegendOpen:
		return true
	case graphLegendShut:
		return false
	}
	return e.graphMission == 0 && !e.graphPicked && !e.graphAdd
}

// graphAside is the width of the graph page's right column: the help line,
// the selected box's fields and the legend. The graph takes the rest.
const graphAside = 420

// modGraphRows lays W's graph page: the graph as the popup's canvas in the
// first column, and in the second the page's help line, the fields of the
// selected box and the legend.
func (e *MapEditor) modGraphRows(s *popupSpec, links *[]int, page CampaignGraphPage) {
	o := &e.obj
	o.rowBlock, o.usesShown, o.viewOffer, o.cell, o.usesFold = nil, false, false, -1, 0
	o.first, o.rowField = len(s.Rows), map[int]int{}
	s.Columns = 1
	if len(page.Nodes) > 0 {
		// The rows stand in the second column, beside the graph.
		s.Columns = 2
	}
	// A label too long for the narrow column stands over its field.
	s.Fit = true
	text := func(words string) {
		for _, part := range e.modLines(words, graphAside-3*popupPad-widgetSpriteSize-2-2*popupTextInset) {
			s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Label: part}), append(*links, 0)
		}
	}
	switch {
	case page.Unread:
		text(e.word("editor.graph.unread"))
		return
	case page.Refused:
		text(e.word("editor.graph.refused"))
	case page.Unbuilt:
		text(e.word("editor.graph.unbuilt"))
	case page.Mod:
		text(e.word("editor.graph.mod"))
	default:
		text(e.word("editor.graph.install"))
	}
	if graphEditable(page) {
		s.Rows, *links = append(s.Rows, popupRow{Kind: popupText}), append(*links, 0)
		e.modRowButtons(&s.Rows[len(s.Rows)-1], len(s.Rows)-1, graphCaptionKey)
		switch {
		case e.graphMission > 0 && !e.graphPicked && !e.graphAdd:
			text(fmt.Sprintf(e.plainWord("editor.graph.mission"), e.graphMission))
		case !e.graphPicked && !e.graphAdd:
			text(e.word("editor.graph.nothing"))
		}
		if e.graphLink {
			text(e.word("editor.graph.target"))
		}
		e.objectFieldRows(s, links)
	}
	if e.graphLegendShown(page) {
		for _, row := range e.graphLegendRows(page) {
			s.Rows, *links = append(s.Rows, row), append(*links, 0)
		}
	}
	// The graph grows down to the status strip and scrolls the rest.
	s.Room = e.popupRoom()
	s.Canvas = e.graphCanvas(page)
	if graphEditable(page) && !e.graphLink {
		s.Drops = []popupDrop{{From: popupCanvasBox, To: popupCanvasBox, Word: "place"}, {From: popupCanvasBox, To: popupCanvasLine, Word: "place"}}
	}
}

// graphMark is a mod mark of a node: its word, its ink and its word-book key.
type graphMark struct {
	canvasMark
	key string
}

// graphMarks is the mod marks node n carries, in the legend's order.
func (e *MapEditor) graphMarks(n CampaignGraphNode) []graphMark {
	var out []graphMark
	add := func(on bool, key string, ink color.RGBA) {
		if on {
			out = append(out, graphMark{canvasMark{Text: e.word("editor.graph.mark." + key), Ink: ink}, key})
		}
	}
	add(n.MapMark, "map", graphMapInk)
	add(n.FlowMark, "flow", graphFlowInk)
	add(n.AddedMark, "added", graphAddedInk)
	add(n.PartyMark, "party", graphPartyInk)
	return out
}

// graphHeroes is the words of the starting heroes h.
func (e *MapEditor) graphHeroes(h HeroAudience) string { return HeroNames(h, e.word) }

const (
	graphOpen        = "graph.open"
	graphOpenInstall = "graph.open.install"
)

func (e *MapEditor) graphMapButtons(n CampaignGraphNode) []InspectionField {
	if n.ModMission == 0 || n.Source == "" {
		return []InspectionField{{Key: graphOpen, Label: e.plainWord("editor.graph.open"), Action: true}}
	}
	return []InspectionField{
		{Key: graphOpen, Label: fmt.Sprintf(e.plainWord("editor.graph.open.mod"), e.graphHeroes(n.ModHeroes)), Action: true},
		{Key: graphOpenInstall, Label: fmt.Sprintf(e.plainWord("editor.graph.open.install"), e.graphHeroes(EveryHero&^n.ModHeroes)), Action: true},
	}
}

// graphLinks are the choices of whose arrow out of mission n is taken away:
// every hero's, then each hero's own arrow by the mission it leads to. A
// mission with one arrow, and an arrow to a guest mission, give none.
func (e *MapEditor) graphLinks(page CampaignGraphPage, n int) []InspectionChoice {
	out := []InspectionChoice{{Value: int64(EveryHero), Label: e.graphHeroes(EveryHero)}}
	for _, r := range page.Routes {
		from, to := page.Nodes[r.From], page.Nodes[r.To]
		if from.Kind == GraphMission && from.Number == n && to.Kind == GraphMission && to.GuestAfter != n && r.Heroes != 0 {
			out = append(out, InspectionChoice{Value: int64(r.Heroes), Label: e.graphHeroes(r.Heroes) + ": " + fmt.Sprintf(e.plainWord("editor.graph.mission"), to.Number)})
		}
	}
	if len(out) < 3 {
		return nil
	}
	return out
}

// askLinkHeroes asks for whom the selected mission's link to value holds,
// one of choices, or of every choice of heroes where there are none.
func (e *MapEditor) askLinkHeroes(value string, choices []InspectionChoice) {
	f := LinkHeroesField(e.plainWord)
	if choices != nil {
		f.Choices = choices
	}
	e.openPrompt(editorPrompt{kind: promptModChoice, path: strconv.FormatInt(f.Value, 10), pick: &modPick{field: f, key: "AutoGetMission", value: value}})
}

// graphBox is node n's box without its place: its text, marks and tip. A
// mission with a map to open takes a press; every other node is a frame.
func (e *MapEditor) graphBox(n CampaignGraphNode) canvasBox {
	number := func(format string) string { return fmt.Sprintf(format, n.Number) }
	ink := GraphInk(n)
	b := canvasBox{Inert: true, Fill: editorPanel, Edge: ink, Band: ink}
	switch n.Kind {
	case GraphStart:
		b.Lines, b.Tip = []string{e.word("editor.graph.start")}, e.word("editor.graph.start.tip")
	case GraphTown:
		b.Bare, b.Band = true, graphNoBand
		b.Lines, b.Tip = []string{number(e.plainWord("editor.graph.town"))}, number(e.plainWord("editor.graph.town.tip"))
		if n.Name != "" && !n.Destination {
			b.Lines[0] = fmt.Sprintf(e.plainWord("editor.graph.town.named"), n.Name, n.Number)
		}
		if n.Destination {
			b.Tip = number(e.plainWord("editor.graph.destination.tip"))
		}
	case GraphFilm:
		files := n.Title
		when := e.word("editor.graph.film.line.start")
		b.Lines, b.Tip = []string{e.word("editor.graph.kind.film"), when}, e.word("editor.graph.film.start")
		if n.Number > 0 {
			b.Tip = number(e.plainWord("editor.graph.film.won"))
			b.Lines[1] = number(e.plainWord("editor.graph.film.line.won"))
		}
		b.Tip += ": " + files
	case GraphHandout:
		b.Tip = e.word("editor.graph.handout.tip")
		switch {
		case n.Place == GraphShop:
			b.Lines = []string{e.word("editor.graph.shop")}
		case n.Place == GraphSchool:
			b.Lines = []string{e.word("editor.graph.school")}
		case n.Empty:
			b.Lines, b.Tip = []string{number(e.plainWord("editor.graph.inn.none"))}, e.word("editor.graph.handout.none")
			if n.Name != "" {
				b.Lines[0] = fmt.Sprintf(e.plainWord("editor.graph.inn.none.named"), n.Name)
			}
		default:
			b.Lines = []string{number(e.plainWord("editor.graph.inn"))}
			if n.Name != "" {
				b.Lines[0] = fmt.Sprintf(e.plainWord("editor.graph.inn.named"), n.Name)
			}
		}
		quest := n.Title
		if n.Payment > 0 {
			reward := PaymentLine(Words{WorldPayment: e.plainWord("editor.graph.reward")}, n.Payment)
			quest = strings.TrimPrefix(quest+", "+reward, ", ")
		}
		if quest != "" && !n.Empty {
			b.Lines = append(b.Lines, quest)
			b.Tip += " " + quest
		}
	case GraphMission:
		title := n.Title
		b.Lines = []string{number(e.plainWord("editor.graph.mission")), title}
		for _, m := range e.graphMarks(n) {
			b.Marks = append(b.Marks, m.canvasMark)
		}
		b.Tip = b.Lines[0]
		if title != "" {
			b.Tip += ": " + title
		}
		if b.Inert = n.Source == "" && n.ModMission == 0; b.Inert {
			b.Tip += ". " + e.word("editor.graph.nomap")
			b.Fill = editorInk
		}
	}
	return b
}

// graphKeep is the canvas built of one graph page and the editor state the
// canvas reads, kept while neither changes.
type graphKeep struct {
	page   CampaignGraphPage
	key    graphKey
	canvas *popupCanvas
}

// wrapKey is one text and the width it is broken to.
type wrapKey struct {
	words string
	width int
}

// wrapKept is the texts of the mod window broken to a width in one font.
type wrapKept struct {
	font  *editorFace
	lines map[wrapKey][]string
}

// modLines is words broken to width in the body font. The mod window asks
// for the same notes and captions on every pointer move and frame, so each
// is broken once per font; the lines are shared and are not written to.
func (e *MapEditor) modLines(words string, width int) []string {
	font, k := e.bodyFont(), &e.wrapKept
	if k.lines == nil || k.font != font || len(k.lines) > 512 {
		*k = wrapKept{font: font, lines: map[wrapKey][]string{}}
	}
	at := wrapKey{words, width}
	if lines, ok := k.lines[at]; ok {
		return lines
	}
	lines := flushLines(editorTextLines(font, words, width))
	k.lines[at] = lines
	return lines
}

// graphKey is what graphCanvas reads of the editor besides the page: the
// fonts that measure it, the word book that names it and the selection that
// marks it. The sheet's scroll point is not one: it is set on each read.
type graphKey struct {
	font, body *editorFace
	book       words.Book
	hasBook    bool
	picked     bool
	mission    int
}

// GraphBuilds is the number of graph canvases the editor has built: the
// tests count it to see that a pan or a frame builds none.
func (e *MapEditor) GraphBuilds() int { return e.graphBuilds }

// graphCanvas is the canvas of page, built again only when the page or the
// editor state it reads changed; a pan reads the kept sheet at its new point.
func (e *MapEditor) graphCanvas(page CampaignGraphPage) *popupCanvas {
	if len(page.Nodes) == 0 {
		return nil
	}
	key := graphKey{font: e.font, body: e.bodyFont(), book: e.book, hasBook: e.hasBook, picked: e.graphPicked, mission: e.graphMission}
	k := &e.graphKept
	if k.canvas == nil || k.key != key || !reflect.DeepEqual(k.page, page) {
		e.graphBuilds++
		*k = graphKeep{page: page, key: key, canvas: e.buildGraphCanvas(page)}
	}
	return k.canvas.scrolledTo(e.graphAt)
}

// buildGraphCanvas is the campaign graph of page as a canvas: one box a node, at
// its column and row, each column as wide as its longest text; one line an
// edge. A town is an area round its region's hand-outs and missions and the
// lines between them, its box the area's caption in the top-left corner; a
// line into or out of it leaves or ends at the area's frame. A line runs
// straight to the node on its right or under it, and otherwise along a lane
// in the gap right of its node's column, over its target's row and into the
// target's top.
// Lines to one target from one gap share a lane. A line that holds for some
// heroes only takes a lane, leaves its node at a level of its own and
// carries the heroes' words there, in the gap left of the lanes.
func (e *MapEditor) buildGraphCanvas(page CampaignGraphPage) *popupCanvas {
	body := e.bodyFont()
	advance := func(s string) int {
		if body == nil {
			return 7 * len(s)
		}
		return body.Advance(s)
	}
	line := fontHeight(body, 15)
	tall, low := 2*line+2*canvasBoxPad, line+2*canvasBoxPad
	// home is the town whose area holds each node, -1 for none. A row gap
	// holds the caption of the area under it, the area's top, the run into
	// the town and the area above.
	home := make([]int, len(page.Nodes))
	for i := range home {
		home[i] = -1
	}
	for i, n := range page.Nodes {
		if n.Kind != GraphTown {
			continue
		}
		home[i] = i
		for _, h := range n.Region {
			if h >= 0 && h < len(page.Nodes) {
				home[h] = i
			}
		}
	}
	caption := line + 2*canvasBoxPad
	pitch := tall + max(graphGapY, 2*graphRunBase+2*graphRegionPadY+graphRunStep) + caption
	c := &popupCanvas{At: e.graphAt, Boxes: make([]canvasBox, len(page.Nodes))}
	cols, rows := 0, 0
	for _, n := range page.Nodes {
		cols, rows = max(cols, n.Column+1), max(rows, n.Row+1)
	}
	widths, marks := make([]int, cols), make([]int, len(page.Nodes))
	taken := map[image.Point]bool{}
	for i, n := range page.Nodes {
		b := e.graphBox(n)
		b.Fixed = n.Kind != GraphMission || !n.AddedMark
		if graphEditable(page) && (n.Kind == GraphMission || n.Pick != "") {
			b.Inert = false
			if n.Kind == GraphMission && n.Number == e.graphMission && !e.graphPicked || n.Kind != GraphMission && e.graphPicked && n.Selected {
				b.Edge, b.Chosen = editorWarning, true
			}
		}
		for _, m := range b.Marks {
			marks[i] += advance(" ") + advance(m.Text)
		}
		w := 0
		for k, s := range b.Lines {
			if k == 0 {
				w = max(w, advance(s)+marks[i])
			} else {
				w = max(w, advance(s))
			}
		}
		if n.Kind != GraphTown {
			widths[n.Column] = max(widths[n.Column], min(graphWide, w+2*canvasBoxPad+2))
		}
		h := low
		if len(b.Lines) > 1 {
			h = tall
		}
		y := graphPad + n.Row*pitch + (tall-h)/2
		if n.Dropped {
			y += h / 3
		}
		b.Area = image.Rect(0, y, 0, y+h)
		c.Boxes[i] = b
		taken[image.Pt(n.Column, n.Row)] = true
	}
	for k := range widths {
		widths[k] = max(widths[k], graphNarrow)
	}
	// inside says line k joins two nodes of one area; outward that it
	// leaves a town's area; leave is the node line k leaves as it leaves
	// it: a town from its area's last column.
	inside := func(k int) bool {
		ed := page.Edges[k]
		return ed.From >= 0 && ed.From < len(page.Nodes) && ed.To >= 0 && ed.To < len(page.Nodes) &&
			home[ed.From] >= 0 && home[ed.From] == home[ed.To]
	}
	outward := func(k int) bool { return page.Nodes[page.Edges[k].From].Kind == GraphTown && !inside(k) }
	leave := func(k int) CampaignGraphNode {
		n := page.Nodes[page.Edges[k].From]
		for _, h := range n.Region {
			if h >= 0 && h < len(page.Nodes) && outward(k) {
				n.Column = max(n.Column, page.Nodes[h].Column)
			}
		}
		return n
	}
	// said is each line's heroes' words, told the lines of each node that
	// carry any, and gutter the room the longest takes in each gap.
	said, told, gutter := make([]string, len(page.Edges)), map[int]int{}, make([]int, cols)
	for k, ed := range page.Edges {
		if ed.Heroes != 0 && ed.From >= 0 && ed.From < len(page.Nodes) {
			said[k] = e.graphHeroes(ed.Heroes)
			told[ed.From]++
			at := leave(k).Column
			gutter[at] = max(gutter[at], advance(said[k])+2*canvasBoxPad)
		}
	}
	mid := func(row int) int { return graphPad + row*pitch + tall/2 }
	// rank is the place of a node among the nodes of its row that lane
	// lines come down to, left to right; above is the level of a line's
	// run over node i, in the gap over its row. A node further right takes
	// a higher run, so the run over it passes above the lines coming down
	// to the nodes before it.
	rank := make([]int, len(page.Nodes))
	above := func(i int) int {
		return graphPad + page.Nodes[i].Row*pitch - graphRunBase - graphRunStep*rank[i]
	}
	clear := func(from, to CampaignGraphNode) bool {
		for k := from.Column + 1; k < to.Column; k++ {
			if taken[image.Pt(k, from.Row)] {
				return false
			}
		}
		return true
	}
	// The routes: straight, down, or a lane of the gap right of the line's
	// node, whose span the lane's lines reach.
	const (
		routeNone = iota
		routeStraight
		routeDown
		routeLane
	)
	route, leaves, nth := make([]int, len(page.Edges)), make([]int, len(page.Edges)), map[int]int{}
	type laneKey struct{ gap, to int }
	spans := map[laneKey][2]int{}
	for k, ed := range page.Edges {
		if ed.From < 0 || ed.From >= len(page.Nodes) || ed.To < 0 || ed.To >= len(page.Nodes) {
			continue
		}
		from, to := leave(k), page.Nodes[ed.To]
		plain := said[k] == ""
		leaves[k] = mid(from.Row)
		if n := told[ed.From]; !plain && n > 1 {
			// The labelled lines of one node leave its side a text line
			// apart, or closer where its side is too short for that.
			step := min(line, (c.Boxes[ed.From].Area.Dy()-2)/(n-1))
			leaves[k] += (2*nth[ed.From] - n + 1) * step / 2
			nth[ed.From]++
		}
		if outward(k) {
			// A town's line out of its area leaves it above the first
			// hand-out's.
			leaves[k] = c.Boxes[ed.From].Area.Min.Y - graphRegionPadY/2
		}
		switch {
		case plain && !outward(k) && from.Row == to.Row && to.Column > from.Column && clear(from, to):
			route[k] = routeStraight
		case plain && from.Column == to.Column && to.Row == from.Row+1:
			route[k] = routeDown
		default:
			route[k] = routeLane
		}
	}
	// A run passes over the columns between its lane and its node; the run
	// over a node that stands under that stretch comes down from lower.
	landed := map[int]bool{}
	for k, ed := range page.Edges {
		if route[k] == routeLane {
			landed[ed.To] = true
		}
	}
	under := map[int][]int{}
	for k, ed := range page.Edges {
		if route[k] != routeLane {
			continue
		}
		from, to := leave(k), page.Nodes[ed.To]
		for j, n := range page.Nodes {
			if j == ed.To || n.Row != to.Row || !landed[j] {
				continue
			}
			if from.Column < to.Column && n.Column > from.Column && n.Column < to.Column ||
				from.Column >= to.Column && n.Column > to.Column && n.Column <= from.Column {
				under[ed.To] = append(under[ed.To], j)
			}
		}
	}
	var climb func(i int, seen map[int]bool) int
	climb = func(i int, seen map[int]bool) int {
		if seen[i] {
			return -1
		}
		seen[i] = true
		best := -1
		for _, j := range under[i] {
			best = max(best, climb(j, seen))
		}
		delete(seen, i)
		return best + 1
	}
	for i := range under {
		rank[i] = min(climb(i, map[int]bool{}), graphRuns-1)
	}
	// top is the top of each town's area, over its boxes and the runs into
	// them; run is the level of line k's run: a line from outside into a
	// town runs over its area's top.
	top := map[int]int{}
	for i, t := range home {
		if t >= 0 {
			if y, ok := top[t]; !ok || c.Boxes[i].Area.Min.Y < y {
				top[t] = c.Boxes[i].Area.Min.Y
			}
		}
	}
	for t := range top {
		top[t] -= caption
	}
	for k, ed := range page.Edges {
		if route[k] != routeLane {
			continue
		}
		if t := home[ed.To]; t >= 0 && (ed.To != t || inside(k)) {
			top[t] = min(top[t], above(ed.To))
		}
	}
	for t := range top {
		top[t] -= graphRegionPadY
	}
	run := func(k int) int {
		if to := page.Edges[k].To; home[to] == to && !inside(k) {
			return top[to] - graphRunBase
		}
		return above(page.Edges[k].To)
	}
	for k, ed := range page.Edges {
		if route[k] != routeLane {
			continue
		}
		key := laneKey{leave(k).Column, ed.To}
		span, ok := spans[key]
		if !ok {
			span = [2]int{run(k), run(k)}
		}
		spans[key] = [2]int{min(span[0], leaves[k]), max(span[1], leaves[k])}
	}
	// The targets of one gap take its lanes in the order their spans begin,
	// each the first lane no earlier span reaches.
	keys := make([]laneKey, 0, len(spans))
	for key := range spans {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := spans[keys[i]], spans[keys[j]]
		if keys[i].gap != keys[j].gap {
			return keys[i].gap < keys[j].gap
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		return keys[i].to < keys[j].to
	})
	ends, lane := make([][]int, cols), map[laneKey]int{}
	for _, key := range keys {
		at := slices.IndexFunc(ends[key.gap], func(end int) bool { return end+2 < spans[key][0] })
		if at < 0 {
			at, ends[key.gap] = len(ends[key.gap]), append(ends[key.gap], 0)
		}
		ends[key.gap][at], lane[key] = spans[key][1], at
	}
	// A gap holds the trunk, the words of its labelled lines, then its lanes.
	inset, gap := make([]int, cols), make([]int, cols)
	for k := range cols {
		inset[k] = max(graphGapX/2, gutter[k])
		gap[k] = max(graphGapX, inset[k]+(len(ends[k])+1)*graphLane)
	}
	left, x := make([]int, cols), graphPad
	for k := range widths {
		left[k] = x
		x += widths[k] + gap[k]
	}
	for i, n := range page.Nodes {
		b := &c.Boxes[i]
		b.Area.Min.X, b.Area.Max.X = left[n.Column], left[n.Column]+widths[n.Column]
		for k := range b.Lines {
			if n.Kind == GraphTown {
				break
			}
			room := widths[n.Column] - 2*canvasBoxPad
			if k == 0 {
				room -= marks[i]
			}
			b.Lines[k] = editorClip(body, b.Lines[k], room)
		}
	}
	centre := func(i int) int {
		k := page.Nodes[i].Column
		return left[k] + widths[k]/2
	}
	// lay draws line k between frames a and b of its two nodes.
	c.Lines = make([]canvasLine, len(page.Edges))
	lay := func(k int, a, b image.Rectangle) {
		ed := page.Edges[k]
		l := canvasLine{Ink: editorPaper, Arrow: true, Over: ed.Marked, Label: said[k]}
		if ed.Marked {
			l.Ink = graphFlowInk
		}
		if route[k] != routeNone {
			from, to := leave(k), page.Nodes[ed.To]
			switch route[k] {
			case routeStraight:
				l.Points = []image.Point{{a.Max.X, mid(from.Row)}, {b.Min.X - 1, mid(to.Row)}}
			case routeDown:
				l.Points = []image.Point{{centre(ed.From), a.Max.Y}, {centre(ed.To), b.Min.Y - 1}}
			case routeLane:
				key := laneKey{from.Column, ed.To}
				x, y := left[from.Column]+widths[from.Column]+inset[from.Column]+(lane[key]+1)*graphLane, run(k)
				l.Points = []image.Point{{a.Max.X, leaves[k]}, {x, leaves[k]}, {x, y}, {centre(ed.To), y}, {centre(ed.To), b.Min.Y - 1}}
			}
		}
		c.Lines[k] = l
	}
	// The lines within an area join the boxes; the area is round its boxes
	// and those lines, from its top. A line into or out of it leaves or ends
	// at the area's frame, a town's, and any other at its node's box.
	frame := make([]image.Rectangle, len(page.Nodes))
	for i := range page.Nodes {
		frame[i] = c.Boxes[i].Area
	}
	for k, ed := range page.Edges {
		if inside(k) {
			lay(k, c.Boxes[ed.From].Area, c.Boxes[ed.To].Area)
			for _, p := range c.Lines[k].Points {
				t := home[ed.From]
				frame[t] = frame[t].Union(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))})
			}
		}
	}
	for i, n := range page.Nodes {
		if n.Kind != GraphTown {
			continue
		}
		for _, h := range n.Region {
			if h >= 0 && h < len(page.Nodes) {
				frame[i] = frame[i].Union(c.Boxes[h].Area)
			}
		}
		frame[i] = image.Rect(frame[i].Min.X-graphRegionPadX, min(top[i], frame[i].Min.Y-graphRegionPadY), frame[i].Max.X+graphRegionPadX, frame[i].Max.Y+graphRegionPadY)
		// The town's box is the area's caption, in its top-left corner.
		b := &c.Boxes[i]
		wide := 2*canvasBoxPad + 2
		for _, s := range b.Lines {
			wide += advance(s)
		}
		frame[i].Max.X = max(frame[i].Max.X, frame[i].Min.X+wide)
		b.Area = image.Rect(frame[i].Min.X+1, frame[i].Min.Y+1, frame[i].Min.X+wide-1, frame[i].Min.Y+1+caption)
		c.Areas = append(c.Areas, canvasArea{Area: frame[i], Fill: graphRegionFill, Edge: GraphInk(n)})
	}
	for k, ed := range page.Edges {
		if !inside(k) {
			if route[k] == routeNone {
				lay(k, image.Rectangle{}, image.Rectangle{})
				continue
			}
			lay(k, frame[ed.From], frame[ed.To])
		}
	}
	// A lane never runs through a town's frame it does not belong to: its
	// upright stretch moves to the right of the frames it would cross, each
	// such lane on a lane of its own; a line out of a town leaves the frame
	// at the caption's level, above the boxes it holds.
	reach, moved, leftAt := 0, 0, map[int]int{}
	for k, ed := range page.Edges {
		pts := c.Lines[k].Points
		if inside(k) || route[k] != routeLane || len(pts) < 5 {
			continue
		}
		if outward(k) {
			y := frame[ed.From].Min.Y + caption/2 + leftAt[ed.From]*graphRunStep
			leftAt[ed.From]++
			pts[0].Y, pts[1].Y = y, y
		}
		x := pts[1].X
		y0, y1 := min(pts[1].Y, pts[2].Y), max(pts[1].Y, pts[2].Y)+1
		hit := -1
		for changed := true; changed; {
			changed = false
			for i, n := range page.Nodes {
				if n.Kind != GraphTown || i == home[ed.From] || i == home[ed.To] {
					continue
				}
				if r := frame[i]; x >= r.Min.X && x < r.Max.X && y0 < r.Max.Y && y1 > r.Min.Y {
					x, hit, changed = r.Max.X, i, true
				}
			}
		}
		if hit >= 0 {
			moved++
			x += moved * graphLane
			pts[1].X, pts[2].X = x, x
			reach = max(reach, x)
		}
	}
	c.Lines = stepCrossings(c.Lines)
	last := cols - 1
	right := max(left[last]+widths[last], reach)
	if len(ends[last]) > 0 || gutter[last] > 0 {
		right += inset[last] + len(ends[last])*graphLane
	}
	sheet := graphPad + rows*pitch - (pitch - tall) + graphPad
	for _, r := range frame {
		sheet = max(sheet, r.Max.Y+graphPad)
	}
	c.Sheet = image.Pt(right+graphPad, sheet)
	c.Beside, c.Aside = true, graphAside
	return c
}

// A line drawn later lies over the lines drawn before it. Where its straight
// segment crosses a perpendicular segment of a line beneath it, it steps over
// that segment: it leaves its line graphStepHalf pixels before the crossing,
// rises graphStepRise pixels (up for a horizontal segment, left for a
// vertical one, the same side for every crossing), and returns graphStepHalf
// pixels after it. The crossed line stays straight. A crossing whose step
// would reach a segment end stays a plain crossing. Crossings within two step
// halves of each other share one step that spans them, so steps never overlap.
const (
	graphStepHalf = 4
	graphStepRise = 4
)

// stepCrossings returns lines with each upper line's crossings stepped.
func stepCrossings(lines []canvasLine) []canvasLine {
	order := make([]int, 0, len(lines))
	for _, over := range []bool{false, true} {
		for k, l := range lines {
			if l.Over == over {
				order = append(order, k)
			}
		}
	}
	rank := make([]int, len(lines))
	for pos, k := range order {
		rank[k] = pos
	}
	out := make([]canvasLine, len(lines))
	for k, line := range lines {
		out[k] = line
		if len(line.Points) < 2 {
			continue
		}
		pts := []image.Point{line.Points[0]}
		for i := 1; i < len(line.Points); i++ {
			a, b := line.Points[i-1], line.Points[i]
			pts = append(pts, stepSegment(a, b, k, lines, rank)...)
			pts = append(pts, b)
		}
		out[k].Points = pts
	}
	return out
}

// stepSegment returns the points that step segment a-b of line k over the
// perpendicular segments of the lines beneath it, between a and b.
func stepSegment(a, b image.Point, k int, lines []canvasLine, rank []int) []image.Point {
	horizontal := a.Y == b.Y && a.X != b.X
	if !horizontal && !(a.X == b.X && a.Y != b.Y) {
		return nil
	}
	// along is the segment's own axis; across is the axis it steps over.
	along := func(p image.Point) int {
		if horizontal {
			return p.X
		}
		return p.Y
	}
	across := func(p image.Point) int {
		if horizontal {
			return p.Y
		}
		return p.X
	}
	point := func(p, q int) image.Point {
		if horizontal {
			return image.Pt(p, q)
		}
		return image.Pt(q, p)
	}
	lo, hi := min(along(a), along(b)), max(along(a), along(b))
	at := across(a)
	var cuts []int
	for j, other := range lines {
		if j == k || rank[j] > rank[k] {
			continue
		}
		for i := 1; i < len(other.Points); i++ {
			c, d := other.Points[i-1], other.Points[i]
			if along(c) != along(d) || across(c) == across(d) {
				continue
			}
			p := along(c)
			low, high := min(across(c), across(d)), max(across(c), across(d))
			if lo < p && p < hi && low < at && at < high {
				cuts = append(cuts, p)
			}
		}
	}
	if len(cuts) == 0 {
		return nil
	}
	slices.Sort(cuts)
	// Crossings closer than two step halves share one step that spans them all.
	var spans [][2]int
	for _, p := range cuts {
		if n := len(spans); n > 0 && p-spans[n-1][1] <= 2*graphStepHalf {
			spans[n-1][1] = p
		} else {
			spans = append(spans, [2]int{p, p})
		}
	}
	dir := sign(along(b) - along(a))
	if dir < 0 {
		slices.Reverse(spans)
	}
	var pts []image.Point
	for _, s := range spans {
		first, last := s[0], s[1]
		if dir < 0 {
			first, last = last, first
		}
		from, to := first-graphStepHalf*dir, last+graphStepHalf*dir
		if min(from, to) <= lo || max(from, to) >= hi {
			continue
		}
		pts = append(pts, point(from, at), point(from, at-graphStepRise), point(to, at-graphStepRise), point(to, at))
	}
	return pts
}

// graphPan moves the graph's sheet by d under W's view, held inside it.
func (e *MapEditor) graphPan(d image.Point) {
	s, _, ok := e.objectSpec()
	if !ok || s.Canvas == nil {
		return
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	room, at := s.Canvas.Sheet.Sub(l.Canvas.Size()), l.CanvasAt.Add(d)
	e.graphAt, e.canvasMoved = image.Pt(max(0, min(at.X, room.X)), max(0, min(at.Y, room.Y))), true
}

// graphShown reports W open on its graph page.
func (e *MapEditor) graphShown() bool {
	return e.windowRules().scope != nil && e.pageRules().graph && !e.prompt.open()
}

// graphKey moves the graph by a key: the arrows a row or two columns' gap,
// the page keys a view less a row, Home and End to the top and the bottom.
func (e *MapEditor) graphKey(key string) bool {
	if key == "escape" && e.graphLink {
		e.graphLink = false
		return true
	}
	if e.obj.focus >= 0 && e.obj.focus < len(e.obj.fields) && e.graphEditing() {
		return false
	}
	s, _, ok := e.objectSpec()
	if !ok || s.Canvas == nil {
		return false
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	step := max(1, l.Pitch)
	page := max(step, l.Canvas.Dy()-step)
	switch key {
	case "up":
		e.graphPan(image.Pt(0, -step))
	case "down":
		e.graphPan(image.Pt(0, step))
	case "left":
		e.graphPan(image.Pt(-2*graphGapX, 0))
	case "right":
		e.graphPan(image.Pt(2*graphGapX, 0))
	case "pageup":
		e.graphPan(image.Pt(0, -page))
	case "pagedown":
		e.graphPan(image.Pt(0, page))
	case "home":
		e.graphPan(image.Pt(0, -s.Canvas.Sheet.Y))
	case "end":
		e.graphPan(image.Pt(0, s.Canvas.Sheet.Y))
	default:
		return false
	}
	return true
}

// graphPress is a press on the graph: on a box of a mod it selects the box
// and shows its fields, and a second press of a double click on a mission
// opens its settings where the mod gives its map, else its map; on a page
// that edits nothing a press on a mission opens its map; on the ground it
// takes hold of the sheet.
func (e *MapEditor) graphPress(part popupPart, n int, p image.Point) {
	if part == popupCanvasGround {
		e.graphHeld, e.graphFrom = true, p
		return
	}
	page, _ := e.modGraph()
	if n < 0 || n >= len(page.Nodes) {
		return
	}
	if graphEditable(page) && page.Nodes[n].Kind != GraphMission && page.Nodes[n].Pick != "" && !e.graphLink {
		if err := e.applyModField(); err != nil {
			return
		}
		if _, err := e.commandSetMapField(mapField{Scope: graphPickScope, Key: "select", Value: page.Nodes[n].Pick}); err != nil {
			e.message = err.Error()
			return
		}
		e.graphMission, e.graphPicked, e.graphAdd = 0, true, false
		e.modFieldsTop = 0
		e.dropObject()
		e.loadObject()
		e.obj.focus = len(e.obj.fields)
		return
	}
	if graphEditable(page) && page.Nodes[n].Kind == GraphMission {
		if err := e.applyModField(); err != nil {
			return
		}
		number := page.Nodes[n].Number
		e.graphPicked, e.graphAdd = false, false
		if e.graphLink {
			e.askLinkHeroes(strconv.Itoa(number), nil)
			return
		}
		e.graphMission = number
		e.modFieldsTop = 0
		e.dropObject()
		e.loadObject()
		e.obj.focus = len(e.obj.fields)
		if e.pressDouble {
			_ = e.openGraphNode(page.Nodes[n], "")
		}
		return
	}
	_ = e.openGraphNode(page.Nodes[n], "")
}

func (e *MapEditor) graphDrop(part popupPart, from, to int) {
	page, _ := e.modGraph()
	var place string
	var heroes HeroAudience
	if part == popupCanvasLine {
		edge := page.Edges[to]
		if page.Nodes[edge.To].Kind == GraphMission {
			heroes = edge.Heroes
		}
		to = edge.From
		if page.Nodes[to].Kind == GraphHandout && page.Nodes[edge.To].Kind == GraphMission {
			place = page.Nodes[to].Pick
		}
		if page.Nodes[to].Kind == GraphMission && page.Nodes[edge.To].GuestAfter == page.Nodes[to].Number {
			e.message = e.plainWord("editor.graph.badtarget")
			return
		}
	}
	if page.Nodes[to].Kind == GraphMission {
		place = LinkValue(heroes, strconv.Itoa(page.Nodes[to].Number))
	}
	if place == "" || !page.Nodes[from].AddedMark {
		e.message = e.plainWord("editor.graph.badtarget")
		return
	}
	if e.applyModField() != nil {
		return
	}
	e.graphMission, e.graphPicked, e.graphAdd = page.Nodes[from].Number, false, false
	e.modFieldsTop = 0
	e.dropObject()
	e.loadObject()
	_ = e.modAction("place", place)
}

// graphPickScope is the workspace scope of the town or hand-out the graph
// has selected; its "select" key names a node's Pick and is no edit.
const graphPickScope = "handout"

// GraphAddScope is the workspace scope of the graph's Add map form. Its keys
// GraphAddOpen, GraphAddOK and GraphAddCancel open, commit and close the
// form; every other key picks one of its lists and is no edit.
const (
	GraphIncoming    = "graph.incoming"
	GraphOfferPrefix = "graph.offer."
	GraphAddScope    = "addmap"
	GraphAddOpen     = "open"
	GraphAddOK       = "ok"
	GraphAddCancel   = "cancel"
)

func (e *MapEditor) modFieldScope() string {
	if e.pageRules().graph {
		if e.graphPicked {
			return graphPickScope
		}
		if e.graphAdd {
			return GraphAddScope
		}
		return "campaign." + strconv.Itoa(e.graphMission)
	}
	if scope := modPageScope(e.modPage); scope != "" {
		return scope
	}
	return "package"
}

func (e *MapEditor) graphAction(key, value string) error {
	page, _ := e.modGraph()
	if !page.Mod || page.Unread || page.Refused || page.Unbuilt {
		return nil
	}
	if rel, ok := strings.CutPrefix(key, GraphOfferPrefix); ok {
		if _, err := e.commandSetMapField(mapField{Scope: GraphAddScope, Key: GraphAddOpen, Value: rel}); err != nil {
			return err
		}
		e.graphAdd, e.graphPicked, e.graphLink = true, false, false
		e.modFieldsTop = 0
	}
	switch key {
	case GraphIncoming:
		i, err := strconv.Atoi(value)
		if err == nil && i >= 0 && i < len(page.Nodes) && (page.Nodes[i].Kind == GraphMission || page.Nodes[i].Pick != "") {
			e.dropObject()
			e.loadObject()
			e.graphLink, e.pressDouble = false, false
			e.graphPress(popupCanvasBox, i, image.Point{})
			return nil
		}
	case graphOpen, graphOpenInstall:
		if i := slices.IndexFunc(page.Nodes, func(n CampaignGraphNode) bool { return n.Kind == GraphMission && n.Number == e.graphMission }); i >= 0 && !e.graphPicked {
			return e.openGraphNode(page.Nodes[i], key)
		}
		return nil
	case "graph.legend":
		e.graphLegendChoice = graphLegendShut
		if !e.graphLegendShown(page) {
			e.graphLegendChoice = graphLegendOpen
		}
		return nil
	case "graph.add":
		if _, err := e.commandSetMapField(mapField{Scope: GraphAddScope, Key: GraphAddOpen}); err != nil {
			e.message = err.Error()
			return err
		}
		e.graphAdd, e.graphPicked = true, false
		e.modFieldsTop = 0
	case "graph.link":
		e.graphLink = true
	case "graph.unlink":
		if links := e.graphLinks(page, e.graphMission); links != nil {
			e.askLinkHeroes("-1", links)
			return nil
		}
		return e.modAction("AutoGetMission", "-1")
	}
	e.dropObject()
	e.loadObject()
	e.obj.focus = len(e.obj.fields)
	return nil
}

// graphDrag moves a held sheet with the pointer and lets go on release.
func (e *MapEditor) graphDrag(p image.Point, down bool) {
	if !e.graphHeld {
		return
	}
	if !down || !e.graphShown() {
		e.graphHeld = false
		return
	}
	e.graphPan(e.graphFrom.Sub(p))
	e.graphFrom = p
}

// openGraphNode leads on from a mission node: a mission of the open mod to
// the settings of its map, an install mission to its map, as the map list
// opens it.
func (e *MapEditor) openGraphNode(n CampaignGraphNode, action string) error {
	switch {
	case n.Kind != GraphMission:
		return nil
	case n.ModMission > 0 && action != graphOpenInstall:
		if err := e.showModThing(ModMissionsPage, ModThing{Key: n.MissionKey}); err != nil {
			return err
		}
		if action == graphOpen && e.shownMapOpens() {
			return e.openShownMap()
		}
	case n.Source != "":
		return e.Open(n.Source)
	}
	return nil
}
