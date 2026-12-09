package game

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// nestedRowRead is a row of read_<page> with the rows under it.
type nestedRowRead struct {
	Key, Group string
	Fields     []modFieldRead
	Rows       []nestedRowRead
}

// nestedPageRead is read_<page>'s answer of a page whose rows stand under
// rows, and each row by its key with the key of the row it stands under.
type nestedPageRead struct {
	Page   string
	Fields []modFieldRead
	Rows   []nestedRowRead
	rows   map[string]nestedRowRead
	under  map[string]string
}

func (h modHarness) nestedRead(t *testing.T, scope string) nestedPageRead {
	t.Helper()
	r := h.must("read_"+pageName(scope), map[string]any{"verbose": true})
	var out nestedPageRead
	if err := json.Unmarshal([]byte(r.Content[0].Text), &out); err != nil {
		t.Fatal(err)
	}
	out.rows, out.under = map[string]nestedRowRead{}, map[string]string{}
	var walk func(rows []nestedRowRead, parent string)
	walk = func(rows []nestedRowRead, parent string) {
		for _, r := range rows {
			if _, twice := out.rows[r.Key]; twice {
				t.Fatalf("read_%s gives row %s twice", scope, r.Key)
			}
			out.rows[r.Key], out.under[r.Key] = r, parent
			walk(r.Rows, r.Key)
		}
	}
	walk(out.Rows, "")
	return out
}

// pageName is the name of the page of rows of scope, which its tools take.
func pageName(scope string) string {
	p, _ := ui.ModRowPageOf(scope)
	return p.Name()
}

// value is field key of row of the read.
func (r nestedPageRead) value(t *testing.T, row, key string) string {
	t.Helper()
	for _, f := range r.rows[row].Fields {
		if f.Key == key {
			return f.Value
		}
	}
	t.Fatalf("read_%s row %s has no field %s: %+v", r.Page, row, key, r.rows[row].Fields)
	return ""
}

// nestedReadShowsPage checks read_<page> against the page's own fields:
// every field of a row stands in that row, under the row the page's kinds
// name as its parent, with the value the page shows, a text of one language
// in every language the page holds.
func nestedReadShowsPage(t *testing.T, h modHarness, scope string) nestedPageRead {
	t.Helper()
	read := h.nestedRead(t, scope)
	page, _ := pageScope(scope)
	kinds := page.rows.shape()
	seen := map[string]bool{}
	for _, f := range h.edits().WorkspaceFields(scope) {
		at, ok := ui.ModRowOf(f.Key, kinds)
		if !ok || at.Field == "" {
			continue
		}
		seen[at.Row] = true
		r, ok := read.rows[at.Row]
		switch {
		case !ok:
			t.Fatalf("read_%s has no row %s", scope, at.Row)
		case r.Group != f.Group:
			t.Fatalf("read_%s row %s is in group %q, the page shows %q", scope, at.Row, r.Group, f.Group)
		}
		if _, shown := read.rows[at.Parent]; shown && read.under[at.Row] != at.Parent {
			t.Fatalf("read_%s row %s stands under %q, not %s", scope, at.Row, read.under[at.Row], at.Parent)
		}
		want := map[string]string{at.Field: pageShown(f)}
		base := strings.TrimSuffix("."+at.Field, "."+strings.ToLower(f.Tag))
		for l, v := range f.Langs {
			want[strings.TrimPrefix(base+"."+l, ".")] = v
		}
		for key, v := range want {
			if got := read.value(t, at.Row, key); got != v {
				t.Fatalf("read_%s %s.%s = %q, the page holds %q", scope, at.Row, key, got, v)
			}
		}
	}
	if len(seen) != len(read.rows) || len(seen) == 0 {
		t.Fatalf("read_%s gives %d rows, the page shows %d", scope, len(read.rows), len(seen))
	}
	return read
}

// pageWrite writes rows to the page of scope as one undo step that one undo
// takes back and a redo makes again.
func pageWrite(t *testing.T, h modHarness, scope string, rows []any) map[string]any {
	t.Helper()
	s := h.edits()
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	r := commandReport(t, h.must("write_"+pageName(scope), map[string]any{"rows": rows}))
	if s = h.edits(); len(s.undoWorkspace) != steps+1 {
		t.Fatalf("write_%s took %d undo steps", scope, len(s.undoWorkspace)-steps)
	}
	after := workspaceBytes(s.workspace)
	h.must("undo", map[string]any{})
	if !bytes.Equal(before, workspaceBytes(h.edits().workspace)) {
		t.Fatalf("one undo did not take write_%s back", scope)
	}
	h.must("redo", map[string]any{})
	if !bytes.Equal(after, workspaceBytes(h.edits().workspace)) {
		t.Fatalf("redo did not make write_%s again", scope)
	}
	return r
}

