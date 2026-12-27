package sim

import "slices"

// InnRewardShow is how the Inn page shows a reward entry and counts it on
// the reward line.
type InnRewardShow uint8

const (
	InnRewardNone  InnRewardShow = iota // not a reward entry
	InnRewardItem                       // an item cell, the line shows its count
	InnRewardMoney                      // the money cell; the line's gold
	InnRewardXP                         // the experience cell; the line's experience
	InnRewardAlly                       // the ally cell and portrait, the line names this ally
)

// innReward is one row of the reward table: the entry key, how the page
// shows it, the row's entries of a finished quest's list and its payment
// of one chosen entry.
type innReward struct {
	key     string
	show    InnRewardShow
	entries func(q InnQuest) []InnOption
	pay     func(w *World, e Entity, q InnQuest, o InnOption) bool
}

// innRewards is the reward table in list order: the prize items, the gold,
// the experience, the ally entry and then the enchant entry when made
// (R2-ENGINE-3970, R2-ENGINE-3855). Gold goes to the purse, experience
// through skill training, an item to the pack, the enchant entry by
// innEnchant (R2-ENGINE-2342, R2-ENGINE-2369).
var innRewards = []innReward{
	{key: "treasureitem", show: InnRewardItem, entries: rewardPrizes, pay: payRewardPrize},
	{key: "treasuremoney", show: InnRewardMoney, entries: rewardPayment,
		pay: func(w *World, e Entity, q InnQuest, _ InnOption) bool {
			return w.creditMoney(e.Owner, int64(q.payment()))
		}},
	{key: "treasurexp", show: InnRewardXP, entries: rewardPayment,
		pay: func(w *World, e Entity, q InnQuest, _ InnOption) bool {
			w.innTraining(indexOfEntity(w.entities, e.ID), q.payment())
			return true
		}},
	{key: "treasureally", show: InnRewardAlly, entries: rewardAlly,
		pay: func(w *World, e Entity, q InnQuest, _ InnOption) bool { return w.innAllyJoin(e, q.Ally) }},
	{key: "treasureenchant", show: InnRewardItem, entries: rewardEnchant,
		pay: func(w *World, e Entity, q InnQuest, o InnOption) bool {
			return o.prize < len(q.Prizes) && w.innEnchant(e, q, q.Prizes[o.prize])
		}},
}

// innRewardOf is the reward row keyed key; ok is false for a key no row
// names.
func innRewardOf(key string) (row innReward, ok bool) {
	if i := slices.IndexFunc(innRewards, func(r innReward) bool { return r.key == key }); i >= 0 {
		return innRewards[i], true
	}
	return innReward{}, false
}

// InnRewardShowOf is how the page shows an entry keyed key; InnRewardNone
// for a key no reward row names.
func InnRewardShowOf(key string) InnRewardShow {
	row, _ := innRewardOf(key)
	return row.show
}

// rewardList is finished quest row i's reward list: each row's entries in
// table order, each requested by its place in the list.
func (q InnQuest) rewardList(i int) []InnOption {
	var out []InnOption
	for _, row := range innRewards {
		for _, o := range row.entries(q) {
			o.Key, o.quest, o.Request = row.key, i, uint32(len(out))
			out = append(out, o)
		}
	}
	return out
}

// rewardItems is how many of q's prizes are prize items: all but the
// enchant piece, the last prize when made.
func rewardItems(q InnQuest) int {
	if q.Enchant != 0 {
		return len(q.Prizes) - 1
	}
	return len(q.Prizes)
}

func rewardPrizes(q InnQuest) []InnOption {
	var out []InnOption
	for j := range rewardItems(q) {
		amount := int32(1)
		if len(q.PrizeCounts) == len(q.Prizes) && q.PrizeCounts[j] != 0 {
			amount = int32(q.PrizeCounts[j])
		}
		out = append(out, InnOption{Item: q.Prizes[j].Code, Amount: amount, prize: j})
	}
	return out
}

func rewardPayment(q InnQuest) []InnOption { return []InnOption{{Amount: q.payment()}} }

func rewardAlly(q InnQuest) []InnOption {
	if q.Ally == 0 {
		return nil
	}
	return []InnOption{{Subject: uint32(q.Ally)}}
}

func rewardEnchant(q InnQuest) []InnOption {
	if q.Enchant == 0 {
		return nil
	}
	items := rewardItems(q)
	return []InnOption{{Item: q.Prizes[items].Code, Amount: 1, prize: items}}
}

// payRewardPrize puts the chosen prize item into the pack at its count and
// reports it as just picked up (R2-ENGINE-5972).
func payRewardPrize(w *World, e Entity, q InnQuest, o InnOption) bool {
	if o.prize >= len(q.Prizes) {
		return false
	}
	count := uint32(o.Amount)
	before, _ := w.CarriedStacks(e.ID)
	if !w.TradeCarried(e.ID, nil, []ItemStack{StackItem(q.Prizes[o.prize], count)}, w.Balance(e.Owner)) {
		return false
	}
	after, _ := w.CarriedStacks(e.ID)
	w.castObservation.recordItemGrant(ItemGrant{Holder: e.ID, Before: before, After: after, Reward: true})
	return true
}
