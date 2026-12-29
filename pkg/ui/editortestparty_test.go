package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/render/terrain"
	"againrom/pkg/words"
)

// partyEdits is a host that offers cards, the same for every kind of hero
// unless byHero says otherwise, and records each chosen party.
type partyEdits struct {
	mapPanelEdits
	cards  []TestPlayCard
	rows   []TestPlayRow
	byHero func(hero int) []TestPlayCard
	heroes []int
	chosen [][]TestPlayMember
}

func (p *partyEdits) TestPlayRows() []TestPlayRow {
	if p.rows != nil {
		return p.rows
	}
	return testRows()
}
func (p *partyEdits) TestPlayCards(hero int) []TestPlayCard {
	if p.byHero != nil {
		return p.byHero(hero)
	}
	return p.cards
}
func (p *partyEdits) TestPlayParty(hero int, choice []TestPlayMember) (string, error) {
	p.heroes, p.chosen = append(p.heroes, hero), append(p.chosen, choice)
	return "Test play: the game opens mission 21", nil
}

func partyCards() []TestPlayCard {
	face := image.NewRGBA(image.Rect(0, 0, 32, 40))
	return []TestPlayCard{{Hero: true, Offered: offered(true, false)}, {Name: "Mage", Key: "npc22", Portrait: face, Offered: offered(true, false)}, {Name: "Monk", Key: "npc23", Offered: offered(false, false)},
		{Name: "Prisoner", Key: "npc24", Offered: offered(true, false)}, {Name: "Brian", Key: "npc25", Offered: offered(false, false)}, {Name: "Rood Glaen", Key: "npc26", Offered: offered(true, false)}}
}

func partyEditor(t *testing.T, p *partyEdits, lang string) *MapEditor {
	t.Helper()
	open := func(source string) (*InspectionDocument, error) {
		v, err := NewViewer("editor", terrain.Grid{Width: 50, Height: 50, Tiles: make([]uint16, 2500)}, &terrain.Tileset{})
		if err != nil {
			return nil, err
		}
		return &InspectionDocument{Viewer: v, Source: source, Width: 50, Height: 50, SourceBytes: []byte("map"), Edits: p}, nil
	}
	e := NewMapEditor(panelFont(), nil, open)
	e.SetWords(words.For(lang))
	e.Layout(1024, 768)
	if err := e.Open("scenario/10.alm"); err != nil {
		t.Fatal(err)
	}
	return e
}

func partyClick(t *testing.T, e *MapEditor, row, card int) {
	t.Helper()
	r, ok := e.FindControl(ControlQuery{Role: ControlPromptGridCell, N: row, K: card})
	if !ok {
		t.Fatalf("row %d of card %d takes no press", row, card)
	}
	editorClickAt(e, r.Min.Add(r.Size().Div(2)), time.Now())
}

