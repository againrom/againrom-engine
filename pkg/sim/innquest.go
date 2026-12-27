package sim

import (
	"fmt"
	"slices"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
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
// parcel word names (R2-ENGINE-537). Levels is each placed unit's level byte
// by entity id, UnitValue the Units row value of a class and level, and
// Flagged the players whose type-5 word sets player +0xa60.
type InnMap struct {
	Sites        []InnSite
	Escorts      []EntityID
	Targets      []EntityID
	Intercepts   []EntityID
	GroupTargets []uint32
	Raiders      []uint32
	ItemFromCode func(uint16) ItemInstance
	Enchant      InnEnchantData
	Levels       []uint8
	UnitValue    func(class int32, level uint8) (int32, bool)
	Flagged      []uint32
	// AllyRows are the Units rows the ally chooser reads, in table order from
	// row 1, and AllyCreature the actor of the last row with a class word and
	// a face (R2-ENGINE-4230, R2-ENGINE-4231); nil for a map with no table.
	AllyRows     func() []InnAllyRow
	AllyCreature func(class, face int32) (SpellCreature, bool)
	// Rewards is the install-derived source of the named and spell reward
	// items; the zero value builds neither.
	Rewards InnRewardItems
}

// The type-11a flags that open the class gates' ranges: class words below
// 0x40, 0x40..0x51 with 0x67..0x6a, and 0x52 up (R2-ENGINE-536,
// R2-ENGINE-3902).
const (
	innGateLow  = 0x10
	innGateMid  = 0x20
	innGateHigh = 0x40
)

// innNear is the distance bound of blocks 4 and 5 (R2-ENGINE-3850).
const innNear = 0x40

// innSummonsSpell is the hero's known-spell bit block 7 needs (R2-ENGINE-3902).
const innSummonsSpell = 22

func (m InnMap) Bind(w *World) []BuildingVisit {
	w.innMap = InnMap{}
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
	w.innMap.Levels = slices.Clone(m.Levels)
	w.innMap.UnitValue = m.UnitValue
	w.innMap.Flagged = slices.Clone(m.Flagged)
	w.innMap.AllyRows, w.innMap.AllyCreature = m.AllyRows, m.AllyCreature
	w.innMap.Rewards = m.Rewards
	if w.innMap.ItemFromCode == nil {
		w.innMap.ItemFromCode = PlainItem
	}
	return slices.Clone(w.inn.InnGuests)
}

// innHero is the owner's own hero, alive or dead. In an older save a raised or
// summoned creature may hold a consumed hero's id; it carries the raised
// actor's mark (R2-ENGINE-782) and is nobody's hero: the original's player
// goes on naming his own unit (R2-ENGINE-1864).
func (w *World) innHero(owner uint32) (Entity, bool) {
	for _, id := range w.mainHeroes {
		if e, ok := w.Entity(id); ok && e.Owner == owner && !e.SuppressRewards {
			return e, true
		}
	}
	return Entity{}, false
}

func (v BuildingVisit) inn(w *World) (Entity, InnSite, bool) {
	if v.Class == VisitInn && slices.ContainsFunc(w.inn.InnGuests, func(g BuildingVisit) bool { return g.Entity == v.Entity && g.Structure == v.Structure }) {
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
// has none (R2-ENGINE-2341). The roll counts them in the order of the checks
// (R2-ENGINE-5078).
func (w *World) otherInn(giver uint32) InnSite {
	sites := w.innVisitOrder()
	if len(sites) < 2 {
		return InnSite{}
	}
	for {
		s := sites[w.uniform(int32(len(sites)-1))]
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
	for i := range w.inn.InnQuests {
		q := &w.inn.InnQuests[i]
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
	rows := slices.DeleteFunc(w.inn.InnQuests, func(q InnQuest) bool { return q.State == innFailed && q.Owner == visitor.Owner && q.Giver == site.Key })
	w.inn.InnQuests = rows
	total := int32(hero.SkillExperienceTotal())
	add := func(q InnQuest) {
		if len(w.inn.InnQuests) < maxROM2Groups {
			q.State, q.Owner, q.Giver = innOffered, visitor.Owner, site.Key
			w.inn.InnQuests = append(w.inn.InnQuests, q)
		}
	}
	s, _ := w.scriptStructure(site.Structure, true)
	offering := innOffering{w: w, site: site, hero: hero, visitor: visitor.Owner, owner: s.Owner, g: w.innGates(site, hero), total: total, rows: rows, add: add}
	for i := range innKinds {
		if row := &innKinds[i]; w.visits || !row.session {
			offering.offer(row)
		}
	}
}

// innGates is what the offer conditions read of one visit
// (R2-ENGINE-3902): the Inn, M the largest of 0 and the hero's five school
// skills, the map-size bound B and the players the blocks walk.
type innGates struct {
	site   InnSite
	m      int32
	bound  int32
	owners []uint32
}

func (w *World) innGates(site InnSite, hero Entity) innGates {
	g := innGates{site: site, bound: 0x40, owners: w.innComputerOwners()}
	if width := w.bounds.Width; width-0x10 >= 0x80 {
		g.bound = width / 2
	}
	if i := indexOfEntity(w.entities, hero.ID); i >= 0 {
		for s := int32(1); s <= 5; s++ {
			g.m = max(g.m, w.entities[i].Skill[s])
		}
	}
	return g
}

// classGate is class gate A of block 1, or with wide gate B of blocks 2
// and 4, over the unit's class word.
func (g innGates) classGate(class int32, wide bool) bool {
	top := int32(0x62)
	if wide {
		top = 0x63
	}
	switch {
	case class >= 0x40 && class <= 0x51, class >= 0x67 && class <= 0x6a:
		return g.site.Flags&innGateMid != 0
	case class >= 0x52 && class <= top:
		return g.site.Flags&innGateHigh != 0
	}
	return wide && class >= 0 && class < 0x40 && g.site.Flags&innGateLow != 0
}

// window is the level window 3M - 50 < L < 3M + 75, L the unit's signed
// defence word plus 25 for a flier and 50 for a mana pool (R2-ENGINE-3900).
func (g innGates) window(e Entity) bool {
	l := min(e.Defence, 1<<15-1)
	if e.Domain == DomainAir {
		l += 0x19
	}
	if e.MaxMana != 0 {
		l += 0x32
	}
	return 3*g.m-0x32 < l && l < 3*g.m+0x4b
}

// near reports whether the unit's cell is below bound in the larger cell
// difference from the Inn, taken as a byte (R2-ENGINE-3901).
func (g innGates) near(e Entity, bound int32) bool {
	return int32(byte(cellOf(&e).chebyshevTo(cell{x: g.site.Col, y: g.site.Row}))) < bound
}

// innLevel is a unit's level byte: the face a unit built from a Units row
// carries, else the map's value for a placed unit and 1 for one made after
// the map loaded; a row's -1 is no value (R2-ENGINE-3973).
func (w *World) innLevel(e Entity) uint8 {
	if w.innMap.Levels == nil {
		return 0
	}
	if b := e.SourceBinding; !e.Humanoid && b.Class != 0 && b.Face != 0 && b.Face != 0xff {
		return b.Face
	}
	if i := int(e.ID); i >= 0 && i < len(w.innMap.Levels) {
		return w.innMap.Levels[i]
	}
	return 1
}

// setInnLevel gives unit id a level byte; the map's slice is copied, never
// written in place, since a candidate World shares it.
func (w *World) setInnLevel(id EntityID, level uint8) {
	i := int(id)
	if w.innMap.Levels == nil || i < len(w.innMap.Levels) && w.innMap.Levels[i] == level || i >= len(w.innMap.Levels) && level == 1 {
		return
	}
	levels := slices.Clone(w.innMap.Levels)
	for len(levels) <= i {
		levels = append(levels, 1)
	}
	levels[i] = level
	w.innMap.Levels = levels
}

// innKey is a unit's hunt key: its class word OR its level byte shifted 8
// (R2-ENGINE-3853, R2-ENGINE-3900).
func (w *World) innKey(e Entity) uint32 {
	return uint32(uint16(e.TypeID) | uint16(w.innLevel(e))<<8)
}

// innHuntClass is the map class of the first unit of a hunt key, -1 when no
// unit has it: the class the page names and portrays.
func (w *World) innHuntClass(key uint32) int32 {
	for _, e := range w.entities {
		if w.innKey(e) == key {
			return e.Class
		}
	}
	return -1
}

// innComputerOwners are the owners of listed units that hold no main hero,
// ascending: the players a block walks.
func (w *World) innComputerOwners() []uint32 {
	var owners []uint32
	for _, e := range w.entities {
		if !scriptListed(e) || slices.Contains(owners, e.Owner) {
			continue
		}
		if _, player := w.innHero(e.Owner); !player {
			owners = append(owners, e.Owner)
		}
	}
	slices.Sort(owners)
	return owners
}

// innMembers are the members of owner's group number, in entity order; one
// who lies unconscious is a member still (R2-ENGINE-1696). The quest's key is
// the map's placed group, which an order's temporary command group leaves alone.
func (w *World) innMembers(owner, group uint32) []int {
	var out []int
	for i := range w.entities {
		e := &w.entities[i]
		if e.Owner == owner && e.Group == group && scriptListed(*e) {
			out = append(out, i)
		}
	}
	return out
}

// innNamed reports whether a registered quest already names the unit or
// group a block would offer: a kill or intercept names a unit, a group kill
// or raid a group (R2-ENGINE-3850).
func (w *World) innNamed(group bool, owner, subject uint32) bool {
	return slices.ContainsFunc(w.inn.InnQuests, func(q InnQuest) bool {
		if q.Subject != subject || q.State == innOffered {
			return false
		}
		row, _ := innKindOf(q.Kind)
		if group {
			return row.hit == hitGroup && q.Party == owner && (!row.has(traitHeldOnly) || q.State == innActive)
		}
		return row.hit == hitUnit && (!row.has(traitHeldOnly) || q.State == innActive)
	})
}

// innTimeLimit is a quest's time limit in ticks: the distance between the two
// Inns times 256 times (r + least/2) over the hero's speed, truncated, r a
// draw of 0..0x7fff over 0x7fff (R2-ENGINE-5074). Only the last division
// drops a fraction. A least of 0 is no limit and no draw; a hero of no speed
// has no offer under a limit.
func (w *World) innTimeLimit(least int64, from, to InnSite, hero Entity) (uint32, bool) {
	if least == 0 {
		return 0, true
	}
	speed := hero.OwnSpeed()
	if speed <= 0 {
		return 0, false
	}
	dx := int64(byte(from.Col)) - int64(byte(to.Col))
	dy := int64(byte(from.Row)) - int64(byte(to.Row))
	r := 2*int64(w.rng.raw()) + least*0x7fff
	return uint32(int32(innScaledRoot((dx*dx+dy*dy)*r*r) / (int64(speed) * 0x7fff))), true
}

// innScaledRoot is 128 times the square root of v, truncated: the whole root,
// then one binary digit at a time, so no product leaves 64 bits.
func innScaledRoot(v int64) int64 {
	root := isqrt64(v)
	rest := v - root*root
	for range 7 {
		root, rest = 2*root, 4*rest
		if step := 2*root + 1; rest >= step {
			root, rest = root+1, rest-step
		}
	}
	return root
}

func (q InnQuest) payment() int32 { return min(max(q.Reward, 250), 16383000) / 250 * 250 }

func (q *InnQuest) preparePrizes(w *World, owner uint32, privilege byte) {
	q.Ready = true
	x := min(max(q.Reward, 250), 16383000)
	hero, heroOK := w.innHero(owner)
	use := uint8(1)
	if heroOK && skillMage(hero) {
		use = 2
	}
	if w.deathItems != nil {
		for _, roll := range []DeathItemRoll{{Min: x, Max: 2 * x, Mask: 0x1b7fffff, Use: use}, {Min: 3 * x / 4, Max: 3 * x / 2, Mask: 0x2bffffff, Use: use}} {
			var bag []ItemInstance
			for _, item := range w.deathItems(roll, func() int { return int(w.rng.raw()) }) {
				if item.Code != 0 {
					bag = append(bag, item)
				}
			}
			// One element of each bag enters the list (R2-ENGINE-3970).
			if len(bag) != 0 {
				q.addPrize(bag[w.uniform(int32(len(bag)-1))].Clone(), 1)
			}
		}
	}
	if item, count, ok := w.innNamedPrize(x); ok {
		q.addPrize(item, count)
	}
	if heroOK {
		if book, ok := w.innSpellPrize(hero, x); ok {
			q.addPrize(book, 1)
		}
		if potion, ok := w.innPotion(hero, x, privilege); ok {
			q.addPrize(potion, 1)
		}
	}
	q.Ally = w.innAlly(owner, x)
	if heroOK && len(q.Prizes) < 254 {
		if piece, slot, ok := w.innEnchantCopy(indexOfEntity(w.entities, hero.ID), int64(x), privilege); ok {
			q.addPrize(piece, 1)
			q.Enchant = slot
		}
	}
}

// addPrize adds one reward item at count units; a list whose prizes all hold
// one unit keeps no counts (R2-ENGINE-3970).
func (q *InnQuest) addPrize(item ItemInstance, count uint16) {
	if count == 0 {
		count = 1
	}
	if q.PrizeCounts == nil && count != 1 {
		q.PrizeCounts = make([]uint16, len(q.Prizes))
		for i := range q.PrizeCounts {
			q.PrizeCounts[i] = 1
		}
	}
	if q.PrizeCounts != nil {
		q.PrizeCounts = append(q.PrizeCounts, count)
	}
	q.Prizes = append(q.Prizes, item)
}

// InnRewardItems is the install-derived item source the Inn reward builder
// reads: the magic item a named table entry finds and the school book a
// spell item row builds (R2-ENGINE-4466, R2-ENGINE-4467). Name is the name of
// a magic item's row, empty for any other code; the session's sack pass and
// pickup read it and Named too.
type InnRewardItems struct {
	Name  func(code uint16) string
	Named func(name string) (ItemInstance, bool)
	Book  func(base, teach string) (ItemInstance, bool)
}

// innNamedItemSpells are the 17 spells of the named item table: Scroll then
// SuperScroll of each, in row order (R2-ENGINE-4466).
var innNamedItemSpells = [...]string{
	"Fire Ball", "Fire Wall", "Protection from Fire", "Poison Cloud",
	"Blizzard", "Protection from Water", "Acid Stream", "Prismatic Spray",
	"Invisibility", "Protection from Air", "Wall of Earth", "Stone Curse",
	"Protection from Earth", "Bless", "Haste", "Teleport", "Heal",
}

// innSpellItemRow is one school book row: the base name, the teachSpell
// token and the spell bit its book mask tests (R2-ENGINE-4467).
type innSpellItemRow struct {
	book, teach string
	bit         uint16
}

var innSpellItemRows = [...]innSpellItemRow{
	{"Book Fire", "Fire_Arrow", 1}, {"Book Fire", "Fire_Ball", 2},
	{"Book Fire", "Wall_of_Fire", 3}, {"Book Fire", "Protection_from_Fire", 4},
	{"Book Water", "Ice_Missile", 5}, {"Book Water", "Poison_Cloud", 6},
	{"Book Water", "Blizzard", 7}, {"Book Water", "Protection_from_Water", 8},
	{"Book Air", "Lightning", 10}, {"Book Air", "Prismatic_Spray", 11},
	{"Book Air", "Invisibility", 12}, {"Book Air", "Protection_from_Air", 13},
	{"Book Earth", "Diamond_Dust", 16}, {"Book Earth", "Wall_of_Earth", 17},
	{"Book Earth", "Stone_Curse", 18}, {"Book Earth", "Protection_from_Earth", 19},
	{"Book Astral", "Bless", 20}, {"Book Astral", "Haste", 21},
	{"Book Astral", "Control_Spirit", 22}, {"Book Astral", "Teleport", 23},
	{"Book Astral", "Drain_Life", 26}, {"Book Astral", "Summon", 25},
}

// innNamedPrize is the one named item the reward list holds after the two
// bag items: a Scroll then SuperScroll whose value p has p < X < 800p, at
// X / p units halved above 10, 20, 50 and 100 (R2-ENGINE-3970, R2-ENGINE-4466).
func (w *World) innNamedPrize(reward int32) (ItemInstance, uint16, bool) {
	data := w.innMap.Rewards
	if data.Named == nil {
		return ItemInstance{}, 0, false
	}
	var prizes []ItemInstance
	var counts []uint16
	x := int64(reward)
	for pass := 0; pass < 2; pass++ {
		prefix := "Scroll "
		if pass == 1 {
			prefix = "SuperScroll "
		}
		for _, spell := range innNamedItemSpells {
			item, ok := data.Named(prefix + spell)
			if !ok || item.Code == 0 {
				continue
			}
			p := int64(item.Price)
			if !(p < x && 800*p > x) {
				continue
			}
			count := x / p
			for _, cap := range []int64{10, 20, 50, 100} {
				if count > cap {
					count = cap + (count-cap)/2
				}
			}
			prizes = append(prizes, item)
			counts = append(counts, uint16(count))
		}
	}
	if len(prizes) == 0 {
		return ItemInstance{}, 0, false
	}
	pick := w.uniform(int32(len(prizes) - 1))
	return prizes[pick].Clone(), counts[pick], true
}

// innSpellPrize is the one school book the reward list holds after the named
// item: mage only, skipping a row whose spell bit the hero's book slot
// already holds, and keeping a book priced between X / 2 and 5X / 4
// (R2-ENGINE-3970, R2-ENGINE-4467).
func (w *World) innSpellPrize(hero Entity, reward int32) (ItemInstance, bool) {
	data := w.innMap.Rewards
	if data.Book == nil || !skillMage(hero) {
		return ItemInstance{}, false
	}
	var books []ItemInstance
	x := int64(reward)
	for _, row := range innSpellItemRows {
		if slot := hero.Book.Slot(row.bit); slot != nil && *slot != (BookSpell{}) {
			continue
		}
		item, ok := data.Book(row.book, row.teach)
		if !ok || item.Code == 0 {
			continue
		}
		p := int64(item.Price)
		if x/2 < p && p < 5*x/4 {
			books = append(books, item)
		}
	}
	if len(books) == 0 {
		return ItemInstance{}, false
	}
	return books[w.uniform(int32(len(books)-1))].Clone(), true
}

// innPotions are the stat potions in the builder's case order: Body, Mind,
// Spirit, Reaction. Each names its MagicItems code and its slot among the
// stats in Body, Reaction, Mind, Spirit order (R2-ENGINE-3970).
var innPotions = [4]struct {
	code uint16
	stat int
}{{0x0e41, 0}, {0x0e43, 2}, {0x0e44, 3}, {0x0e42, 1}}

// statBelow reports whether the hero's stat, in Body, Reaction, Mind, Spirit
// order, is below its cap: with what he wears and spells give, or with own
// his own value alone, as a potion's room counts it.
func (e Entity) statBelow(slot int, limit int32, own bool) bool {
	if s := &e.ActorLoad.Source; s.Class != 0 {
		stat := s.Number(NumberBody + SourceNumber(slot))
		if own {
			stat = intmath.Add32(stat, -s.Number(NumberModBody+SourceNumber(slot)))
		}
		return stat < limit
	}
	if own {
		return e.PotionHeadroom[slot] > 0
	}
	return [4]int32{e.NativeBasis.Body, e.Reaction, e.Mind, e.Spirit}[slot] < limit
}

// innPotion is the stat potion the reward list holds after the bags, named
// and spell items: offered when the hero's experience total is above
// 18,000,000 and the reward at least 1,000,000, or the privilege allows, and
// a stat is below its class-and-sex cap. Each draw of rand(3) is retried
// until its stat is below the cap (R2-ENGINE-3970, R2-ENGINE-4233).
func (w *World) innPotion(hero Entity, reward int32, privilege byte) (ItemInstance, bool) {
	if !(int64(hero.SkillExperienceTotal()) > 18000000 && reward >= 1000000) && privilege <= 50 {
		return ItemInstance{}, false
	}
	typeID := int32(hero.TypeID)
	if hero.ActorLoad.Source.Class != 0 {
		typeID = int32(hero.ActorLoad.Source.TypeID)
	}
	caps := w.rules.StatCapBase(skillMage(hero), rules.FemaleHeroTypeID(typeID))
	var below [4]bool
	open := false
	for k, p := range innPotions {
		below[k] = hero.statBelow(p.stat, caps[p.stat], w.build.InnPotionOwnStats)
		open = open || below[k]
	}
	if !open {
		return ItemInstance{}, false
	}
	for {
		if k := w.uniform(3); below[k] {
			return w.scriptItem(innPotions[k].code), true
		}
	}
}

// InnOption is one entry of an Inn's list for its visitor: an offer, named
// by Request from InnOfferKey up, or a reward, named by its index. Kind is
// the offer's quest kind, Subject its unit, class, group, player or hero,
// Party a group's owner, Count its kill count or threshold and Duration a
// message's time limit in ticks. A reward list is the prize items, the gold,
// the experience, the ally entry and then the enchant entry when made (R2-ENGINE-3970,
// R2-ENGINE-3855).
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
	// Settled marks an entry of InnSettled, a finished or failed quest.
	Settled bool
	// Seen marks a unit subject that has left the world: Class and SeenCol,
	// SeenRow are where the quest last saw it.
	Seen             bool
	SeenCol, SeenRow int32
	Giver            uint32
	// Class is a hunt's map class, of the first unit of its key; -1 when
	// none has it, and zero on every other kind.
	Class int32
	Level uint8
	quest int
	prize int
}

func (v BuildingVisit) InnOptions(w *World) []InnOption {
	e, site, ok := v.inn(w)
	if !ok {
		return nil
	}
	var out []InnOption
	for i, q := range w.inn.InnQuests {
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
			return q.rewardList(i)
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
	switch row, _ := innKindOf(q.Kind); row.subject {
	case InnSubjectKey:
		o.Class, o.Level = w.innHuntClass(q.Subject), uint8(q.Subject>>8)
	case InnSubjectUnit:
		if i := indexOfEntity(w.entities, EntityID(q.Subject)); i >= 0 {
			o.Level = w.innLevel(w.entities[i])
		} else if q.SeenClass != 0 {
			o.Seen, o.Class, o.SeenCol, o.SeenRow = true, q.SeenClass-1, q.SeenCol, q.SeenRow
		}
	}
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
	for i, q := range w.inn.InnQuests {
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
	for i, q := range w.inn.InnQuests {
		if q.Owner != owner || q.State != innActive {
			continue
		}
		if o, ok := q.option(w, i); ok {
			out = append(out, o)
		}
	}
	return out
}

func (v BuildingVisit) ChooseInn(w *World, request uint32) ([]CreatedActor, bool) {
	return v.chooseInn(w, request, nil)
}

func (v BuildingVisit) chooseInn(w *World, request uint32, result *CommandSettled) ([]CreatedActor, bool) {
	if request == InnGiveUp {
		e, site, ok := v.inn(w)
		if !ok {
			return nil, false
		}
		for i, q := range w.inn.InnQuests {
			if q.Owner == e.Owner && q.Giver == site.Key && q.State == innActive {
				w.inn.InnQuests[i].State = innFailed
				return nil, true
			}
		}
		return nil, false
	}
	choices := v.InnOptions(w)
	index := int(request)
	if request >= InnOfferKey {
		index = slices.IndexFunc(choices, func(o InnOption) bool { return o.Request == request })
	}
	if index < 0 || uint64(index) >= uint64(len(choices)) {
		return nil, false
	}
	o := choices[index]
	q := w.inn.InnQuests[o.quest]
	if result != nil {
		result.InnOwner, result.Choice = q.Owner, o
	}
	e, _, _ := v.inn(w)
	if q.State == innOffered {
		row, _ := innKindOf(q.Kind)
		if row.escorted() && !w.EntityAlive(EntityID(q.Subject)) {
			w.inn.InnQuests = slices.Delete(w.inn.InnQuests, o.quest, o.quest+1)
			return nil, false
		}
		if row.carried() {
			hero, ok := w.innHero(q.Owner)
			code := uint16(q.Subject) | 0x0e00
			item := w.innMap.ItemFromCode(code)
			if !ok || !w.TradeCarried(hero.ID, nil, []ItemStack{StackItem(item, 1)}, w.Balance(q.Owner)) {
				return nil, false
			}
		}
		q.State = innActive
		if q.timeRuns() {
			q.Start = w.innTime()
		}
		if i := indexOfEntity(w.entities, EntityID(q.Subject)); i >= 0 && row.subject == InnSubjectUnit {
			q.SeenClass, q.SeenCol, q.SeenRow = w.entities[i].Class+1, w.entities[i].X, w.entities[i].Y
		}
		if i := indexOfEntity(w.entities, EntityID(q.Subject)); i >= 0 && row.escorted() {
			w.transferInnEscort(i, e.Owner)
		}
		w.inn.InnQuests[o.quest] = q
		w.innSendTargets(q)
		w.clearInnOffers(q.Giver, q.Owner)
		return nil, true
	}
	var obs castObs
	prev := w.castObservation
	w.castObservation = &obs
	defer func() {
		w.castObservation = prev
		if prev != nil {
			prev.createdActors = append(prev.createdActors, obs.createdActors...)
			prev.itemGrants = append(prev.itemGrants, obs.itemGrants...)
		}
	}()
	if !w.payInnOption(e, q, o) {
		return nil, false
	}
	w.inn.InnQuests = slices.Delete(w.inn.InnQuests, o.quest, o.quest+1)
	return obs.createdActors, true
}

// payInnOption pays the one chosen entry of a finished quest's reward list
// to the visitor through its reward row; an entry no row keys pays nothing
// and succeeds.
func (w *World) payInnOption(e Entity, q InnQuest, o InnOption) bool {
	if row, ok := innRewardOf(o.Key); ok {
		return row.pay(w, e, q, o)
	}
	return true
}

// InnSettled is the visitor's finished and failed quests: the entries a
// notice names, each with its Failed mark.
func (BuildingVisit) InnSettled(w *World, owner uint32) []InnOption {
	var out []InnOption
	for i, q := range w.inn.InnQuests {
		if q.Owner != owner || q.State != innFinished && q.State != innFailed {
			continue
		}
		if o, ok := q.option(w, i); ok {
			o.Failed, o.Settled = q.State == innFailed, true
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

// InnTargets are the living units an open quest names: the unit of a unit
// subject, every living member of a group subject, every living unit of a
// hunt's key. Other subjects name no unit.
func (BuildingVisit) InnTargets(w *World, o InnOption) []EntityID {
	card, ok := InnCardOf(o.Kind)
	if !ok {
		return nil
	}
	var out []EntityID
	for _, e := range w.entities {
		if !e.Alive() {
			continue
		}
		switch card.Subject {
		case InnSubjectUnit:
			if uint32(e.ID) == o.Subject {
				out = append(out, e.ID)
			}
		case InnSubjectGroup:
			if e.Owner == o.Party && e.Group == o.Subject {
				out = append(out, e.ID)
			}
		case InnSubjectKey:
			if w.innKey(e) == o.Subject {
				out = append(out, e.ID)
			}
		}
	}
	return out
}

// InnPrize is the item a reward entry holds as the quest made it, effects
// included; false for an entry that holds none.
func (BuildingVisit) InnPrize(w *World, o InnOption) (ItemInstance, bool) {
	if o.Item == 0 || o.quest < 0 || o.quest >= len(w.inn.InnQuests) {
		return ItemInstance{}, false
	}
	q := w.inn.InnQuests[o.quest]
	if o.prize < 0 || o.prize >= len(q.Prizes) {
		return ItemInstance{}, false
	}
	return q.Prizes[o.prize].Clone(), true
}

// innSendTargets gives the whole group of the unit an intercept names, or the
// group a raid names, programme 2 toward the Inn, and marks it active: its
// members walk there and fight what they see (R2-ENGINE-4520, R2-ENGINE-1985).
func (w *World) innSendTargets(q InnQuest) {
	row, _ := innKindOf(q.Kind)
	var g *SavedGroup
	switch row.post {
	case postUnit:
		g = w.savedGroupFor(EntityID(q.Subject))
	case postGroup:
		if members := w.innMembers(q.Party, q.Subject); len(members) != 0 {
			g = w.savedFormationGroup(members)
		}
	}
	at := slices.IndexFunc(w.innMap.Sites, func(site InnSite) bool { return site.Key == q.Giver })
	if g == nil || at < 0 {
		return
	}
	site := w.innMap.Sites[at]
	goal := cell{site.Col, site.Row}
	if si := indexOfStructure(w.structures, site.Structure); si >= 0 {
		if use, _ := structureUseGoal(w.structures[si]); use.chebyshevTo(goal) <= 4 {
			goal = use
		}
	}
	members, _ := w.savedLiving(g)
	for _, i := range members {
		w.cancelScroll(i)
		w.dropCastApproach(i)
		w.leaveSupport(i)
	}
	setGroupWords(w, g, members, rowOrderToCell, groupValues{order: orderSwarm, commanded: goal})
	setGroupWords(w, g, nil, rowNamed, groupValues{})
	w.setROM2GroupForced(g.Owner.Owner, g.Selector, true)
}
