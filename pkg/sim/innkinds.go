package sim

import (
	"slices"
)

// innPlace is what a kind keeps in a quest's Target: no Inn, another Inn
// than the giver, or the giving Inn itself.
type innPlace uint8

const (
	placeNone innPlace = iota
	placeOther
	placeGiver
)

// InnSubject is what a quest of a kind names in its Subject. The offer
// draws or reads it, the arrival and acceptance rules follow from it, and
// the Inn page finds a card's class and place by it.
type InnSubject uint8

const (
	InnSubjectNone  InnSubject = iota // nothing: Subject is zero
	InnSubjectKey                     // a hunt key: class word OR level byte << 8
	InnSubjectUnit                    // a unit of the row's list
	InnSubjectGroup                   // a group number of the row's list; Party is its owner
	InnSubjectOwner                   // an owner of the row's list
	InnSubjectHero                    // the visiting hero
	InnSubjectWord                    // the giving Inn's parcel word, an item
)

// drawn reports whether an offer draws its subject over candidates.
func (s InnSubject) drawn() bool { return s >= InnSubjectKey && s <= InnSubjectOwner }

// innList names the map list a row draws its unit, group or owner from.
type innList uint8

const (
	listNone innList = iota
	listTargets
	listIntercepts
	listEscorts
	listGroupTargets
	listRaiders
	listFlagged
)

// list is the map's list l as subject words.
func (m InnMap) list(l innList) []uint32 {
	units := func(ids []EntityID) []uint32 {
		out := make([]uint32, len(ids))
		for i, id := range ids {
			out[i] = uint32(id)
		}
		return out
	}
	switch l {
	case listTargets:
		return units(m.Targets)
	case listIntercepts:
		return units(m.Intercepts)
	case listEscorts:
		return units(m.Escorts)
	case listGroupTargets:
		return m.GroupTargets
	case listRaiders:
		return m.Raiders
	case listFlagged:
		return m.Flagged
	}
	return nil
}

// innAdmit is whose subjects an offer walks: of the players the blocks
// walk, all, those the Inn's owner does not own (unless the map counts its
// own), those hostile to the visitor, those other than the Inn's owner, or
// those the Inn's owner is hostile to; or the Inn's owner alone.
type innAdmit uint8

const (
	admitAll innAdmit = iota
	admitOutsiders
	admitHostile
	admitStrangers
	admitRivals
	admitOwn
)

// innGate is one check a drawn subject passes; a row's gates are its checks.
type innGate uint16

const (
	gateOnMap     innGate = 1 << iota // the unit is not off the map
	gateSettled                       // the unit has not fallen
	gateClassA                        // class gate A over the unit's class word
	gateClassB                        // class gate B
	gateNear                          // nearer the Inn than the row's near bound
	gateWindow                        // the level window
	gateUnnamed                       // no registered quest names the subject
	gateUnoffered                     // no taken visit quest of this kind names it
	gateInn                           // the owner holds an Inn
	gateDraws                         // at most innDraws candidates
)

// innNeeds is what a visit must have before a row offers: a mage hero who
// knows spell bit spell, and the Inn's flag bits.
type innNeeds struct {
	mage  bool
	spell uint8
	flag  uint32
}

// innHitShape names which death event finishes or advances a kind.
type innHitShape uint8

const (
	hitNone  innHitShape = iota
	hitUnit              // the named unit dies
	hitKey               // a unit of the named key dies to the quest's player
	hitGroup             // the last living member of the named group dies
	hitOwner             // the last living unit of the named owner dies
)

// innPostShape names the check a kind makes at its giving Inn each period.
type innPostShape uint8

const (
	postNone  innPostShape = iota
	postUnit               // the named unit near the Inn fails the quest
	postGroup              // a member of the named group near the Inn fails it
	postCount              // enough of the owner's class units near the Inn finish it
)

// innTrait is what else a kind's offer and quest do beyond the row values;
// every row names its traits, traitNone for none.
type innTrait uint8

const traitNone innTrait = 0

const (
	traitHeldOnly  innTrait = 1 << iota // a registered offer names its subject only while active
	traitWithdraws                      // another player's credit withdraws the quest
)

// innTally is a sums row's class word and reward divisor.
type innTally struct {
	class  int32
	reward innTallyReward
}

// innTallyReward names the divisor of a sums quest's reward, h x h.
type innTallyReward uint8

const (
	tallyEighth innTallyReward = iota // zero value: square >> 3
	tallyFifth                        // square / 5
)

// InnCardArg names one argument of a kind's card line, in the order the
// row's main text row formats them.
type InnCardArg uint8

