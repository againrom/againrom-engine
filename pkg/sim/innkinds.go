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

// innSubjectRule is what a kind requires of a quest's Subject.
type innSubjectRule uint8

const (
	subjectAny  innSubjectRule = iota
	subjectNone                // zero
	subjectWord                // an item word, 1..65535
)

// innOfferShape names how a kind builds its offer. Each is one routine over
// the row's data; the table, not the routine, says which kind uses it.
type innOfferShape uint8

const (
	offerNone      innOfferShape = iota
	offerHunt                    // one key drawn over the units' classes and levels
	offerUnit                    // one unit drawn over the kill targets
	offerGroup                   // one flagged group drawn
	offerIntercept               // one unit drawn over the intercept targets
	offerEscort                  // one escort drawn, delivered to another Inn
	offerSummons                 // one kind of the pooled rows drawn
	offerRival                   // one rival owner drawn
	offerMessage                 // a timed delivery to another Inn
	offerParcel                  // the Inn's parcel word delivered to another Inn
)

// innAdmit is whose groups a group offer walks: those the Inn's owner does
// not own (unless the map counts its own), or those hostile to the visitor.
type innAdmit uint8

const (
	admitOutsiders innAdmit = iota
	admitHostile
)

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

// innArriveShape names how a kind's arrival at its target Inn settles.
type innArriveShape uint8

const (
	arriveNone   innArriveShape = iota
	arriveUnit                  // the named unit arrives alive
	arriveTimed                 // the named unit arrives within the time limit
	arriveParcel                // the quest's owner carries the named item there
)

// innAcceptShape names what taking an offer of a kind does besides marking
// it active.
type innAcceptShape uint8

const (
	acceptPlain  innAcceptShape = iota
	acceptUnit                  // the named unit must still live
	acceptParcel                // the item is put in the hero's pack
	acceptTimed                 // the clock starts
)

// InnCardText names which arguments a kind's card line formats.
type InnCardText uint8

const (
	InnCardPlain      InnCardText = iota // the row as it is
	InnCardUnitPlace                     // unit name, region, landmark; needs a placed unit
	InnCardHunt                          // kill count, unit name
	InnCardGroupPlace                    // region, landmark; needs a placed group
	InnCardDestRegion                    // region of the target Inn
	InnCardTimed                         // minutes, seconds, region of the target Inn
	InnCardCount                         // the count
	InnCardName                          // unit name
	InnCardRegion                        // region of the named place
)

// InnTarget names how a kind's card finds the class and place it shows.
type InnTarget uint8

const (
	InnTargetNone      InnTarget = iota
	InnTargetClass               // a class, no cell
	InnTargetUnit                // the named unit's class and cell
	InnTargetUnitClass           // the named unit's class, no cell
	InnTargetGroup               // the named group's centre
	InnTargetStructure           // the named owner's first structure
)

// InnCard is how a kind shows on the Inn page: Slot is the offset of its
// picture in the page's quest pictures and of its row in main text from the
// first quest card row.
type InnCard struct {
	Slot   int
	Text   InnCardText
	Target InnTarget
}

// innKind is one row of the quest kind table: everything the Inn offer, the
// arrival and death checks, the store validation and the page read of one
// kind. A kind is added as a row.
type innKind struct {
	kind uint8

	// Store validation.
	place              innPlace
	countMin, countMax uint8
	subject            innSubjectRule
	party              bool

	// Offer. session limits it to session maps; scale is a multiplier of
	// the offer's experience value, or the divisor of the hero's experience
	// total for the delivery shapes.
	offer   innOfferShape
	session bool
	scale   int32
	admit   innAdmit
	near    int32 // group offers: the distance bound, 0 for the map's bound
	flagged func(InnMap) []uint32

	// Events.
	hit        innHitShape
	withdraw   bool // another player's credit withdraws the quest
	heldOnly   bool // an offer's registered quest names its subject only while active
	deathFails bool // the named unit's death fails the quest
	post       innPostShape
	arrive     innArriveShape
	accept     innAcceptShape

	// Summons rows: the class word counted and the reward divisor.
	class int32
	fifth bool

	card InnCard
}