// F5 asks who plays the map: six cards, the hero alone at first; a click
// switches a card and its boxes, Start plays with exactly the choice, Cancel
// plays nothing and the next window starts from the last choice.
func TestTestPlayAsksWhoPlaysTheMap(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			book := words.For(lang)
			p := &partyEdits{mapPanelEdits: mapPanelEdits{facts: playable()}, cards: partyCards()}
			e := partyEditor(t, p, lang)
			if err := e.Key("testplay"); err != nil {
				t.Fatal(err)
			}
			if !e.TestPartyOpen() || p.plays != 0 || len(p.chosen) != 0 {
				t.Fatalf("F5 did not ask: prompt %+v, %d plays", e.prompt, p.plays)
			}
			s, _ := e.promptSpec()
			g := s.Grid
			if s.Title != book.Text("editor.testparty.title") || g == nil || g.Cols != 6 || len(g.Cells) != 24 || len(s.Notes) != 0 {
				t.Fatalf("window %q: grid %+v notes %q", s.Title, g, s.Notes)
			}
			wantHeads := []string{book.Text("editor.testparty.hero"), "Mage", "Monk", "Prisoner", "Brian", "Rood Glaen"}
			wantRows := []string{book.Text("editor.testparty.plays"), book.Text("editor.testparty.skills"), book.Text("editor.testparty.spells"), book.Text("editor.testparty.best")}
			if !slices.Equal(g.ColHeads, wantHeads) || !slices.Equal(g.RowHeads, wantRows) || s.Buttons[0] != book.Text("editor.testparty.start") {
				t.Fatalf("heads %q rows %q buttons %q", g.ColHeads, g.RowHeads, s.Buttons)
			}
			if g.Cells[1].Icon == nil || g.Cells[0].Icon != nil || g.Cells[0].Label != wantHeads[0] {
				t.Fatalf("the portrait box: mage %+v hero %+v", g.Cells[1], g.Cells[0])
			}
			if want := []TestPlayMember{tpm(true, false, false, false), {}, {}, {}, {}, {}}; !slices.Equal(e.TestPartyChoice(), want) || s.Disabled[testPartyStart] {
				t.Fatalf("the first choice is %+v, Start off %v", e.TestPartyChoice(), s.Disabled)
			}
			// A card whose character does not cast has no spells box.
			for card, c := range p.cards {
				if _, ok := e.FindControl(ControlQuery{Role: ControlPromptGridCell, N: testPartyRowSpells, K: card}); ok != c.Offered[rowSpells] {
					t.Fatalf("card %d: spells box %t, caster %t", card, ok, c.Offered[rowSpells])
				}
			}
			partyClick(t, e, testPartyRowPlays, 1)
			partyClick(t, e, testPartyRowSkills, 1)
			partyClick(t, e, testPartyRowSpells, 1)
			partyClick(t, e, testPartyRowPlays, 4)
			partyClick(t, e, testPartyRowSkills, 0)
			want := []TestPlayMember{tpm(true, true, false, false), tpm(true, true, true, false), {}, {}, tpm(true, false, false, false), {}}
			if !slices.Equal(e.TestPartyChoice(), want) || !e.TestPartyOpen() {
				t.Fatalf("after the clicks the choice is %+v", e.TestPartyChoice())
			}
			if s, _ = e.promptSpec(); !s.Grid.Cells[1].Pressed || !s.Grid.Cells[1].Ticked || !s.Grid.Cells[6].Ticked || s.Grid.Cells[2].Pressed {
				t.Fatalf("the boxes do not show the choice: %+v", s.Grid.Cells[:8])
			}
			_ = e.Key("escape")
			if e.prompt.open() || len(p.chosen) != 0 || p.plays != 0 {
				t.Fatal("Cancel played the map or left the window open")
			}
			_ = e.Key("testplay")
			if !slices.Equal(e.TestPartyChoice(), want) {
				t.Fatalf("the second window starts from %+v", e.TestPartyChoice())
			}
			start, _ := e.controlPromptButtonRect(testPartyStart)
			editorClickAt(e, start.Min.Add(start.Size().Div(2)), time.Now())
			if e.prompt.open() || len(p.chosen) != 1 || !slices.Equal(p.chosen[0], want) || p.plays != 0 || !strings.HasPrefix(e.Message(), "Test play:") {
				t.Fatalf("Start: chosen %+v, message %q", p.chosen, e.Message())
			}
			// With nobody chosen Start takes no press and Enter plays nothing.
			_ = e.Key("testplay")
			for _, card := range []int{0, 1, 4} {
				partyClick(t, e, testPartyRowPlays, card)
			}
			if s, _ = e.promptSpec(); !s.Disabled[testPartyStart] {
				t.Fatal("Start takes a press with nobody chosen")
			}
			start, _ = e.controlPromptButtonRect(testPartyStart)
			editorClickAt(e, start.Min.Add(start.Size().Div(2)), time.Now())
			_ = e.Key("enter")
			if !e.TestPartyOpen() || len(p.chosen) != 1 {
				t.Fatalf("an empty party played: %+v", p.chosen)
			}
			partyClick(t, e, testPartyRowPlays, 5)
			_ = e.Key("enter")
			if e.prompt.open() || len(p.chosen) != 2 || !p.chosen[1][5].On || p.chosen[1][0].On {
				t.Fatalf("Enter: chosen %+v", p.chosen)
			}
		})
	}
}

