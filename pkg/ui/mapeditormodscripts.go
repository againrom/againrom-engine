package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/modui"
	"againrom/pkg/namefold"
)

type ModScripts interface {
	CheckScripts(preview bool) ([]string, []ScriptPreview, error)
}

type ScriptPreview struct {
	modui.Entry
	SampleItems modui.Units
	app         *App
	index       int
	town        string
	square      bool
	prepare     func()
}

func (a *App) TownScriptPreviews(mod string, selectTown func(int, bool)) []ScriptPreview {
	var out []ScriptPreview
	f := a.flow
	host := f.town.(modRoomHost)
	host.ModSquares(func(square ModSquare) {
		id, key := square.ID, square.Key
		for i, s := range f.modUI.screens {
			v := s.Entry
			if v == nil || v.Fill == nil || v.Mod != mod || v.Place != "town" || !f.entryInTown(v, key) {
				continue
			}
			p := ScriptPreview{Entry: *v, app: a, index: i, town: fmt.Sprintf("%d %s", id, key), prepare: func() { selectTown(id, v.Hero == "mage") }}
			p.square = true
			out = append(out, p)
			p.square = false
			out = append(out, p)
		}
	})
	return out
}

type scriptReport struct {
	Lines   []string `json:"lines"`
	Error   string   `json:"error,omitempty"`
	Window  string   `json:"window,omitempty"`
	next    int
	picture *image.RGBA
}

func (e *MapEditor) checkScripts(preview bool) (*scriptReport, error) {
	host, ok := Seam[ModScripts](e.modEdits())
	if !ok {
		return nil, errNoEditHost
	}
	lines, windows, err := host.CheckScripts(preview)
	report := &scriptReport{Lines: lines}
	if err != nil {
		report.Error = err.Error()
		return report, nil
	}
	if !preview {
		return report, nil
	}
	if len(windows) == 0 {
		report.Lines = append(report.Lines, e.word("editor.mod.scripts.none"))
		return report, nil
	}
	n := 0
	if last := e.obj.scripts; last != nil {
		n = last.next % len(windows)
	}
	entry := windows[n]
	report.Window, report.next = entry.Name, n+1
	report.Lines = append(report.Lines, e.word("editor.mod.scripts.sample")+" "+entry.Name)
	var pic *image.RGBA
	if entry.app != nil {
		report.Lines = append(report.Lines, entry.town)
		if entry.square {
			report.Lines = append(report.Lines, e.word("editor.mod.scripts.square"))
		}
		pic, err = entry.picture(report)
	} else {
		pic, err = e.scriptPicture(entry)
	}
	if err != nil {
		report.Error = err.Error()
	} else {
		report.picture = pic
	}
	return report, nil
}

func (p ScriptPreview) picture(report *scriptReport) (*image.RGBA, error) {
	a := p.app
	f := a.flow
	p.prepare()
	f.showTown("")
	if p.square {
		return a.composeTownScreen()
	}
	return a.previewPage(p.index, ScreenTown, report)
}

func (a *App) previewPage(index int, back Screen, report *scriptReport) (*image.RGBA, error) {
	f := a.flow
	entry := f.modUI.screens[index].Entry
	fill := entry.Fill
	var failure error
	entry.Fill = func(v modui.View) (modui.Row, error) {
		row, err := fill(v)
		failure = err
		return row, err
	}
	defer func() { entry.Fill = fill }()
	f.openModScreen(index, back, 0)
	if failure != nil {
		return nil, failure
	}
	if f.screen != ScreenMod {
		return nil, fmt.Errorf("%s", a.HeadlessMessageText())
	}
	page := f.modPage()
	page.backdrop = false
	if page.room != nil && report != nil {
		page.room.cut = func(n int, name string) {
			line := fmt.Sprintf(f.word("editor.mod.scripts.cut"), n, name)
			if !slices.Contains(report.Lines, line) {
				report.Lines = append(report.Lines, line)
			}
		}
	}
	pic := a.settingsPicture(page)
	return pic.SubImage(page.dialog.Rectangle).(*image.RGBA), nil
}

