package game

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"againrom/pkg/base"
	"againrom/pkg/locale"
	"againrom/pkg/namefold"
	"againrom/pkg/savename"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// The second game's page geometry, in the 640x480 frame: the 488 by 360 window
// less its shadow, and the texts, name box and lists at their own places in
// it (R2-ENGINE-2804).
var (
	secondPagePanel = image.Rect(80, 44, 560, 396)
	secondPageTitle = image.Rect(102, 70, 538, 98)
	secondPageName  = image.Rect(120, 112, 528, 136)
	// The message lines stand between the list and the buttons.
	secondLoadMessage = image.Rect(120, 331, 527, 349)
	secondSaveMessage = image.Rect(120, 309, 527, 329)
	// savePageQuestion is the delete question's window; its body height
	// follows the wrapped lines, the 296-wide window including the 8-pixel
	// shadow (R2-ENGINE-2804).
	savePageQuestion = ui.Dialog{ShapeSize: image.Pt(288, 160), FitHeight: true, TextTop: 56, TextBoxLeft: 40, TextWidth: 216, LinePitch: 17,
		AnswerSize: image.Pt(84, 24), AnswerLeft: 42, AnswerGap: 43, AnswerBottom: 28}
	// firstPageQuestion is the first game's, for two to five rows (MENU-566).
	firstPageQuestion = ui.Dialog{ShapeSize: image.Pt(288, 224), TextTop: 56, TextBoxLeft: 40, TextWidth: 236, LinePitch: 17,
		AnswerSize: image.Pt(84, 24), AnswerLeft: 42, AnswerGap: 43, AnswerBottom: 28}
	// secondSaveList and secondLoadList are the list arguments: 384 wide,
	// the 24-pixel bar after them reaches the name box's right edge.
	secondSaveList = image.Rect(120, 172, 504, 172)
	secondLoadList = image.Rect(120, 136, 504, 136)
)

const (
	secondSaveRows = 7
	secondLoadRows = 10
)

// secondEmptyInk is the Empty Slot row's white, selected or not.
var secondEmptyInk = color.RGBA{240, 240, 240, 255}

// The first game's save page: the window and the three buttons of its LOAD
// window (SESS-296), the name box at the claimed (40,68) and the list at
// (40,128) inside it (MENU-126, MENU-121), seven rows of the LOAD list's
// pitch, and the buttons 24 below them as LOAD's stand.
var (
	firstPagePanel   = image.Rect(76, 60, 556, 412)
	firstPageTitle   = image.Rect(129, 86, 513, 114)
	firstPageName    = image.Rect(116, 128, 524, 152)
	firstPageHeading = image.Pt(116, 164)
	firstSaveList    = image.Rect(116, 188, 497, 188)
	firstPageMessage = image.Rect(116, 325, 516, 345)
)

const (
	firstSaveRows      = 7
	firstSaveButtonTop = 347
)

// pageButtonRow places Ok, Delete and Cancel: the first at left and top,
// each width wide and 24 high, one every 122 pixels.
func pageButtonRow(left, top, width int) [3]ui.PageButton {
	var out [3]ui.PageButton
	for i := range out {
		out[i].Rect = image.Rect(left+i*122, top, left+i*122+width, top+24)
	}
	return out
}

func secondPageButtons(top int) [3]ui.PageButton { return pageButtonRow(153, top, 97) }

// savePageWords are the installed texts of a game's load and save pages: the
// dialogs.txt and patch.txt rows, which both games number alike (R2-ASSET-098,
// MENU-096, MENU-472).
type savePageWords struct {
	f              *FrontEnd
	dialogs, patch *TextTable
	selector       int
	// asks holds the questions' window and answers.
	asks ui.PageConfirm
}

func (f *FrontEnd) savePageWords() savePageWords {
	w := savePageWords{f: f, dialogs: &TextTable{}, patch: &TextTable{}, selector: f.textSelector()}
	if f.Archives != nil {
		w.dialogs = LoadTextTable(f.Archives.Containers, DialogsTextPath, f.textCode())
		if p, err := openInstallContainers(f.Archives, patchArchive); err == nil {
			w.patch = LoadTextTable(p, patchTextPath, f.textCode())
		}
	}
	w.asks = ui.PageConfirm{Window: savePageQuestion,
		Yes: encodeEngineWord(f.Words.Engine.Text("load.delete.yes"), w.selector),
		No:  encodeEngineWord(f.Words.Engine.Text("load.delete.no"), w.selector)}
	if f.Archives != nil {
		main := LoadTextTable(f.Archives.Containers, MainTextPath, f.textCode())
		w.asks.Yes, w.asks.No = w.row(main, 75, w.asks.Yes), w.row(main, 76, w.asks.No)
	}
	return w
}

