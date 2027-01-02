package main

import (
	"cmp"
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	basepkg "againrom/pkg/base"
	"againrom/pkg/launch"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/render/textfit"
	"againrom/pkg/starterart"
	"againrom/pkg/ui/widgetkit"
)

// paper gathers the items of a page. Every page, the front page too, is written
// with the builders of this type.
type paper struct {
	a     *app
	items []item
	// The page's list: whether its rows are being written, how many there are
	// and how many of them are in view.
	listed bool
	list   listState
}

// listState is the list of a page: its first row in view, the rows in view and
// all of them.
type listState struct{ top, shown, all int }

func listAt(top, all, room int) listState {
	top = widgetkit.ListTop(top, all, room)
	return listState{top, min(room, all-top), all}
}

const (
	mainBar = iota
	detailBar
)

func (p *paper) scrollBar(l listState, which, right int) {
	if l.all <= l.shown {
		return
	}
	r := image.Rect(right-10, modPanel.Min.Y, right, modPanel.Max.Y)
	h := max(14, r.Dy()*l.shown/l.all)
	last := l.all - l.shown
	y := r.Min.Y + ((r.Dy()-h)*l.top+last/2)/last
	p.add(item{kind: iBar, rect: r, thumb: image.Rect(r.Min.X, y, r.Max.X, y+h), act: action{aScrollBar, which}})
}

// moves reports whether the list can go on by lines.
func (l listState) moves(lines int) bool {
	return lines < 0 && l.top > 0 || lines > 0 && l.top+l.shown < l.all
}

func (l listState) pageStep() int { return max(l.shown-1, 1) }

// side is where the point of a word lies on it.
type side int

const (
	middle side = iota
	left
	right
)

// underline is a line under a word: how far below the baseline and how thick;
// zero thickness is none.
type underline struct{ down, thick float64 }

var (
	linkLine = underline{3.5, 1}
	tabLine  = underline{5, 2}
	langLine = underline{4, 1.6}
)

// The letters on the sheet.
var (
	titleWord = frontWord{size: 1.06, pen: 2.5, look: lookInk}
	textWord  = frontWord{size: 0.7, pen: 2.15, look: lookInk, side: left}
	tipWord   = frontWord{size: 0.65, pen: 2.1, look: lookDim, side: left}
)

// The places on the sheet: the left and the right end of a line, the title, the
// tabs, the first and the last line of a page, the line that explains and the
// line of links.
const (
	sheetLeft  = 90
	sheetRight = 556
	titleY     = 82
	tabsY      = 116
	valueX     = 330
	tipY       = 374
	tipEnd     = 394
	linksY     = 412
)

var (
	sealPlace = image.Rect(starterart.SealX-starterart.SealR, starterart.SealY-starterart.SealR, starterart.SealX+starterart.SealR, starterart.SealY+starterart.SealR)
	backTo    = action{kind: aBack}
)

// pageUp is the page each page was opened from.
var pageUp = [viewCount]viewKind{viewModSettings: viewMods, viewCheck: viewMods, viewAllSettings: viewSettings, viewAbout: viewSettings}

func (p *paper) add(it item) *item {
	it.listed = p.listed
	p.items = append(p.items, it)
	return &p.items[len(p.items)-1]
}

// put is the line s in at most wide pixels: it becomes smaller, and one still too
// long is cut and says all of itself in the line under the page. It fills its
// rectangle, or the zone it is given.
func (p *paper) put(w frontWord, s string, wide float64, act action, zone image.Rectangle) *item {
	least, full := min(leastSize, w.size), s
	if act.kind == aShowMod {
		least = tipWord.size
	}
	if w.tail {
		small := w
		small.size = least
		s = textfit.Spec{Measure: func(s string) int { return int(small.letters(s, false).Width()) }, Unit: textfit.Rune, Side: textfit.Start}.Fit(s, int(wide))
	}
	fit := w.letters(s, false).Fit(wide, least)
	w.size = fit.Scale
	half := fit.Width() / 2
	switch w.side {
	case left:
		w.x += half
	case right:
		w.x -= half
	}
	w.side = middle
	if zone.Empty() {
		zone = w.ink(fit.Text)
	}
	it := item{kind: iWord, rect: zone, text: fit.Text, word: w, act: act}
	if fit.Text != full {
		it.tip = full
	}
	return p.add(it)
}

// ink is where the letters of s stand, with their tails.
func (w frontWord) ink(s string) image.Rectangle {
	half := w.letters(s, false).Width()/2 + 1
	return image.Rect(int(w.x-half), w.y-int(14*w.size), int(w.x+half), w.y+int(5*w.size)+1)
}

