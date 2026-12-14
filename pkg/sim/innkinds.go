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
	offerDeliver                 // a delivery to another Inn, its subject from the row's source
	offerSummons                 // one kind of the pooled rows drawn
	offerRival                   // one rival owner drawn
)

// innSubjectFrom is where a delivery's subject comes from.
type innSubjectFrom uint8

const (
	fromEscort innSubjectFrom = iota // one of the owner's escorts, drawn before the Inn
	fromHero                         // the visiting hero
	fromWord                         // the giving Inn's parcel word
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

// innArrive is how a kind's arrival at its target Inn settles. A row with
// none has no arrival.
type innArrive struct {
	carried   bool // the subject is an item word taken from a hero's pack at the Inn
	ownerOnly bool // carried: another hero's pack fails the quest
	alive     bool // the named unit must arrive alive
	limited   bool // the named unit must arrive within the quest's time limit
}

// innAccept is what taking an offer of a kind does besides marking it
// active.
type innAccept struct {
	lives bool // the named unit must still live
	pack  bool // the subject item is put in the hero's pack
	clock bool // the clock starts
}

// InnCardArg names one argument of a kind's card line, in the order the
// row's main text row formats them.
type InnCardArg uint8

const (
	InnCardArgCount      InnCardArg = iota // the count
	InnCardArgName                         // unit name with its count
	InnCardArgRegionAt                     // region of the named place
	InnCardArgLandmarkAt                   // landmark of the named place
	InnCardArgRegionDest                   // region of the target Inn
	InnCardArgMinutes                      // whole minutes of the time limit
	InnCardArgSeconds                      // seconds past the minutes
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
//
// Args are the card line's arguments, none for a line shown as it is.
// Placed says the line needs the target's place and shows nothing without
// one.
type InnCard struct {
	Slot   int
	Args   []InnCardArg
	Placed bool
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
	from    innSubjectFrom // delivery offers: where the subject comes from
	timed   bool           // delivery offers: a time limit drawn from the distance

	// Events.
	hit        innHitShape
	withdraw   bool // another player's credit withdraws the quest
	heldOnly   bool // an offer's registered quest names its subject only while active
	deathFails bool // the named unit's death fails the quest
	post       innPostShape
	arrive     innArrive
	accept     innAccept

	// Summons rows: the class word counted and the reward divisor.
	class int32
	fifth bool

	card InnCard
}

// innKinds is the quest kind table, in offer order: each row builds its
// offer in turn, so the order is the order of the draws.
var innKinds = []innKind{
	{kind: innHunt, countMin: 1, countMax: innHuntMost, offer: offerHunt, session: true, hit: hitKey,
		card: InnCard{Slot: 1, Args: []InnCardArg{InnCardArgCount, InnCardArgName}, Target: InnTargetClass}},
	{kind: innKill, countMin: 1, countMax: 1, offer: offerUnit, session: true, scale: 2, hit: hitUnit, heldOnly: true,
		card: InnCard{Slot: 0, Args: []InnCardArg{InnCardArgName, InnCardArgRegionAt, InnCardArgLandmarkAt}, Placed: true, Target: InnTargetUnit}},
	{kind: innGroupKill, party: true, offer: offerGroup, session: true, scale: 5, admit: admitOutsiders,
		flagged: func(m InnMap) []uint32 { return m.GroupTargets }, hit: hitGroup, heldOnly: true,
		card: InnCard{Slot: 2, Args: []InnCardArg{InnCardArgRegionAt, InnCardArgLandmarkAt}, Placed: true, Target: InnTargetGroup}},
	{kind: innIntercept, place: placeGiver, offer: offerIntercept, session: true, scale: 3, hit: hitUnit, withdraw: true, post: postUnit,
		card: InnCard{Slot: 10, Args: []InnCardArg{InnCardArgName}, Target: InnTargetUnit}},
	{kind: innRaid, place: placeGiver, party: true, offer: offerGroup, session: true, scale: 6, admit: admitHostile, near: innNear,
		flagged: func(m InnMap) []uint32 { return m.Raiders }, hit: hitGroup, withdraw: true, post: postGroup,
		card: InnCard{Slot: 11}},
	{kind: innEscort, place: placeOther, offer: offerDeliver, from: fromEscort, scale: 33, deathFails: true, arrive: innArrive{alive: true}, accept: innAccept{lives: true},
		card: InnCard{Slot: 3, Args: []InnCardArg{InnCardArgRegionDest}, Target: InnTargetUnitClass}},
	{kind: innGhosts, place: placeGiver, countMin: 3, countMax: 9, subject: subjectNone, offer: offerSummons, session: true,
		post: postCount, class: 0x45, card: InnCard{Slot: 9, Args: []InnCardArg{InnCardArgCount}}},
	{kind: innSkeletons, place: placeGiver, countMin: 3, countMax: 9, subject: subjectNone, offer: offerSummons, session: true,
		post: postCount, class: 0x59, fifth: true, card: InnCard{Slot: 8, Args: []InnCardArg{InnCardArgCount}}},
	{kind: innZombies, place: placeGiver, countMin: 3, countMax: 9, subject: subjectNone, offer: offerSummons, session: true,
		post: postCount, class: 0x52, fifth: true, card: InnCard{Slot: 7, Args: []InnCardArg{InnCardArgCount}}},
	{kind: innRival, offer: offerRival, session: true, scale: 10, hit: hitOwner,
		card: InnCard{Slot: 12, Args: []InnCardArg{InnCardArgRegionAt}, Target: InnTargetStructure}},
	{kind: innMessage, place: placeOther, offer: offerDeliver, session: true, from: fromHero, timed: true, scale: 50, arrive: innArrive{limited: true}, accept: innAccept{clock: true},
		card: InnCard{Slot: 5, Args: []InnCardArg{InnCardArgMinutes, InnCardArgSeconds, InnCardArgRegionDest}}},
	{kind: innParcel, place: placeOther, subject: subjectWord, offer: offerDeliver, from: fromWord, scale: 100, arrive: innArrive{carried: true, ownerOnly: true}, accept: innAccept{pack: true},
		card: InnCard{Slot: 4, Args: []InnCardArg{InnCardArgRegionDest}}},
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
	case offerDeliver:
		c.deliver(row)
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
	}
}

// deliver offers row's kind to another Inn, paying the hero's experience
// total over row.scale. An escort is drawn before the Inn, the other
// subjects are read after it, as the draws of the original offers fall.
func (c innOffering) deliver(row *innKind) {
	w, site := c.w, c.site
	var subject uint32
	subjectOf := func() bool {
		switch row.from {
		case fromEscort:
			var escorts []EntityID
			for _, id := range w.innMap.Escorts {
				unit, ok := w.Entity(id)
				if ok && unit.Owner == c.owner && unit.Alive() && unit.Decay == DecayNone && !slices.ContainsFunc(c.rows, func(q InnQuest) bool { return q.Kind == row.kind && q.Subject == uint32(id) }) {
					escorts = append(escorts, id)
				}
			}
			if len(escorts) == 0 {
				return false
			}
			subject = uint32(escorts[w.rng.uniform(int32(len(escorts)-1))])
		case fromHero:
			subject = uint32(c.hero.ID)
		case fromWord:
			subject = uint32(site.Word)
		}
		return row.from != fromWord || subject != 0
	}
	if row.from == fromEscort && !subjectOf() {
		return
	}
	dest := w.otherInn(site.Key)
	if row.from != fromEscort && !subjectOf() || dest.Key == 0 {
		return
	}
	q := InnQuest{Kind: row.kind, Target: dest.Key, Subject: subject, Reward: c.total / row.scale}
	if row.timed {
		ticks, ok := w.innMessageTime(site, dest, c.hero)
		if !ok {
			return
		}
		q.Duration = ticks
	}
	c.add(q)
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