// row is line i of t, or fallback.
func (w savePageWords) row(t *TextTable, i int, fallback string) string {
	if s, ok := t.At(i); ok {
		return s
	}
	return fallback
}

// caption is dialogs.txt row i at a point, gold while the list has the focus.
func (w savePageWords) caption(i int, fallback string, at image.Point) ui.PageText {
	return ui.PageText{Text: w.row(w.dialogs, i, fallback), At: at, Focus: true}
}

// title is dialogs.txt row i centred in box.
func (w savePageWords) title(i int, fallback string, box image.Rectangle) ui.PageText {
	return ui.PageText{Text: w.row(w.dialogs, i, fallback), Box: box}
}

// question is a question in the pages' window with their answers.
func (w savePageWords) question(before, after string) ui.PageConfirm {
	w.asks.Before, w.asks.After = before, after
	return w.asks
}

// deletes is patch.txt row 50, the label and row 51 (MENU-472, R2-ENGINE-438).
func (w savePageWords) deletes() ui.PageConfirm {
	return w.question(w.row(w.patch, 50, "Delete"), w.row(w.patch, 51, "?"))
}

// overwrites is the engine's own question before a save is replaced (DIV-7174).
func (w savePageWords) overwrites() ui.PageConfirm {
	before, after, _ := strings.Cut(w.f.Words.Engine.Text("save.overwrite.ask"), "%s")
	return w.question(encodeEngineWord(before, w.selector), encodeEngineWord(after, w.selector))
}

// captioned gives a page its Ok, Delete and Cancel words.
func (w savePageWords) captioned(page ui.SavePage) ui.SavePage {
	for i, caption := range []string{w.row(w.dialogs, 0, "Ok"), w.row(w.dialogs, 157, "Delete"), w.row(w.dialogs, 1, "Cancel")} {
		page.Buttons[i].Caption = caption
	}
	page.Confirm = w.deletes()
	return page
}

// savePage is the one builder of a game's save page: page holds the game's
// geometry, look and file rule, and the words, the Empty Slot row and the
// questions are common.
func (w savePageWords) savePage(profile ui.SavePageProfile, page ui.SavePage, title image.Rectangle, heading image.Point) *ui.SavePage {
	page = w.captioned(page)
	page.Texts = []ui.PageText{
		w.title(29, "Save Game", title),
		listing(w.caption(31, "Saved Games", heading)),
	}
	page.RowHint = true
	page.Overwrite = w.overwrites()
	page.NameHint = strings.ToUpper(w.row(w.dialogs, 30, "Enter a name for the saved game"))
	page.EmptySlot = fontText(w.row(w.dialogs, 28, "<<< Empty Slot >>>"), w.selector)
	out := ui.NewSavePage(profile, page)
	return &out
}

// firstSavePages is the first game's save page; its LOAD window asks before a
// delete as that page does (MENU-472). The window, the answers of main.txt
// rows 75 and 76 and the buttons' tips are MENU-566's.
func firstSavePages(f *FrontEnd) *ui.SavePages {
	w := f.savePageWords()
	w.asks.Window = firstPageQuestion
	buttons := pageButtonRow(149, firstSaveButtonTop, 97)
	for i, row := range []int{32, 158, 33} {
		buttons[i].Hint = w.row(w.dialogs, row, "")
	}
	return &ui.SavePages{LoadDelete: w.deletes(), Save: w.savePage(ui.AskingSlotListPageProfile(), ui.SavePage{
		Panel: firstPagePanel,
		List:  firstSaveList, Rows: firstSaveRows, Framed: true, BarGap: 3,
		Message: firstPageMessage, Buttons: buttons,
		NameBox: firstPageName,
		Hidden:  saveHidden(missionStartSlot),
		Slot:    numberedSaveSlot,
	}, firstPageTitle, firstPageHeading)}
}

// secondSavePages builds the second game's load and save pages.
func secondSavePages(f *FrontEnd) *ui.SavePages {
	w := f.savePageWords()
	load := ui.NewSavePage(ui.SlotListPageProfile(), w.captioned(ui.SavePage{
		Panel: secondPagePanel,
		Texts: []ui.PageText{
			w.title(151, "Load Saved Game", secondPageTitle),
			w.caption(24, "Load Game", image.Pt(120, 112)),
		},
		List: secondLoadList, Rows: secondLoadRows, Ruled: true, RowHint: true,
		Message: secondLoadMessage, Buttons: secondPageButtons(352),
		OKNeedsSave: true, HeldPick: true,
	}))
	return &ui.SavePages{Load: load, Save: w.savePage(ui.SlotListPageProfile(), ui.SavePage{
		Panel: secondPagePanel,
		List:  secondSaveList, Rows: secondSaveRows, Ruled: true, HeldPick: true,
		Message: secondSaveMessage, Buttons: secondPageButtons(331),
		// The name box limit is the install language's record (R2-ENGINE-443).
		NameBox: secondPageName, NameLimit: locale.OfEntry(f.Base().Profile.Language).SecondSaveNameLimit,
		EmptyInk:    secondEmptyInk,
		Hidden:      secondSaveHidden(),
		Slot:        secondSaveSlot,
		MatchBytes:  true,
		RefusedText: f.refusedText(),
	}, secondPageTitle, image.Pt(120, 148))}
}

