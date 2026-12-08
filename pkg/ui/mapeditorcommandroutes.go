package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
)

// The decoders and apply methods of the command table's rows over window
// routes that are no host edit of their own: the wizard's New global, the
// Texts inside the map switch, the script form question, a paste into
// another open map, test play, and the search field's read.

func (e *MapEditor) decodeAddGlobal(raw json.RawMessage) (struct{}, error) {
	if _, err := decodeArgs[struct{}](raw, nil); err != nil {
		return struct{}{}, err
	}
	if _, ok := e.workspace(); !ok {
		return struct{}{}, errNoEditHost
	}
	return struct{}{}, nil
}

// commandNewGlobal is the wizard's New global choice as one edit: the
// Globals page's adder, the document it answers adopted, and the global it
// added named in the result.
func (e *MapEditor) commandNewGlobal(struct{}) (editorChange, error) {
	had := heldGlobals(e.doc)
	next, err := e.commandAddGlobal()
	if err != nil {
		return editorChange{}, err
	}
	made := addedGlobal(next, had)
	if made == nil {
		return editorChange{}, errNoEditHost
	}
	name := made.Name
	ch, err := e.adopted(next, nil)
	ch.detail = map[string]any{"global": made.Value, "name": e.mcpDisplay(name)}
	return ch, err
}

func (e *MapEditor) decodeTextsInside(raw json.RawMessage) (textsInside, error) {
	a, err := decodeArgs[textsInside](raw, editorCommandArgs("set_texts_inside"))
	if err != nil {
		return a, err
	}
	if _, ok := e.textsInsideHost(); !ok {
		return a, errNoEditHost
	}
	return a, nil
}

// decodeScriptForm is fold_script's direction: true folds.
func (e *MapEditor) decodeScriptForm(raw json.RawMessage) (bool, error) {
	a, err := decodeArgs[struct{ Extend bool }](raw, editorCommandArgs("fold_script"))
	if err != nil {
		return false, err
	}
	if _, ok := Seam[InspectionScriptForm](e.doc.Edits); !ok || e.doc.Script == nil {
		return false, errNoEditHost
	}
	switch extended := e.doc.Script.Extended; {
	case a.Extend && extended:
		return false, fmt.Errorf("the map is extended already: its triggers are in the Againrom script record")
	case !a.Extend && !extended:
		return true, fmt.Errorf("the map is an original map: its triggers are in the original trigger records")
	}
	return !a.Extend, nil
}

// mapPaste is a paste into open map Map.
type mapPaste struct {
	Map   int
	Paste recordsPaste
}

func (e *MapEditor) decodePasteIntoMap(raw json.RawMessage) (mapPaste, error) {
	a, err := decodeArgs[struct {
		Map     int
		Records []RecordRef
		Area    []int
		X, Y    int
	}](raw, editorCommandArgs("paste_into_map"))
	if err != nil {
		return mapPaste{}, err
	}
	if a.Map < 0 || a.Map >= len(e.openMaps) || a.Map == e.shownMap || e.openMaps[a.Map].doc == nil {
		return mapPaste{}, fmt.Errorf("map must be an open map other than the one shown; open_maps lists %d", e.OpenMapCount())
	}
	if _, ok := e.selectionHost(); !ok {
		return mapPaste{}, errNoEditHost
	}
	clip, err := e.clipOf("paste_into_map", a.Records, a.Area)
	if err != nil {
		return mapPaste{}, err
	}
	to := e.openMaps[a.Map].doc
	cell := image.Pt(a.X, a.Y)
	if a.X < 0 || a.Y < 0 || a.X >= to.Width || a.Y >= to.Height {
		return mapPaste{}, fmt.Errorf("cell %d,%d is outside open map %d", a.X, a.Y, a.Map)
	}
	return mapPaste{Map: a.Map, Paste: recordsPaste{Clip: clip, Cell: cell}}, nil
}

// commandPasteIntoMap shows open map p.Map, as a click on its tab does, and
// pastes there as a Ctrl+V click does; a refused paste shows the map shown
// before again.
func (e *MapEditor) commandPasteIntoMap(p mapPaste) (editorChange, error) {
	from := e.shownMap
	if !e.ShowOpenMap(p.Map) {
		return editorChange{}, fmt.Errorf("no open map %d", p.Map)
	}
	before := e.doc
	ch, err := e.commandPaste(p.Paste)
	if err != nil {
		e.ShowOpenMap(from)
		return editorChange{}, err
	}
	ch.from = before
	ch.detail = map[string]any{"map": p.Map}
	return ch, nil
}