func (p *paper) wide(w frontWord, s string) float64 { return w.letters(s, false).Width() }

// text is a line from x on in at most wide pixels.
func (p *paper) text(s string, x, y int, l look, wide float64) *item {
	w := textWord.at(x, y)
	w.look = l
	return p.put(w, s, wide, action{}, image.Rectangle{})
}

// link is a word that does something, underlined; x is its left end, or its right
// one. It returns the other end.
func (p *paper) link(s string, x, y int, act action, end side) int {
	w := textWord.at(x, y)
	w.look, w.side = lookRed, end
	waits := p.a.waits(act)
	if waits {
		w.look = lookDim
	}
	it := p.put(w, s, frontW, act, image.Rectangle{})
	if it.off = waits; !waits {
		it.line = linkLine
	}
	r := it.word.ink(it.text)
	grow := max(4, (16-r.Dx())/2)
	it.rect = image.Rect(r.Min.X-grow, y-14, r.Max.X+grow, y+7)
	if end == right {
		return r.Min.X
	}
	return r.Max.X
}

// choice is a ring or a box with its words, marked when it is on. A click
// anywhere in zone does act.
func (p *paper) choice(round, on bool, s string, x, y int, l look, wide float64, act action, zone image.Rectangle) {
	frame, mark := "☐", "✓"
	pen := 2.5
	if round {
		frame, mark, pen = "○", "●", 7
	}
	const size = 0.98
	w := textWord.at(x, y)
	w.pen = 1.3
	w.size = size
	p.put(w, frame, frontW, act, zone).on = on
	if on {
		m := w
		m.x += (w.pen - pen) / 2 * size
		m.pen, m.look = pen, lookRed
		p.put(m, mark, frontW, act, zone)
	}
	if s != "" {
		w = textWord.at(x+22, y)
		w.look = l
		p.put(w, s, wide, act, zone).on = on
	}
}

// zone tells tip while the pointer is in r.
func (p *paper) zone(r image.Rectangle, tip string) { p.add(item{kind: iZone, rect: r, tip: tip}) }

func (p *paper) rule(y int) {
	p.add(item{kind: iRule, rect: image.Rect(sheetLeft-10, y, sheetRight, y+1)})
}

// tabs are the names of a page's lists, the shown one red.
func (p *paper) tabs(names []captionID, now int, act actionKind) {
	x := float64(sheetLeft)
	for i, id := range names {
		s, w := p.a.t(id), textWord
		w.x, w.y, w.look = x, tabsY, lookDim
		if i == now {
			w.look = lookRed
		}
		across := p.wide(w, s)
		it := p.put(w, s, frontW, action{act, i}, image.Rect(int(x)-6, tabsY-16, int(x+across)+6, tabsY+9))
		if i == now {
			it.line, it.on = tabLine, true
		}
		x += across + 34
	}
}

// written is the text of the field id as a link; the frame comes when it is typed
// in.
func (p *paper) written(id fieldID, x, y, wide int) {
	f, ok := p.a.fieldOf(id)
	if !ok || p.a.focus == id {
		p.typed(id, x, y, wide, false)
		return
	}
	w := textWord.at(x, y)
	w.look, w.tail = lookRed, true
	it := p.put(w, cmp.Or(f.text, f.empty), float64(wide), action{aFocus, int(id)}, image.Rectangle{})
	it.line, it.rect = linkLine, image.Rect(x-4, y-14, it.rect.Max.X+4, y+7)
}

// typed is the field id in a frame wide pixels wide; a quiet one has none until
// the pointer comes. A path keeps its end when it is too long.
func (p *paper) typed(id fieldID, x, y, wide int, quiet bool) {
	a := p.a
	f, ok := a.fieldOf(id)
	if !ok {
		return
	}
	act, open := action{aFocus, int(id)}, a.focus == id
	r := image.Rect(x, y-15, x+wide, y+7)
	box := p.add(item{kind: iField, rect: r, act: act, open: open, quiet: quiet})
	at, s, l := x+8, f.text, lookInk
	if quiet {
		at = x + 4
	}
	switch {
	case open:
		s = a.draft
		if a.wrongNow(f) != nil {
			l = lookAlarm
		}
	case s == "":
		s, l = f.empty, lookDim
	case f.number && f.check(strings.TrimSpace(s)) != nil:
		l = lookAlarm
	}
	box.caret = at
	if s == "" {
		return
	}
	w := textWord.at(at, y)
	w.look, w.tail = l, !f.number
	i := len(p.items) - 1
	it := p.put(w, s, float64(x+wide-6-at), act, r)
	p.items[i].caret = it.word.ink(it.text).Max.X + 1
}

