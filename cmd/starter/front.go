package main

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"

	basepkg "againrom/pkg/base"
	"againrom/pkg/installinfo"
	"againrom/pkg/launch"
	"againrom/pkg/locale"
	"againrom/pkg/starterart"
	"againrom/pkg/ui/widgetkit"
)

// Every page is laid out for the size of the game's menu and drawn at the pixels
// of the window.
const (
	frontW = starterart.PageW
	frontH = starterart.PageH
)

// frontGameCount is how many games the front page has a logo for.
const frontGameCount = 2

// frontGames are the games of the front page from the top down, in the order of
// base.Games. Each has a place its logo fills as far as its shape allows; a
// name in letters stands around middle, in colours of its own.
var frontGames = [frontGameCount]struct {
	name   captionID
	short  captionID // on the pages, beside the other's
	place  image.Rectangle
	middle int
	look   look
	glow   starterart.Glow
}{
	{cNameFirst, cTabFirst, image.Rect(175, 69, 465, 202), 128, lookGold, starterart.Violet},
	{cNameSecond, cTabSecond, image.Rect(168, 198, 472, 296), 242, lookTeal, starterart.Turquoise},
}

// frontWord is a line of a page: where its middle, or its left or right end,
// stands on the baseline, its size in pixels of the page to one of the letters'
// grid, the width of its strokes and its colours. A line with tail set keeps its
// end when it is cut.
type frontWord struct {
	x         float64
	y         int
	size, pen float64
	look      look
	side      side
	tail      bool
}

// frontLine is a choice under the logos.
type frontLine struct {
	id    captionID
	act   actionKind
	x, y  int
	games bool // it needs the folder of a game
}

// frontRows are the choices under the logos, each at a place of its own that no
// state of the page moves. The ones a game must be named for are grey before.
var frontRows = []frontLine{
	{cFrontMods, aFrontMods, 320, 314, true},
	{cHeadMissions, aFrontMissions, 178, 342, true},
	{cFrontEditor, aFrontEditor, 312, 342, true},
	{cSettings, aFrontSettings, 458, 342, false},
	{cFrontExit, aExit, 320, 370, false},
}

// The size and the pen of the letters over the light.
var (
	nameWord    = frontWord{size: 2.35, pen: 2.8}
	subWord     = frontWord{size: 1.2, pen: 2.6}
	choiceWord  = frontWord{size: 1.12, pen: 2.7}
	noteWord    = frontWord{size: 0.78, pen: 2, look: lookPale}
	hintWord    = frontWord{size: 0.66, pen: 2, look: lookPale}
	underWord   = frontWord{size: 0.62, pen: 2, look: lookPale}
	langWord    = frontWord{size: 0.8, pen: 2.2}
	versionWord = frontWord{size: 0.55, pen: 1.9, look: lookGrey}
)

// leastSize is how small a line may become to fit its place.
const leastSize = 0.5

// at is the word at x on the baseline y.
func (w frontWord) at(x, y int) frontWord {
	w.x, w.y = float64(x), y
	return w
}

// letters is s as the word, in its colours at rest or under the pointer.
func (w frontWord) letters(s string, hot bool) starterart.Word {
	colors := lookColors[w.look][0]
	if hot {
		colors = lookColors[w.look][1]
	}
	return starterart.Word{Text: s, Scale: w.size, Pen: w.pen, Colors: colors, Flat: w.look >= lookInk}
}

// Where the front page's own small lines stand: what a choice does, or the last
// word of the starter, the languages and the version.
const (
	hintLine    = 392
	hintWide    = 400
	cornerLine  = 462
	langLeft    = 566
	langStep    = 34
	versionLeft = 20
)

// The message covers the logos, and the lines too when it is long.
var (
	plateArea  = image.Rect(110, 84, 530, 290)
	plateWhole = image.Rect(110, 84, 530, 400)
)

// frontState is what the front page keeps.
type frontState struct {
	asked bool // the logos choose the game the editor opens
	noted bool // the player has put the last message away
	// told is set while the last word of the starter goes before what the line
	// under the pointer, then at toldAt, has to say.
	told   bool
	toldAt image.Point
	// hot is the choice under the pointer, last at the point at, or reached
	// with the keys, when byKey is set.
	hot   action
	at    image.Point
	byKey bool
	// found is an install of each game at a place the programs look in, once
	// looked for. want is the game whose folder was asked for, from 1.
	found  [frontGameCount]string
	looked bool
	want   int
	pics   [frontGameCount]gameArt
	// reading counts the folders whose pictures are being read.
	reading int
	face    frontFace
}

