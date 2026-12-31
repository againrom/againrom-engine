package ui

import (
	"errors"
	"slices"
	"strings"

	"againrom/pkg/modui"
)

// callHost is where the calls of a press go: the settings of its page and the
// hand sets of its hero. bound says that the page has a hero.
type callHost struct {
	mod     string
	hero    uint32
	bound   bool
	options func(hero bool) []LiveOption
	kit     func(mod string, actor uint32, set int) (KitRow, bool)
}

// runCalls gives h the calls of a press and returns the last open or close,
// which is for the page.
func (f *flow) runCalls(h callHost, calls []modui.Row) (leave modui.Row) {
	for _, call := range calls {
		switch call.Kind {
		case "set", "reset":
			f.changeLive(h, call)
		case "swap", "take":
			h.orderKit(call)
		case "open", "close":
			leave = call
		}
	}
	return leave
}

// AnswerPress keeps what a press of this player said at its step until the
// next frame shows it.
func (v *Viewer) AnswerPress(answer modui.PressAnswer) {
	v.pressAnswers = append(v.pressAnswers, answer)
}

func (f *flow) pressedPages() []modui.PressOrder {
	if f.gameOptions.Pressed == nil || !f.overMission() {
		return nil
	}
	return f.gameOptions.Pressed()
}

// pressWaits reports that control id of the open page, or its row index, waits
// for the step of its press.
func (f *flow) pressWaits(id string, index int) bool {
	m := &f.modUI
	if m.open < 0 || m.open >= len(m.screens) || m.screens[m.open].Entry == nil {
		return false
	}
	return f.entryWaits(m.screens[m.open].Entry, id, index)
}

func (f *flow) entryWaits(e *modui.Entry, id string, index int) bool {
	return slices.ContainsFunc(f.pressedPages(), func(o modui.PressOrder) bool {
		return o.Mod == e.Mod && o.Page == e.Name && o.ID == id && o.Index == index
	})
}

// orderPress sends a press that acts. While one waits, another is not taken.
func (f *flow) orderPress(view modui.View, order modui.PressOrder) {
	if len(f.pressedPages()) != 0 {
		return
	}
	text, ok := order.Text()
	if !ok {
		f.sayView(f.word("mods.act.large"), MessageWhite)
		return
	}
	f.gameOptions.Press(view.Hero.ID, view.HasHero, text)
}

// pressAnswered shows the answer of a press after its step. Only the page that
// was pressed, or the portrait on the bare map, opens another or closes.
func (f *flow) pressAnswered(answer modui.PressAnswer) {
	m := &f.modUI
	row := modui.Row{Messages: answer.Messages}
	for _, c := range answer.Calls {
		row.Children = append(row.Children, modui.Row{Kind: c.Kind, ID: c.ID, Value: c.Value})
	}
	if answer.Refused.Word != "" {
		row.Messages = append(row.Messages, answer.Refused.Text(f.word))
	}
	var err error
	if answer.Fault != "" {
		err = errors.New(answer.Fault)
	}
	host := callHost{mod: answer.Mod, hero: answer.Hero, bound: answer.HasHero, options: func(hero bool) []LiveOption {
		if f.gameOptions.Live == nil || hero && !answer.HasHero {
			return nil
		}
		return f.gameOptions.Live(hero, answer.Hero)
	}}
	if answer.HasHero {
		host.kit = f.gameOptions.Kit
	}
	if f.screen == ScreenMod && f.overMission() && m.open >= 0 && m.open < len(m.screens) {
		if e := m.screens[m.open].Entry; e != nil && e.Mod == answer.Mod && e.Name == answer.Page {
			m.dynamic.changed = true
			f.showAnswer(e, row, err, host, true)
			return
		}
	}
	if i := slices.IndexFunc(m.screens, func(s ModScreen) bool {
		return s.Entry != nil && s.Entry.Place == modui.Portrait && s.Entry.Mod == answer.Mod && s.Entry.Name == answer.Page
	}); i >= 0 && f.screen == ScreenMap {
		f.showAnswer(m.screens[i].Entry, row, err, host, true)
		return
	}
	f.runCalls(host, row.Children)
	if err != nil {
		f.sayFault(err, row.Messages...)
	} else if len(row.Messages) > 0 {
		f.sayView(strings.Join(row.Messages, " "), MessageWhite)
	}
}
