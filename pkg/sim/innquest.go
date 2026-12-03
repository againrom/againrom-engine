package sim

import (
	"fmt"
	"slices"
)

const (
	innEscort   = 4
	innParcel   = 5
	innMessage  = 6
	innActive   = 0
	innFinished = 1
	innFailed   = 2
	innOffered  = 3
)

type InnSite struct {
	Structure StructureID
	Key       uint32
	Col, Row  int32
	Word      uint16
}

type InnMap struct {
	Sites        []InnSite
	Escorts      []EntityID
	ItemFromCode func(uint16) ItemInstance
}

func (m InnMap) Bind(w *World) []BuildingVisit {
	w.innMap = InnMap{}
	if !w.game.innDeliveries {
		return nil
	}
	byKey := make(map[uint32]int)
	for _, site := range m.Sites {
		s, ok := w.scriptStructure(site.Structure, true)
		if !ok || s.Col != site.Col || s.Row != site.Row || w.game.buildings.class(s.Kind) != VisitInn {
			continue
		}
		if i, exists := byKey[site.Key]; exists {
			w.innMap.Sites[i] = site
			continue
		}
		byKey[site.Key] = len(w.innMap.Sites)
		w.innMap.Sites = append(w.innMap.Sites, site)
	}
	w.innMap.Escorts = slices.Clone(m.Escorts)
	w.innMap.ItemFromCode = m.ItemFromCode
	if w.innMap.ItemFromCode == nil {
		w.innMap.ItemFromCode = PlainItem
	}
	return slices.Clone(w.rom2.InnGuests)
}

func (w *World) innHero(owner uint32) (Entity, bool) {
	for _, id := range w.mainHeroes {
		if e, ok := w.Entity(id); ok && e.Owner == owner {
			return e, true
		}
	}
	return Entity{}, false
}

func (v BuildingVisit) inn(w *World) (Entity, InnSite, bool) {
	if v.Class == VisitInn && w.game.innDeliveries && slices.ContainsFunc(w.rom2.InnGuests, func(g BuildingVisit) bool { return g.Entity == v.Entity && g.Structure == v.Structure }) {
		if e, ok := w.Entity(v.Entity); ok && e.OffMap && e.Alive() {
			for _, s := range w.innMap.Sites {
				if s.Structure == v.Structure {
					return e, s, true
				}
			}
		}
	}
	return Entity{}, InnSite{}, false
}

func (w *World) otherInn(giver uint32) InnSite {
	sites := w.innMap.Sites
	for {
		s := sites[w.rng.uniform(int32(len(sites)-1))]
		if s.Key != giver {
			return s
		}
	}
}

func (v BuildingVisit) OpenInn(w *World, privilege byte) {
	visitor, site, ok := v.inn(w)
	if !ok {
		return
	}
	existing := false
	for i := range w.rom2.InnQuests {
		q := &w.rom2.InnQuests[i]
		if q.Owner != visitor.Owner || q.Giver != site.Key || q.State == innFailed {
			continue
		}
		if q.State == innFinished {
			if !q.Ready && (q.Reward != 0 || privilege > 50) {
				q.preparePrizes(w)
			}
			return
		}
		existing = true
	}
	if existing || len(w.innMap.Sites) < 2 {
		return
	}
	hero, ok := w.innHero(visitor.Owner)
	if !ok {
		return
	}
	rows := slices.DeleteFunc(w.rom2.InnQuests, func(q InnQuest) bool { return q.State == innFailed && q.Owner == visitor.Owner && q.Giver == site.Key })
	w.rom2.InnQuests = rows
	total := int32(hero.SkillExperienceTotal())
	var passes uint8
	for _, q := range rows {
		if q.Giver == site.Key && q.State == innOffered {
			passes = q.OfferPasses
			break
		}
	}
	offer := func(kind uint8, subject uint32, dest InnSite, divisor int32) {
		if dest.Key == 0 || len(w.rom2.InnQuests) >= maxROM2Groups {
			return
		}
		w.rom2.InnQuests = append(w.rom2.InnQuests, InnQuest{Kind: kind, State: innOffered, Owner: visitor.Owner, Giver: site.Key, Target: dest.Key, Subject: subject, Reward: total / divisor, OfferPasses: passes})
	}
	s, _ := w.scriptStructure(site.Structure, true)
	var escorts []EntityID
	for _, id := range w.innMap.Escorts {
		unit, ok := w.Entity(id)
		if ok && unit.Owner == s.Owner && unit.Alive() && unit.Decay == DecayNone && !slices.ContainsFunc(rows, func(q InnQuest) bool { return q.Kind == innEscort && q.Subject == uint32(id) }) {
			escorts = append(escorts, id)
		}
	}
	if len(escorts) > 0 {
		escort := escorts[w.rng.uniform(int32(len(escorts)-1))]
		offer(innEscort, uint32(escort), w.otherInn(site.Key), 33)
	}
	dest := w.otherInn(site.Key)
	if site.Word != 0 {
		offer(innParcel, uint32(site.Word), dest, 100)
	}
}

func (q InnQuest) payment() int32 { return min(max(q.Reward, 250), 16383000) / 250 * 250 }