// gameBase is the folder the game i of frontGames starts from: the selected
// one, else the one used last, else the first usable install of that game.
// Settings still lists absent folders under the game they last held.
func (a *app) gameBase(i int) (base, bool) {
	for _, key := range []string{a.s.LastBase, a.s.LastOf[i], ""} {
		for _, b := range a.s.Bases {
			if (key == "" || sameKey(b.Key, key)) && gameOf(a.infos[b.Path]) == i {
				return b, true
			}
		}
	}
	return base{}, false
}

// games counts the games that have a folder.
func (a *app) games() int {
	n := 0
	for i := range frontGames {
		if _, ok := a.gameBase(i); ok {
			n++
		}
	}
	return n
}

// selectBase selects the base key and keeps it as the last of its game.
func (a *app) selectBase(key string) {
	a.s.LastBase = key
	for i := range frontGames {
		if b, ok := a.gameBase(i); ok && sameKey(b.Key, key) {
			a.s.LastOf[i] = b.Key
		}
	}
}

// foundInstall is the first folder that holds the game i among those every
// program looks in: the one the environment names, the working directory and
// the starter's own folder.
func (a *app) foundInstall(i int) string {
	if !a.front.looked && a.deps.inspect != nil {
		a.front.looked = true
		for _, dir := range append([]string{strings.TrimSpace(os.Getenv(launch.AssetsEnv))}, launch.ProcessDirs(a.selfPath)...) {
			if dir == "" {
				continue
			}
			if n := gameOf(a.deps.inspect(dir)); n >= 0 && a.front.found[n] == "" {
				a.front.found[n] = dir
			}
		}
	}
	return a.front.found[i]
}

// gameOf is the place in frontGames of the game an install holds, -1 for a
// folder that is no install.
func gameOf(info installinfo.Info) int {
	if !info.Valid() {
		return -1
	}
	return slices.Index(basepkg.Games(), info.Base.Profile.GameOf())
}

// message is what a page tells in full: a refusal, a failed program or
// a selected folder that is no install, with the lines that go with it.
func (a *app) message() []string {
	if len(a.failures) > 0 {
		f := a.failures[0]
		lines := []string{a.t(cGameFailed, f.line)}
		if f.report != "" {
			dir := filepath.Dir(f.report)
			lines = append(lines, a.t(cCrashReport, filepath.Base(f.report)), dir)
			if f.openErr != nil {
				lines = append(lines, a.t(cCannotStart, dir, f.openErr))
			}
		}
		return lines
	}
	root, ok := a.selectedRoot()
	lost := ok && !a.infos[root].Valid() && len(a.output) > 0 && a.view == viewFront
	if a.view == viewCheck {
		return nil // the page itself shows it
	}
	if a.front.noted || !a.statusBad && !lost {
		return nil
	}
	var out []string
	if a.status != "" {
		out = append(out, a.status)
	}
	return append(out, a.output...)
}

// frontLayout is the front page. It is one page in every state: what a state
// has not is grey or drawn by the starter, in the same place.
func (a *app) frontLayout(p *paper) {
	rows := true
	if note := a.message(); note != nil {
		rows = p.message(note)
	} else {
		for i := range frontGames {
			p.game(i)
		}
	}
	none := a.games() == 0
	switch {
	case !rows:
	case a.front.asked:
		p.put(choiceWord.at(frontW/2, 320), a.t(cWhichEditor), frontW-160, action{}, image.Rectangle{})
		p.big(cFrontBack, action{kind: aFrontBack}, frontW/2, 352, false)
	default:
		for _, l := range frontRows {
			p.big(l.id, action{kind: l.act}, l.x, l.y, none && l.games)
		}
	}
	if s, bad := a.hint(); rows && s != "" {
		w := hintWord.at(frontW/2, hintLine)
		if bad {
			w.look = lookBad
		}
		p.put(w, s, hintWide, action{}, image.Rectangle{})
	}
	p.languages(langLeft, cornerLine, langWord, 4)
	version := versionWord.at(versionLeft, cornerLine+2)
	version.side = left
	p.put(version, a.t(cFrontTitle, shortVersion(a.starterVersion)), 200, action{}, image.Rectangle{})
}

// big is a choice in the letters of the front page; one that is off is grey.
func (p *paper) big(id captionID, act action, x, y int, off bool) {
	w, s := choiceWord.at(x, y), p.a.t(id)
	if off {
		w.look = lookGrey
	}
	half := int(p.wide(w, s)/2) + 6
	p.put(w, s, frontW, act, image.Rect(x-half, y-20, x+half, y+7)).off = off
}