// number is a field with a step down and a step up beside it.
func (p *paper) number(id fieldID, x, y int) {
	f, ok := p.a.fieldOf(id)
	if !ok {
		return
	}
	s, open := f.text, p.a.focus == id
	switch {
	case open:
		s = p.a.draft
	case s == "":
		s = f.empty
	}
	wide := min(max(58, int(p.wide(textWord, s))+18), 150)
	if !open {
		p.link("-", x, y, action{aDown, int(id)}, left)
		p.link("+", x+wide+30, y, action{aUp, int(id)}, left)
	}
	p.typed(id, x+17, y, wide, false)
}

// title is the head of the page.
func (p *paper) title(s string) {
	p.put(titleWord.at(318, titleY), s, 440, action{}, image.Rectangle{})
	p.rule(titleY + 12)
}

// rows are the rows of the page's list in view: the list's first one and how
// many. rows is how many the page has room for. Where they stand among all is
// said beside the tabs.
func (p *paper) rows(all, rows int) (top, shown int) {
	top, shown = p.scrolled(all, rows)
	if where := p.where(); where != "" {
		p.aside(where)
	}
	return top, shown
}

// aside is a line at the right end of the tabs.
func (p *paper) aside(s string) {
	w := textWord.at(sheetRight, tabsY)
	w.size, w.look, w.side = tipWord.size, lookDim, right
	p.put(w, s, 230, action{}, image.Rectangle{})
}

// where says which rows of a list are in view; nothing when all are.
func (p *paper) where() string {
	if l := p.list; l.shown < l.all {
		return p.a.t(cSettingsInView, l.top+1, l.top+l.shown, l.all)
	}
	return ""
}

func (p *paper) scrolled(all, rows int) (top, shown int) {
	p.list = listAt(p.a.scroll[p.a.view], all, rows)
	p.a.scroll[p.a.view] = p.list.top
	return p.list.top, p.list.shown
}

type wrappedNotes struct {
	width         int
	source, lines []note
}

func (c *wrappedNotes) wrap(said []note, width int) []note {
	if c.width == width && slices.Equal(c.source, said) {
		return c.lines
	}
	var all []note
	for _, n := range said {
		for _, s := range wrap(n.text, tipWord, float64(width)) {
			all = append(all, note{s, n.look})
		}
	}
	c.width, c.source, c.lines = width, said, all
	return all
}

// lines wraps a page of text or the details beside the list of modules.
func (p *paper) lines(said []note, area image.Rectangle, details bool) {
	const pitch = 15
	text := &wrappedNotes{}
	if details {
		text = &p.a.detailText
	}
	all := text.wrap(said, area.Dx())
	room := (area.Dy()-1)/pitch + 1
	var top, shown int
	if details {
		l := listAt(p.a.details.top, len(all), room)
		p.a.details = l
		p.scrollBar(l, detailBar, sheetRight)
		top, shown = l.top, l.shown
	} else {
		top, shown = p.rows(len(all), room)
		p.listed = true
	}
	for k := range shown {
		w := tipWord.at(area.Min.X, area.Min.Y+k*pitch)
		w.look = all[top+k].look
		if n := all[top+k]; n.text != "" {
			p.put(w, n.text, float64(area.Dx()), action{}, image.Rectangle{})
		}
	}
	p.listed = false
}

var (
	pageText = image.Rect(sheetLeft, 134, sheetRight, linksY-27)
	modPanel = image.Rect(318, 159, sheetRight, 327)
)

// note is a line of a text page.
type note struct {
	text string
	look look
}

// tip is the line under the page: what may be typed in the open field, what a
// second click will do, what the line under the pointer or reached with Tab has
// to say, the last word of the starter, else what the page says by itself.
func (p *paper) tip(own string, bad bool) {
	a := p.a
	s, l := own, lookDim
	if a.saveErr != nil {
		s, l = a.t(cSaveFailed, a.saveErr), lookAlarm
	} else if bad {
		l = lookAlarm
	}
	f, open := a.fieldOf(a.focus)
	switch over := p.pointed(); {
	case open && a.front.told && a.status != "":
		if s, l = a.status, lookInk; a.statusBad {
			l = lookAlarm
		}
	case open:
		s, l = a.t(cTypeText), lookDim
		wrong := a.wrongNow(f)
		if f.number {
			s = a.rangeText(f)
		} else if wrong != nil {
			s = a.errText(wrong)
		}
		if wrong != nil {
			l = lookAlarm
		}
	case a.sure.kind != aNone:
		s, l = a.t(cSure), lookAlarm
	case a.front.told && a.status != "" && !a.statusBad:
		s, l = a.status, lookInk
	case over != "":
		s, l = over, lookDim
	}
	if s == "" {
		return
	}
	// The larger letters where the text has room for them.
	w, lines, pitch := tipWord, []string(nil), 0
	for _, size := range []float64{tipWord.size, 0.5, 0.42} {
		w.size, pitch = size, int(24*size)
		if lines = wrap(s, w, sheetRight-sheetLeft-6); (len(lines)-1)*pitch <= tipEnd-tipY {
			break
		}
	}
	w.look = l
	for k, line := range lines {
		if k*pitch > tipEnd-tipY {
			break
		}
		p.put(w.at(sheetLeft, tipY+k*pitch), line, frontW, action{}, image.Rectangle{})
	}
}