const (
	InnCardArgCount      InnCardArg = iota // the count
	InnCardArgName                         // unit name with its level
	InnCardArgRegionAt                     // region of the named place
	InnCardArgLandmarkAt                   // landmark of the named place
	InnCardArgRegionDest                   // region of the target Inn
	InnCardArgMinutes                      // whole minutes of the time limit
	InnCardArgSeconds                      // seconds past the minutes
)

// InnCard is how a kind shows on the Inn page: Slot is the offset of its
// picture in the page's quest pictures and of its row in main text from the
// first quest card row.
//
// Args are the card line's arguments, none for a line shown as it is.
// Placed says the line needs the subject's place. Shows says the card shows
// the subject; InnCardOf then sets Subject, which the page reads, and
// Escorted, true for a unit led to another Inn.
type InnCard struct {
	Slot     int
	Args     []InnCardArg
	Placed   bool
	Shows    bool
	Subject  InnSubject
	Escorted bool
}

// innKind is one row of the quest kind table: everything the Inn offer, the
// arrival and death checks, the store validation and the page read of one
// kind. A kind is added as a row; traits, pool and tally carry what several
// rows share.
type innKind struct {
	kind uint8

	// Store validation; the subject also says what Subject may hold.
	place              innPlace
	countMin, countMax uint8
	party              bool

	// Offer. session limits it to session maps. The subject is drawn over
	// list, of the owners admit takes, passing gates; near is the distance
	// bound, 0 for the map's. The reward is the hero's experience total over
	// scale for share, otherwise scale x the subject's value x the count (at
	// least 1). Rows with the same non-zero pool id draw once among
	// themselves, in table order. limit is twice the least factor of the time
	// limit's draw (innTimeLimit), 0 for no limit.
	subject InnSubject
	list    innList
	admit   innAdmit
	gates   innGate
	near    int32
	session bool
	scale   int32
	share   bool
	pool    uint8
	needs   innNeeds
	traits  innTrait
	limit   int64

	// Events.
	hit  innHitShape
	post innPostShape

	// Summons rows: the class word counted and the reward divisor.
	tally innTally

	card InnCard
}

