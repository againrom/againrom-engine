package game

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/locale"
	"againrom/pkg/savename"
	"againrom/pkg/ui"
)

func TestSecondSaveSlotTakesTheSmallestUnusedNumber(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		listed []string
		want   string
	}{
		{nil, "game0000.sav"},
		{[]string{"game0000.sav", "game0001.sav", "game0003.sav"}, "game0002.sav"},
		{[]string{"GAME0000.SAV", "game0002.sav"}, "game0001.sav"},
		// Characters 4..7 that are not four digits use no number.
		{[]string{"gamex000.sav", "game12.sav", "game0000.sav"}, "game0001.sav"},
	} {
		if got := secondSaveSlot(dir, "", tc.listed); got != tc.want {
			t.Errorf("listed %q: slot %q, want %q", tc.listed, got, tc.want)
		}
	}
	// An unlisted file that holds a number is never the slot.
	if err := os.WriteFile(filepath.Join(dir, "game0000.sav"), []byte("not a save"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := secondSaveSlot(dir, "", nil); got != "game0001.sav" {
		t.Fatalf("slot over an unlisted file: %q", got)
	}
	// 9998 and 9999 are never chosen.
	var all []string
	for n := 0; n < 9998; n++ {
		all = append(all, fmt.Sprintf("game%04d.sav", n))
	}
	if got := secondSaveSlot(dir, "", all); got != "" {
		t.Fatalf("full slot range answered %q", got)
	}
}

// Every new save takes its number from one list, which ends below the restore
// points' game9998 and game9999.
func TestNewSaveNumbersEndBelowTheRestorePoints(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"game0000.savx", "Game0002.SAV", "game0003.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	free := freeSaveNumbers(dir, []string{"game0004.sav"})
	if len(free) != 9998-3 || !reflect.DeepEqual(free[:3], []int{1, 3, 5}) || free[len(free)-1] != 9997 {
		t.Fatalf("%d free numbers, from %v to %d", len(free), free[:3], free[len(free)-1])
	}
	if got := numberedSaveSlot(dir, "", nil); got != "game0001.sav" {
		t.Fatalf("the save page takes %q", got)
	}
	if name, err := (SaveStore{Dir: dir}).WriteOriginal("", labelledSave(3, "x")); err != nil || name != "game0001.sav" {
		t.Fatalf("the store takes %q, %v", name, err)
	}
}

func TestSecondSaveSlotNamesTheFileByTheTypedLabel(t *testing.T) {
	dir := t.TempDir()
	if got := secondSaveSlot(dir, "Camp fire", nil); got != "Camp fire.sav" {
		t.Fatalf("slot %q", got)
	}
	if got := secondSaveSlot(dir, "Привал у реки", nil); got != "Привал у реки.sav" {
		t.Fatalf("Cyrillic slot %q", got)
	}
	for _, tc := range []struct{ label, want string }{
		{`a<b>c:d"e/f\g|h?i*j`, "a_b_c_d_e_f_g_h_i_j.sav"},
		{"tab	here", "tab_here_.sav"},
		{"name. . ", "name.sav"},
		{"con", "con_.sav"},
		{"NUL", "NUL_.sav"},
		{"Com1", "Com1_.sav"},
		{"lpt9.x", "lpt9_.x.sav"},
		{"com0", "com0_.sav"},
		{"console", "console.sav"},
		{"", "game0000.sav"},
		{"...", "game0000.sav"},
		{"   ", "game0000.sav"},
	} {
		if got := secondSaveSlot(dir, tc.label, nil); got != tc.want {
			t.Errorf("label %q: slot %q, want %q", tc.label, got, tc.want)
		}
	}
	long := secondSaveSlot(dir, strings.Repeat("ж", 300), nil)
	if len(long) > 255 || !utf8.ValidString(long) || !strings.HasSuffix(long, ".sav") || len(long) < 150 {
		t.Fatalf("long label slot has %d bytes, valid %v", len(long), utf8.ValidString(long))
	}
}

// The writer takes every name the Empty Slot gives, for any label the name box
// admits.
func TestSecondSaveSlotNameIsTakenByTheWriter(t *testing.T) {
	dir := t.TempDir()
	for _, label := range []string{strings.Repeat("ж", 60), strings.Repeat("ж", 61), strings.Repeat("ж", 127), " Привал", "\u00a0Привал.\u00a0", "x.sav", "con"} {
		first := secondSaveSlot(dir, label, nil)
		for _, slot := range []string{first, secondSaveSlot(dir, label, []string{first})} {
			base, err := namedSaveBase(slot)
			if err != nil || string(base)+savename.Original != slot {
				t.Errorf("label %q: slot %q is taken as %q, %v", label, slot, base, err)
			}
		}
	}
}

func TestSecondSaveSlotNeverTakesAnExistingOrHiddenName(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Camp.sav", "camp 2.SAV", "Camp 3.txt", "game9998.sav", "Quick save", "Boss.savx"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := secondSaveSlot(dir, "CAMP", []string{"Camp.sav"}); got != "CAMP 3.sav" {
		t.Fatalf("taken name gave %q", got)
	}
	if got := secondSaveSlot(dir, "game9998", nil); got != "game9998 2.sav" {
		t.Fatalf("hidden name gave %q", got)
	}
	if got := secondSaveSlot(dir, "boss", nil); got != "boss 2.sav" {
		t.Fatalf("the name of a .savx save gave %q", got)
	}
	if got := secondSaveSlot(dir, "game9999-rom1", nil); got != "game9999-rom1 2.sav" {
		t.Fatalf("a restore point's name gave %q", got)
	}
	if got := secondSaveSlot(dir, "game9999-river", nil); got != "game9999-river.sav" {
		t.Fatalf("a name no restore point takes gave %q", got)
	}
	hidden := secondSaveHidden()
	for _, h := range hidden {
		if strings.Contains(h, "[") {
			continue // the pattern of many names, no name itself
		}
		base := strings.TrimSuffix(h, savename.Original)
		if got := secondSaveSlot(dir, base, nil); got == h || strings.EqualFold(got, h) {
			t.Fatalf("label %q took hidden name %q", base, got)
		}
	}
}