// pointed is what the item under the pointer, or the one reached with the keys,
// has to say.
func (p *paper) pointed() string {
	s, front := "", p.a.front
	for _, it := range p.items {
		if it.tip == "" {
			continue
		}
		if front.byKey && it.act.kind != aNone && it.act == front.hot || !front.byKey && front.at.In(it.rect) {
			s = it.tip
		}
	}
	return s
}

// sheetLayout is a page on the sheet: what it shows, or a message over it, and
// the seal that leads back.
func (a *app) sheetLayout(p *paper) {
	if said := a.message(); said != nil {
		a.details.shown = 0
		p.notice(said)
	} else {
		switch a.view {
		case viewMods:
			p.mods()
		case viewModSettings:
			p.modSettings()
		case viewMissions:
			p.missions()
		case viewCheck:
			p.check()
		case viewSettings:
			p.settings()
		case viewAllSettings:
			p.allSettings()
		case viewAbout:
			p.about()
		}
	}
	a.list = p.list
	seal := p.add(item{kind: iZone, rect: sealPlace, act: backTo, tip: a.t(cSealTip)})
	if a.front.hot == backTo {
		w := frontWord{size: 6.6, pen: 0.4, look: lookSeal}.at(starterart.SealX, starterart.SealY+25)
		p.put(w, "○", frontW, backTo, seal.rect)
	}
}

// notice is a message in place of what the page shows.
func (p *paper) notice(text []string) {
	a := p.a
	var said []note
	for i, s := range text {
		l := lookInk
		if i == 0 && (len(a.failures) > 0 || a.statusBad) {
			l = lookAlarm
		}
		said = append(said, note{s, l})
	}
	p.lines(said, pageText, false)

	end := p.link(a.t(cClose), sheetLeft, linksY, action{kind: aCloseNote}, left)
	if id, act := a.remedy(); a.view != viewSettings || act.kind != aFrontSettings {
		p.link(a.t(id), end+24, linksY, act, left)
	}
}

// gameTabs are the tabs of the two games. It reports whether the shown one has a
// folder; without one it says so and offers to name it.
func (p *paper) gameTabs() (base, bool) {
	a := p.a
	p.tabs([]captionID{frontGames[0].short, frontGames[1].short}, a.tab, aTab)
	b, ok := a.gameBase(a.tab)
	if !ok {
		why, l := a.t(cNoFolder), lookDim
		if lost, named := a.shownFolder(a.tab); named {
			why, l = a.errText(folderProblem(a.infos[lost.Path])), lookAlarm
		}
		p.text(why, sheetLeft, 152, l, sheetRight-sheetLeft)

		p.link(a.t(cNameFolder), sheetLeft, 180, action{aChooseBase, a.tab}, left)
	}
	return b, ok
}

