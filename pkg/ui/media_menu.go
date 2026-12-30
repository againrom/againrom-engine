package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"path"
	"strings"
	"time"

	"againrom/pkg/namefold"
	"againrom/pkg/render/frame"
	"github.com/hajimehoshi/ebiten/v2"
)

type CutsceneEntry struct{ Directory, Title string }
type CutsceneLibraryWords struct{ Title, OK, Cancel string }
type CreditsView struct {
	Lines []string // installed text bytes, including empty lines
	Logos map[string]*image.RGBA
	// Hall: the roll opened from the menu closes to the Hall of Fame
	// (R2-ENGINE-442).
	Hall bool
}

type mediaMessages struct{ Empty, Unavailable, HistoryFailed string }

func (a *App) mediaMessages() mediaMessages {
	f := a.flow
	return mediaMessages{f.word("media.empty"), f.word("media.unavailable"), f.word("media.history_failed")}
}

type mediaUI struct {
	catalog []CutsceneEntry
	seen    map[string]bool
	record  func(string) error
	words   CutsceneLibraryWords
	list    *Picker
	press   windowRun
	bar     scrollBarInput
	rowHeld bool // the held button began on the list
	message string
	layout  CutsceneLibraryLayout
	credits func() CreditsView
	roll    CreditsView
	scroll  []*image.RGBA
	back    Screen
	at      time.Time // last roll step; zero before the first
	steps   int       // pixels the roll has advanced

	replayPending bool // List replay awaits its first frame (MENU-ROUTE-163).
	blackBackdrop bool // Hide the menu behind the list (MENU-ROUTE-163).
}

func (a *App) SetCutsceneLibrary(entries []CutsceneEntry, seen []string, record func(string) error, words CutsceneLibraryWords) {
	a.media.catalog = append([]CutsceneEntry(nil), entries...)
	a.media.seen = make(map[string]bool)
	for _, key := range seen {
		a.media.seen[key] = true
	}
	a.media.record, a.media.words = record, words
}

func (a *App) SetCredits(source func() CreditsView) { a.media.credits = source }

func (a *App) SetCutsceneScrollArt(frames []*image.RGBA) {
	a.media.scroll = frames
	a.flow.helpScroll = &helpScrollArt{frames: frames}
	if a.flow.viewer != nil {
		a.flow.viewer.setHelpScrollArt(frames)
	}
}

// SetHoverArt installs interface/Ball.bmp, the hover box's corner picture
// (MENU-128). Nil leaves the corners unpainted.
func (a *App) SetHoverArt(ball image.Image) { a.tooltip.ball = ball }

func (a *App) seenCutscenes() []CutsceneEntry {
	var entries []CutsceneEntry
	for _, entry := range a.media.catalog {
		if a.media.seen[entry.Directory] || entry.Directory == "intro" && a.assets.Bindings().FilmsListedAtOnce {
			entries = append(entries, entry)
		}
	}
	return entries
}

