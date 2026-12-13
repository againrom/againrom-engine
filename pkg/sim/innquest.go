package sim

import (
	"fmt"
	"slices"
)

// The quest kinds of the offer blocks (R2-ENGINE-3785) and the quest states.
const (
	innKill      = 1
	innHunt      = 2
	innGroupKill = 3
	innEscort    = 4
	innParcel    = 5
	innMessage   = 6
	innZombies   = 8
	innSkeletons = 9
	innGhosts    = 10
	innIntercept = 11
	innRaid      = 12
	innRival     = 13
	innActive    = 0
	innFinished  = 1
	innFailed    = 2
	innOffered   = 3
)

// innSummons is block 7: the kind a draw of 0, 1 or 2 picks, the class word
// of the units its Inn counts and whether its reward is h x h / 5 or
// h x h >> 3 (R2-ENGINE-3851, R2-ENGINE-3852, R2-ENGINE-3786).
var innSummons = [...]innSummonsRow{{innGhosts, 0x45, false}, {innSkeletons, 0x59, true}, {innZombies, 0x52, true}}

type innSummonsRow struct {
	kind  uint8
	class int32
	fifth bool
}

// innSummonsFlag is the type-11a flag that opens block 7 (R2-ENGINE-536).
const innSummonsFlag = 4

// innDraws is the most candidates a block collects (R2-ENGINE-3850).
const innDraws = 0x100

// InnOfferKey is the first request value that names an offer by its key;
// a value below it indexes the list the page shows (R2-ENGINE-3731).
const InnOfferKey = 0x100

// InnGiveUp is the request that gives up the visitor's open quest of the
// Inn (R2-ENGINE-1912, R2-ENGINE-2366).
const InnGiveUp = 0xaaaaaaaa

// innHuntMost is the largest kill count a hunt offer names: the inclusive
// draw of 8, plus 2 (R2-ENGINE-3854).
const innHuntMost = 10

// InnSite is one Inn of the map: its structure, key and cell, its type-11a
// parcel word and its type-11a flags.
type InnSite struct {
	Structure StructureID
	Key       uint32
	Col, Row  int32
	Word      uint16
	Flags     uint32
}