// mods is the page of the mods of a game.
func (p *paper) mods() {
	a := p.a
	a.details.shown = 0
	p.title(a.t(cFrontMods))
	if _, ok := p.gameTabs(); !ok {
		p.tip("", false)
		return
	}
	plain := a.s.Mods[a.tab].Plain
	p.choice(true, plain, a.t(cPlainGame), sheetLeft, 146, lookInk, 200, action{aPlain, 1}, image.Rect(sheetLeft-4, 131, 320, 153))
	p.choice(true, !plain, a.t(cWithMods), 340, 146, lookInk, 190, action{aPlain, 0}, image.Rect(336, 131, sheetRight, 153))
	const first, pitch, room = 174, 21, 8
	rows := a.modRows()
	top, shown := p.scrolled(len(rows), room)
	on := len(a.s.Mods[a.tab].On)
	count := a.t(cModsOn, on)
	if shown < len(rows) {
		count = a.t(cModsInView, top+1, top+shown, len(rows), on)
	}
	p.aside(count)
	selected := max(0, slices.IndexFunc(rows, func(r modRow) bool { return r.id == a.selMod }))
	p.listed = true
	for k := range shown {
		m, i, y := rows[top+k], top+k, first+k*pitch
		name := lookInk
		if m.why != nil {
			name = lookAlarm
		} else if plain {
			name = lookDim
		}
		const x = sheetLeft + 22
		bottom := y + 6
		start := len(p.items)
		p.choice(false, m.enabled, "", sheetLeft, y, name, 0, action{aToggleMod, i}, image.Rect(sheetLeft-4, y-15, x-2, bottom))
		w := textWord.at(x, y)
		w.look = name
		title := m.title
		if m.problem == "" {
			title = cmp.Or(a.scannedMod(m.id).Manifest.Title, title)
		}
		it := p.put(w, title, 294-x, action{aShowMod, i}, image.Rect(x-2, y-15, 299, bottom))
		it.on = i == selected
		dir := filepath.Join(a.scanDir, m.id)
		for j := start; j < len(p.items); j++ {
			p.items[j].modDir = dir
		}
	}
	p.listed = false
	p.scrollBar(p.list, mainBar, 310)
	if len(rows) > 0 {
		a.selectMod(rows[selected].id)
		p.modDetails(rows[selected], selected)
	}
	hint, bad := a.t(cModOrder), false
	switch {
	case a.scanErr != nil && len(rows) > 0:
		hint, bad = a.t(cModsReadError, a.scanErr.Error()), true
	case a.scanErr != nil:
		p.text(a.t(cModsReadError, a.scanErr.Error()), sheetLeft, first, lookAlarm, sheetRight-sheetLeft)
		hint = ""
	case len(rows) == 0:
		p.text(a.t(cNoMods), sheetLeft, first, lookDim, sheetRight-sheetLeft)
		for k, line := range wrap(a.s.modsDir(a.selfDir()), tipWord, sheetRight-sheetLeft) {
			p.text(line, sheetLeft, first+pitch+k*15, lookDim, sheetRight-sheetLeft)
		}
		hint = ""
	}
	if translocated(a.selfPath, a.goos, strings.TrimSpace(a.s.ModsDir)) {
		hint, bad = a.t(cTranslocated), true
	}
	const folderY = 350
	folder := p.text(a.t(cFolder), sheetLeft, folderY, lookDim, 100)
	x := folder.rect.Max.X + 4
	p.typed(fModsDir, x, folderY, sheetRight-x, true)
	end := p.link(a.t(cOtherFolder), sheetLeft, linksY, action{kind: aChooseMods}, left)
	end = p.link(a.t(cRescan), end+24, linksY, action{kind: aRescan}, left)
	p.link(a.t(cCheck), end+24, linksY, action{kind: aCheck}, left)
	p.tip(hint, bad)
}

func (a *app) scannedMod(id string) mod.Entry {
	for _, entry := range a.scan {
		if entry.Folder == id {
			return entry
		}
	}
	return mod.Entry{}
}

func (a *app) modGames(bases []string) string {
	var names []string
	var seen [frontGameCount]bool
	for _, name := range bases {
		j := slices.IndexFunc(basepkg.ModBases, func(b basepkg.ModBase) bool { return b.Name == name })
		if j < 0 {
			names = append(names, name)
			continue
		}
		game := gameOf(basepkg.ModBases[j].Game)
		for i, g := range frontGames {
			if !seen[i] && (name == basepkg.AllBases || game == i) {
				names = append(names, a.t(g.short))
				seen[i] = true
			}
		}
	}
	return strings.Join(names, ", ")
}

func (p *paper) modDetails(r modRow, i int) {
	a := p.a
	e := a.scannedMod(r.id)
	var said []note
	if r.why != nil {
		said = append(said, note{r.why(), lookAlarm})
	}
	said = append(said, note{r.title, lookInk})
	field := func(id captionID, value string) {
		if value != "" {
			said = append(said, note{a.t(id, value), lookDim})
		}
	}
	m := e.Manifest
	field(cModAuthor, m.Author)
	if r.about != "" {
		said = append(said, note{r.about, lookInk})
	} else if r.title != r.id {
		said = append(said, note{r.id, lookDim})
	}
	split := len(said)
	said = append(said, note{})
	field(cModGames, a.modGames(m.AppliesTo))
	if r.order > 0 {
		said = append(said, note{a.t(cModPlace, r.order), lookDim})
	}
	field(cModRequires, strings.Join(m.Requires, ", "))
	field(cModConflicts, strings.Join(m.Conflicts, ", "))
	field(cModAfter, strings.Join(m.LoadAfter, ", "))
	if e.Dir != "" {
		field(cModFolder, filepath.Base(e.Dir))
	}
	if len(said) == split+1 {
		said = said[:split]
	}
	area := image.Rect(324, 174, 540, 322)
	if r.problem == "" {
		if settings, err := a.settingsOf(r.id); err != nil || len(settings) > 0 {
			area.Max.Y -= 20
			p.link(a.t(cSetUp), area.Min.X, 321, action{aSetUp, i}, left)
		}
	}
	p.lines(said, area, true)
}