// innKinds is the quest kind table, in offer order: each row builds its
// offer in turn, so the order is the order of the draws. Hunt is block 1,
// kill 2, group kill 3, intercept 4, raid 5, escort 6, summons 7, rival 8,
// message 9 and parcel 10 (R2-ENGINE-3850, R2-ENGINE-3851, R2-ENGINE-3900,
// R2-ENGINE-3901, R2-ENGINE-3902).
var innKinds = []innKind{
	{kind: innHunt, traits: traitNone, limit: 0, countMin: 1, countMax: innHuntMost, subject: InnSubjectKey, gates: gateOnMap | gateClassA | gateWindow,
		session: true, scale: 1, hit: hitKey, card: InnCard{Slot: 1, Args: []InnCardArg{InnCardArgCount, InnCardArgName}, Shows: true}},
	{kind: innKill, countMin: 1, countMax: 1, subject: InnSubjectUnit, list: listTargets, admit: admitStrangers,
		gates: gateOnMap | gateClassB | gateNear | gateWindow | gateDraws, session: true, scale: 2, hit: hitUnit, traits: traitHeldOnly, limit: 0,
		card: InnCard{Slot: 0, Args: []InnCardArg{InnCardArgName, InnCardArgRegionAt, InnCardArgLandmarkAt}, Placed: true, Shows: true}},
	{kind: innGroupKill, party: true, subject: InnSubjectGroup, list: listGroupTargets, admit: admitOutsiders,
		gates: gateNear | gateWindow | gateUnnamed | gateDraws, session: true, scale: 5, hit: hitGroup, traits: traitHeldOnly, limit: 0,
		card: InnCard{Slot: 2, Args: []InnCardArg{InnCardArgRegionAt, InnCardArgLandmarkAt}, Placed: true, Shows: true}},
	{kind: innIntercept, place: placeGiver, subject: InnSubjectUnit, list: listIntercepts, admit: admitHostile, near: innNear,
		gates: gateOnMap | gateClassB | gateNear | gateWindow | gateUnnamed | gateDraws, session: true, scale: 3, hit: hitUnit, traits: traitWithdraws, limit: 0, post: postUnit,
		card: InnCard{Slot: 10, Args: []InnCardArg{InnCardArgName}, Shows: true}},
	{kind: innRaid, place: placeGiver, party: true, subject: InnSubjectGroup, list: listRaiders, admit: admitHostile, near: innNear,
		gates: gateNear | gateWindow | gateUnnamed | gateDraws, session: true, scale: 6, hit: hitGroup, traits: traitWithdraws, limit: 0, post: postGroup,
		card: InnCard{Slot: 11, Shows: true}},
	{kind: innEscort, traits: traitNone, limit: 0, place: placeOther, subject: InnSubjectUnit, list: listEscorts, admit: admitOwn, gates: gateSettled | gateUnnamed | gateUnoffered | gateDraws,
		share: true, scale: 33, card: InnCard{Slot: 3, Args: []InnCardArg{InnCardArgRegionDest}, Shows: true}},
	{kind: innGhosts, traits: traitNone, limit: 0, place: placeGiver, countMin: 3, countMax: 9, pool: innPoolSummons, needs: innSummonsNeeds, session: true,
		post: postCount, tally: innTally{class: 0x45}, card: InnCard{Slot: 9, Args: []InnCardArg{InnCardArgCount}}},
	{kind: innSkeletons, traits: traitNone, limit: 0, place: placeGiver, countMin: 3, countMax: 9, pool: innPoolSummons, needs: innSummonsNeeds, session: true,
		post: postCount, tally: innTally{class: 0x59, reward: tallyFifth}, card: InnCard{Slot: 8, Args: []InnCardArg{InnCardArgCount}}},
	{kind: innZombies, traits: traitNone, limit: 0, place: placeGiver, countMin: 3, countMax: 9, pool: innPoolSummons, needs: innSummonsNeeds, session: true,
		post: postCount, tally: innTally{class: 0x52, reward: tallyFifth}, card: InnCard{Slot: 7, Args: []InnCardArg{InnCardArgCount}}},
	{kind: innRival, traits: traitNone, limit: 0, subject: InnSubjectOwner, list: listFlagged, admit: admitRivals, gates: gateInn | gateDraws, session: true, scale: 10,
		hit: hitOwner, card: InnCard{Slot: 12, Args: []InnCardArg{InnCardArgRegionAt}, Shows: true}},
	{kind: innMessage, place: placeOther, subject: InnSubjectHero, session: true, traits: traitNone, limit: 3, share: true, scale: 50,
		card: InnCard{Slot: 5, Args: []InnCardArg{InnCardArgMinutes, InnCardArgSeconds, InnCardArgRegionDest}}},
	{kind: innParcel, traits: traitNone, limit: 0, place: placeOther, subject: InnSubjectWord, share: true, scale: 100,
		card: InnCard{Slot: 4, Args: []InnCardArg{InnCardArgRegionDest}}},
}

// innSummonsNeeds is block 7's visit: a mage hero who knows the summons
// spell at an Inn whose flag opens the block.
var innSummonsNeeds = innNeeds{mage: true, spell: innSummonsSpell, flag: innSummonsFlag}

// innPoolSummons is the pool id of the summons rows.
const innPoolSummons = 1

// innSummons is the summons rows of the table: the kind a draw of 0, 1 or 2
// picks, the class word of the units its Inn counts and whether its reward
// is h x h / 5 or h x h >> 3.
var innSummons = innSummonsRows()

type innSummonsRow struct {
	kind  uint8
	tally innTally
}

func innSummonsRows() []innSummonsRow {
	var out []innSummonsRow
	for _, k := range innKinds {
		if k.pool != 0 {
			out = append(out, innSummonsRow{k.kind, k.tally})
		}
	}
	return out
}

// innKindOf is kind's row; an unknown kind has the zero row and ok false.
func innKindOf(kind uint8) (row innKind, ok bool) {
	if i := slices.IndexFunc(innKinds, func(k innKind) bool { return k.kind == kind }); i >= 0 {
		return innKinds[i], true
	}
	return innKind{}, false
}

// InnCardOf is how kind shows on the Inn page; ok is false for a kind the
// table does not hold.
func InnCardOf(kind uint8) (InnCard, bool) {
	row, ok := innKindOf(kind)
	card := row.card
	if card.Shows {
		card.Subject, card.Escorted = row.subject, row.escorted()
	}
	return card, ok
}

// has reports whether the row has trait t.
func (k innKind) has(t innTrait) bool { return k.traits&t != 0 }

// carried reports whether the subject is an item word: put in the hero's
// pack when the offer is taken, taken from a pack at the target Inn, and
// another player's pack fails the quest.
func (k innKind) carried() bool { return k.subject == InnSubjectWord }

// escorted reports whether the subject is a unit led to another Inn: an
// offer of a dead unit is withdrawn when taken, its death fails the quest
// and it arrives only alive.
func (k innKind) escorted() bool { return k.subject == InnSubjectUnit && k.place == placeOther }