// wizardTextParam is the field text a write_trigger parameter given as text
// puts in parameter p's field: a dialogue file's name as typed, a global by
// its name.
func (e *MapEditor) wizardTextParam(p wizParam, text string) (string, error) {
	switch p.kind {
	case wpDialogue:
		return strings.TrimSpace(text), nil
	case wpGlobal:
		if v, ok := e.globalNamed(text); ok {
			return strconv.FormatInt(v, 10), nil
		}
		return "", fmt.Errorf("the mod has no global %q; trigger_items lists the globals, add_global adds one", text)
	}
	return "", fmt.Errorf("a %s parameter takes no text; a text names a dialogue file or a global", wizParamNames[p.kind])
}

// wizItemTakes reports that item it takes params as write_trigger gives
// them: a text only at a dialogue or global parameter, and at a parameter
// that says where a dialog comes from the item's own source. Of the items
// one key names (a dialog from a message page or from a dialogue file) the
// first that takes the parameters is the row's.
func wizItemTakes(it wizItem, params []json.RawMessage) bool {
	if len(params) > len(it.params) {
		return false
	}
	for k, raw := range params {
		var text string
		var v int64
		switch p := it.params[k]; {
		case json.Unmarshal(raw, &text) == nil:
			if p.kind != wpDialogue && p.kind != wpGlobal {
				return false
			}
		case p.kind == wpSource:
			if json.Unmarshal(raw, &v) != nil || v != int64(it.sourceValue()) {
				return false
			}
		}
	}
	return true
}

// testPartyArg is the schema of test_play's party.
func testPartyArg() map[string]any {
	return map[string]any{"type": "array", "description": "Who plays, as the party window's boxes choose: each card that plays by its key (the result lists the cards; hero is the map maker's hero) with the rows it comes with by their key; a card left out does not play",
		"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"card"}, "properties": map[string]any{
			"card": textArg("Card key"), "rows": map[string]any{"type": "array", "items": textArg("Row key"), "description": "The rows the card comes with"}}}}
}

// testPartyPick is one card of test_play's party.
type testPartyPick struct {
	Card string
	Rows []string
}

// testPlayCall is test_play's choice: the kind of hero when hero is set,
// one choice per card of that hero (nil keeps the window's choice), the
// Standard switch when standard is set, and the answer to the notice.
type testPlayCall struct {
	hero      int
	heroSet   bool
	party     []TestPlayMember
	standard  *bool
	confirmed bool
}

func (e *MapEditor) decodeTestPlay(raw json.RawMessage) (testPlayCall, error) {
	a, err := decodeArgs[struct {
		Hero      *int
		Party     []testPartyPick
		Standard  *bool
		Confirmed bool
	}](raw, editorCommandArgs("test_play"))
	if err != nil {
		return testPlayCall{}, err
	}
	c := testPlayCall{standard: a.Standard, confirmed: a.Confirmed}
	if _, ok := Seam[InspectionTestPlay](e.doc.Edits); !ok {
		return c, errors.New(e.plainWord("editor.testplay.unavailable"))
	}
	host, chosen := Seam[InspectionTestPlayParty](e.doc.Edits)
	var cards []TestPlayCard
	if chosen {
		c.hero, cards = testPartyOffer(host, e.testPartyHero)
	}
	if len(cards) == 0 {
		if a.Hero != nil || a.Party != nil || a.Standard != nil {
			return c, fmt.Errorf("this map's test play takes no chosen party: hero, party and standard are the party window's")
		}
		return c, nil
	}
	if a.Hero != nil {
		if *a.Hero < 0 || *a.Hero >= TestPlayHeroes {
			return c, fmt.Errorf("hero is 0..%d", TestPlayHeroes-1)
		}
		c.hero, c.heroSet = *a.Hero, true
		if cards = host.TestPlayCards(c.hero); len(cards) == 0 {
			return c, fmt.Errorf("the map does not play for hero %d", c.hero)
		}
	}
	d, _ := Seam[InspectionTestPlayDeclared](e.doc.Edits)
	switch declared := d != nil && d.TestPlayDeclaresParty(); {
	case a.Standard != nil && !declared:
		return c, fmt.Errorf("the mission declares no party of its own; standard is for one that does")
	case a.Standard != nil && *a.Standard && a.Party != nil:
		return c, fmt.Errorf("standard plays the mission's own party; party is the window's custom choice")
	}
	if a.Party == nil {
		return c, nil
	}
	rows := host.TestPlayRows()
	rows = rows[:min(len(rows), TestPlayMostRows)]
	keys := make([]string, len(cards))
	for i, card := range cards {
		keys[i] = testPartyKey(card)
	}
	c.party = make([]TestPlayMember, len(cards))
	for _, p := range a.Party {
		i := slices.Index(keys, p.Card)
		if i < 0 || c.party[i].On {
			return c, fmt.Errorf("party names card %q not once among the cards %s", p.Card, strings.Join(keys, ", "))
		}
		c.party[i].On = true
		for _, r := range p.Rows {
			k := slices.IndexFunc(rows, func(row TestPlayRow) bool { return row.Profile == r })
			if k < 0 || !cards[i].Offered[k] {
				return c, fmt.Errorf("card %q takes no row %q", p.Card, r)
			}
			c.party[i].Rows[k] = true
		}
	}
	if len(a.Party) == 0 {
		return c, fmt.Errorf("party names nobody; the window's %s takes no press with nobody chosen", e.plainWord("editor.testparty.start"))
	}
	return c, nil
}

