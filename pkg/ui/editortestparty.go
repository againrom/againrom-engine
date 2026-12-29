package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"maps"
	"strconv"
)

// TestPlayHeroes is the number of kinds a hero is, in the order male
// fighter, female fighter, male mage, female mage.
const TestPlayHeroes = 4

// TestPlayCard is one character the party window before a test play offers.
// Hero marks the map maker's own hero, whom the window names itself; any
// other card carries the game's name of its character and Key, the
// character the card stands for whatever hero it is offered beside, which
// the choice is remembered by. Portrait is nil when the game holds no
// picture of the character, and Offered says by row which boxes the card
// takes: the spells box where the character casts, the gear box where the
// install's item tables hold the best gear for him.
type TestPlayCard struct {
	Name     string
	Key      string
	Portrait *image.RGBA
	Hero     bool
	// Offered is, by the host's row, whether the character can take the
	// row; a box of a row not offered takes no press.
	Offered [TestPlayMostRows]bool
	// Picks is, by the host's row, for a choice row the values the character
	// takes, as a mask with bit n for the row's nth value; a switch row has
	// none.
	Picks [TestPlayMostRows]uint8
	// Looks is the picture of the character dressed as the choice row's nth
	// value, by that number; nil where the game holds none, and the card
	// then shows Portrait.
	Looks [TestPlayMostRows]*image.RGBA
}

// TestPlayMostRows is the most rows after the plays row that the window
// holds.
const TestPlayMostRows = 8

// TestPlayRow is one switch row of the window after the plays row, as the
// host names it: Label is the word key of the row's head, NoTip the word key
// of the tip a box shows on a card the row is not offered for (empty for
// none), and Profile the key the row's box is kept under in the editor's
// profile file.
type TestPlayRow struct {
	Label, NoTip, Profile string
	// Values, for a choice row, are the word keys of its values, 1 first;
	// the box then holds 0 for none or the number of its value, and the last
	// value is the one an old profile's tick meant. A switch row has none.
	Values []string
}

// TestPlayMember is what the window chose for one card: whether the
// character plays, and by the host's row whether he comes with what the row
// grants.
type TestPlayMember struct {
	On bool
	// Rows is 0 or 1 for a switch row, and for a choice row 0 or the
	// number of its value.
	Rows [TestPlayMostRows]uint8
}

// offered is m with every row the card is not offered for cleared.
func (m TestPlayMember) offered(c TestPlayCard) TestPlayMember {
	for i := range m.Rows {
		if !c.Offered[i] || c.Picks[i] != 0 && c.Picks[i]&(1<<m.Rows[i]) == 0 {
			m.Rows[i] = 0
		}
	}
	return m
}

// InspectionTestPlayParty is implemented by edits whose host lets the map
// maker choose who plays the test. TestPlayCards are the characters offered
// beside a hero of kind hero, in the window's order: the companions as the
// game builds them for that hero. None when the open map's test play takes
// no chosen party or does not play for that hero. TestPlayParty is TestPlay
// for that hero with the choice, one entry per card.
// TestPlayRows are the window's switch rows after the plays row, at most
// TestPlayMostRows, in the order the cards' Offered and the choices' Rows
// follow.
type InspectionTestPlayParty interface {
	TestPlayRows() []TestPlayRow
	TestPlayCards(hero int) []TestPlayCard
	TestPlayParty(hero int, choice []TestPlayMember) (string, error)
}

// InspectionTestPlayDeclared is implemented by hosts whose open mission may
// declare its own party. The party window then carries a switch: Standard
// starts the mission with that party, Custom with the window's choice.
// TestPlayDeclaresParty reports that the open mission declares one.
type InspectionTestPlayDeclared interface{ TestPlayDeclaresParty() bool }

// testPartyPrompt is what the party window holds while it is open: the
// cards and the kind of hero they are offered beside.
type testPartyPrompt struct {
	host  InspectionTestPlayParty
	cards []TestPlayCard
	rows  []TestPlayRow
	hero  int
	// declared: the mission declares its own party; the window then holds the
	// switch between that party and the window's choice.
	declared bool
	// heroIn: the choice had nobody in, so the open window shows the hero in.
	// It belongs to the window; the remembered choice takes it only when the
	// map maker changes the hero's card or presses Start.
	heroIn bool
	// gear is the open select of a choice row's values on one card.
	gear *testPartyGear
}

// testPartyGear is the open select of a choice row: the grid row and card
// it stands on, and the choice list of the values the card is offered.
type testPartyGear struct {
	row, card int
	choices   choiceList
	list      *Picker
}