// modSettings is the page of one mod's own settings.
func (p *paper) modSettings() {
	a := p.a
	name := a.selMod
	for _, r := range a.modRows() {
		if r.id == a.selMod {
			name = r.title
		}
	}
	p.title(name)
	hint, bad := "", false
	id, _ := a.panelMod()
	decl, err := a.settingsOf(id)
	switch {
	case err != nil:
		p.text(a.t(cSettingsToml, a.errText(err)), sheetLeft, 146, lookAlarm, sheetRight-sheetLeft)
		hint, bad = a.errText(err), true
	case len(decl) == 0:
		p.text(a.t(cNoModSettings), sheetLeft, 146, lookDim, sheetRight-sheetLeft)
	default:
		const first, pitch, room = 142, 27, 8
		top, shown := p.rows(len(decl), room)
		p.listed = true
		for k := range shown {
			i, st, y := top+k, decl[top+k], first+k*pitch
			name, val := st.Label(a.lang()), a.settingText(id, st)
			label := name
			if st.Kind == mod.KindInt {
				label += " (" + strconv.FormatInt(st.Min, 10) + ".." + strconv.FormatInt(st.Max, 10) + ")"
			}
			v, perr := st.Parse(val)
			// An empty value is the default; any other the loader refuses shows
			// the loader's own words.
			if perr != nil && strings.TrimSpace(val) != "" {
				p.zone(image.Rect(sheetLeft-6, y-16, sheetRight, y+10), perr.Error())
				if hint == "" {
					hint, bad = name+": "+perr.Error(), true
				}
			}
			p.text(label, sheetLeft, y, lookInk, valueX-sheetLeft-10)
			switch st.Kind {
			case mod.KindInt:
				p.number(fSetting0+fieldID(i), valueX, y)
			case mod.KindBool:
				p.link(a.onOff(perr == nil && v.Bool), valueX, y, action{aSettingCycle, i}, left)
			default:
				p.link(val, valueX, y, action{aSettingCycle, i}, left)
			}
		}
		p.listed = false
	}
	end := p.link(a.t(cStepBack), sheetLeft, linksY, backTo, left)
	if err == nil && len(decl) > 0 {
		p.link(a.t(cDefaults), end+24, linksY, action{kind: aSettingReset}, left)
	}
	p.tip(hint, bad)
}

// missions is the page of the missions of the mods a game runs with.
func (p *paper) missions() {
	a := p.a
	p.title(a.t(cHeadMissions))
	if _, ok := p.gameTabs(); !ok {
		p.tip("", false)
		return
	}
	rows, name := a.missionRows()
	if len(rows) == 0 {
		p.text(a.t(cNoMissions), sheetLeft, 152, lookDim, sheetRight-sheetLeft)
		p.link(a.t(cToMods), sheetLeft, 180, action{kind: aFrontMods}, left)
		p.tip("", false)
		return
	}
	const first, pitch, room = 146, 26, 8
	top, shown := p.scrolled(len(rows), room)
	if name != "" {
		p.aside(name)
	}
	id, number, _ := a.chosenMission()
	p.listed = true
	for k := range shown {
		m, y := rows[top+k], first+k*pitch
		wide := float64(sheetRight - sheetLeft)
		if !m.mission {
			l := lookDim
			if m.err != nil {
				l = lookAlarm
			}
			p.text(m.text, sheetLeft, y, l, wide)
			continue
		}
		p.choice(true, m.number == number && m.id == id, m.text, sheetLeft, y, lookInk, wide-22,
			action{aSelectMission, top + k}, image.Rect(sheetLeft-4, y-15, sheetRight, y+9))
	}
	p.listed = false
	end := p.link(a.t(cStartMission), sheetLeft, linksY, action{kind: aStartMission}, left)
	p.link(a.t(cToMods), end+24, linksY, action{kind: aFrontMods}, left)
	p.tip(p.where(), false)
}

