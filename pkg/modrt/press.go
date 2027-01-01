package modrt

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"go.starlark.net/starlark"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

// pagePress runs the functions of one map page at a step of the game.
type pagePress struct {
	mod, page, hero, lang string
	handlers              map[drawName]*starlark.Function
	open                  func(*starlark.Function) string
	call                  func(modui.View, starlark.Callable, string, int, *action) (*pageToken, error)
}

// onMap: the press stands on a page of a running mission.
func (a *action) onMap() bool { return a != nil && (a.step || a.Order != nil) }

// carry readies the order a press becomes at its first acting call.
func (a *action) carry(handlers map[drawName]*starlark.Function, fn starlark.Callable, o rules.PressOrder) {
	if f, ok := fn.(*starlark.Function); ok {
		o.File, o.Func = f.Position().Filename(), f.Name()
	}
	a.order, a.known = o, handlers[drawName{o.File, o.Func}] != nil
}

// unavailable stops a call that acts where nothing takes it. On a map page the
// whole press goes on as an order instead.
func (a *action) unavailable() error {
	if a.Order == nil {
		return a.stop(a.Unavailable)
	}
	if !a.known {
		return a.stop(a.Word("mods.act.handler"))
	}
	a.sent = true
	return errors.New("the press goes on at a step of the game")
}

// stepSource is the World as a press reads it at its step.
type stepSource interface {
	rules.UnitSource
	Seconds() uint64
	Spell(id uint32, spell int) rules.BookSpell
	Cells(id uint32) []rules.PressCell
	Book(id uint32) []uint16
}

// stepUnits is a page's source at a step. It has no shown name and no picture,
// which every machine has in its own language.
type stepUnits struct {
	stepSource
	party []uint32
}

func (u stepUnits) Open() rules.UnitSource {
	picture, ok := u.stepSource.Open().(stepSource)
	if !ok {
		return u
	}
	return stepUnits{picture, u.party}
}

func (u stepUnits) Party() []uint32                             { return u.party }
func (stepUnits) Member(uint32) string                          { return "" }
func (stepUnits) ItemName(rules.ItemRef) string                 { return "" }
func (stepUnits) PlayerName(uint32) string                      { return "" }
func (stepUnits) ChoiceName(rules.ItemChoice) string            { return "" }
func (stepUnits) ItemCell(rules.ItemRef) modui.Cell             { return modui.Cell{} }
func (stepUnits) ItemLines(rules.ItemRef, *modui.Cell) []string { return nil }

// gear lists the things and the spells of hero id in the order of his page,
// with the gold his pack shows.
func (u stepUnits) gear(id uint32, gold int64) *modui.Gear {
	g := &modui.Gear{}
	for _, c := range u.Cells(id) {
		g.Items = append(g.Items, modui.Cell{Slot: c.Slot, Pack: c.Pack, Count: c.Count})
	}
	if gold != 0 {
		g.Items = append(g.Items, modui.Cell{Purse: true, Balance: gold})
	}
	for _, spell := range u.Book(id) {
		g.Book = append(g.Book, modui.Cell{ID: int(spell)})
	}
	return g
}

// stepAct gives the units after a call in the form a page reads.
type stepAct struct {
	rules.Act
	party []uint32
}

func (a stepAct) Units() rules.UnitSource {
	if s, ok := a.Act.Units().(stepSource); ok {
		return stepUnits{s, a.party}
	}
	return noUnits{}
}

const stepPress = "a press that acts on a map"

// unnamed refuses a shown name in an event and in a press at its step.
func unnamed(page modui.Units, source string) error {
	if page == nil {
		return shownName(source)
	}
	if _, step := page.(stepUnits); step {
		return shownNameIn(source, stepPress)
	}
	return nil
}

func (p *pagePress) run(e rules.Event) {
	press, answer := e.Press, e.Press.Answer
	fn := p.handlers[drawName{press.File, press.Func}]
	source, ok := e.Units.(stepSource)
	if fn == nil || !ok || e.Act == nil || (p.hero == "") != e.NoHero || p.hero == "mage" && !press.Mage || p.hero == "fighter" && press.Mage {
		return
	}
	party := make([]uint32, len(e.Party))
	for i, u := range e.Party {
		party[i] = u.ID
	}
	units := stepUnits{source, party}
	view := modui.View{Local: press.Local, Texts: press.Texts,
		Snapshot: modui.Snapshot{Gold: press.Gold, Mission: e.Mission, Kills: press.Kills, Units: units}}
	if !e.NoHero {
		var gold int64
		if press.Purse {
			gold = press.Gold
		}
		view.Hero, view.HasHero, view.Mage, view.Gear = e.Hero, true, press.Mage, units.gear(e.Hero.ID, gold)
	}
	view.Live = press.Live
	act := &action{Press: modui.Press{State: stepAct{e.Act, party}}, step: true, store: e.Store, chance: e.Chance, lang: p.lang, open: p.open}
	tok, err := p.call(view, fn, press.ID, press.Index, act)
	act.texts.tell(e)
	row, fault := act.result(tok)
	if err == nil {
		err = fault
	}
	answer.Refused, answer.Messages = rules.Refusal{}, row.Messages
	for _, c := range row.Children {
		answer.Calls = append(answer.Calls, rules.PressCall{Kind: c.Kind, ID: c.ID, Value: c.Value})
	}
	switch {
	case err == nil:
	case act.refused.Word != "":
		answer.Refused = act.refused
	case act.notice != "":
		answer.Messages = append(answer.Messages, act.notice)
	default:
		answer.Fault = pageFault(p.mod, fn.Position(), fn.Name(), err).Error()
	}
}

// pressing is the decision of the presses of every mod, false without a page
// that acts on a map.
func (sh *shared) pressing(opt Options, digest string) (rules.Decision, bool) {
	if len(sh.presses) == 0 {
		return rules.Decision{}, false
	}
	var mods []string
	for _, p := range sh.presses {
		if !slices.Contains(mods, p.mod) {
			mods = append(mods, p.mod)
		}
	}
	find := func(o rules.PressOrder) *pagePress {
		for i := range sh.presses {
			if p := &sh.presses[i]; p.mod == o.Mod && p.page == o.Page && p.handlers[drawName{o.File, o.Func}] != nil {
				return p
			}
		}
		return nil
	}
	var told sync.Map
	return rules.Decision{Mod: strings.Join(mods, ","), Digest: digest, Calls: 1,
		Knows: func(o rules.PressOrder) bool { return find(o) != nil },
		Decide: func(e rules.Event, over bool) int64 {
			if e.Press == nil || over {
				return 0
			}
			p := find(e.Press.PressOrder)
			if p == nil {
				return 0
			}
			p.run(e)
			fault := e.Press.Answer.Fault
			if opt.Trace != nil {
				opt.Trace(fmt.Sprintf("tick %d %s press %s %s player %d %s", e.Tick, p.mod, p.page, e.Press.Func, e.Press.Player, fault))
			}
			if fault != "" && opt.Report != nil {
				if _, seen := told.LoadOrStore(fault, true); !seen {
					opt.Report(fault)
				}
			}
			return 0
		}}, true
}