// testPartyHeroKey is the key the hero's card is remembered by.
const testPartyHeroKey = "hero"

// testPartyKey is the key card c's choice is remembered by.
func testPartyKey(c TestPlayCard) string {
	if c.Hero {
		return testPartyHeroKey
	}
	return c.Key
}

// testPartyGame is one game's remembered party window settings: the kind of
// hero and the switch for a mission with its own party (false: Standard, true:
// Custom).
type testPartyGame struct {
	hero   int
	custom bool
}

// testPartyOtherGame is the game shown when it is not the first game (kept at
// the top of the profile entry), and "" for the first game or no host.
func (e *MapEditor) testPartyOtherGame() string {
	if e.gameHost == nil {
		return ""
	}
	games := e.gameHost.Games()
	now := e.gameNow()
	if len(games) == 0 || now == "" || now == games[0] {
		return ""
	}
	return now
}

// testPartySettings is the hero kind and party switch of the game shown now.
func (e *MapEditor) testPartySettings() testPartyGame {
	if game := e.testPartyOtherGame(); game != "" {
		return e.testPartyGames[game]
	}
	return testPartyGame{hero: e.testPartyHero, custom: e.testPartyCustom}
}

// setTestPartySettings keeps s as the hero kind and party switch of the game
// shown now.
func (e *MapEditor) setTestPartySettings(s testPartyGame) {
	if game := e.testPartyOtherGame(); game != "" {
		if e.testPartyGames == nil {
			e.testPartyGames = map[string]testPartyGame{}
		}
		e.testPartyGames[game] = s
		return
	}
	e.testPartyHero, e.testPartyCustom = s.hero, s.custom
}

func (e *MapEditor) setTestPartyHero(hero int) {
	s := e.testPartySettings()
	s.hero = hero
	e.setTestPartySettings(s)
}

func (e *MapEditor) setTestPartyCustom(custom bool) {
	s := e.testPartySettings()
	s.custom = custom
	e.setTestPartySettings(s)
}

// testPartyKeptAs is the key the choice of the card keyed key is kept by. Both
// games name their cards alike, so every game but the first has its name before
// the key; the first keeps the keys the profile had.
func (e *MapEditor) testPartyKeptAs(key string) string {
	if game := e.testPartyOtherGame(); game != "" {
		return game + gameMark + key
	}
	return key
}

// testPartyRowPlays is the party window's first row; each row after it is
// a row the host names.
const testPartyRowPlays = 0

// testPartyTicked is the value a box holds in the profile file when an old
// file kept it as a tick: a switch is on, and a choice row takes its last
// value.
const testPartyTicked = -1

// testPartyOnKey is the key of the plays box in the profile file; the other
// boxes are kept by the profile key of their row.
const testPartyOnKey = "on"

// The party window's buttons, in order.

const (
	testPartyStart = iota
	testPartyKind
	testPartyStay
	testPartyMode
)

// testPartyKinds are the words of the kinds a hero is, in their order.
var testPartyKinds = [TestPlayHeroes]string{"editor.message.hero.manfighter", "editor.message.hero.womanfighter",
	"editor.message.hero.manmage", "editor.message.hero.womanmage"}

// testPartySide is a card's width, wide enough for the longest companion
// name, and testPartyHigh its portrait's height.
const testPartySide, testPartyHigh = 104, 80

// askTestParty opens the party window before a test play when the host
// offers characters, and reports whether it did. The window starts from the
// kind of hero and the boxes the map maker last chose, kept in the editor's
// profile, or from a man fighter alone. A choice that puts none of the cards
// in the party puts the hero in.
func (e *MapEditor) askTestParty() bool {
	host, ok := Seam[InspectionTestPlayParty](e.doc.Edits)
	if !ok {
		return false
	}
	hero, cards := testPartyOffer(host, e.testPartySettings().hero)
	if len(cards) == 0 {
		return false
	}
	e.leave(leaveDrag | leavePick)
	d, _ := Seam[InspectionTestPlayDeclared](e.doc.Edits)
	rows := host.TestPlayRows()
	rows = rows[:min(len(rows), TestPlayMostRows)]
	e.openPrompt(editorPrompt{kind: promptTestParty, party: &testPartyPrompt{host: host, hero: hero, cards: cards, rows: rows, declared: d != nil && d.TestPlayDeclaresParty()}})
	e.prompt.party.heroIn = !e.testPartyAny()
	return true
}

// testPartyOffer is the first kind of hero, from kind from on and round,
// for whom host offers cards, and those cards.
func testPartyOffer(host InspectionTestPlayParty, from int) (int, []TestPlayCard) {
	for i := range TestPlayHeroes {
		hero := (from + i) % TestPlayHeroes
		if cards := host.TestPlayCards(hero); len(cards) != 0 {
			return hero, cards
		}
	}
	return from, nil
}