// secondSaveHidden are the second game's: it has two restore points (R2-SESSION-179).
func secondSaveHidden() []string { return saveHidden(townLeaveSlot, missionStartSlot) }

// saveHidden are the names, as savename.Match reads them, that a save page
// does not list: the game's restore points (MENU-472 for the first game's one)
// under every name of restartSlotName and no other, and the engine's quick and
// timed slots, which only their own keys write (DIV-3080, DIV-7176).
func saveHidden(restore ...string) []string {
	var out []string
	mods := "-" + strings.Repeat("[0-9a-f]", 12)
	spare := fmt.Sprintf("-[2-%d]", restartSpares)
	for _, slot := range restore {
		names := []string{slot}
		for _, g := range base.Games() {
			own := slot + "-" + g.Edition().SlotWord
			names = append(names, own, own+spare, own+mods, own+mods+spare)
		}
		for _, name := range names {
			for _, ext := range savename.Extensions() {
				out = append(out, name+ext)
			}
		}
	}
	for _, k := range allOwnedSlotKinds() {
		for slot := range 3 {
			for _, ext := range savename.Extensions() {
				out = append(out, string(k.slotBase(slot))+ext)
			}
		}
	}
	return out
}

func listing(t ui.PageText) ui.PageText {
	t.Listing = true
	return t
}

// secondSaveSlot names the Empty Slot's file: the typed label made a valid
// host file name plus .sav, or gameNNNN.sav (R2-SESSION-179) when the label
// leaves nothing. A name that is taken gets a number (freeSaveBase), so the
// slot never overwrites a file (DIV-4708).
func secondSaveSlot(dir, label string, listed []string) string {
	if base := saveFileBase(label); base != "" {
		if base = freeSaveBase(dir, base, listed); base != "" {
			return base + savename.Original
		}
	}
	return numberedSaveSlot(dir, label, listed)
}

// freeSaveBase is base, or base with the smallest number " 2", " 3" and so on,
// that no save or slot record of dir, no name of listed and no hidden name
// carries under any extension, compared as the host compares names. It is
// empty when every number is taken.
func freeSaveBase(dir, base string, listed []string) string {
	taken := map[string]bool{}
	take := func(name string) {
		ext := filepath.Ext(name)
		if savename.Is(name) || namefold.HostEqual(ext, quickSlots.ownerExt) || namefold.HostEqual(ext, timedSlots.ownerExt) {
			taken[namefold.Host(strings.TrimSuffix(name, ext))] = true
		}
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			take(e.Name())
		}
	}
	for _, name := range listed {
		take(name)
	}
	hidden := secondSaveHidden()
	return namefold.Suffix{Join: " ", First: 2, Last: 9999}.Free(base, func(name string) bool {
		return taken[namefold.Host(name)] || saveFileAt(dir, name, savename.Extensions()...) ||
			slices.ContainsFunc(hidden, func(h string) bool { return savename.Match(h, name+savename.Original) })
	})
}

// saveFileAt reports whether dir holds anything named base with one of exts.
func saveFileAt(dir, base string, exts ...string) bool {
	return slices.ContainsFunc(exts, func(ext string) bool {
		_, err := os.Lstat(filepath.Join(dir, base+ext))
		return err == nil
	})
}

// newSaveNumbers is the count of numbers a new save may take, from 0: the two
// above them are the restore points' files, townLeaveSlot and
// missionStartSlot, which a mission start or a way out of town writes over.
const newSaveNumbers = 9998

// freeSaveNumbers are the numbers of gameNNNN open to a new save, lowest
// first: those no name of listed carries (MENU-472, R2-SESSION-179) and no
// game* save in dir holds under either extension, whatever its content.
func freeSaveNumbers(dir string, listed []string) []int {
	taken := map[int]bool{}
	for _, name := range listed {
		if n, ok := saveSlotNumber(name); ok {
			taken[n] = true
		}
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if n, ok := saveSlotNumber(e.Name()); ok && isGameSaveName(e.Name()) {
				taken[n] = true
			}
		}
	}
	var free []int
	for n := range newSaveNumbers {
		if !taken[n] {
			free = append(free, n)
		}
	}
	return free
}

// numberedSaveSlot is the Empty Slot's gameNNNN.sav, whatever the label: the
// first of freeSaveNumbers, or nothing when all are taken.
func numberedSaveSlot(dir, _ string, listed []string) string {
	free := freeSaveNumbers(dir, listed)
	if len(free) == 0 {
		return ""
	}
	return fmt.Sprintf("game%04d%s", free[0], savename.Original)
}