// encounterCutscene lists the catalog group of the movie and keeps it in the
// profile. A logo has no group. A multipart group replays its complete
// numbered sequence in the selected archive family.
func (a *App) encounterCutscene(name string) {
	directory, _, ok := strings.Cut(namefold.Archive(strings.ReplaceAll(name, `\`, "/")), "/")
	if !ok {
		return
	}
	for _, entry := range a.media.catalog {
		if entry.Directory != directory || a.media.seen[directory] {
			continue
		}
		a.media.seen[directory] = true
		if a.media.record != nil {
			if err := a.media.record(directory); err != nil {
				a.media.message = a.mediaMessages().HistoryFailed
			}
		}
		return
	}
}

// CutsceneLibraryLayout is a game's View Cutscenes page: the panel and the
// rectangle its title is centred in, how many row slots the list holds, where
// the list stands, how wide and how high it is (zero height: whole rows), its
// scroll bar and chosen-row shade, and the Ok and Cancel rectangles.
type CutsceneLibraryLayout struct {
	Panel     GeneratorRect  `json:"panel"`
	Title     GeneratorRect  `json:"title"`
	Rows      int            `json:"rows"`
	ListAt    GeneratorPoint `json:"list-at"`
	ListWidth int            `json:"list-width"`
	// ListHeight, when set, cuts the list's last row slot short.
	ListHeight int `json:"list-height"`
	// Bar, when set, is the scroll bar's rectangle.
	Bar GeneratorRect `json:"bar"`
	// Shade, when nonzero, darkens the chosen row's ground at this level
	// instead of drawing rules (R2-ENGINE-6408).
	Shade uint8 `json:"shade"`
	// Framed gives each row the menu list class's bevel, else a rule.
	Framed bool          `json:"framed"`
	OK     GeneratorRect `json:"ok"`
	Cancel GeneratorRect `json:"cancel"`
	Cite   []string      `json:"cite"`
}

// defaultCutsceneLibraryLayout stands for an application no game wired.
var defaultCutsceneLibraryLayout = CutsceneLibraryLayout{
	Panel: GeneratorRect{120, 62, 520, 424}, Title: GeneratorRect{148, 88, 492, 116},
	Rows: 10, ListAt: GeneratorPoint{170, 134}, ListWidth: 296,
	OK: GeneratorRect{172, 376, 296, 400}, Cancel: GeneratorRect{348, 376, 472, 400},
}

// SetCutsceneLibraryLayout installs the game's list and button geometry.
func (a *App) SetCutsceneLibraryLayout(l CutsceneLibraryLayout) { a.media.layout = l }

// cutsceneLayout is the installed layout, or the default when none names rows.
func (a *App) cutsceneLayout() CutsceneLibraryLayout {
	if a.media.layout.Rows > 0 {
		return a.media.layout
	}
	return defaultCutsceneLibraryLayout
}

func (a *App) movieVisibleRows() int { return a.cutsceneLayout().Rows }

// The library's controls: its two buttons and its list.
const (
	movieOKButton = iota
	movieCancelButton
	movieListControl
)

// movieWindow is the library's controls, the list focused first. Enter over
// the list is Ok. The keys that choose a film give the list the focus, as on
// the pages with a list of files.
func (a *App) movieWindow() windowSpec {
	l := a.cutsceneLayout()
	return windowSpec{First: movieListControl, Enter: movieOKButton, Sound: a.controlClick, Controls: []controlSpec{
		{ID: movieListControl, Rect: a.movieListBox().Rect, Field: true, Keys: pageListKeyed},
		{ID: movieOKButton, Rect: l.OK.Rectangle()},
		{ID: movieCancelButton, Rect: l.Cancel.Rectangle()},
	}}
}

// chooseMovieButton runs one of the library's buttons.
func (a *App) chooseMovieButton(id int) {
	if id == movieCancelButton {
		a.flow.toMenu()
		return
	}
	a.replayMovie()
}

// movieListBox is the library's shared list.
func (a *App) movieListBox() listBox {
	l := a.cutsceneLayout()
	at := l.ListAt.Pt()
	box := newListBox(image.Rectangle{Min: at, Max: image.Pt(at.X+l.ListWidth, at.Y)}, l.Rows, a.flow.menuFont)
	if l.ListHeight > 0 {
		box.Rect.Max.Y = at.Y + l.ListHeight
	}
	if bar := l.Bar.Rectangle(); !bar.Empty() {
		box.BarRect = bar
	}
	box.Shade = l.Shade
	if box.Ruled = !l.Framed && l.Shade == 0; l.Framed {
		return box.framed()
	}
	return box
}

// movieList is the shared list over the seen entries, rebuilt when the seen
// set changes and keeping the selected index.
func (a *App) movieList() *Picker {
	entries := a.seenCutscenes()
	if a.media.list == nil || a.media.list.Len() != len(entries) {
		sel := 0
		if a.media.list != nil {
			sel = max(a.media.list.Selection(), 0)
		}
		rows := make([]PickerRow, len(entries))
		for i, e := range entries {
			rows[i] = PickerRow{Text: e.Title, Choosable: true}
		}
		a.media.list = NewPicker(rows).SetWindow(a.movieVisibleRows())
		a.media.list.Select(clampIndex(sel, len(rows)))
	}
	return a.media.list
}

func (a *App) openCutsceneLibrary() {
	a.media.replayPending, a.media.blackBackdrop = false, false
	a.media.list, a.media.press, a.media.bar = nil, windowRun{}, scrollBarInput{}
	a.flow.setScreen(ScreenCutsceneLibrary)
	if a.media.words.Title == "" {
		a.media.words.Title = "View Cutscenes"
	}
	if a.media.words.OK == "" {
		a.media.words.OK = "OK"
	}
	if a.media.words.Cancel == "" {
		a.media.words.Cancel = "Cancel"
	}
	// Opening the viewer is observational: it never marks catalog entries.
}

func (a *App) selectMovie(index int) {
	l := a.movieList()
	l.Select(clampIndex(index, l.Len()))
}

func (a *App) replayMovie() {
	entries := a.seenCutscenes()
	if len(entries) == 0 {
		return
	}
	a.media.message = ""
	if !a.PlayCutsceneSequence(NumberedCutscenes(entries[max(a.movieList().Selection(), 0)].Directory)) {
		a.media.message = a.mediaMessages().Unavailable
		return
	}
	a.media.replayPending = a.assets.Bindings().BlackAfterReplay
}

// modifiersOnly reports keys that are all Shift, Ctrl or Pause.
func modifiersOnly(keys []ebiten.Key) bool {
	for _, k := range keys {
		switch k {
		case ebiten.KeyShift, ebiten.KeyShiftLeft, ebiten.KeyShiftRight, ebiten.KeyPause,
			ebiten.KeyControl, ebiten.KeyControlLeft, ebiten.KeyControlRight:
		default:
			return false
		}
	}
	return len(keys) > 0
}

func (a *App) stepMedia(in appInput, now time.Time) {
	if in.Unfocused {
		a.media.press.Clear()
		a.media.bar.reset()
		a.media.at = time.Time{}
		return
	}
	if a.flow.screen == ScreenCredits {
		// A key-down or a left-button press ends the roll; the right button
		// does not (FAME-031).
		bindings := a.assets.Bindings()
		// A key with Alt is no key-down of the original's: Alt+S takes its
		// picture and the roll stays.
		anyKey := in.AnyKey && !in.Viewer.Alt && !(bindings.CreditsKeepModifiers && modifiersOnly(in.Keys))
		if in.Escape || anyKey || in.Enter || in.PrimaryPressed {
			a.closeCredits()
			return
		}
		// One pixel per step, and a step only when creditsStepGap has passed
		// since the last one; the first step waits for nothing (FAME-030). A
		// tick that follows a pause only restarts the gap.
		switch {
		case a.media.at.IsZero() && a.media.steps > 0:
			a.media.at = now
		case a.media.at.IsZero() || cadence(creditsStepGap).due(a.media.at, now):
			// The remainder of a gap is kept, a whole missed gap is not.
			if bindings.CreditsCatchUp && !cadence(2*creditsStepGap).due(a.media.at, now) {
				a.media.at = a.media.at.Add(creditsStepGap)
			} else {
				a.media.at = now
			}
			a.media.steps++
		}
		// The roll ends after creditsStart plus line count times line pitch
		// steps (FAME-030).
		if lines := a.media.roll.Lines; lines != nil && (len(lines) == 0 || a.media.steps >= creditsStart+len(lines)*a.creditsPitch()) {
			a.closeCredits()
		}
		return
	}
	if in.Escape || in.SecondaryPressed {
		a.flow.toMenu()
		return
	}
	list := a.movieList()
	listKey(list, in.Up, in.Down, in.PageUp, in.PageDown)
	if in.Home {
		a.selectMovie(0)
	}
	if in.End {
		a.selectMovie(list.Len() - 1)
	}
	if wheel := pickerList.WheelStep(in); wheel != 0 {
		list.Move(wheel)
	}
	window := a.movieWindow()
	a.media.press.keys(window, in)
	if id, enter := a.media.press.enter(window, in); enter {
		a.chooseMovieButton(id)
		return
	}
	p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY)
	box := a.movieListBox()
	owner := listOwner(box, list)
	if a.media.bar.drive(&owner, p, ok, in) != barNone {
		return
	}
	if a.media.bar.active() {
		return
	}
	if in.PrimaryPressed {
		a.media.rowHeld = ok && box.holds(p)
	}
	if !in.PrimaryPressed && !in.Viewer.PrimaryDown {
		a.media.rowHeld = false
	}
	if a.media.rowHeld && ok {
		// The press chooses, and the choice follows the held pointer.
		if n, hit := box.EntryAt(list, p); hit {
			a.selectMovie(n)
		}
	}
	at, inside := window.at(p, ok)
	if id, activated := a.media.press.point(window, in, at, inside); activated {
		a.chooseMovieButton(id)
	}
}

func (a *App) composeCutsceneLibrary() *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))
	if a.media.blackBackdrop {
		draw.Draw(dst, dst.Bounds(), image.Black, image.Point{}, draw.Src)
	} else if a.assets != nil {
		draw.Draw(dst, dst.Bounds(), a.assets.Compose(a.sel.State()), image.Point{}, draw.Src)
	}
	layout := a.cutsceneLayout()
	panel := windowFrame(layout.Panel.Rectangle(), a.flow.menuArt)
	panel.Snap = true
	spec := Dialog{Box: dst.Bounds(), Frames: []dialogFrame{{Spec: panel}}}
	font := a.flow.menuFont
	if font == nil {
		drawDialog(dst, nil, spec)
		return dst
	}
	entries := a.seenCutscenes()
	window := a.movieWindow()
	box := a.movieListBox()
	box.Unlit = a.media.press.focused(window) != movieListControl
	spec.Picker = &dialogPicker{Box: box, List: a.movieList(), Text: func(row, _ int) string { return entries[row].Title }}
	spec.Lines = []dialogLine{inkedLine(townShellTitleLine(font, a.media.words.Title, layout.Title.Rectangle()), townShellText)}
	// The message line stands a button's height and a gap above the buttons.
	messageY := layout.OK.Rectangle().Min.Y - 26
	message := func(s string, x int) {
		spec.Lines = append(spec.Lines, dialogLine{Runs: []inkRun{{Text: a.flow.menuDisplayText(s)}}, At: image.Pt(x, messageY), Ink: townShellText})
	}
	if len(entries) == 0 {
		message(a.mediaMessages().Empty, box.Rect.Min.X+4)
	}
	pointer, pointerOK := a.pointerFrame()
	for i, r := range []image.Rectangle{layout.OK.Rectangle(), layout.Cancel.Rectangle()} {
		inside := pointerOK && pointer.In(r)
		spec.Pushes = append(spec.Pushes, pushButton{Rect: r, Label: []string{a.media.words.OK, a.media.words.Cancel}[i],
			Hover: inside, Focus: a.media.press.focused(window) == i, Pressed: a.media.press.Pressed(i), Inside: inside})
	}
	if a.media.message != "" {
		message(a.media.message, box.Rect.Min.X)
	}
	paintDialog(dst, font, a.media.scroll, spec, layoutDialog(spec, font), pointer, pointerOK)
	return dst
}

func (a *App) openCredits(back Screen) {
	a.media.roll = CreditsView{}
	if a.media.credits != nil {
		a.media.roll = a.media.credits()
	}
	a.media.back, a.media.at, a.media.steps = back, time.Time{}, 0
	a.flow.setScreen(ScreenCredits)
}

func (a *App) closeCredits() {
	a.flow.setScreen(a.media.back)
	if a.media.back == ScreenEnding && a.flow.ending.pendingResult() {
		a.flow.endingToHall()
	}
	if a.media.roll.Hall && a.media.back == ScreenMenu {
		a.flow.showHallOfFame()
	}
	a.media.roll = CreditsView{}
	// A key/click which leaves the roll belongs entirely to that screen.
	a.cutsceneDrain = true
	a.suppressPrimaryRelease, a.suppressSecondaryRelease = true, true
}

// creditsStart is the roll's start offset in pixels and creditsStepGap the
// shortest time between two one-pixel steps (FAME-030).
const (
	creditsStart   = 480
	creditsStepGap = 23 * time.Millisecond
)

// creditsBlankLogo is a logo line without a picture: it draws nothing (MENU-489).
const creditsBlankLogo = "monolith"

// creditsScroll is the number of one-pixel steps the roll has taken.
func (a *App) creditsScroll() int { return a.media.steps }

// creditsPitch is the installed font's own line height (15 in both
// installs); 15 stands in when no font is installed.
func (a *App) creditsPitch() int {
	if h := a.flow.menuFont.Height(); h > 0 {
		return h
	}
	return 15
}

// CreditsLogoName is the logo a credits line names, lowercased. A line that
// starts with a quote names a picture file (R2-ENGINE-442), read without its
// quotes and extension, and never draws as text.
func CreditsLogoName(line string) (name string, picture bool) {
	name = namefold.Archive(line)
	if picture = strings.HasPrefix(name, `"`); picture {
		name = name[1:max(1, len(name)-1)]
		name = strings.TrimSuffix(name, path.Ext(name))
	}
	return name, picture
}

func (a *App) composeCredits() *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))
	draw.Draw(dst, dst.Bounds(), image.Black, image.Point{}, draw.Src)
	font := a.flow.menuFont
	if font == nil {
		return dst
	}
	if a.media.roll.Lines == nil {
		drawTownShellText(dst, font, a.flow.menuDisplayText(a.flow.endingWords().MissingCredits), image.Rect(20, 220, 620, 260), townShellText)
		return dst
	}
	for i, line := range a.media.roll.Lines {
		y := creditsStart - a.creditsScroll() + i*a.creditsPitch()
		name, picture := CreditsLogoName(line)
		if logo := a.media.roll.Logos[name]; logo != nil {
			drawPicture(dst, logo, image.Pt((frame.W-logo.Bounds().Dx())/2, y), dst.Bounds(), pictureSrc)
		} else if y > -a.creditsPitch() && y < frame.H && line != "" && !picture && name != creditsBlankLogo {
			// The first line and each line after an empty one are white, the
			// others grey (R2-ENGINE-6062).
			ink := color.RGBA{210, 210, 210, 255}
			if i == 0 || a.media.roll.Lines[i-1] == "" {
				ink = color.RGBA{255, 255, 255, 255}
			}
			drawChargenCentered(dst, font, line, image.Rect(0, y, frame.W, y+a.creditsPitch()), ink)
		}
	}
	return dst
}

func (a *App) headlessCutscene(target string) error {
	movies := a.seenCutscenes()
	match, err := headlessMatch(target, "movies", len(movies), func(i int) bool {
		if target == "@first" {
			return i == 0
		}
		return a.headlessNames(target, movies[i].Title)
	})
	if err != nil {
		return err
	}
	if match < 0 {
		return fmt.Errorf("cutscenes has no encountered movie %q", target)
	}
	for n := 0; n < len(movies) && a.movieList().Selection() != match; n++ {
		key := "down"
		if a.movieList().Selection() > match {
			key = "up"
		}
		if err := a.HeadlessKey(key); err != nil {
			return err
		}
	}
	return a.HeadlessKey("enter")
}