// innOffering is what the offer builder reads of one visit.
type innOffering struct {
	w       *World
	site    InnSite
	hero    Entity
	visitor uint32
	owner   uint32
	g       innGates
	total   int32
	rows    []InnQuest
	add     func(InnQuest)
}

// innCandidate is one subject an offer may draw, its value and key tally.
type innCandidate struct {
	subject, party uint32
	value, tally   int32
}

// offer builds row's offer if the visit's conditions hold. The draws fall
// in the original offers' order: the pooled row, the subject, the count,
// the target Inn, then the time limit.
func (c innOffering) offer(row *innKind) {
	w, site := c.w, c.site
	if n := row.needs; n.mage && (!skillMage(c.hero) || c.hero.KnownSpells&(1<<n.spell) == 0) || site.Flags&n.flag != n.flag {
		return
	}
	if row.pool != 0 {
		var pool []*innKind
		for i := range innKinds {
			if innKinds[i].pool == row.pool {
				pool = append(pool, &innKinds[i])
			}
		}
		if pool[0] != row {
			return
		}
		row = pool[w.uniform(int32(len(pool)-1))]
	}
	found := c.candidates(row)
	if len(found) == 0 {
		return
	}
	pick := found[0]
	if row.subject.drawn() {
		pick = found[w.uniform(int32(len(found)-1))]
	}
	q := InnQuest{Kind: row.kind, Subject: pick.subject, Party: pick.party, Count: innCount(w, row, pick)}
	var dest InnSite
	switch row.place {
	case placeGiver:
		q.Target = site.Key
	case placeOther:
		if dest = w.otherInn(site.Key); dest.Key == 0 {
			return
		}
		q.Target = dest.Key
	}
	value, ok := c.price(row, pick)
	if !ok {
		return
	}
	if q.Duration, ok = w.innTimeLimit(row.limit, site, dest, c.hero); !ok {
		return
	}
	if row.share {
		q.Reward = c.total / row.scale
	} else {
		q.Reward = row.scale * value * max(int32(q.Count), 1)
	}
	c.add(q)
}

// candidates are the subjects row's offer takes one of. A key counts the
// walked owners' units with a level byte of 1..5 and +0x148 clear, per class
// word and level byte; a unit, group or owner is one of the row's list.
func (c innOffering) candidates(row *innKind) []innCandidate {
	w := c.w
	var found []innCandidate
	room := func() bool { return row.gates&gateDraws == 0 || len(found) < innDraws }
	owners := c.owners(row.admit)
	list := w.innMap.list(row.list)
	switch row.subject {
	case InnSubjectKey:
		var tally [5][0x40]int32
		for _, e := range w.entities {
			level := w.innLevel(e)
			if level < 1 || level > 5 || e.TypeID < 0x40 || e.TypeID >= 0x80 || !slices.Contains(owners, e.Owner) || !scriptListed(e) ||
				e.RetainedU148() != 0 || !c.passes(row, e) {
				continue
			}
			tally[level-1][e.TypeID-0x40]++
		}
		for i := range 0x40 {
			for j := range 5 {
				if n := tally[j][i]; n != 0 {
					found = append(found, innCandidate{subject: uint32(i+0x40) | uint32(j+1)<<8, tally: n})
				}
			}
		}
	case InnSubjectUnit:
		for _, owner := range owners {
			for _, id := range list {
				unit, ok := w.Entity(EntityID(id))
				if ok && unit.Owner == owner && scriptListed(unit) && c.passes(row, unit) && c.fresh(row, id, 0) && room() {
					found = append(found, innCandidate{subject: id, value: unit.ExperienceValue()})
				}
			}
		}
	case InnSubjectGroup:
		for _, owner := range owners {
			for _, group := range list {
				members := w.innMembers(owner, group)
				// A group is offered when any member passes the
				// level window and the distance (R2-ENGINE-5644).
				if !slices.ContainsFunc(members, func(i int) bool { return c.passes(row, w.entities[i]) }) || !c.fresh(row, group, owner) || !room() {
					continue
				}
				pick := innCandidate{subject: group, party: owner}
				for _, i := range members {
					pick.value = max(pick.value, w.entities[i].ExperienceValue())
				}
				found = append(found, pick)
			}
		}
	case InnSubjectOwner:
		for _, owner := range owners {
			inn := func(s Structure) bool { return s.Owner == owner && w.game.buildings.class(s.Kind) == VisitInn }
			if !slices.Contains(list, owner) || row.gates&gateInn != 0 && !slices.ContainsFunc(w.structures, inn) || !room() {
				continue
			}
			pick := innCandidate{subject: owner}
			for _, e := range w.entities {
				if e.Owner == owner && scriptListed(e) {
					pick.value = max(pick.value, e.ExperienceValue())
				}
			}
			found = append(found, pick)
		}
	case InnSubjectHero:
		found = append(found, innCandidate{subject: uint32(c.hero.ID)})
	case InnSubjectWord:
		found = append(found, innCandidate{subject: uint32(c.site.Word)})
	default:
		found = append(found, innCandidate{})
	}
	return found
}