// check is the page of what the game says about its folder and mods.
func (p *paper) check() {
	a := p.a
	p.title(a.t(cCheckHead))
	var said []note
	if a.status != "" {
		l := lookInk
		if a.statusBad {
			l = lookAlarm
		}
		said = append(said, note{a.status, l}, note{"", lookInk})
	}
	for _, s := range a.output {
		said = append(said, note{s, lookInk})
	}
	if a.checkCmd != "" {
		said = append(said, note{"", lookInk}, note{a.t(cCommand, a.checkCmd), lookDim})
	}
	p.lines(said, pageText, false)
	p.link(a.t(cStepBack), sheetLeft, linksY, backTo, left)
}

// folders is the part of the settings that names the folder of each game.
func (p *paper) folders() {
	a := p.a
	at := sheetLeft + 14
	for _, g := range frontGames {
		at = max(at, sheetLeft+14+int(p.wide(textWord, a.t(g.short))))
	}
	for i, g := range frontGames {
		y := 118 + i*46
		p.text(a.t(g.short), sheetLeft, y, lookRed, 130)
		b, ok := a.shownFolder(i)
		first, act := cNameFolder, action{aChooseBase, i}
		if ok {
			first = cChange
		}
		end := p.link(a.t(first), sheetRight, y, act, right)
		p.typed(fFolder0+fieldID(i), at-4, y, end-10-at, true)
		second := y + 19
		if !ok {
			if dir := a.foundInstall(i); dir != "" {
				end = p.link(a.t(cTakeFound), sheetRight, second, action{aTakeFound, i}, right)
				w := textWord.at(at, second)
				w.look, w.tail = lookDim, true
				p.put(w, a.t(cFoundGame, dir), float64(end-12-at), action{}, image.Rectangle{})
			}
			continue
		}
		index := slices.Index(a.s.Bases, b)
		end = p.link(a.t(cRemove), sheetRight, second, action{aRemoveBase, index}, right)
		if all := a.gameFolders(i); len(all) > 1 {
			now := slices.Index(all, b)
			next := slices.Index(a.s.Bases, all[(now+1)%len(all)])
			end = p.link(a.t(cOther, now+1, len(all)), end-14, second, action{aSelectBase, next}, right)
		}
		info := a.infos[b.Path]
		s, l, tip := "", lookDim, ""
		if info.Valid() {
			s, tip = a.folderState(info), a.baseNote(info)
		} else {
			s, l = a.errText(folderProblem(info)), lookAlarm
		}
		if more := a.answer(b.Path, info); len(more) > 0 {
			tip = strings.Join(more, " ")
		}
		w := textWord.at(at, second)
		w.look = l
		p.put(w, s, float64(end-12-at), action{}, image.Rectangle{}).tip = tip
	}
}

// settings is the first page of the settings: the folders of the games and what
// is changed most often.
func (p *paper) settings() {
	a := p.a
	p.title(a.t(cSettings))
	p.folders()
	p.rule(196)
	y := 220
	for _, r := range settingsRows {
		if r.daily {
			p.setting(r, y)
			y += 25
		}
	}
	end := p.link(a.t(cAllSettings), sheetLeft, linksY, action{kind: aAllSettings}, left)
	p.link(a.t(cAbout), end+24, linksY, action{kind: aAbout}, left)
	p.tip(a.t(cPointLine), false)
}

// allSettings is the page of every setting, by tabs.
func (p *paper) allSettings() {
	a := p.a
	p.title(a.t(cAllSettingsHead))
	p.tabs(settingsTabs[:], a.allTab, aSettingsTab)
	y := 146
	for _, r := range settingsRows {
		if r.tab == a.allTab {
			p.setting(r, y)
			y += 25
		}
	}
	end := p.link(a.t(cStepBack), sheetLeft, linksY, backTo, left)
	p.link(a.t(cDefaults), end+24, linksY, action{kind: aDefaults}, left)
	if strings.TrimSpace(a.s.Mission) != "" && a.s.Picker {
		p.tip(a.t(cPickerMission), true)
		return
	}
	p.tip(a.t(cPointLine), false)
}