// commandTestPlay is Test play as the window's key, notice and party window
// run it, with c's choices in place of the person's presses.
func (e *MapEditor) commandTestPlay(c testPlayCall) (editorChange, error) {
	if err := e.saveUnitDraft(); err != nil {
		return editorChange{}, err
	}
	e.leave(leaveDrag | leavePick | leavePrompt)
	if g, ok := Seam[InspectionTestPlayGate](e.doc.Edits); ok && g.TestPlayRefusal() != nil {
		if err := e.testPlay(); err != nil {
			return editorChange{}, err
		}
		return e.testPlayed(nil), nil
	}
	if e.noticeNeeded(noticeTestPlay) && !c.confirmed {
		return editorChange{}, fmt.Errorf("%s: %s; confirmed true plays anyway, as %s does", e.plainWord("editor.notice.testplay"),
			strings.Join(e.mcpLines(e.noticeNotes()), "; "), e.plainWord("editor.notice.continue"))
	}
	if !e.askTestParty() {
		if err := e.testPlay(); err != nil {
			return editorChange{}, err
		}
		return e.testPlayed(nil), nil
	}
	p := e.prompt.party
	if c.heroSet && c.hero != p.hero {
		p.hero, p.cards, e.testPartyHero = c.hero, p.host.TestPlayCards(c.hero), c.hero
	}
	if c.standard != nil {
		e.testPartyCustom = !*c.standard
	}
	if c.party != nil {
		e.testPartyCustom = e.testPartyCustom || p.declared
		for i, card := range p.cards {
			e.testPartyKeep(testPartyKey(card), c.party[i])
		}
		p.heroIn = false
	}
	e.savePanels()
	party := e.testPartyRead(p)
	err := e.testPartyGo()
	if e.prompt.kind == promptTestParty {
		e.leave(leavePrompt)
		return editorChange{}, fmt.Errorf("nobody plays; the window's %s takes no press with nobody chosen", e.plainWord("editor.testparty.start"))
	}
	if err != nil {
		return editorChange{}, err
	}
	return e.testPlayed(party), nil
}

// testPartyRead is the party window's choice as test_play reports it: the
// kind of hero, the rows, each card with its choice, and the Standard switch.
func (e *MapEditor) testPartyRead(p *testPartyPrompt) map[string]any {
	rows := []map[string]any{}
	for _, r := range p.rows {
		rows = append(rows, map[string]any{"row": r.Profile, "label": e.plainWord(r.Label)})
	}
	cards := []map[string]any{}
	for i, m := range e.TestPartyChoice() {
		card := p.cards[i]
		offered, with := []string{}, []string{}
		for k, r := range p.rows {
			if card.Offered[k] {
				offered = append(offered, r.Profile)
			}
			if m.Rows[k] && card.Offered[k] {
				with = append(with, r.Profile)
			}
		}
		cards = append(cards, map[string]any{"card": testPartyKey(card), "name": e.mcpDisplay(card.Name), "plays": m.On, "rows": with, "offered": offered})
	}
	out := map[string]any{"hero": p.hero, "rows": rows, "cards": cards}
	if p.declared {
		out["standard"] = !e.testPartyCustom
	}
	return out
}

// testPlayed is a test play's result: the map stays as it was.
func (e *MapEditor) testPlayed(party map[string]any) editorChange {
	detail := map[string]any{"played": true}
	if party != nil {
		detail["party"] = party
	}
	return editorChange{detail: detail}
}

// readSearch is the search field's (Ctrl+F) hit list as data.
func (e *MapEditor) readSearch(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ Text string }](raw, editorCommandArgs("search"))
	if err != nil {
		return nil, err
	}
	if e.doc == nil {
		return nil, fmt.Errorf("no map is open")
	}
	hits := []map[string]any{}
	for _, m := range e.searchHitsOf(a.Text) {
		hit := map[string]any{"category": m.row.of, "label": e.mcpDisplay(searchItemLabel(m.row.of, m.text, e.word))}
		switch g := m.row.group; {
		case g.set:
			hit["group"] = map[string]any{"player": g.player, "group": g.group, "units": len(g.members)}
		case m.row.record >= 0 && m.row.record < len(e.doc.Records):
			r := e.doc.Records[m.row.record]
			hit["record"] = RecordRef{Kind: r.Kind, Index: r.Index}
		}
		hits = append(hits, hit)
	}
	return map[string]any{"hits": hits}, nil
}