// InnMap is the map's Inn data: the Inns, the units whose type-6 flag bit 4
// makes them escorts (block 6), bit 1 kill targets (block 2) and bit 2
// intercept targets (block 4), the group numbers whose type-10 flag 4 makes
// them group targets (block 3) and flag 8 raiders (block 5), and the item a
// parcel word names (R2-ENGINE-537).
type InnMap struct {
	Sites        []InnSite
	Escorts      []EntityID
	Targets      []EntityID
	Intercepts   []EntityID
	GroupTargets []uint32
	Raiders      []uint32
	ItemFromCode func(uint16) ItemInstance
	Enchant      InnEnchantData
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
	w.innMap.Intercepts = slices.Clone(m.Intercepts)
	w.innMap.GroupTargets = slices.Clone(m.GroupTargets)
	w.innMap.Raiders = slices.Clone(m.Raiders)
	w.innMap.ItemFromCode = m.ItemFromCode
	w.innMap.Enchant = m.Enchant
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
				q.preparePrizes(w, visitor.Owner, privilege)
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
	add := func(q InnQuest) {
		if len(w.rom2.InnQuests) < maxROM2Groups {
			q.State, q.Owner, q.Giver, q.OfferPasses = innOffered, visitor.Owner, site.Key, passes
			w.rom2.InnQuests = append(w.rom2.InnQuests, q)
		}
	}
	offer := func(kind uint8, subject uint32, dest InnSite, divisor int32) {
		if dest.Key != 0 {
			add(InnQuest{Kind: kind, Target: dest.Key, Subject: subject, Reward: total / divisor})
		}
	}
	s, _ := w.scriptStructure(site.Structure, true)
	// Blocks 1 to 5 and 7 to 9 build on a session map only.
	if w.visits {
		if q, ok := w.innHuntDraw(visitor.Owner); ok {
			add(q)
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
		id := targets[w.rng.uniform(int32(len(targets)-1))]
		unit, _ := w.Entity(id)
		add(InnQuest{Kind: innKill, Subject: uint32(id), Count: 1, Reward: 2 * unit.ExperienceValue()})
	}
	if w.visits {
		w.innGroupOffer(innGroupKill, w.innMap.GroupTargets, 5, 0, func(owner uint32) bool { return owner != s.Owner }, add)
		w.innInterceptOffer(visitor.Owner, site, add)
		w.innGroupOffer(innRaid, w.innMap.Raiders, 6, site.Key, func(owner uint32) bool { return w.relations.Hostile(visitor.Owner, owner) }, add)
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
	if w.visits {
		if site.Flags&innSummonsFlag != 0 {
			row := innSummons[w.rng.uniform(int32(len(innSummons)-1))]
			add(InnQuest{Kind: row.kind, Target: site.Key, Count: uint8(w.rng.uniform(6) + 3)})
		}
		w.innRivalOffer(s.Owner, add)
		if dest := w.otherInn(site.Key); dest.Key != 0 {
			if ticks, ok := w.innMessageTime(site, dest, hero); ok {
				add(InnQuest{Kind: innMessage, Target: dest.Key, Subject: uint32(hero.ID), Duration: ticks, Reward: total / 50})
			}
		}
	}
	dest := w.otherInn(site.Key)
	if site.Word != 0 {
		offer(innParcel, uint32(site.Word), dest, 100)
	}
}

// innHuntDraw is block 1 of the offer generator: the living creatures of
// owners that hold no main hero, counted per class in entity order, and one
// class drawn. Its count is drawn by how many the map holds, and its reward
// is the count times the experience value of the class's first creature
// (R2-ENGINE-536, R2-ENGINE-3854). DIV-5310 names the gates this build does
// not apply and the unit-table value it stands in for.
func (w *World) innHuntDraw(visitor uint32) (InnQuest, bool) {
	var classes []int32
	counts := make(map[int32]int)
	values := make(map[int32]int32)
	for _, e := range w.entities {
		if e.TypeID == 0 || e.Owner == visitor || !e.Alive() || e.OffMap || e.Decay != DecayNone {
			continue
		}
		if _, player := w.innHero(e.Owner); player {
			continue
		}
		if counts[e.Class] == 0 {
			classes = append(classes, e.Class)
			values[e.Class] = e.ExperienceValue()
		}
		counts[e.Class]++
	}
	if len(classes) == 0 {
		return InnQuest{}, false
	}
	class := classes[w.rng.uniform(int32(len(classes)-1))]
	var count int32
	switch n := counts[class]; {
	case n < 2:
		count = w.rng.uniform(3) + 1
	case n < 4:
		count = w.rng.uniform(4) + 2
	case n < 8:
		count = w.rng.uniform(5) + 2
	default:
		count = w.rng.uniform(8) + 2
	}
	return InnQuest{Kind: innHunt, Subject: uint32(class), Count: uint8(count), Reward: count * values[class]}, true
}

// innComputerOwners are the owners of living units that hold no main hero,
// ascending: the players a block walks.
func (w *World) innComputerOwners() []uint32 {
	var owners []uint32
	for _, e := range w.entities {
		if !e.Alive() || slices.Contains(owners, e.Owner) {
			continue
		}
		if _, player := w.innHero(e.Owner); !player {
			owners = append(owners, e.Owner)
		}
	}
	slices.Sort(owners)
	return owners
}

// innMembers are the living members of owner's group number, in entity
// order.
func (w *World) innMembers(owner, group uint32) []int {
	var out []int
	for i := range w.entities {
		e := &w.entities[i]
		if e.Owner == owner && effectiveGroup(e) == group && e.Alive() {
			out = append(out, i)
		}
	}
	return out
}

// innNamed reports whether a registered quest already names the unit or
// group a block would offer: a kill or intercept names a unit, a group kill
// or raid a group (R2-ENGINE-3850).
func (w *World) innNamed(group bool, owner, subject uint32) bool {
	return slices.ContainsFunc(w.rom2.InnQuests, func(q InnQuest) bool {
		if q.Subject != subject || q.State == innOffered {
			return false
		}
		if group {
			return q.Party == owner && (q.Kind == innGroupKill && q.State == innActive || q.Kind == innRaid)
		}
		return q.Kind == innKill && q.State == innActive || q.Kind == innIntercept
	})
}

// innGroupOffer is blocks 3 and 5: the flagged groups of the computer owners
// admit takes, each with a living member and named by no quest, one drawn;
// its reward is scale times its largest member's experience value
// (R2-ENGINE-3850). Block 5's quest names the giving Inn as target.
func (w *World) innGroupOffer(kind uint8, flagged []uint32, scale int32, target uint32, admit func(uint32) bool, add func(InnQuest)) {
	type candidate struct {
		owner, group uint32
		value        int32
	}
	var found []candidate
	for _, owner := range w.innComputerOwners() {
		if !admit(owner) {
			continue
		}
		for _, group := range flagged {
			members := w.innMembers(owner, group)
			if len(members) == 0 || w.innNamed(true, owner, group) || len(found) >= innDraws {
				continue
			}
			c := candidate{owner: owner, group: group}
			for _, i := range members {
				c.value = max(c.value, w.entities[i].ExperienceValue())
			}
			found = append(found, c)
		}
	}
	if len(found) == 0 {
		return
	}
	c := found[w.rng.uniform(int32(len(found)-1))]
	add(InnQuest{Kind: kind, Subject: c.group, Party: c.owner, Target: target, Reward: scale * c.value})
}

// innInterceptOffer is block 4: the type-6 bit-2 units of the computer
// owners hostile to the visitor, living and named by no quest, one drawn;
// it names the giving Inn and pays 3 x the unit's experience value
// (R2-ENGINE-3850).
func (w *World) innInterceptOffer(visitor uint32, site InnSite, add func(InnQuest)) {
	owners := w.innComputerOwners()
	var found []EntityID
	for _, id := range w.innMap.Intercepts {
		unit, ok := w.Entity(id)
		if ok && unit.Alive() && !unit.OffMap && slices.Contains(owners, unit.Owner) && w.relations.Hostile(visitor, unit.Owner) &&
			!w.innNamed(false, 0, uint32(id)) && len(found) < innDraws {
			found = append(found, id)
		}
	}
	if len(found) == 0 {
		return
	}
	unit, _ := w.Entity(found[w.rng.uniform(int32(len(found)-1))])
	add(InnQuest{Kind: innIntercept, Subject: uint32(unit.ID), Target: site.Key, Reward: 3 * unit.ExperienceValue()})
}

// innRivalOffer is block 8: the computer owners the Inn's owner is hostile
// to that hold a structure, one drawn; it pays 10 x the largest experience
// value of that owner's units (R2-ENGINE-3851).
func (w *World) innRivalOffer(innOwner uint32, add func(InnQuest)) {
	var found []uint32
	for _, owner := range w.innComputerOwners() {
		if w.relations.Hostile(innOwner, owner) && slices.ContainsFunc(w.structures, func(s Structure) bool { return s.Owner == owner }) && len(found) < innDraws {
			found = append(found, owner)
		}
	}
	if len(found) == 0 {
		return
	}
	owner := found[w.rng.uniform(int32(len(found)-1))]
	var value int32
	for _, e := range w.entities {
		if e.Owner == owner && e.Alive() {
			value = max(value, e.ExperienceValue())
		}
	}
	add(InnQuest{Kind: innRival, Subject: owner, Reward: 10 * value})
}

// innMessageTime is block 9's time limit in ticks: the distance between the
// two Inns times 256 times (r + 1.5) over the hero's speed, truncated
// (R2-ENGINE-3851). r is a draw of 0..0x7fff over 0x8000 and the speed
// stands for the hero's word +0x8c; DIV-5310 keeps both open. The distance
// is held in 16 fraction bits, so the product is exact integer arithmetic. A
// hero of no speed has no message offer.
func (w *World) innMessageTime(from, to InnSite, hero Entity) (uint32, bool) {
	if hero.Speed <= 0 {
		return 0, false
	}
	dx := int64(byte(from.Col)) - int64(byte(to.Col))
	dy := int64(byte(from.Row)) - int64(byte(to.Row))
	distance := isqrt64((dx*dx + dy*dy) << 32)
	r := int64(w.rng.raw()) + 0xc000
	return uint32(int32(distance * r / (int64(hero.Speed) << 23))), true
}

func (q InnQuest) payment() int32 { return min(max(q.Reward, 250), 16383000) / 250 * 250 }

func (q *InnQuest) preparePrizes(w *World, owner uint32, privilege byte) {
	q.Ready = true
	x := min(max(q.Reward, 250), 16383000)
	if w.deathItems != nil {
		for _, roll := range []DeathItemRoll{{Min: x, Max: 2 * x, Mask: 0x1b7fffff}, {Min: 3 * x / 4, Max: 3 * x / 2, Mask: 0x2bffffff}} {
			items := w.deathItems(roll, func() int { return int(w.rng.raw()) })
			for _, item := range items {
				if item.Code != 0 && len(q.Prizes) < 254 {
					q.Prizes = append(q.Prizes, item.Clone())
				}
			}
		}
	}
	if hero, ok := w.innHero(owner); ok && len(q.Prizes) < 254 {
		if piece, slot, ok := w.innEnchantCopy(indexOfEntity(w.entities, hero.ID), int64(x), privilege); ok {
			q.Prizes = append(q.Prizes, piece)
			q.Enchant = slot
		}
	}
}

// InnOption is one entry of an Inn's list for its visitor: an offer, named
// by Request from InnOfferKey up, or a reward, named by its index. Kind is
// the offer's quest kind, Subject its unit, class, group, player or hero,
// Party a group's owner, Count its kill count or threshold and Duration a
// message's time limit in ticks. A reward list is the gold, the experience
// and the prize items, the last item the enchant entry (R2-ENGINE-3855).
type InnOption struct {
	Key      string
	Request  uint32
	Kind     uint8
	Subject  uint32
	Party    uint32
	Count    uint8
	Duration uint32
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
			out = []InnOption{{Key: "treasuremoney", Amount: q.payment(), quest: i}, {Key: "treasurexp", Amount: q.payment(), quest: i}}
			for j, item := range q.Prizes {
				key := "treasureitem"
				if q.Enchant != 0 && j == len(q.Prizes)-1 {
					key = "treasureenchant"
				}
				out = append(out, InnOption{Key: key, Item: item.Code, quest: i, prize: j})
			}
			for j := range out {
				out[j].Request = uint32(j)
			}
			return out
		}
	}
	return out
}

