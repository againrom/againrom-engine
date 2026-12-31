package game

import (
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// pressPage puts a press on a page of the running map among the local player's
// orders.
func (f *FrontEnd) pressPage(actor uint32, bound bool, text string) {
	mw := f.live
	if mw == nil || mw.world == nil {
		return
	}
	hero := sim.PressNoHero
	if bound {
		hero = sim.EntityID(actor)
	}
	mw.pending = append(mw.pending, sim.PressPage(mw.localSlot, hero, text))
}

// pressedPages lists the local player's presses the World has not run. A step
// that drops one ends its wait too.
func (f *FrontEnd) pressedPages() (out []rules.PressOrder) {
	if f.live == nil {
		return nil
	}
	f.live.eachQueued(func(commands []sim.Command, _ []bool) {
		for _, c := range commands {
			if c.Kind != sim.KindModPress {
				continue
			}
			if order, ok := rules.ReadPress(c.Text); ok {
				out = append(out, order)
			}
		}
	})
	return out
}

// answerPresses shows the answers of the local player's presses to him alone.
func (mw *mapWorld) answerPresses(answers []rules.PressAnswer) {
	for _, answer := range answers {
		if answer.Player == mw.localSlot && mw.view != nil {
			mw.view.AnswerPress(answer)
		}
	}
}
