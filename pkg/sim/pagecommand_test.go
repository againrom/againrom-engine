package sim

import (
	"reflect"
	"testing"
)

type oneDeal struct {
	trade TradeDeal
}

func (d oneDeal) TradeDeal(ticket uint32) (TradeDeal, bool) { return d.trade, ticket == 1 }
func (d oneDeal) WearDeal(uint32) (WearDeal, bool)          { return WearDeal{}, false }

func TestPageCommandsChangeTheWorldOnlyWhenAStepAppliesThem(t *testing.T) {
	inn, _, v := innVisitWorld(t)
	enterQuestInn(t, inn, v, 0)
	inn.inn.InnQuests[0].State = innActive
	if _, ok := inn.AfterPage([]Command{ChooseInn(v, InnGiveUp)}, nil); ok || inn.inn.InnQuests[0].State != innActive {
		t.Fatal("deal preview took a quest action")
	}
	w := cheatWorld(t)
	if !w.CheatAddItem(1, StackItem(PlainItem(0xe03), 2)) || !w.CheatAddGold(SelfSlot, 50) {
		t.Fatal("setup refused")
	}
	deals := oneDeal{TradeDeal{Sold: []int{0}, Bought: []ItemStack{StackItem(PlainItem(0xe05), 1)}, Purse: 30}}
	queued := []Command{TradeCarried(1, 1), PickUpUnderfoot(1)}
	hash, tick := w.Hash(), w.Tick()
	if _, ok := w.AfterPage(queued, deals); ok || w.Hash() != hash {
		t.Fatal("preview accepted a pickup or changed the pack")
	}
	if ahead, ok := w.AfterPage(queued[:1], deals); !ok || ahead.Purse(SelfSlot) != 30 || w.Hash() != hash {
		t.Fatal("deal preview did not isolate the purse")
	}
	if StepHeld(w, queued[:0], deals); w.Hash() != hash {
		t.Fatal("an empty held step changed the world")
	}
	if rep := StepReported(w, queued[:1]); w.Tick() != tick+1 || len(rep.Settled) != 1 || rep.Settled[0].OK {
		t.Fatalf("a step with no deal source took the deal: %+v", rep.Settled)
	}
	w = cheatWorld(t)
	w.CheatAddItem(1, StackItem(PlainItem(0xe03), 2))
	w.CheatAddGold(SelfSlot, 50)
	hash, tick = w.Hash(), w.Tick()
	rep := StepHeld(w, queued[:1], deals)
	carried, _ := w.Carried(1)
	if len(rep.Settled) != 1 || !rep.Settled[0].OK || w.Hash() == hash || w.Tick() != tick || w.Purse(SelfSlot) != 30 ||
		!reflect.DeepEqual(carried, []uint16{0xe03, 0xe05}) {
		t.Fatalf("held deal: settled %+v purse %d carry %x tick %d", rep.Settled, w.Purse(SelfSlot), carried, w.Tick())
	}
}