// setting is one line of the settings: its name and its value. What it does
// stands in the line under the page while the pointer is on it.
func (p *paper) setting(r settingsRow, y int) {
	a := p.a
	label, tip := "", captionID("")
	from := len(p.items)
	p.zone(image.Rect(sheetLeft-6, y-17, sheetRight, y+8), "")
	toggle := func(on bool, act actionKind) { p.link(a.onOff(on), valueX, y, action{kind: act}, left) }
	const room = sheetRight - valueX
	switch r.kind {
	case rowSetting:
		v := viewOf(r.key)
		st, _ := launch.ByKey(v.key)
		label, tip = a.labelText(st, v), v.tip
		switch st.Kind {
		case launch.Switch:
			toggle(*v.value(&a.s).(*bool), v.act)
		case launch.Override, launch.Choice:
			p.link(a.valueText(st, v, a.s.option(st)), valueX, y, action{kind: v.act}, left)
		case launch.Number:
			p.number(v.edit, valueX, y)
		default:
			p.written(v.edit, valueX, y, room)
		}
	case rowCloseOnPlay:
		label, tip = a.t(cCloseAfterPlay), cTipClose
		toggle(a.s.CloseOnPlay, aCloseOnPlay)
	case rowGameProgram:
		label, tip = a.t(cGameProgram), cTipProgram
		p.written(fAgainrom, valueX, y, room)
	case rowLanguage:
		label, tip = a.t(cStarterLang), cTipLang
		p.languages(valueX, y, textWord, 4)
	}
	p.text(label, sheetLeft, y, lookInk, valueX-sheetLeft-10)
	for i := from; i < len(p.items); i++ {
		if it := &p.items[i]; it.tip == "" {
			it.tip = a.t(tip)
		}
	}
}

// languages are the languages of the starter's words, the spoken one underlined.
func (p *paper) languages(x, y int, w frontWord, grow int) {
	all := locale.All()
	for n := range all {
		i := len(all) - 1 - n // RU stands before EN
		on := all[i].Code == p.a.lang()
		s, one := caption(all[i].Code, cLangMark), w.at(x+n*langStep, y)
		one.side = left
		switch paper := w.look == lookInk; {
		case paper && !on:
			one.look = lookRed
		case !paper && !on:
			one.look = lookGrey
		}
		it := p.put(one, s, frontW, action{aLanguage, i}, image.Rectangle{})
		it.on = on
		it.rect = image.Rect(it.rect.Min.X-grow, y-18, it.rect.Max.X+grow, y+10)
		if on {
			it.line = langLine
		}
	}
}

// shownFolder is the folder of the game i the settings show.
func (a *app) shownFolder(i int) (base, bool) {
	for _, b := range a.gameFolders(i) {
		if launch.SameFolder(b.Path, a.look[i]) {
			return b, true
		}
	}
	if b, ok := a.gameBase(i); ok {
		return b, true
	}
	if all := a.gameFolders(i); len(all) > 0 {
		return all[0], true
	}
	return base{}, false
}

// gameFolders are the folders of the game i. One that cannot be used and was
// never played stands with the first game.
func (a *app) gameFolders(i int) []base {
	var out []base
	for _, b := range a.s.Bases {
		if a.gameIndex(b) == i {
			out = append(out, b)
		}
	}
	return out
}

// gameIndex is the game of the folder b, by frontGames: what it holds, else what
// the file remembers of it, else what it was last used for, else the first.
func (a *app) gameIndex(b base) int {
	if i := installGame(a.infos[b.Path]); b.Key != "" && i >= 0 {
		return i
	}
	if i, ok := a.s.baseGame(b.Key); ok {
		return i
	}
	for i, key := range a.s.LastOf {
		if launch.SameBaseKey(b.Key, key) {
			return i
		}
	}
	return 0
}

// about is the page that says what the starter is.
func (p *paper) about() {
	a := p.a
	p.title(a.t(cAboutHead))
	profile, saves := a.about[0], a.about[1]
	var said []note
	say := func(l look, id captionID, args ...any) { said = append(said, note{a.t(id, args...), l}) }
	say(lookInk, cAboutVersions, a.displayVersion(), a.starterVersion+" ("+shortRevision()+")")
	say(lookInk, cAboutEngine)
	say(lookInk, cAboutNotMade)
	say(lookInk, cAboutLicence)
	say(lookInk, cAboutRepository, repositoryURL)
	say(lookInk, cAboutProblems, problemsURL)
	say(lookInk, cSettingsFile, a.iniPath)
	say(lookInk, cAboutProfile, profile)
	say(lookInk, cAboutSaves, saves)
	if a.notices == "" {
		say(lookDim, cAboutNoNotices)
	} else {
		say(lookInk, cAboutTexts, filepath.Join(a.notices, "LICENSES"))
		say(lookInk, cAboutComponents)
		for _, row := range a.components {
			said = append(said, note{row, lookDim})
		}
	}
	p.lines(said, pageText, false)
	p.link(a.t(cStepBack), sheetLeft, linksY, backTo, left)
}

// firstWithSettings is the row of the first mod with settings of its own, -1
// for none.
func (a *app) firstWithSettings() int {
	return slices.IndexFunc(a.modRows(), func(r modRow) bool {
		decl, err := a.settingsOf(r.id)
		return err == nil && len(decl) > 0
	})
}