func (q *InnQuest) preparePrizes(w *World) {
	q.Ready = true
	if w.deathItems == nil {
		return
	}
	x := min(max(q.Reward, 250), 16383000)
	for _, roll := range []DeathItemRoll{{Min: x, Max: 2 * x, Mask: 0x1b7fffff}, {Min: 3 * x / 4, Max: 3 * x / 2, Mask: 0x2bffffff}} {
		items := w.deathItems(roll, func() int { return int(w.rng.raw()) })
		for _, item := range items {
			if item.Code != 0 && len(q.Prizes) < 254 {
				q.Prizes = append(q.Prizes, item.Clone())
			}
		}
	}
}

type InnOption struct {
	Key      string
	Target   uint32
	Col, Row int32
	Item     uint16
	Amount   int32
	quest    int
	prize    int
}

func (v BuildingVisit) InnOptions(w *World) []InnOption {
	e, site, ok := v.inn(w)
	if !ok {
		return nil
	}
	var out []InnOption
	for i, q := range w.rom2.InnQuests {
		if q.Owner != e.Owner || q.Giver != site.Key {
			continue
		}
		switch q.State {
		case innOffered:
			for _, dest := range w.innMap.Sites {
				if dest.Key == q.Target {
					out = append(out, InnOption{Key: fmt.Sprintf("quest%d", q.Kind), Target: q.Target, Col: dest.Col, Row: dest.Row, quest: i})
					break
				}
			}
		case innFinished:
			if !q.Ready {
				return nil
			}
			out = nil
			for j, item := range q.Prizes {
				out = append(out, InnOption{Key: "treasureitem", Item: item.Code, quest: i, prize: j})
			}
			out = append(out, InnOption{Key: "treasuremoney", Amount: q.payment(), quest: i}, InnOption{Key: "treasurexp", Amount: q.payment(), quest: i})
			return out
		}
	}
	return out
}

func (v BuildingVisit) ChooseInn(w *World, request uint32) bool {
	if request == 0xaaaaaaaa {
		e, site, ok := v.inn(w)
		if !ok {
			return false
		}
		for i, q := range w.rom2.InnQuests {
			if q.Owner == e.Owner && q.Giver == site.Key && q.State == innActive {
				w.rom2.InnQuests[i].State = innFailed
				return true
			}
		}
		return false
	}
	choices := v.InnOptions(w)
	if uint64(request) >= uint64(len(choices)) {
		return false
	}
	index := int(request)
	o := choices[index]
	q := w.rom2.InnQuests[o.quest]
	e, _, _ := v.inn(w)
	if q.State == innOffered {
		switch q.Kind {
		case innEscort:
			if !w.EntityAlive(EntityID(q.Subject)) {
				w.rom2.InnQuests = slices.Delete(w.rom2.InnQuests, o.quest, o.quest+1)
				return false
			}
		case innParcel:
			hero, ok := w.innHero(q.Owner)
			code := uint16(q.Subject) | 0x0e00
			item := w.innMap.ItemFromCode(code)
			if !ok || !w.TradeCarried(hero.ID, nil, []ItemStack{StackItem(item, 1)}, w.Purse(q.Owner)) {
				return false
			}
		case innMessage:
			q.Start = w.innTime()
		}
		q.State = innActive
		q.OfferPasses = 0
		w.rom2.InnQuests[o.quest] = q
		w.clearInnOffers(q.Giver, q.Owner)
		return true
	}
	switch o.Key {
	case "treasuremoney":
		if !w.creditMoney(e.Owner, uint32(q.payment())) {
			return false
		}
	case "treasurexp":
		w.innTraining(indexOfEntity(w.entities, e.ID), q.payment())
	case "treasureitem":
		if uint32(index) >= uint32(len(choices)-1) || !w.TradeCarried(e.ID, nil, []ItemStack{StackItem(q.Prizes[o.prize], 1)}, w.Purse(e.Owner)) {
			return false
		}
	}
	w.rom2.InnQuests = slices.Delete(w.rom2.InnQuests, o.quest, o.quest+1)
	return true
}

func (w *World) innTraining(i int, amount int32) {
	e := &w.entities[i]
	if e.ActorLoad.Source.Class == 0 && !e.NativeBasis.ScalarIsKnown(ScalarU130) {
		e.NativeBasis.Scalars[ScalarU130] = e.SkillExperienceTotal()
		e.NativeBasis.ScalarsPresent = true
		e.NativeBasis.ScalarKnown |= 1 << ScalarU130
	}
	cap := w.rules.SkillXP(100)
	var carry int32
	for s := int32(1); s <= 5; s++ {
		if s == 5 || s == e.MainSkill {
			carry += amount / 5
		} else {
			carry = (carry >> 3) + amount/40
		}
		gained := int32(min(int64(carry), max(0, int64(cap)-int64(e.SkillXP[s]))))
		e.SkillXP[s] = min(cap, e.SkillXP[s]+gained)
		if e.ActorLoad.Source.Class == 2 {
			e.ActorLoad.Source.SkillXP[s] = uint32(e.SkillXP[s])
		}
		carry -= gained
		if e.SkillXP[s] < cap {
			level := w.game.skillAward.heldLevel(w.rules, e.SkillXP[s])
			if level > w.trainedSkill(i, s) {
				w.writeTrainedSkill(i, e, s, level)
			}
		}
	}
}