// innKinds is the quest kind table, in offer order: each row builds its
// offer in turn, so the order is the order of the draws.
var innKinds = []innKind{
	{kind: innHunt, countMin: 1, countMax: innHuntMost, offer: offerHunt, session: true, hit: hitKey,
		card: InnCard{1, InnCardHunt, InnTargetClass}},
	{kind: innKill, countMin: 1, countMax: 1, offer: offerUnit, session: true, scale: 2, hit: hitUnit, heldOnly: true,
		card: InnCard{0, InnCardUnitPlace, InnTargetUnit}},
	{kind: innGroupKill, party: true, offer: offerGroup, session: true, scale: 5, admit: admitOutsiders,
		flagged: func(m InnMap) []uint32 { return m.GroupTargets }, hit: hitGroup, heldOnly: true,
		card: InnCard{2, InnCardGroupPlace, InnTargetGroup}},
	{kind: innIntercept, place: placeGiver, offer: offerIntercept, session: true, scale: 3, hit: hitUnit, withdraw: true, post: postUnit,
		card: InnCard{10, InnCardName, InnTargetUnit}},
	{kind: innRaid, place: placeGiver, party: true, offer: offerGroup, session: true, scale: 6, admit: admitHostile, near: innNear,
		flagged: func(m InnMap) []uint32 { return m.Raiders }, hit: hitGroup, withdraw: true, post: postGroup,
		card: InnCard{11, InnCardPlain, InnTargetNone}},
	{kind: innEscort, place: placeOther, offer: offerEscort, scale: 33, deathFails: true, arrive: arriveUnit, accept: acceptUnit,
		card: InnCard{3, InnCardDestRegion, InnTargetUnitClass}},
	{kind: innGhosts, place: placeGiver, countMin: 3, countMax: 9, subject: subjectNone, offer: offerSummons, session: true,
		post: postCount, class: 0x45, card: InnCard{9, InnCardCount, InnTargetNone}},
	{kind: innSkeletons, place: placeGiver, countMin: 3, countMax: 9, subject: subjectNone, offer: offerSummons, session: true,
		post: postCount, class: 0x59, fifth: true, card: InnCard{8, InnCardCount, InnTargetNone}},
	{kind: innZombies, place: placeGiver, countMin: 3, countMax: 9, subject: subjectNone, offer: offerSummons, session: true,
		post: postCount, class: 0x52, fifth: true, card: InnCard{7, InnCardCount, InnTargetNone}},
	{kind: innRival, offer: offerRival, session: true, scale: 10, hit: hitOwner,
		card: InnCard{12, InnCardRegion, InnTargetStructure}},
	{kind: innMessage, place: placeOther, offer: offerMessage, session: true, scale: 50, arrive: arriveTimed, accept: acceptTimed,
		card: InnCard{5, InnCardTimed, InnTargetNone}},
	{kind: innParcel, place: placeOther, subject: subjectWord, offer: offerParcel, scale: 100, arrive: arriveParcel, accept: acceptParcel,
		card: InnCard{4, InnCardDestRegion, InnTargetNone}},
}

// innSummons is the summons rows of the table: the kind a draw of 0, 1 or 2
// picks, the class word of the units its Inn counts and whether its reward
// is h x h / 5 or h x h >> 3.
var innSummons = innSummonsRows()

type innSummonsRow struct {
	kind  uint8
	class int32
	fifth bool
}