// Seconds is a message offer's time limit in whole seconds: the arrival
// check reads Duration in sixteenths of a second.
func (o InnOption) Seconds() uint32 { return o.Duration >> 4 }

// option is quest row i as a list entry; a delivery whose Inn the map no
// longer holds has none.
func (q InnQuest) option(w *World, i int) (InnOption, bool) {
	o := InnOption{Key: fmt.Sprintf("quest%d", q.Kind), Kind: q.Kind, Subject: q.Subject, Party: q.Party, Count: q.Count, Duration: q.Duration, Target: q.Target, Giver: q.Giver, quest: i}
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

// payInnOption pays the one chosen entry of a finished quest's reward list
// to the visitor: gold to the purse, experience through skill training, an
// item to the pack, the enchant entry by innEnchant (R2-ENGINE-2342,
// R2-ENGINE-2369).
func (w *World) payInnOption(e Entity, q InnQuest, o InnOption) bool {
	switch o.Key {
	case "treasuremoney":
		return w.creditMoney(e.Owner, uint32(q.payment()))
	case "treasurexp":
		w.innTraining(indexOfEntity(w.entities, e.ID), q.payment())
	case "treasureitem":
		return o.prize < len(q.Prizes) && w.TradeCarried(e.ID, nil, []ItemStack{StackItem(q.Prizes[o.prize], 1)}, w.Purse(e.Owner))
	case "treasureenchant":
		return o.prize < len(q.Prizes) && w.innEnchant(e, q, q.Prizes[o.prize])
	}
	return true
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