// The party window holds the warnings the notice before a test play lists,
// what they mean behind its title's (?), and a host that offers no cards
// keeps the notice.
func TestThePartyWindowHoldsTheNoticeLines(t *testing.T) {
	f, rows := endless()
	p := &partyEdits{mapPanelEdits: mapPanelEdits{facts: f, rows: rows}, cards: partyCards()}
	e := partyEditor(t, p, "en")
	_ = e.Key("testplay")
	s, _ := e.promptSpec()
	if notes := strings.Join(s.Notes, " / "); !e.TestPartyOpen() || !strings.HasPrefix(notes, "Start point:") || !strings.Contains(notes, "Victory:") ||
		!strings.Contains(s.TitleHelp, e.word("editor.notice.testplay.help")) {
		t.Fatalf("the window's notes: %q help %q", s.Notes, s.TitleHelp)
	}
	_ = e.Key("enter")
	if e.prompt.open() || len(p.chosen) != 1 {
		t.Fatalf("Start after the lines: prompt %+v, chosen %+v", e.prompt, p.chosen)
	}
	p.cards = nil
	_ = e.Key("testplay")
	if e.prompt.kind != promptNotice || p.plays != 0 {
		t.Fatalf("a host with no cards: prompt %+v", e.prompt)
	}
	_ = e.Key("enter")
	if p.plays != 1 || len(p.chosen) != 1 {
		t.Fatalf("Continue: %d plays, chosen %+v", p.plays, p.chosen)
	}
}

// The window names the kind of hero its cards stand beside. A press on that
// button takes the next kind the host offers cards for, the cards change
// with it, a spells tick stays remembered but unshown and unplayed on a card
// that no longer casts, Start plays for the kind shown, and the next window
// opens on it.
func TestThePartyWindowNamesTheHeroKind(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			book := words.For(lang)
			p := &partyEdits{mapPanelEdits: mapPanelEdits{facts: playable()}}
			p.byHero = func(hero int) []TestPlayCard {
				switch hero {
				case 0:
					return []TestPlayCard{{Hero: true, Offered: offered(false, false)}, {Name: "Reniesta", Key: "npc22", Offered: offered(true, false)}}
				case 2:
					return []TestPlayCard{{Hero: true, Offered: offered(true, false)}, {Name: "Danath", Key: "npc22", Offered: offered(false, false)}}
				case 3:
					return []TestPlayCard{{Hero: true, Offered: offered(true, false)}, {Name: "Naira", Key: "npc22", Offered: offered(false, false)}}
				}
				return nil
			}
			e := partyEditor(t, p, lang)
			_ = e.Key("testplay")
			label := func(hero int) string {
				return book.Text("editor.testparty.hero") + ": " + book.Text(testPartyKinds[hero])
			}
			s, _ := e.promptSpec()
			if e.TestPartyHero() != 0 || len(s.Buttons) != 3 || s.Buttons[testPartyKind] != label(0) || s.Grid.ColHeads[1] != "Reniesta" {
				t.Fatalf("the first window: kind %d, buttons %q, heads %q", e.TestPartyHero(), s.Buttons, s.Grid.ColHeads)
			}
			if _, ok := e.FindControl(ControlQuery{Role: ControlPromptGridCell, N: testPartyRowSpells, K: 0}); ok {
				t.Fatal("a fighter hero has a spells box")
			}
			partyClick(t, e, testPartyRowPlays, 1)
			partyClick(t, e, testPartyRowSpells, 1)
			next := func() {
				r, _ := e.controlPromptButtonRect(testPartyKind)
				editorClickAt(e, r.Min.Add(r.Size().Div(2)), time.Now())
			}
			// The host offers nothing for a female fighter: the press passes her.
			next()
			s, _ = e.promptSpec()
			want := []TestPlayMember{tpm(true, false, false, false), tpm(true, false, false, false)}
			if e.TestPartyHero() != 2 || s.Buttons[testPartyKind] != label(2) || s.Grid.ColHeads[1] != "Danath" ||
				!slices.Equal(e.TestPartyChoice(), []TestPlayMember{tpm(true, false, false, false), tpm(true, false, true, false)}) || s.Grid.Cells[2*2+1].Ticked {
				t.Fatalf("after the press: kind %d, buttons %q, heads %q, choice %+v", e.TestPartyHero(), s.Buttons, s.Grid.ColHeads, e.TestPartyChoice())
			}
			if _, ok := e.FindControl(ControlQuery{Role: ControlPromptGridCell, N: testPartyRowSpells, K: 1}); ok {
				t.Fatal("the fighter companion has a spells box")
			}
			_ = e.Key("enter")
			if len(p.heroes) != 1 || p.heroes[0] != 2 || !slices.Equal(p.chosen[0], want) {
				t.Fatalf("Start played for kinds %v with %+v", p.heroes, p.chosen)
			}
			_ = e.Key("testplay")
			if e.TestPartyHero() != 2 {
				t.Fatalf("the next window opens on kind %d", e.TestPartyHero())
			}
			next()
			next()
			if s, _ = e.promptSpec(); e.TestPartyHero() != 0 || s.Grid.ColHeads[1] != "Reniesta" {
				t.Fatalf("the round ends on kind %d, heads %q", e.TestPartyHero(), s.Grid.ColHeads)
			}
		})
	}
}