// pageRefuses is a write the page refuses with words, the mod and its
// history as they were.
func pageRefuses(t *testing.T, h modHarness, scope, words string, rows []any) {
	t.Helper()
	s := h.edits()
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	if msg := toolError(t, h.tool("write_"+pageName(scope), map[string]any{"rows": rows})); !strings.Contains(msg, words) {
		t.Fatalf("write_%s refused with %q, want the page's %q", scope, msg, words)
	}
	if s = h.edits(); !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatalf("the refused write_%s changed the mod or its history", scope)
	}
}

// The Towns page reads whole, each tavern offer among its town's rows and
// its talk in both languages; one write changes an offer's talk and moves
// another to a chapter (a new key), adds an offer and drops one as one undo
// step, and the saved mod loads as written; a town name the page refuses
// changes nothing; a talk written in one language leaves the other as it
// was.
func TestReadWriteTownsPage(t *testing.T) {
	e, _, dir := handoutEditFixture(t, "english", "", [2]string{"dialogs/words.toml", "[[node]]\nid = 1\nspeaker = 7\nen = \"The ford is held.\"\n"})
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, dir: dir, tool: tool, must: must}
	h.x = h.edits().inspector
	scope := ui.ModTownsScope
	adds(scope, "add", "5", "add", "6", "add", "8")(t, h)
	offerOf := func(npc int) (string, town.OfferRow) {
		for _, o := range h.edits().workspace.Project.Towns {
			if o.Row.NPC == npc {
				return strings.TrimSuffix(townsOfferName(town.TavernTable.Key(o.Row)), "."), o.Row
			}
		}
		t.Fatalf("no offer of %d", npc)
		return "", town.OfferRow{}
	}
	kept, _ := offerOf(5)
	moved, _ := offerOf(6)
	dropped, _ := offerOf(8)
	read := nestedReadShowsPage(t, h, scope)
	if _, at, _ := strings.Cut(kept, "."); read.under[kept] != "town."+strings.Split(at, ".")[0] {
		t.Fatalf("offer %s stands under %q", kept, read.under[kept])
	}
	r := pageWrite(t, h, scope, []any{row(kept, "talk.en", "Words of the tavern"), row(moved, "chapter", "20"),
		newRow("add", "9"), map[string]any{"key": dropped, "remove": true}})
	added, _ := offerOf(9)
	moved, chapter := offerOf(6)
	if got := r["rows"].([]any); got[0] != kept || got[1] != moved || got[2] != added || got[3] != "" || chapter.Chapter() != 20 {
		t.Fatalf("the write names its rows %v, the offer of 6 is in chapter %d", got, chapter.Chapter())
	}
	read = nestedReadShowsPage(t, h, scope)
	if _, ok := read.rows[dropped]; ok || read.under[added] == "" || read.value(t, kept, "talk.en") != "Words of the tavern" {
		t.Fatalf("read_towns after the write: %+v", read.Rows)
	}
	pageRefuses(t, h, scope, "glyph", []any{row(kept, "talk.en", "Other words"), row("town.1", "name", "Harbor")})
	ru := read.value(t, kept, "talk.ru")
	pageWrite(t, h, scope, []any{row(kept, "talk.ru", "Слова таверны")})
	if read = h.nestedRead(t, scope); read.value(t, kept, "talk.en") != "Words of the tavern" || read.value(t, kept, "talk.ru") != "Слова таверны" || ru == "Слова таверны" {
		t.Fatalf("a talk written in Russian reads en %q, ru %q", read.value(t, kept, "talk.en"), read.value(t, kept, "talk.ru"))
	}
	// A tavern quest's keys: the mission by its row's key, a talk of the
	// mod's dialogue folder, a when list and a lifetime.
	quest := map[string]string{"missionkey": "first", "talk": "words", "when": `[{ hero = "mage" }]`, "lasts": "1"}
	pageWrite(t, h, scope, []any{row(added, "mission", "first", "talk", "words", "when", quest["when"], "lasts", "1")})
	read = h.nestedRead(t, scope)
	for key, want := range quest {
		if got := read.value(t, added, key); got != want {
			t.Fatalf("read_towns gives %s of %s as %q, want %q", key, added, got, want)
		}
	}
	h.set(t, "package", "save", "")
	_, res := h.loaded(t)
	var offers []string
	for _, o := range res.Towns.Offers {
		name := strings.TrimSuffix(townsOfferName(town.TavernTable.Key(o.Row)), ".")
		offers = append(offers, name)
		if r := o.Row; name == added && (r.MissionKey != "first" || r.Topic != 10 || r.Talk.Name != "words" || len(r.When) != 1 || r.When[0].Hero != town.HeroMage || r.Lasts != 1) {
			t.Fatalf("the mod reader finds the quest row %s as %+v", added, r)
		}
	}
	slices.Sort(offers)
	want := []string{kept, moved, added}
	slices.Sort(want)
	if !slices.Equal(offers, want) {
		t.Fatalf("the mod reader finds offers %v, want %v", offers, want)
	}
	_, talk := offerOf(5)
	path, _ := talkPath(talk)
	for l, words := range map[string]string{"en": "Words of the tavern", "ru": "Слова таверны"} {
		rel, _ := talkFile(h.edits().workspace.Project, l, path)
		if b, err := os.ReadFile(filepath.Join(h.dir, filepath.FromSlash(rel))); err != nil || mod.TalkBody(b) != words {
			t.Fatalf("the saved %s talk of %s is %q: %v", l, kept, b, err)
		}
	}
}