func innSummonsRows() []innSummonsRow {
	var out []innSummonsRow
	for _, k := range innKinds {
		if k.offer == offerSummons {
			out = append(out, innSummonsRow{k.kind, k.class, k.fifth})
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
	return row.card, ok
}

// innOffering is what the offer routines read of one visit.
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

// offer builds the offer row asks for, if the visit's conditions hold.
func (c innOffering) offer(row *innKind) {
	w, site, g := c.w, c.site, c.g
	switch row.offer {
	case offerHunt:
		if q, ok := w.innHuntDraw(row.kind, g); ok {
			c.add(q)
		}
	case offerUnit:
		var targets []EntityID
		for _, owner := range g.owners {
			for _, id := range w.innMap.Targets {
				unit, ok := w.Entity(id)
				if owner != c.owner && ok && unit.Owner == owner && unit.Alive() && !unit.OffMap && unit.Decay == DecayNone &&
					g.classGate(unit.TypeID, true) && g.near(unit, g.bound) && g.window(unit) && len(targets) < innDraws {
					targets = append(targets, id)
				}
			}
		}
		if len(targets) > 0 {
			id := targets[w.rng.uniform(int32(len(targets)-1))]
			unit, _ := w.Entity(id)
			c.add(InnQuest{Kind: row.kind, Subject: uint32(id), Count: 1, Reward: row.scale * unit.ExperienceValue()})
		}
	case offerGroup:
		admit := func(owner uint32) bool { return !w.build.InnOwnerGroups || owner != c.owner }
		if row.admit == admitHostile {
			admit = func(owner uint32) bool { return w.relations.Hostile(c.visitor, owner) }
		}
		bound := g.bound
		if row.near != 0 {
			bound = row.near
		}
		var target uint32
		if row.place == placeGiver {
			target = site.Key
		}
		w.innGroupOffer(row.kind, row.flagged(w.innMap), row.scale, target, g.owners, admit,
			func(e Entity) bool { return g.window(e) && g.near(e, bound) }, c.add)
	case offerIntercept:
		w.innInterceptOffer(row.kind, row.scale, c.visitor, g, c.add)
	case offerEscort:
		var escorts []EntityID
		for _, id := range w.innMap.Escorts {
			unit, ok := w.Entity(id)
			if ok && unit.Owner == c.owner && unit.Alive() && unit.Decay == DecayNone && !slices.ContainsFunc(c.rows, func(q InnQuest) bool { return q.Kind == row.kind && q.Subject == uint32(id) }) {
				escorts = append(escorts, id)
			}
		}
		if len(escorts) > 0 {
			escort := escorts[w.rng.uniform(int32(len(escorts)-1))]
			c.deliver(row, uint32(escort), w.otherInn(site.Key))
		}
	case offerSummons:
		// The pooled rows draw once, at the first of them.
		first := slices.IndexFunc(innKinds, func(k innKind) bool { return k.offer == offerSummons })
		if &innKinds[first] != row || !skillMage(c.hero) || site.Flags&innSummonsFlag == 0 || c.hero.KnownSpells&(1<<innSummonsSpell) == 0 {
			return
		}
		var pool []*innKind
		for i := range innKinds {
			if innKinds[i].offer == offerSummons {
				pool = append(pool, &innKinds[i])
			}
		}
		pick := pool[w.rng.uniform(int32(len(pool)-1))]
		c.add(InnQuest{Kind: pick.kind, Target: site.Key, Count: uint8(w.rng.uniform(6) + 3)})
	case offerRival:
		w.innRivalOffer(row.kind, row.scale, c.owner, c.add)
	case offerMessage:
		if dest := w.otherInn(site.Key); dest.Key != 0 {
			if ticks, ok := w.innMessageTime(site, dest, c.hero); ok {
				c.add(InnQuest{Kind: row.kind, Target: dest.Key, Subject: uint32(c.hero.ID), Duration: ticks, Reward: c.total / row.scale})
			}
		}
	case offerParcel:
		dest := w.otherInn(site.Key)
		if site.Word != 0 {
			c.deliver(row, uint32(site.Word), dest)
		}
	}
}

// deliver offers row's kind to dest, paying the hero's experience total
// over row.scale.
func (c innOffering) deliver(row *innKind, subject uint32, dest InnSite) {
	if dest.Key != 0 {
		c.add(InnQuest{Kind: row.kind, Target: dest.Key, Subject: subject, Reward: c.total / row.scale})
	}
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
	case subjectNone:
		return q.Subject == 0
	case subjectWord:
		return q.Subject != 0 && q.Subject <= 65535
	}
	return true
}

// groupFlagged reports whether any group kind's list holds group.
func (w *World) groupFlagged(group uint32) bool {
	return slices.ContainsFunc(innKinds, func(k innKind) bool {
		return k.hit == hitGroup && slices.Contains(k.flagged(w.innMap), group)
	})
}