// nameLang is the language the game i is named in: its install's, and with no
// folder the starter's.
func (a *app) nameLang(i int) string {
	if b, ok := a.gameBase(i); ok {
		if l, ok := locale.ByEntry(a.infos[b.Path].Language); ok {
			return l.Code
		}
	}
	return a.lang()
}

// game is the title of the game i: its logo, its name in letters where the
// logo cannot be read, and the name in grey with what a click does where no
// folder is named.
func (p *paper) game(i int) {
	a := p.a
	g, act, art := frontGames[i], action{aFrontGame, i}, a.front.pics[i]
	_, named := a.gameBase(i)
	full := caption(a.nameLang(i), g.name)
	if named && (art.logo != nil || art.pending) {
		one := item{kind: iLogo, rect: g.place, text: full, pic: art.logo, act: act}
		if art.logo != nil {
			size, place := art.logo.Rect.Size(), g.place.Size()
			s, off := widgetkit.FitContent(place.X, place.Y, size.X, size.Y, 1)
			one.rect = image.Rect(0, 0, int(float64(size.X)*s), int(float64(size.Y)*s)).Add(g.place.Min).Add(off)
		}
		p.add(one)
		return
	}
	name, rest, _ := strings.Cut(full, ": ")
	const wide = 430.0
	line, main, sub := g.middle+12, nameWord, subWord
	if main.look, sub.look = g.look, g.look; !named {
		main.look, sub.look = lookGrey, lookGrey
		line -= 8
	}
	if rest != "" {
		line -= 10
	}
	across := main.letters(name, false).Width()
	if rest != "" {
		across = max(across, sub.letters(rest, false).Width())
	}
	half := int(min(max(across, 200), wide) / 2)
	zone := image.Rect(frontW/2-half, g.middle-46, frontW/2+half, g.middle+46)
	p.put(main.at(frontW/2, line), name, wide, act, zone)
	if rest != "" {
		p.put(sub.at(frontW/2, line+27), rest, wide, act, zone)
	}
	if named {
		return
	}
	if dir := a.foundInstall(i); dir != "" {
		p.put(underWord.at(frontW/2, g.middle+38), a.t(cFoundGame, dir), hintWide, act, zone)
		p.put(underWord.at(frontW/2, g.middle+52), a.t(cClickTake), hintWide, act, zone)
		return
	}
	under := g.middle + 22
	if rest != "" {
		under += 17
	}
	p.put(underWord.at(frontW/2, under), a.t(cClickName), hintWide, act, zone)
}

// hint is the small line under the choices: what the game under the pointer will
// do, else the last word of the starter, and whether it tells of a trouble.
func (a *app) hint() (string, bool) {
	hot := a.front.hot
	b, named := a.gameBase(hot.i)
	switch {
	case hot.kind != aFrontGame || a.message() != nil:
	case !named && a.foundInstall(hot.i) != "":
		return a.t(cClickTake), false
	case !named:
		return a.t(cNotGameDo), false
	case a.front.asked:
		return a.t(cHintEditor, captionErr(frontGames[hot.i].name)), false
	case len(a.s.Mods[hot.i].active()) == 0:
		return a.t(cHintPlain), false
	default:
		if a.infos[b.Path].Valid() {
			for _, m := range a.modRowsOn(hot.i) {
				if m.enabled && m.why != nil {
					return a.t(cHintRefused, m.id, m.why), true
				}
			}
		}
		return a.t(cHintMods, len(a.s.Mods[hot.i].active())), false
	}
	switch {
	case a.saveErr != nil && a.message() == nil:
		return a.t(cSaveFailed, a.saveErr), true
	case a.status != "" && !a.statusBad && !a.front.noted:
		return a.status, false
	case a.games() == 0:
		return a.t(cNotGameDo), false
	case a.status == "" && len(a.output) > 0 && !a.front.noted:
		return a.output[0], false
	}
	return "", false
}