// The Screens page reads whole, each body row under its screen; one write
// changes a screen and a paragraph, adds a paragraph and removes one as one
// undo step, and the saved mod loads as written; removing the last
// paragraph of a screen is refused and changes nothing; a paragraph written
// in one language leaves the other as it was.
func TestReadWriteScreensPage(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	scope := ui.ModScreensScope
	adds(scope, screensAddKey, "", screensAddKey, "", "screen.0.addline", "")(t, h)
	read := nestedReadShowsPage(t, h, scope)
	if read.under["screen.0.text.2"] != "screen.0" || read.under["screen.1.text.1"] != "screen.1" {
		t.Fatalf("read_screens stands its paragraphs under %v", read.under)
	}
	r := pageWrite(t, h, scope, []any{row("screen.0", "title.en", "Facts"), row("screen.1.text.1", "en", "First paragraph"),
		newRow("screen.1.addline", "", "en", "Second paragraph"), map[string]any{"key": "screen.0.text.1", "remove": true}})
	if got := r["rows"].([]any); got[0] != "screen.0" || got[1] != "screen.1.text.1" || got[2] != "screen.1.text.2" || got[3] != "" {
		t.Fatalf("the write names its rows %v", got)
	}
	read = nestedReadShowsPage(t, h, scope)
	if _, ok := read.rows["screen.0.text.2"]; ok || read.value(t, "screen.1.text.2", "en") != "Second paragraph" {
		t.Fatalf("read_screens after the write: %+v", read.Rows)
	}
	pageRefuses(t, h, scope, h.x.word("editor.screens.err.last"), []any{row("screen.1.text.2", "en", "Changed"),
		map[string]any{"key": "screen.0.text.1", "remove": true}})
	ru := read.value(t, "screen.1.text.1", "ru")
	pageWrite(t, h, scope, []any{row("screen.1.text.1", "ru", "Первый абзац")})
	if read = h.nestedRead(t, scope); read.value(t, "screen.1.text.1", "en") != "First paragraph" || read.value(t, "screen.1.text.1", "ru") != "Первый абзац" || ru == "Первый абзац" {
		t.Fatalf("a paragraph written in Russian reads en %q, ru %q", read.value(t, "screen.1.text.1", "en"), read.value(t, "screen.1.text.1", "ru"))
	}
	h.set(t, "package", "save", "")
	entry, res := h.loaded(t)
	sc := res.Screens.Screens
	if len(sc) != 2 || sc[0].Title != "Facts" || len(sc[0].Paragraphs) != 1 || !slices.Equal(sc[1].Paragraphs, []string{"First paragraph", "Second paragraph"}) {
		t.Fatalf("the mod reader finds screens %+v", sc)
	}
	ruRes, err := modrt.Load([]mod.Entry{entry}, "rom1-ru", nil, modrt.Options{})
	if err != nil || len(ruRes.Screens.Screens) != 2 || ruRes.Screens.Screens[1].Paragraphs[0] != "Первый абзац" {
		t.Fatalf("the Russian game's mod reader finds %+v: %v", ruRes.Screens.Screens, err)
	}
}