// testPartyKeep remembers m as the choice of the card keyed key, each box
// under its profile key. A box of the profile file that no row names stays.
func (e *MapEditor) testPartyKeep(key string, m TestPlayMember) {
	key = e.testPartyKeptAs(key)
	if e.testPartyKept == nil {
		e.testPartyKept = map[string]map[string]int{}
	}
	boxes := maps.Clone(e.testPartyKept[key])
	if boxes == nil {
		boxes = map[string]int{}
	}
	boxes[testPartyOnKey] = 0
	if m.On {
		boxes[testPartyOnKey] = 1
	}
	for i, r := range e.prompt.party.rows {
		boxes[r.Profile] = int(m.Rows[i])
	}
	e.testPartyKept[key] = boxes
}

// testPartyMemberOf is the choice kept as boxes, read through rows.
func testPartyMemberOf(boxes map[string]int, rows []TestPlayRow) TestPlayMember {
	m := TestPlayMember{On: boxes[testPartyOnKey] != 0}
	for i, r := range rows {
		v := boxes[r.Profile]
		if v == testPartyTicked {
			v = max(1, len(r.Values))
		}
		m.Rows[i] = uint8(max(0, min(v, max(1, len(r.Values)))))
	}
	return m
}

// testPartyMember is the remembered choice of card c: the hero alone plays
// on a card the map maker never chose for. A spells tick stays remembered
// on a card that does not cast; the window shows it and the play takes it
// only where the card casts.
func (e *MapEditor) testPartyMember(c TestPlayCard) TestPlayMember {
	rows := e.prompt.party.rows
	if c.Hero && e.prompt.party.heroIn {
		m := testPartyMemberOf(e.testPartyKept[e.testPartyKeptAs(testPartyHeroKey)], rows)
		m.On = true
		return m
	}
	if boxes, ok := e.testPartyKept[e.testPartyKeptAs(testPartyKey(c))]; ok {
		return testPartyMemberOf(boxes, rows)
	}
	return TestPlayMember{On: c.Hero}
}

// TestPartyHero is the kind of hero the party window's cards stand beside,
// or the kind the next window starts from.
func (e *MapEditor) TestPartyHero() int {
	if p := e.prompt.party; p != nil {
		return p.hero
	}
	return e.testPartySettings().hero
}

// TestPartyOpen reports whether the party window before a test play is open.
func (e *MapEditor) TestPartyOpen() bool { return e.prompt.kind == promptTestParty }

// TestPartyChoice is the open party window's choice, one entry per card,
// with the spells ticks remembered on cards that do not cast; none while no
// window is open.
func (e *MapEditor) TestPartyChoice() []TestPlayMember {
	p := e.prompt.party
	if p == nil {
		return nil
	}
	out := make([]TestPlayMember, len(p.cards))
	for i, c := range p.cards {
		out[i] = e.testPartyMember(c)
	}
	return out
}

// controlPromptGridCellRect is the window rectangle of the open prompt's grid
// box in row and column col; false for a box that takes no press. In the
// party window the rows are plays and the host's rows and a column is a card.
func (e *MapEditor) controlPromptGridCellRect(row, col int) (image.Rectangle, bool) {
	s, ok := e.promptSpec()
	if !ok || s.Grid == nil {
		return image.Rectangle{}, false
	}
	n := row*s.Grid.Cols + col
	l := layoutPopup(s, e.font, e.bodyFont())
	if row < 0 || col < 0 || col >= s.Grid.Cols || n >= len(l.GridCells) || l.GridInert[n] {
		return image.Rectangle{}, false
	}
	return l.GridCells[n], true
}

// testPartyAny reports that the choice has a character who plays.
func (e *MapEditor) testPartyAny() bool {
	for _, m := range e.TestPartyChoice() {
		if m.On {
			return true
		}
	}
	return false
}