// message is the message of the front page: its ground, its lines and what can be
// done with it. It reports whether the choices under the logos keep their place.
func (p *paper) message(note []string) bool {

	a := p.a
	var text []item
	// The larger letters in the smaller plate, else what the text needs.
	var area image.Rectangle
	pitch, most := 0, 0
	for _, try := range []struct {
		area image.Rectangle
		word frontWord
	}{{plateArea, noteWord}, {plateArea, underWord}, {plateWhole, underWord}} {
		area, pitch, text = try.area, int(28*try.word.size), nil
		most = (area.Dy()-60)/pitch + 1
		for n, s := range note {
			w := try.word
			if n == 0 && (len(a.failures) > 0 || a.statusBad) {
				w.look = lookBad
			}
			for _, line := range wrap(s, w, float64(area.Dx()-28)) {
				text = append(text, item{kind: iWord, text: line, word: w})
			}
		}
		if len(text) <= most {
			break
		}
	}
	if len(text) > most {
		text = text[:most]
		text[most-1].text += " ..."
	}
	p.add(item{kind: iPlate, rect: area})
	for n, one := range text {
		one.word = one.word.at(frontW/2, area.Min.Y+26+n*pitch)
		one.rect = one.word.ink(one.text)
		p.add(one)
	}
	first, act := a.remedy()
	p.big(first, act, 220, area.Max.Y-18, false)
	p.big(cClose, action{kind: aCloseNote}, 420, area.Max.Y-18, false)
	return area == plateArea
}

// remedy is what can be done about a message beside putting it away.
func (a *app) remedy() (captionID, action) {
	if len(a.failures) > 0 && a.failures[0].report != "" {
		return cOpenFolder, action{kind: aOpenReport}
	}
	return cGameFolders, action{kind: aFrontSettings}
}

// wrap breaks s into lines of w at most wide: at a blank, and inside a word
// longer than a line.
func wrap(s string, w frontWord, wide float64) []string {
	long := func(s string) bool { return w.letters(s, false).Width() > wide }
	var out []string
	for _, line := range strings.Split(s, "\n") {
		for long(line) {
			cut, blank := 0, 0
			for i, r := range line {
				if i > 0 && long(line[:i]) {
					break
				}
				if cut = i; r == ' ' {
					blank = i
				}
			}
			if blank > 0 {
				cut = blank
			}
			if cut == 0 {
				break
			}
			out = append(out, line[:cut])
			line = strings.TrimLeft(line[cut:], " ")
		}
		out = append(out, line)
	}
	return out
}

// applyFront does what a choice of the front page says.
func (a *app) applyFront(act action) {
	if a.games() == 0 && slices.ContainsFunc(frontRows, func(l frontLine) bool { return l.games && l.act == act.kind }) {
		a.ok(cNameGame)
		return
	}
	switch act.kind {
	case aFrontGame:
		a.frontGame(act.i)
	case aFrontMods:
		if a.view == viewMissions {
			a.setView(viewMods) // of the same game
			return
		}
		a.showGames(viewMods)
	case aFrontMissions:
		a.showGames(viewMissions)
	case aFrontEditor:
		a.front.asked = true
		if a.games() > 1 {
			a.front.noted = true
			return
		}
		for i := range frontGames {
			if _, ok := a.gameBase(i); ok {
				a.frontGame(i)
				return
			}
		}
	case aFrontSettings:
		a.setView(viewSettings)
	case aFrontBack:
		a.front.asked = false
	case aCloseNote:
		a.front.noted = true
	case aLanguage:
		a.speak(act.i)
	case aExit:
		a.closing = true
	}
}

// frontGame starts the game i of frontGames as Play does, or opens the editor
// for it when that was the question. A game without a folder takes the one the
// starter found, or asks for one.
func (a *app) frontGame(i int) {
	b, ok := a.gameBase(i)
	editor := a.front.asked
	a.front.asked = false
	if !ok {
		a.front.want = i + 1
		if found := a.foundInstall(i); found != "" {
			a.takeFolder(found)
			return
		}
		ask := baseFolderChoice
		ask.game, ask.field = frontGames[i].name, fFolder0+fieldID(i)
		a.chooseFolder(ask)
		return
	}
	a.reinspect(b.Path)
	a.selectBase(b.Key)
	a.printed(nil)
	if editor {
		a.openMapEditor()
		return
	}
	a.play()
}

// point takes in where the pointer stands on the page. A pointer that did not
// move leaves the choice Tab reached.
func (a *app) point(p image.Point) {
	if p == a.front.at {
		return
	}
	// What the page tells under the pointer may change with every step of it.
	a.front.at, a.front.byKey = p, false
	a.dirty = a.dirty || a.view != viewFront && a.over(p) != a.lastOver
	a.lastOver = a.over(p)
	if d := p.Sub(a.front.toldAt); d.X*d.X+d.Y*d.Y > 100 {
		a.dirty, a.front.told = a.dirty || a.front.told, false
	}
	c := a.controlAt(p)
	if a.held.by == byMouse {
		// While the button is down nothing but the held item answers.
		over := a.held.holds(c)
		a.dirty = a.dirty || over != a.held.over
		if a.held.over = over; !over {
			c = control{}
		}
	}
	a.heat(c.act)
}

