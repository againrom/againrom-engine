package sim

import "testing"

func TestPendingCommandKinds(t *testing.T) {
	immediate := map[uint8]string{
		KindReturnHero:    "only network sessions send this order and they have no SAVE",
		KindLeaveBuilding: "LOAD reads inn guests from the world and sends them out again when the page closes",
		KindTradeCarried:  "the trade needs the open shop page, which SAVE omits",
		KindWearCarried:   "the equipment change needs the open shop page, which SAVE omits",
		KindOpenInn:       "the visit belongs to the open inn page, which SAVE omits",
		KindChooseInn:     "the choice belongs to the open inn page, which SAVE omits",
	}
	for id, row := range commandKinds {
		kind := uint8(id)
		reason, now := immediate[kind]
		if !row.Known {
			if kind <= KindPickUpUnderfoot || kind == KindPlayerDropGold || kind >= KindPlayerParameter && kind <= KindModPress || now || row.Pending {
				t.Errorf("command %d lacks a known row, restore it in commandKinds", kind)
			}
			continue
		}
		if now && row.Pending {
			t.Errorf("command %d cannot wait in a save (%s), clear Pending or revise the exception", kind, reason)
		} else if !now && !row.Pending {
			t.Errorf("command %d would be lost on saving, set Pending or document its immediate use", kind)
		}
	}
}