func TestAnyGameSaveMatchesTheNamePatternWhateverTheContent(t *testing.T) {
	dir := t.TempDir()
	if anyGameSave(dir) || anyGameSave("") || anyGameSave(filepath.Join(dir, "missing")) {
		t.Fatal("an empty or missing directory reported a save")
	}
	for _, name := range []string{"save.sav", "game.txt", "mygame1.sav"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if anyGameSave(dir) {
		t.Fatal("names outside game*.sav reported a save")
	}
	if err := os.WriteFile(filepath.Join(dir, "Game0007.SAV"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !anyGameSave(dir) {
		t.Fatal("game0007.sav with any content is a save file")
	}
	only := t.TempDir()
	if err := os.WriteFile(filepath.Join(only, "game0000.savx"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !anyGameSave(only) {
		t.Fatal("a folder with only a .savx save keeps LOAD locked")
	}
	name, err := (SaveStore{Dir: only}).WriteOriginal("", labelledSave(3, "x"))
	if err != nil || name != "game0001.sav" {
		t.Fatalf("slot beside game0000.savx: %q, %v", name, err)
	}
}

// TestSecondGamePagesAskDeleteInTheQuestionWindow: the second game's Load and
// Save pages draw the card's rectangles and ask their delete and overwrite
// questions in the card's window, with main.txt rows 75 and 76 for answers.
func TestSecondGamePagesAskDeleteInTheQuestionWindow(t *testing.T) {
	p := secondSavePages(&FrontEnd{})
	if p.Save == nil {
		t.Fatal("no save page")
	}
	// The window is 488 by 360 with its 8-pixel shadow (R2-ENGINE-2804).
	if want := image.Rect(80, 44, 560, 396); p.Load.Panel != want || p.Save.Panel != want {
		t.Fatalf("the pages' windows are %v and %v, want %v", p.Load.Panel, p.Save.Panel, want)
	}
	if p.Save.NameBox != image.Rect(120, 112, 528, 136) || p.Save.List != image.Rect(120, 172, 504, 172) ||
		p.Load.List != image.Rect(120, 136, 504, 136) {
		t.Fatalf("name box %v, lists %v and %v", p.Save.NameBox, p.Save.List, p.Load.List)
	}
	for _, b := range []struct {
		page *ui.SavePage
		top  int
	}{{p.Save, 331}, {&p.Load, 352}} {
		for i, want := range []image.Rectangle{
			image.Rect(153, b.top, 250, b.top+24), image.Rect(275, b.top, 372, b.top+24), image.Rect(397, b.top, 494, b.top+24),
		} {
			if b.page.Buttons[i].Rect != want {
				t.Fatalf("page %v button %d at %v, want %v", b.page.Panel, i, b.page.Buttons[i].Rect, want)
			}
		}
	}
	for name, c := range map[string]ui.PageConfirm{"load": p.Load.Confirm, "save": p.Save.Confirm, "overwrite": p.Save.Overwrite} {
		w := c.Window
		if !reflect.DeepEqual(w, savePageQuestion) || w.ShapeSize != image.Pt(288, 160) || !w.FitHeight || w.TextTop != 56 ||
			w.TextBoxLeft != 40 || w.TextWidth != 216 || w.LinePitch != 17 || w.AnswerSize != image.Pt(84, 24) ||
			w.AnswerLeft != 42 || w.AnswerGap != 43 || w.AnswerBottom != 28 || c.Yes != "Yes" || c.No != "No" {
			t.Fatalf("%s page: window %+v, answers %q %q", name, w, c.Yes, c.No)
		}
	}
	for _, tc := range []struct {
		name, id, lang, yes, no string
	}{
		{"english", "0", "english", "Proceed", "Back out"},
		{"russian", "1", "russian", string([]byte{0xc4, 0xe0}), string([]byte{0xcd, 0xe5, 0xf2})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := townTextFS(t, []synth.File{
				{Path: "id", Data: []byte(tc.id)},
				{Path: "text/main.txt", Data: textFile(274, map[int]string{75: tc.yes, 76: tc.no})},
			})
			f := &FrontEnd{}
			f.Archives = &Archives{Containers: src, Base: base.Match{Profile: base.Profile{Game: base.GameROM2, Language: tc.lang}}}
			table := LoadTextTable(src, MainTextPath, f.textCode())
			wantYes, okYes := table.At(75)
			wantNo, okNo := table.At(76)
			if !okYes || !okNo || wantYes == "" || wantNo == "" {
				t.Fatalf("main.txt rows 75 and 76 absent: %q %q", wantYes, wantNo)
			}
			if tc.id == "1" && (wantYes == tc.yes || wantNo == tc.no) {
				t.Fatalf("Russian rows were not converted by the text reader: %q %q", wantYes, wantNo)
			}
			pages := secondSavePages(f)
			for name, c := range map[string]ui.PageConfirm{"load": pages.Load.Confirm, "save": pages.Save.Confirm, "overwrite": pages.Save.Overwrite} {
				if c.Yes != wantYes || c.No != wantNo {
					t.Fatalf("%s page answers %q %q, want %q %q", name, c.Yes, c.No, wantYes, wantNo)
				}
			}
		})
	}
}

func TestSecondSavePageNameLimitFollowsTheInstallLanguage(t *testing.T) {
	want := map[string]int{"english": 123, "russian": 127, "": 123, "other": 123}
	for _, l := range locale.All() {
		if _, ok := want[l.Entry]; !ok {
			t.Fatalf("no expected limit for the language %q", l.Entry)
		}
	}
	for entry, limit := range want {
		f := &FrontEnd{}
		f.Archives = &Archives{Containers: townTextFS(t, nil), Base: base.Match{Profile: base.Profile{Language: entry}}}
		p := secondSavePages(f)
		if p.Save == nil || p.Save.NameLimit != limit {
			t.Errorf("language %q: name limit %+v, want %d", entry, p.Save, limit)
		}
	}
}

func TestSaveRowDetailFormatsTheLastWriteTime(t *testing.T) {
	at := time.Date(2001, 2, 3, 4, 5, 6, 0, time.Local)
	if got, want := saveRowDetail("Fort", at), "Fort  03.02.2001  04:05:06"; got != want {
		t.Fatalf("detail %q, want %q", got, want)
	}
}

// A save under a typed name is listed by content, and the Load lock's content
// scan finds it with no game*.sav present (DIV-4708).
func TestNamedSecondGameSaveIsListedAndOpensTheLoadLock(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Привал у реки.sav", "not a save.sav"} {
		raw := []byte("not a save")
		if name[0] != 'n' {
			raw = secondFixtureTown("Second town", secondFixtureHero(), 44)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := ownGameSaves(dir, 0, base.GameROM2)
	if len(got) != 1 || got[0].Name != "Привал у реки.sav" {
		t.Fatalf("rows %+v, want the named save alone", got)
	}
	if anyGameSave(dir) {
		t.Fatal("the name pattern alone opens the lock")
	}
	if n := len(scanSaves(saveScan{Dir: dir, OfGame: true, Game: base.GameROM2, First: true})); n != 1 {
		t.Fatalf("lock scan found %d saves", n)
	}
}

// savedAs is the file of store whose title is title: a new save's name is a
// number the list picks.
func savedAs(t testing.TB, store SaveStore, title string) string {
	t.Helper()
	rows, err := store.List()
	for _, row := range rows {
		if row.Label == title {
			return row.Name
		}
	}
	t.Fatalf("no save titled %q in %v: %v", title, rows, err)
	return ""
}

// TestFirstGameSaveListNumbersNewFilesAndAsksBeforeOverwrite drives the first
// game's Save list without a mouse: the Empty Slot makes the lowest free
// gameNNNN.sav, a row puts its title into the field, a write over a save asks
// first and a refusal keeps its bytes, an equal title picks its save's file,
// whatever the file is called, and Delete asks before it removes a row.
func TestFirstGameSaveListNumbersNewFilesAndAsksBeforeOverwrite(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	store := SaveStore{Dir: t.TempDir()}
	app := f.App("first game Save list")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err, app.HeadlessMessage())
		}
	}
	state := func() ui.HeadlessSaveDialog {
		t.Helper()
		s, ok := app.HeadlessSaveState()
		if !ok {
			t.Fatal("the Save list is closed", app.Screen())
		}
		return s
	}
	open := func(saves int) {
		t.Helper()
		must(app.HeadlessKey("ctrl-f2"))
		if s := state(); len(s.Entries) != saves || s.Request.Label != "" {
			t.Fatalf("opened with %d saves and title %q, want %d and none", len(s.Entries), s.Request.Label, saves)
		}
		if rows := app.HeadlessRows(); len(rows) != saves+1 || rows[0].Text != "<<< Empty Slot >>>" {
			t.Fatalf("rows %+v", rows)
		}
	}
	write := func(title string) {
		t.Helper()
		must(app.HeadlessSaveEdit("", title, ui.SaveSAV))
		must(app.HeadlessSaveAction("save"))
	}
	closed := func() {
		t.Helper()
		if app.Screen() != ui.ScreenMap {
			t.Fatal("the save did not finish", app.Screen(), app.HeadlessMessage())
		}
	}
	asked := func(name string) {
		t.Helper()
		if s := state(); !s.Confirmation || len(s.Existing) != 1 || filepath.Base(s.Existing[0]) != name {
			t.Fatalf("no question over %s: %+v", name, s)
		}
	}

	open(0) // the mission's restart save game9999.sav is not listed
	if app.HeadlessSaveAction("save") == nil {
		t.Fatal("an empty title was saved")
	}
	write("Camp")
	closed()
	if name := savedAs(t, store, "Camp"); name != "game0000.sav" {
		t.Fatalf("the first new save is %s", name)
	}

	own := filepath.Join(store.Dir, "my own.sav")
	must(os.Rename(filepath.Join(store.Dir, "game0000.sav"), own))
	before, err := os.ReadFile(own)
	must(err)
	open(1)
	must(app.HeadlessSaveSelect(1))
	if s := state(); s.Request.Label != "Camp" {
		t.Fatalf("the row put %q into the field", s.Request.Label)
	}
	write("Camp two")
	asked("my own.sav")
	must(app.HeadlessSaveAction("back"))
	if s := state(); s.Confirmation || s.Request.Label != "Camp two" {
		t.Fatalf("No left %+v", s)
	}
	if now, err := os.ReadFile(own); err != nil || string(now) != string(before) {
		t.Fatal("No changed the save", err)
	}
	must(app.HeadlessSaveAction("save"))
	must(app.HeadlessSaveAction("overwrite"))
	closed()
	if name := savedAs(t, store, "Camp two"); name != "my own.sav" {
		t.Fatalf("the overwrite went to %s", name)
	}

	open(1)
	write("New")
	closed()
	if name := savedAs(t, store, "New"); name != "game0000.sav" {
		t.Fatalf("the next new save is %s", name)
	}
	rowOf := func(title string) int {
		t.Helper()
		for i, r := range app.HeadlessRows() {
			if r.Text == title {
				return i
			}
		}
		t.Fatalf("no row %q", title)
		return 0
	}
	before, err = os.ReadFile(own)
	must(err)
	open(2)
	for _, row := range []int{rowOf("New"), 0} {
		for _, no := range []func() error{
			func() error { return app.HeadlessSaveAction("back") },
			func() error { return app.HeadlessKey("escape") },
			func() error { return app.HeadlessKey("enter") },
		} {
			must(app.HeadlessSaveSelect(row))
			write("Camp two")
			asked("my own.sav")
			must(no())
			if s := state(); s.Confirmation || s.Request.Label != "Camp two" || app.HeadlessListSelection() != row {
				t.Fatalf("No left row %d, want %d: %+v", app.HeadlessListSelection(), row, s)
			}
		}
	}
	write("Camp three")
	closed()
	if name := savedAs(t, store, "Camp three"); name != "game0001.sav" {
		t.Fatalf("after No a new title went to %s", name)
	}
	if now, err := os.ReadFile(own); err != nil || string(now) != string(before) {
		t.Fatal("a new title after No changed the refused save", err)
	}

	// Of two saves with one title the chosen one is written.
	must(os.WriteFile(filepath.Join(store.Dir, "copy.sav"), before, 0o644))
	open(4)
	for i, r := range app.HeadlessRows() {
		if r.Text == "Camp two" {
			must(app.HeadlessSaveSelect(i))
			must(app.HeadlessSaveAction("save"))
			asked(filepath.Base(state().Entries[i-1].Name))
			must(app.HeadlessSaveAction("back"))
		}
	}
	must(app.HeadlessSaveSelect(rowOf("New")))
	must(app.HeadlessSaveAction("delete"))
	if s := state(); !s.Confirmation || len(s.Entries) != 4 {
		t.Fatalf("Delete did not ask: %+v", s)
	}
	must(app.HeadlessSaveAction("confirm"))
	if s := state(); s.Confirmation || len(s.Entries) != 3 || s.Request.Label != "Camp two" {
		t.Fatalf("after the delete: %+v", s)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "game0000.sav")); !os.IsNotExist(err) {
		t.Fatal("the deleted save remains", err)
	}
}