func (a *app) heat(hot action) {
	if hot != a.front.hot {
		a.front.hot, a.dirty = hot, true
	}
}

// over is the last item of the page at p that has something to say.
func (a *app) over(p image.Point) int {
	last := -1
	for i, it := range a.layout() {
		if it.tip != "" && p.In(it.rect) {
			last = i
		}
	}
	return last
}

// reach is a choice of a page and whether it stands in its list.
type reach struct {
	act    action
	listed bool
}

// reaches are what the page lets the player do, in its order.
func (a *app) reaches() []reach {
	var all []reach
	for _, it := range a.layout() {
		if it.act.kind != aNone && !it.off {
			if !slices.ContainsFunc(all, func(r reach) bool { return r.act == it.act }) {
				all = append(all, reach{it.act, it.listed})
			}
		}
	}
	return all
}

func (a *app) choices() []action {
	var acts []action
	for _, r := range a.reaches() {
		acts = append(acts, r.act)
	}
	return acts
}

// step goes to the choice by places after the one reached, around the page. At
// the end of a list that goes on it scrolls. An open field is taken first.
func (a *app) step(by int) {
	a.endPress()
	if a.folderDialogResults != nil || !a.takeField() {
		return
	}
	find := func(all []reach) int {
		return slices.IndexFunc(all, func(r reach) bool { return r.act == a.front.hot })
	}
	all := a.reaches()
	at := find(all)
	if at >= 0 && all[at].listed && a.list.moves(by) {
		if next := at + by; next < 0 || next >= len(all) || !all[next].listed {
			a.scroll[a.view] += by
			a.dirty = true
			all = a.reaches()
			at = find(all)
		}
	}
	if at < 0 && by < 0 {
		at = 0
	}
	if n := len(all); n > 0 {
		a.dirty = a.dirty || a.front.told
		a.front.byKey, a.front.told = true, false
		a.heat(all[((at+by)%n+n)%n].act)
	}
}

// takeFolder adds and selects.
func (a *app) takeFolder(text string) {
	want := a.front.want
	a.front.want = 0
	path, err := a.folderFit(text)
	if err != nil {
		a.printed(nil)
		a.fail(cText, err)
		if path != "" {
			a.explain(path)
		}
		return
	}
	game := gameOf(a.infos[path])
	a.look[game] = ""
	key := a.s.addBase(path)
	a.seenBase(base{Key: key, Path: path})
	a.selectBase(key)
	a.explain(path)
	if want > 0 && game != want-1 {
		a.ok(cFolderOther, captionErr(frontGames[game].name))
	} else {
		a.ok(cFolderTaken, path)
	}
}

// pages are the pages -screenshot-page names. A refused start is drawn as the
// front page shows it: what a start would refuse is asked, nothing starts.
var pages = map[string]func(a *app){
	"front": func(*app) {},
	"editor": func(a *app) {
		if a.games() > 1 {
			a.apply(action{kind: aFrontEditor})
		}
	},
	"second":   func(a *app) { a.heat(action{aFrontGame, 1}) },
	"modules":  func(a *app) { a.apply(action{kind: aFrontMods}) },
	"missions": func(a *app) { a.apply(action{kind: aFrontMissions}) },
	"settings": func(a *app) { a.setView(viewSettings) },
	"more":     func(a *app) { a.setView(viewAllSettings) },
	"advanced": func(a *app) { a.allTab = 1; a.setView(viewAllSettings) },
	"starter":  func(a *app) { a.allTab = 2; a.setView(viewAllSettings) },
	"about":    func(a *app) { a.readNotices(); a.setView(viewAbout) },
	"module": func(a *app) {
		a.showGames(viewMods)
		a.setUp(max(a.firstWithSettings(), 0))
	},
	"check": func(a *app) {
		a.showGames(viewCheck)
		a.check()
	},
	"number": func(a *app) {
		a.setView(viewSettings)
		a.open(fVolume)
		a.typed("40")
	},
	"wrong": func(a *app) {
		a.allTab = 1
		a.setView(viewAllSettings)
		a.open(fShopStockMultiplier)
		a.typed("0000")

	},
	"refused": func(a *app) {
		if _, _, err := a.launchPlan(a.selected(), false, ""); err != nil {
			a.fail(cCannotPlay, err)
		}
	},
}