// testPartySpec is the party window as a popup description: one column per
// card under the character's name, his portrait as the box that says he
// plays, and under it the skills and spells boxes; a card whose character
// does not cast has no spells box. The warnings the notice before a test
// play lists stand in the window, what they mean behind the title's (?),
// and Start takes no press with nobody chosen. Standard shows no grid: the
// mission's own party plays and no box could change it.
// The middle button names the kind of hero the cards stand beside, since
// the game composes three of the companions by the hero's class and sex; a
// press takes the next kind. A name wider than its card takes two lines.
func (e *MapEditor) testPartySpec() popupSpec {
	cards := e.prompt.party.cards
	q := question{title: e.word("editor.testparty.title"), help: e.word("editor.testparty.title.help"), high: testPartyHigh}
	if e.noticeNeeded(noticeTestPlay) {
		q.notes = e.noticeNotes()
		q.help += " " + e.word("editor.notice.testplay.help")
	}
	kind := fmt.Sprintf(e.word("editor.testparty.herokind"), e.word(testPartyKinds[e.prompt.party.hero]))
	q.buttons = []string{e.word("editor.testparty.start"), kind, e.word("editor.button.cancel")}
	partyCustom := e.testPartySettings().custom
	custom := !e.prompt.party.declared || partyCustom
	q.disabled = []bool{custom && !e.testPartyAny(), !custom, false}
	if e.prompt.party.declared {
		mode := e.word("editor.testparty.standard")
		if partyCustom {
			mode = e.word("editor.testparty.custom")
		}
		q.buttons, q.disabled = append(q.buttons, fmt.Sprintf(e.word("editor.testparty.partykind"), mode)), append(q.disabled, false)
	}
	if !custom {
		return e.questionSpec(q)
	}
	rows := e.prompt.party.rows
	heads := []string{e.word("editor.testparty.plays")}
	for _, r := range rows {
		heads = append(heads, e.word(r.Label))
	}
	g := &popupGrid{Rows: 1 + len(rows), Cols: len(cards), RowHeads: heads, Side: testPartySide, HeadFlat: true, HeadWrap: testPartySide + testPartySide/4}
	choice := e.TestPartyChoice()
	for row := range 1 + len(rows) {
		for i, c := range cards {
			name := c.Name
			if c.Hero {
				name = e.word("editor.testparty.hero")
			}
			if row == testPartyRowPlays {
				g.ColHeads = append(g.ColHeads, name)
			}
			g.Cells = append(g.Cells, testPartyCell(row, rows, c, name, choice[i], custom, e.word))
		}
	}
	q.grid = g
	return e.questionSpec(q)
}

// testPartyCell is the box of row on card c, named name, under choice m. A
// box of a row the card is not offered for shows no tick.
func testPartyCell(row int, rows []TestPlayRow, c TestPlayCard, name string, m TestPlayMember, custom bool, word func(string) string) popupGridCell {
	if row == testPartyRowPlays {
		face := c.Portrait
		for i, r := range rows {
			if v := int(m.Rows[i]); len(r.Values) > 0 && v > 0 && v < len(c.Looks) && c.Looks[v] != nil && c.Offered[i] {
				face = c.Looks[v]
			}
		}
		cell := popupGridCell{Icon: face, Tip: name, Pressed: m.On, Ticked: m.On, Inert: !custom}
		if face == nil {
			cell.Label = name
		}
		return cell
	}
	i := row - 1
	m = m.offered(c)
	on := m.Rows[i] != 0
	cell := popupGridCell{Pressed: on, Ticked: on, Inert: !c.Offered[i] || !custom}
	if on && len(rows[i].Values) > 0 {
		cell.Label = word(rows[i].Values[m.Rows[i]-1])
	}
	if len(rows[i].Values) > 0 && !cell.Inert {
		if cell.Label == "" {
			cell.Label = word("editor.switch.off")
		}
		cell.Label += " v"
	}
	if tip := rows[i].NoTip; tip != "" && !c.Offered[i] {
		cell.Tip = word(tip)
	}
	return cell
}

// testPartyNextHero offers the next kind of hero's cards.
func (e *MapEditor) testPartyNextHero() {
	p := e.prompt.party
	if hero, cards := testPartyOffer(p.host, p.hero+1); len(cards) != 0 {
		p.hero, p.cards = hero, cards
		e.setTestPartyHero(hero)
		e.savePanels()
	}
}

// testPartySwitchMode switches between the mission's own party and the
// window's choice.
func (e *MapEditor) testPartySwitchMode() {
	e.setTestPartyCustom(!e.testPartySettings().custom)
	e.savePanels()
}

// testPartyList is the open select of a choice row, on its card's box.
func (e *MapEditor) testPartyList() promptList {
	p := e.prompt.party
	if p == nil || p.gear == nil {
		return promptList{}
	}
	cell, ok := e.controlPromptGridCellRect(p.gear.row, p.gear.card)
	if !ok {
		return promptList{}
	}
	shut := func() { p.gear = nil }
	return promptList{list: p.gear.list, open: true, cell: cell, acts: dropdownActs{Choose: e.testPartyChoose, Toggle: shut, Off: shut}}
}