// At the least window a name wider than its card stands whole on two lines,
// in both languages; a window wide enough keeps one line.
func TestThePartyWindowShowsALongNameWhole(t *testing.T) {
	names := map[string]string{"en": "Rood Glaen", "ru": "\x90\xe3\xa4 \x83\xab\xa0\xed\xad"}
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			cards := partyCards()
			cards[5].Name = names[lang]
			p := &partyEdits{mapPanelEdits: mapPanelEdits{facts: playable()}, cards: cards}
			e := partyEditor(t, p, lang)
			// The body font is about as wide as the install's: nine pixels a letter.
			body := panelFont()
			for k := range body.Glyphs {
				body.Glyphs[k].Advance = 8
			}
			// The install's fonts hold a letter in one byte, as the host's text does.
			e.hostText = func(s string) string {
				var b []byte
				for _, r := range s {
					if r >= 0x80 {
						r = 0x80 + r%0x40
					}
					b = append(b, byte(r))
				}
				return string(b)
			}
			body = e.face(body)
			e.body = body
			for _, size := range []image.Point{{640, 480}, {1280, 960}} {
				e.Layout(size.X, size.Y)
				_ = e.Key("testplay")
				s, _ := e.promptSpec()
				l := layoutPopup(s, e.font, body)
				if !l.Rect.In(image.Rectangle{Max: size}) || len(l.GridColHeads) != len(cards) {
					t.Fatalf("%v: the window %v holds %d heads", size, l.Rect, len(l.GridColHeads))
				}
				for c, r := range l.GridColHeads {
					name := s.Grid.ColHeads[c]
					lines := headLines(body, name, r.Dx()-4)
					if strings.Join(lines, " ") != name || r.Dy() < len(lines)*fontHeight(body, 15) {
						t.Fatalf("%v: head %q is %q in a row %d high", size, name, lines, r.Dy())
					}
					for _, line := range lines {
						if body.Advance(line) > r.Dx()-4 || editorClip(body, line, r.Dx()-4) != line {
							t.Fatalf("%v: line %q of %q is %d wide in %d", size, line, name, body.Advance(line), r.Dx()-4)
						}
					}
					if narrow := size.X == 640; c == 5 && (len(lines) == 2) != narrow {
						t.Fatalf("%v: the long name takes %d lines (%d wide in %d)", size, len(lines), body.Advance(name), r.Dx()-4)
					}
				}
				_ = e.Key("escape")
			}
		})
	}
}

// twoGames is a window's host of two games.
type twoGames struct {
	GameHost
	now string
}

func (g *twoGames) Games() []string { return []string{"rom1", "rom2"} }
func (g *twoGames) GameNow() string { return g.now }