// owners are the players admit takes, in the order the blocks walk them.
func (c innOffering) owners(admit innAdmit) []uint32 {
	w := c.w
	if admit == admitOwn {
		return []uint32{c.owner}
	}
	return slices.DeleteFunc(slices.Clone(c.g.owners), func(owner uint32) bool {
		switch admit {
		case admitOutsiders:
			return w.build.InnOwnerGroups && owner == c.owner
		case admitHostile:
			return !w.relations.Hostile(c.visitor, owner)
		case admitStrangers:
			return owner == c.owner
		case admitRivals:
			return !w.relations.Hostile(c.owner, owner)
		}
		return false
	})
}

// passes reports whether unit e passes row's unit gates.
func (c innOffering) passes(row *innKind, e Entity) bool {
	g, has := c.g, func(gate innGate) bool { return row.gates&gate != 0 }
	bound := g.bound
	if row.near != 0 {
		bound = row.near
	}
	return (!has(gateOnMap) || !e.OffMap) && (!has(gateSettled) || e.Decay == DecayNone) &&
		(!has(gateClassA) || g.classGate(e.TypeID, false)) && (!has(gateClassB) || g.classGate(e.TypeID, true)) &&
		(!has(gateNear) || g.near(e, bound)) && (!has(gateWindow) || g.window(e))
}

// fresh reports whether subject passes row's naming gates.
func (c innOffering) fresh(row *innKind, subject, party uint32) bool {
	if row.gates&gateUnnamed != 0 && c.w.innNamed(row.subject == InnSubjectGroup, party, subject) {
		return false
	}
	return row.gates&gateUnoffered == 0 || !slices.ContainsFunc(c.rows, func(q InnQuest) bool {
		// An offer nobody took holds no quest entry (R2-ENGINE-3902).
		return q.State != innOffered && q.Kind == row.kind && q.Subject == subject
	})
}

// innCount is an offer's count: for a key, N drawn by how many units hold
// it, never bounded by that (R2-ENGINE-3900); otherwise drawn over the row's
// range, or its least when the range is one value.
func innCount(w *World, row *innKind, pick innCandidate) uint8 {
	switch n := pick.tally; {
	case row.subject != InnSubjectKey:
		if row.countMax > row.countMin {
			return row.countMin + uint8(w.uniform(int32(row.countMax-row.countMin)))
		}
		return row.countMin
	case n < 2:
		return uint8(w.uniform(3) + 1)
	case n < 4:
		return uint8(w.uniform(4) + 2)
	case n < 8:
		return uint8(w.uniform(5) + 2)
	}
	return uint8(w.uniform(8) + 2)
}

// price is the drawn subject's experience value. A key takes its Units row
// value and an Inn with no parcel word has nothing to give: either makes
// no offer.
func (c innOffering) price(row *innKind, pick innCandidate) (int32, bool) {
	switch row.subject {
	case InnSubjectKey:
		if c.w.innMap.UnitValue == nil {
			return 0, false
		}
		return c.w.innMap.UnitValue(int32(pick.subject&0xff), uint8(pick.subject>>8))
	case InnSubjectWord:
		return 0, pick.subject != 0
	}
	return pick.value, true
}

// valid reports whether q's fields fit its kind.
func (k innKind) valid(q InnQuest) bool {
	switch {
	case k.place == placeNone && q.Target != 0,
		k.place == placeOther && (q.Target == 0 || q.Target == q.Giver),
		k.place == placeGiver && q.Target != q.Giver,
		q.Party != 0 && !k.party,
		q.Count < k.countMin || q.Count > k.countMax:
		return false
	}
	switch k.subject {
	case InnSubjectNone:
		return q.Subject == 0
	case InnSubjectWord:
		return q.Subject != 0 && q.Subject <= 65535
	}
	return true
}

// groupFlagged reports whether any group kind's list holds group.
func (w *World) groupFlagged(group uint32) bool {
	return slices.ContainsFunc(innKinds, func(k innKind) bool {
		return k.hit == hitGroup && slices.Contains(w.innMap.list(k.list), group)
	})
}