// testPartySwitch switches box n of the grid. The choice is the editor's and
// its profile's, so the next window starts from it, in this run and the
// next.
func (e *MapEditor) testPartySwitch(n int) {
	p := e.prompt.party
	if p == nil || n < 0 || len(p.cards) == 0 || p.declared && !e.testPartySettings().custom {
		return
	}
	row, card := n/len(p.cards), n%len(p.cards)
	c := p.cards[card]
	m := e.testPartyMember(c)
	switch {
	case row == testPartyRowPlays:
		m.On = !m.On
	case row > testPartyRowPlays && row <= len(p.rows) && c.Offered[row-1] && len(p.rows[row-1].Values) > 0:
		e.testPartyOpenGear(row, card, m.Rows[row-1])
		return
	case row > testPartyRowPlays && row <= len(p.rows) && c.Offered[row-1]:
		m.Rows[row-1] = 1 - min(m.Rows[row-1], 1)
	default:
		return
	}
	e.testPartyStore(c, m)
}

// testPartyStore remembers m as card c's choice.
func (e *MapEditor) testPartyStore(c TestPlayCard, m TestPlayMember) {
	e.testPartyKeep(testPartyKey(c), m)
	if c.Hero {
		e.prompt.party.heroIn = false
	}
	e.savePanels()
}

// testPartyOpenGear opens the select of the choice row on card: none, then
// the values the card is offered, the value held marked.
func (e *MapEditor) testPartyOpenGear(row, card int, held uint8) {
	p := e.prompt.party
	r := p.rows[row-1]
	f := InspectionField{Choices: []InspectionChoice{{Value: 0, Label: e.word("editor.switch.off")}}}
	for n, v := range r.Values {
		if p.cards[card].Picks[row-1]&(1<<(n+1)) != 0 {
			f.Choices = append(f.Choices, InspectionChoice{Value: int64(n + 1), Label: e.word(v)})
		}
	}
	choices, list := e.openChoiceList(f, strconv.Itoa(int(held)), func(n int) int { return min(10, n) })
	p.gear = &testPartyGear{row: row, card: card, choices: choices, list: list}
}

// testPartyChoose sets the open select's value from its list row and
// closes it.
func (e *MapEditor) testPartyChoose(row int) {
	p := e.prompt.party
	g := p.gear
	p.gear = nil
	i := g.choices.index(row)
	if i < 0 {
		return
	}
	c := p.cards[g.card]
	m := e.testPartyMember(c)
	m.Rows[g.row-1] = uint8(g.choices.field.Choices[i].Value)
	e.testPartyStore(c, m)
}

// testPartyGo leaves the party window and plays the map with the choice,
// the spells ticks of cards that do not cast left out; with nobody chosen
// it stays. The kind shown is the one the next window starts from.
func (e *MapEditor) testPartyGo() error {
	p := e.prompt.party
	if p != nil && p.declared && !e.testPartySettings().custom {
		e.leave(leavePrompt)
		return e.testPlay()
	}
	if p == nil || !e.testPartyAny() {
		return nil
	}
	hero, choice := p.hero, e.TestPartyChoice()
	for i, c := range p.cards {
		choice[i] = choice[i].offered(c)
		if c.Hero && p.heroIn {
			e.testPartyKeep(testPartyHeroKey, e.testPartyMember(c))
			e.savePanels()
		}
	}
	if e.testPartySettings().hero != hero {
		e.setTestPartyHero(hero)
		e.savePanels()
	}
	e.leave(leavePrompt)
	return e.testPlayBy(func() (string, error) { return p.host.TestPlayParty(hero, choice) })
}

// testPartyBoxes reads one card's boxes of the profile file: a number is a
// value, and a tick of an old file is testPartyTicked. A card with another
// kind of box does not read.
func testPartyBoxes(raw map[string]json.RawMessage) (map[string]int, bool) {
	boxes := make(map[string]int, len(raw))
	for k, v := range raw {
		var tick bool
		var n int
		switch {
		case json.Unmarshal(v, &tick) == nil:
			boxes[k] = 0
			if tick {
				boxes[k] = testPartyTicked
			}
		case json.Unmarshal(v, &n) == nil:
			boxes[k] = n
		default:
			return nil, false
		}
	}
	return boxes, true
}

// testPartyBoxesOut is one card's boxes as the profile file writes them: a
// tick an old file kept stays a tick, and a value is its number.
func testPartyBoxesOut(boxes map[string]int) map[string]any {
	out := make(map[string]any, len(boxes))
	for k, v := range boxes {
		switch v {
		case testPartyTicked:
			out[k] = true
		case 0:
			out[k] = false
		default:
			out[k] = v
		}
	}
	return out
}
