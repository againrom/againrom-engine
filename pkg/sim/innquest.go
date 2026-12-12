package sim

import (
	"fmt"
	"slices"
)

const (
	innKill     = 1
	innHunt     = 2
	innEscort   = 4
	innParcel   = 5
	innMessage  = 6
	innActive   = 0
	innFinished = 1
	innFailed   = 2
	innOffered  = 3
)

// InnOfferKey is the first request value that names an offer by its key;
// a value below it indexes the list the page shows (R2-ENGINE-3731).
const InnOfferKey = 0x100

// InnGiveUp is the request that gives up the visitor's open quest of the
// Inn (R2-ENGINE-1912, R2-ENGINE-2366).
const InnGiveUp = 0xaaaaaaaa

// innHuntMost is the largest kill count a hunt offer names (R2-ENGINE-536).
const innHuntMost = 9

// innHuntDivisor divides the hero's experience total into a kill offer's
// reward: the offer classes' reward fields are unread, so a kill pays as a
// parcel does.
const innHuntDivisor = 100

type InnSite struct {
	Structure StructureID
	Key       uint32
	Col, Row  int32
	Word      uint16
}

// InnMap is the map's Inn data: the Inns, the units whose type-6 flag bit 4
// makes them escorts (block 6) and bit 1 kill targets (block 2), and the
// item a parcel word names (R2-ENGINE-537).
type InnMap struct {
	Sites        []InnSite
	Escorts      []EntityID
	Targets      []EntityID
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
	w.innMap.Targets = slices.Clone(m.Targets)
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

// otherInn draws another Inn of the map; an Inn that is the map's only one
// has none (R2-ENGINE-2341).
func (w *World) otherInn(giver uint32) InnSite {
	sites := w.innMap.Sites
	if len(sites) < 2 {
		return InnSite{}
	}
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
	if existing || !w.visits && len(w.innMap.Sites) < 2 {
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
	hunt := func(kind uint8, subject uint32, count uint8) {
		if len(w.rom2.InnQuests) < maxROM2Groups {
			w.rom2.InnQuests = append(w.rom2.InnQuests, InnQuest{Kind: kind, State: innOffered, Owner: visitor.Owner, Giver: site.Key, Subject: subject, Count: count, Reward: total / innHuntDivisor, OfferPasses: passes})
		}
	}
	if w.visits {
		if class, count, ok := w.innHuntDraw(visitor.Owner); ok {
			hunt(innHunt, class, count)
		}
	}
	var targets []EntityID
	for _, id := range w.innMap.Targets {
		if !w.visits {
			break
		}
		unit, ok := w.Entity(id)
		if ok && unit.Owner != s.Owner && unit.Alive() && !unit.OffMap && unit.Decay == DecayNone {
			targets = append(targets, id)
		}
	}
	if len(targets) > 0 {
		hunt(innKill, uint32(targets[w.rng.uniform(int32(len(targets)-1))]), 1)
	}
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

// innHuntDraw is block 1 of the offer generator: the living creatures of
// owners that hold no main hero, counted per class in entity order, one class
// drawn and its count kept to nine (R2-ENGINE-536). DIV-5310 names the gates
// this build does not apply.
func (w *World) innHuntDraw(visitor uint32) (uint32, uint8, bool) {
	var classes []int32
	counts := make(map[int32]int)
	for _, e := range w.entities {
		if e.TypeID == 0 || e.Owner == visitor || !e.Alive() || e.OffMap || e.Decay != DecayNone {
			continue
		}
		if _, player := w.innHero(e.Owner); player {
			continue
		}
		if counts[e.Class] == 0 {
			classes = append(classes, e.Class)
		}
		counts[e.Class]++
	}
	if len(classes) == 0 {
		return 0, 0, false
	}
	class := classes[w.rng.uniform(int32(len(classes)-1))]
	return uint32(class), uint8(min(counts[class], innHuntMost)), true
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

// InnOption is one entry of an Inn's list for its visitor: an offer, named
// by Request from InnOfferKey up, or a prize, named by its index. Kind is the
// offer's quest kind, Subject its unit or class and Count its kill count.
type InnOption struct {
	Key      string
	Request  uint32
	Kind     uint8
	Subject  uint32
	Count    uint8
	Target   uint32
	Col, Row int32
	Item     uint16
	Amount   int32
	Failed   bool
	Giver    uint32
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
			if o, ok := q.option(w, i); ok {
				o.Request = InnOfferKey + uint32(len(out))
				out = append(out, o)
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
			for j := range out {
				out[j].Request = uint32(j)
			}
			return out
		}
	}
	return out
}

// option is quest row i as a list entry; a delivery whose Inn the map no
// longer holds has none.
func (q InnQuest) option(w *World, i int) (InnOption, bool) {
	o := InnOption{Key: fmt.Sprintf("quest%d", q.Kind), Kind: q.Kind, Subject: q.Subject, Count: q.Count, Target: q.Target, Giver: q.Giver, quest: i}
	if q.Target == 0 {
		return o, true
	}
	for _, dest := range w.innMap.Sites {
		if dest.Key == q.Target {
			o.Col, o.Row = dest.Col, dest.Row
			return o, true
		}
	}
	return InnOption{}, false
}

// InnHeld is the visitor's open quest of this Inn, the one request
// InnGiveUp gives up.
func (v BuildingVisit) InnHeld(w *World) (InnOption, bool) {
	e, site, ok := v.inn(w)
	if !ok {
		return InnOption{}, false
	}
	for i, q := range w.rom2.InnQuests {
		if q.Owner == e.Owner && q.Giver == site.Key && q.State == innActive {
			return q.option(w, i)
		}
	}
	return InnOption{}, false
}

// InnTaken is the visitor's open quests of every Inn, in row order.
func (v BuildingVisit) InnTaken(w *World) []InnOption {
	e, _, ok := v.inn(w)
	if !ok {
		return nil
	}
	return v.InnOpenQuests(w, e.Owner)
}

func (BuildingVisit) InnOpenQuests(w *World, owner uint32) []InnOption {
	var out []InnOption
	for i, q := range w.rom2.InnQuests {
		if q.Owner != owner || q.State != innActive {
			continue
		}
		if o, ok := q.option(w, i); ok {
			out = append(out, o)
		}
	}
	return out
}

func (v BuildingVisit) ChooseInn(w *World, request uint32) bool {
	if request == InnGiveUp {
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
	index := int(request)
	if request >= InnOfferKey {
		index = slices.IndexFunc(choices, func(o InnOption) bool { return o.Request == request })
	}
	if index < 0 || uint64(index) >= uint64(len(choices)) {
		return false
	}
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
	if !w.payInnOption(e, q, o) {
		return false
	}
	w.rom2.InnQuests = slices.Delete(w.rom2.InnQuests, o.quest, o.quest+1)
	return true
}

// payInnOption pays one entry of a finished quest's reward list to the
// visitor: gold to the purse, experience through skill training, an item to
// the pack.
func (w *World) payInnOption(e Entity, q InnQuest, o InnOption) bool {
	switch o.Key {
	case "treasuremoney":
		return w.creditMoney(e.Owner, uint32(q.payment()))
	case "treasurexp":
		w.innTraining(indexOfEntity(w.entities, e.ID), q.payment())
	case "treasureitem":
		return o.prize < len(q.Prizes) && w.TradeCarried(e.ID, nil, []ItemStack{StackItem(q.Prizes[o.prize], 1)}, w.Purse(e.Owner))
	}
	return true
}

// InnReward is what a hand-in paid: gold, experience and the items that
// fitted the pack.
type InnReward struct {
	Kind             uint8
	Gold, Experience int32
	Items            int
}

// InnHandIn settles the visitor's finished quest of this Inn on a session
// map, where the page has no reward list to choose from: every entry of the
// list is paid, then the quest is removed so the Inn offers again. An entry
// that cannot be paid (a full pack) is lost with the list. A quest of no
// reward builds no list and stays finished (R2-ENGINE-2342).
func (v BuildingVisit) InnHandIn(w *World) (InnReward, bool) {
	e, site, ok := v.inn(w)
	if !ok || !w.visits {
		return InnReward{}, false
	}
	i := slices.IndexFunc(w.rom2.InnQuests, func(q InnQuest) bool {
		return q.Owner == e.Owner && q.Giver == site.Key && q.State == innFinished
	})
	if i < 0 {
		return InnReward{}, false
	}
	q := w.rom2.InnQuests[i]
	if !q.Ready {
		return InnReward{}, false
	}
	paid := InnReward{Kind: q.Kind}
	for _, o := range v.InnOptions(w) {
		if !w.payInnOption(e, q, o) {
			continue
		}
		switch o.Key {
		case "treasuremoney":
			paid.Gold = q.payment()
		case "treasurexp":
			paid.Experience = q.payment()
		case "treasureitem":
			paid.Items++
		}
	}
	w.rom2.InnQuests = slices.Delete(w.rom2.InnQuests, i, i+1)
	return paid, true
}

// InnSettled is the visitor's finished and failed quests: the entries a
// notice names, each with its Failed mark.
func (BuildingVisit) InnSettled(w *World, owner uint32) []InnOption {
	var out []InnOption
	for i, q := range w.rom2.InnQuests {
		if q.Owner != owner || q.State != innFinished && q.State != innFailed {
			continue
		}
		if o, ok := q.option(w, i); ok {
			o.Failed = q.State == innFailed
			out = append(out, o)
		}
	}
	return out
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