// saveFileBaseLimit is the longest base name in bytes: hosts admit 255 bytes
// of a name, and the number and extension follow it.
const saveFileBaseLimit = 200

// saveFileBase is label as a base name namedSaveBase takes: a character no
// host admits or a control character becomes "_", outer spaces and trailing
// dots go, a Windows device name gets a "_" suffix and the result is cut on a
// character boundary. It is empty when nothing is left.
func saveFileBase(label string) string {
	var b strings.Builder
	for _, r := range label {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == utf8.RuneError || strings.ContainsRune(saveNameForbidden, r) {
			r = '_'
		}
		b.WriteRune(r)
	}
	s := strings.TrimLeftFunc(b.String(), unicode.IsSpace)
	if len(s) > saveFileBaseLimit {
		cut := saveFileBaseLimit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	s = strings.TrimRightFunc(s, func(r rune) bool { return r == '.' || unicode.IsSpace(r) })
	if s == "" {
		return ""
	}
	if namefold.WindowsReserved(s) {
		stem, _, _ := strings.Cut(s, ".")
		s = stem + "_" + s[len(stem):]
	}
	return s
}

// saveSlotNumber reads name characters 4..7 as four decimal digits.
func saveSlotNumber(name string) (int, bool) {
	if len(name) < 8 {
		return 0, false
	}
	n := 0
	for _, c := range name[4:8] {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// isGameSaveName is the game* pattern under either save extension.
func isGameSaveName(name string) bool {
	return len(name) >= len("game.sav") && namefold.HostEqual(name[:4], "game") && savename.Is(name)
}

// anyGameSave reports whether dir holds a game* save of either extension, whatever its
// content (R2-ENGINE-437).
func anyGameSave(dir string) bool {
	if dir == "" {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if isGameSaveName(e.Name()) {
			return true
		}
	}
	return false
}

// ownGameSaves lists the saves of game g in dir, newest last write first, by
// their label: the regular save files whose document validateOriginalGame, the
// first check of a LOAD, admits. An older second-game save of the engine
// carries the first game's Asg& envelope with the game named in its
// current-session leaf. Quick and timed saves are listed beside game*.sav
// (DIV-3079).
func ownGameSaves(dir string, selector int, g base.Game) []SaveEntry {
	return gameSaves(gameScan(dir, g), selector)
}

// gameScan selects the saves of game g in either the profile or the install.
func gameScan(dir string, g base.Game) saveScan {
	return saveScan{Dir: dir, OfGame: true, Game: g}
}

// gameSaves are the entries of scan by their row label.
func gameSaves(scan saveScan, selector int) []SaveEntry {
	var out []SaveEntry
	for _, e := range scanSaves(scan) {
		out = append(out, SaveEntry{Name: e.Name, Label: e.rowLabel(selector), labelBytes: string(e.Label), Mod: e.Mod, Unread: e.Unread})
	}
	return out
}

// saveRowDetail is the row hint: label, then day, month, year, hour, minute
// and second of the last write time.
func saveRowDetail(label string, mod time.Time) string {
	t := mod.Local()
	return fmt.Sprintf("%s  %02d.%02d.%d  %02d:%02d:%02d", label, t.Day(), int(t.Month()), t.Year(), t.Hour(), t.Minute(), t.Second())
}

// ownSaveRows are game g's page rows for saves; token maps a file name to the
// name the page passes back.
func ownSaveRows(g base.Game, saves []SaveEntry, token func(string) string) []ui.SaveEntry {
	detail := filesOf(g).saveDetail
	out := make([]ui.SaveEntry, len(saves))
	for i, e := range saves {
		out[i] = ui.SaveEntry{Name: token(e.Name), Label: e.Label, LabelBytes: e.labelBytes, Unread: e.Unread}
		if detail != nil {
			out[i].Detail = detail(e.Label, e.Mod)
		}
	}
	return out
}

// nameUnread says in each row of a file that cannot be read now, beside its
// file name, that it cannot.
func nameUnread(rows []ui.SaveEntry, book words.Book) []ui.SaveEntry {
	for i, row := range rows {
		if row.Unread {
			rows[i].Label = fmt.Sprintf(book.Text("save.unread"), row.Label)
		}
	}
	return rows
}

// savedGame is the installed game, or the first game without archives.
func (f *FrontEnd) savedGame() base.Game {
	if f.Archives == nil {
		return base.Game("")
	}
	return f.Archives.Game()
}

// fontText is font-encoded text as the runes a list row and the name box hold,
// so the Empty Slot row draws and edits like a typed label.
func fontText(s string, selector int) string {
	return asciiLabel([]byte(s), selector)
}