// Only the picture reaches the editor. The preview has no mission, input
// loop, setting writer or button handler.
func (e *MapEditor) scriptPicture(entry ScriptPreview) (*image.RGBA, error) {
	a := NewApp("", nil, nil, nil)
	f := a.flow
	f.words.Engine = e.editorBook()
	if face := e.bodyFont(); face != nil {
		font := *face
		font.Encode = nil
		f.menuFont = &font
		if face.Encode != nil {
			f.encodeMenuKey = func(r rune) (byte, bool) {
				s := face.Encode(string(r))
				if len(s) != 1 {
					return 0, false
				}
				return s[0], true
			}
		}
	}
	f.viewer = &Viewer{}
	f.viewer.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) {
		sample := modui.Snapshot{SampleItems: entry.SampleItems, HasHero: true, Mage: entry.Hero == "mage", Kills: 7, Gear: &modui.Gear{}}
		sample.Hero.ID = 1
		sample.Hero.HP = 75
		sample.Hero.MaxHP = 100
		sample.Hero.Mana = 40
		return 1, sample
	})
	shown := entry.Entry
	if shown.Place == modui.Portrait {
		// It has no page: the picture shows its button in a window.
		fill := shown.Fill
		shown.Place, shown.Fill = "panel", func(v modui.View) (modui.Row, error) {
			row, err := fill(v)
			page := modui.Row{Kind: "window", Label: shown.Caption, Read: row.Read}
			if row.Kind != "" {
				page.Children = []modui.Row{row}
			}
			return page, err
		}
	}
	if err := a.SetModScreens(nil, shown); err != nil {
		return nil, err
	}
	return a.previewPage(0, ScreenMap, nil)
}

func (e *MapEditor) scriptNotes(foot *popupSpec, width int, id string) {
	report := e.obj.scripts
	if report.Error != "" {
		first := len(foot.Notes)
		e.addNote(foot, NoteWarning, "", report.Error, width)
		if !strings.HasPrefix(report.Error, "mod \"") || strings.HasPrefix(report.Error, "mod "+strconv.Quote(id)+": ") {
			for i := first; i < len(foot.Notes); i++ {
				e.modStatusLinks[i] = modPageScripts
			}
		}
	}
	for _, line := range report.Lines {
		e.addNote(foot, NoteInfo, "", line, width)
	}
}

// Prefer the innermost file and the longest matching path.
func (e *MapEditor) scriptLocation() {
	report := e.obj.scripts
	if report == nil || e.applyModField() != nil || e.obj.scripts != report {
		return
	}
	groups := modGroups(e.obj.fields)
	best, field, line := -1, -1, 0
	for i, f := range e.obj.fields {
		if f.Group == "" || f.ReadOnly {
			continue
		}
		group := namefold.ModTree(f.Group)
		for at := len(report.Error) - 1; at >= len(f.Group) && at >= best; at-- {
			if report.Error[at] != ':' || namefold.ModTree(report.Error[at-len(f.Group):at]) != group {
				continue
			}
			if at == best && len(f.Group) <= len(e.obj.fields[field].Group) {
				break
			}
			digits, _, _ := strings.Cut(report.Error[at+1:], ":")
			n, err := strconv.Atoi(digits)
			if err == nil && n > 0 {
				best, field, line = at, i, n
				break
			}
		}
	}
	if field < 0 {
		return
	}
	if e.modChosen == nil {
		e.modChosen = map[int]int{}
	}
	e.modChosen[modPageScripts], e.modReveal = slices.Index(groups, e.obj.fields[field].Group), true
	e.modFieldsTop = 0
	e.focusObjectField(field)
	delete(e.obj.textFirst, field)
	if m, _ := e.inputModel(); m != nil {
		at := 0
		for line > 1 {
			i := strings.IndexByte(m.Text[at:], '\n')
			if i < 0 {
				break
			}
			at += i + 1
			line--
		}
		m.MoveTo(utf8.RuneCountInString(m.Text[:at]), false)
	}
}