// Both games name their cards alike, and each keeps its own party, hero kind
// and Standard/Custom switch. What an older profile held at the top is taken
// over once for every other game, and changes in one game do not move another.
func TestThePartyOfEachGameIsItsOwn(t *testing.T) {
	g := &twoGames{now: "rom2"}
	e := &MapEditor{gameHost: g, testPartyKept: map[string]map[string]int{"npc24": {testPartyOnKey: 1}}}
	e.prompt.party = &testPartyPrompt{}
	card := TestPlayCard{Key: "npc24"}
	if e.testPartyMember(card).On {
		t.Fatal("the second game takes the first game's party")
	}
	e.testPartyKeep(testPartyHeroKey, TestPlayMember{On: false})
	hero := TestPlayCard{Hero: true}
	if e.testPartyMember(hero).On {
		t.Fatal("the second game forgets its hero")
	}
	if g.now = "rom1"; !e.testPartyMember(card).On || !e.testPartyMember(hero).On {
		t.Fatal("the first game lost the party the profile held")
	}

	var file []byte
	save := func(b []byte) error { file = append([]byte(nil), b...); return nil }
	d := &declaredEdits{partyEdits{mapPanelEdits: mapPanelEdits{facts: playable()}, byHero: kindCards}}
	ed := partyEditor(t, &d.partyEdits, "en")
	ed.doc.Edits = d
	ed.SetGameHost(g)
	old := []byte(`{"testparty":{"hero":2,"custom":true,"cards":{"npc24":{"on":true}}}}`)
	ed.SetPanelProfile(old, nil, save)

	// Both games inherit the older profile's hero and switch at reading.
	_ = ed.Key("testplay")
	if s, _ := ed.promptSpec(); ed.TestPartyHero() != 2 || s.Disabled[testPartyKind] {
		t.Fatalf("rom1 from old profile: hero %d, disabled %v", ed.TestPartyHero(), s.Disabled)
	}
	partyNextKind(ed)
	partyPressMode(ed)
	_ = ed.Key("escape")

	// Switching to the second game within the run keeps its inherited values.
	g.now = "rom2"
	_ = ed.Key("testplay")
	if s, _ := ed.promptSpec(); ed.TestPartyHero() != 2 || s.Disabled[testPartyKind] {
		t.Fatalf("rom2 after rom1 edit: hero %d, disabled %v", ed.TestPartyHero(), s.Disabled)
	}
	partyNextKind(ed)
	partyNextKind(ed)
	_ = ed.Key("escape")

	// Switching back to the first game keeps its own values.
	g.now = "rom1"
	_ = ed.Key("testplay")
	if s, _ := ed.promptSpec(); ed.TestPartyHero() != 3 || !s.Disabled[testPartyKind] {
		t.Fatalf("rom1 after rom2 edit: hero %d, disabled %v", ed.TestPartyHero(), s.Disabled)
	}
	_ = ed.Key("escape")

	// Saved profile holds both games apart and reloads into a fresh editor.
	got := readPanelProfile(file, nil)
	if got.partyHero != 3 || got.partyCustom || got.partyGames["rom2"] != (testPartyGame{hero: 0, custom: true}) {
		t.Fatalf("saved profile: hero=%d custom=%v games=%+v", got.partyHero, got.partyCustom, got.partyGames)
	}
	g2 := &twoGames{now: "rom1"}
	d2 := &declaredEdits{partyEdits{mapPanelEdits: mapPanelEdits{facts: playable()}, byHero: kindCards}}
	again := partyEditor(t, &d2.partyEdits, "en")
	again.doc.Edits = d2
	again.SetGameHost(g2)
	again.SetPanelProfile(file, nil, save)
	if again.TestPartyHero() != 3 || again.testPartySettings().custom {
		t.Fatalf("reloaded rom1: %+v", again.testPartySettings())
	}
	g2.now = "rom2"
	if again.TestPartyHero() != 0 || !again.testPartySettings().custom {
		t.Fatalf("reloaded rom2: %+v", again.testPartySettings())
	}

	// An out-of-range hero for the second game falls back to a man fighter.
	bad := []byte(`{"testparty":{"hero":2,"custom":true,"games":{"rom2":{"hero":9,"custom":false}}}}`)
	again.SetPanelProfile(bad, nil, save)
	if again.TestPartyHero() != 0 || again.testPartySettings().custom {
		t.Fatalf("rom2 with bad hero: %+v", again.testPartySettings())
	}
	g2.now = "rom1"
	if again.TestPartyHero() != 2 || !again.testPartySettings().custom {
		t.Fatalf("rom1 with rom2 bad hero: %+v", again.testPartySettings())
	}

	// MCP test_play reads and writes the active game's hero and Standard switch.
	g2.now = "rom2"
	stdFalse := false
	ch, err := again.commandTestPlay(testPlayCall{hero: 3, heroSet: true, standard: &stdFalse})
	if err != nil {
		t.Fatalf("commandTestPlay rom2 custom: %v", err)
	}
	party := ch.detail["party"].(map[string]any)
	if party["hero"] != 3 || party["standard"] != false || again.TestPartyHero() != 3 || !again.testPartySettings().custom {
		t.Fatalf("commandTestPlay rom2 custom = %+v, settings %+v", party, again.testPartySettings())
	}
	stdTrue := true
	ch, err = again.commandTestPlay(testPlayCall{standard: &stdTrue})
	if err != nil {
		t.Fatalf("commandTestPlay rom2 standard: %v", err)
	}
	party = ch.detail["party"].(map[string]any)
	if party["standard"] != true || again.testPartySettings().custom {
		t.Fatalf("commandTestPlay rom2 standard = %+v, settings %+v", party, again.testPartySettings())
	}
	g2.now = "rom1"
	if again.TestPartyHero() != 2 || !again.testPartySettings().custom {
		t.Fatalf("rom1 after rom2 commandTestPlay: %+v", again.testPartySettings())
	}
}
