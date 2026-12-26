package sim

import (
	"cmp"
	"math"
	"slices"

	"againrom/pkg/intmath"
)

func (w *World) innTime() uint32 { return innTimeAt(w.tick) }

func innTimeAt(tick uint64) uint32 { return uint32(tick * 1000 / 16) }

// InnTimeRuns reports a quest that real time passed before tick since counts on.
func (w *World) InnTimeRuns(since uint64) bool {
	return slices.ContainsFunc(w.inn.InnQuests, func(q InnQuest) bool { return q.timeCounts(innTimeAt(since)) })
}

func (q InnQuest) timeRuns() bool {
	row, _ := innKindOf(q.Kind)
	return q.State == innActive && row.limit != 0
}

// timeCounts reports a quest whose limit takes the real time passed before
// since: it runs, or its delivery arrived from since on.
func (q InnQuest) timeCounts(since uint32) bool {
	row, _ := innKindOf(q.Kind)
	return row.limit != 0 && (q.State == innActive || q.State == innFinished && q.Arrived >= since)
}

// expired reports a running limit that is over at now.
func (q InnQuest) expired(now uint32) bool { return q.timeRuns() && q.over(now) }

// over is the original's raw compare of the limit (R2-ENGINE-2367); a start
// passInnTime moved before the clock's zero stands above now and counts the
// span.
func (q InnQuest) over(now uint32) bool {
	limit := q.Duration * 1000 >> 4
	return now >= q.Start+limit || q.Start > now && now-q.Start >= limit
}

// passInnTime moves the start of every running limit back by the ms of real
// time that passed before tick since, so the limit follows the real clock the
// original reads (R2-ENGINE-5405). In a network session that time comes some
// turns late: a delivery that arrived meanwhile fails if it was over by then.
func (w *World) passInnTime(ms int32, since uint64) {
	for i := range w.inn.InnQuests {
		q := &w.inn.InnQuests[i]
		if !q.timeCounts(innTimeAt(since)) {
			continue
		}
		q.Start -= uint32(ms)
		if q.State == innFinished && q.over(q.Arrived) {
			q.fail()
		}
	}
}

func (w *World) periodicBuildings() {
	w.rechargeStructures()
	w.ageInnOffers()
	w.drainInnKills()
	w.checkInnArrivalsAt(w.innTime())
	w.checkInnPosts()
	w.outpostPass()
	w.sessionSackPass()
	w.arenaRoundPass()
	w.leavePass()
	w.runePass()
}

// checkInnPosts is each Inn's periodic check of the quests that name it
// (R2-ENGINE-3852). An intercept or a raid fails when its unit or a member
// of its group is within the radius. A summons quest at its threshold of
// units there pays by their summed maximum health h, which is counted whole
// (DIV-7454), and kills them. An unconscious unit counts in all three.
func (w *World) checkInnPosts() {
	if !w.visits || len(w.inn.InnQuests) == 0 {
		return
	}
	for _, site := range w.innVisitOrder() {
		for n := range w.inn.InnQuests {
			q := &w.inn.InnQuests[n]
			if q.State != innActive || q.Target != site.Key || q.Target != q.Giver {
				continue
			}
			near := func(i int) bool { e := w.entities[i]; return scriptListed(e) && !e.OffMap && site.within(e) }
			row, _ := innKindOf(q.Kind)
			switch row.post {
			case postUnit:
				if i := indexOfEntity(w.entities, EntityID(q.Subject)); i >= 0 && near(i) {
					q.State = innFailed
				}
			case postGroup:
				if slices.ContainsFunc(w.innMembers(q.Party, q.Subject), near) {
					q.State = innFailed
				}
			case postCount:
				var counted []int
				var h int64
				for i, e := range w.entities {
					if e.Owner == q.Owner && e.Class == row.tally.class && near(i) {
						counted = append(counted, i)
						h += int64(e.MaxHP)
					}
				}
				if len(counted) < int(q.Count) {
					continue
				}
				h = max(0, min(h, math.MaxInt32))
				q.Reward = intmath.Clamp32(h * h >> 3)
				if row.tally.reward == tallyFifth {
					q.Reward = intmath.Clamp32(h * h / 5)
				}
				q.State = innFinished
				for _, i := range counted {
					w.setUnitProperty(i, propertyHealth, -50)
				}
			}
		}
	}
}

// innVisitOrder is the Inns in the order the checks visit them: by bucket
// (key >> 4) mod 17, the latest first within one (R2-ENGINE-5078).
func (w *World) innVisitOrder() []InnSite {
	sites := slices.Clone(w.innMap.Sites)
	slices.Reverse(sites)
	slices.SortStableFunc(sites, func(a, b InnSite) int { return cmp.Compare(a.Key>>4%17, b.Key>>4%17) })
	return sites
}

func (w *World) clearInnOffers(giver, owner uint32) {
	w.inn.InnQuests = slices.DeleteFunc(w.inn.InnQuests, func(q InnQuest) bool {
		return q.State == innOffered && q.Giver == giver && (owner == 0 || q.Owner == owner)
	})
}

// ageInnOffers adds one to each Inn's counter; above innPassLimit an Inn with
// no visitor clears its offers and starts again at 0 (R2-ENGINE-5079). The
// counters are a new slice, never written in place: a candidate World shares
// the old one.
func (w *World) ageInnOffers() {
	if len(w.innMap.Sites) == 0 {
		return
	}
	counted := make([]InnPasses, 0, len(w.innMap.Sites))
	for _, s := range w.innMap.Sites {
		p := InnPasses{Inn: s.Key, Passes: 1}
		if i, ok := slices.BinarySearchFunc(w.inn.InnPasses, s.Key, func(p InnPasses, key uint32) int { return cmp.Compare(p.Inn, key) }); ok {
			p.Passes = min(w.inn.InnPasses[i].Passes+1, innPassLimit+1)
		}
		if p.Passes > innPassLimit && !slices.ContainsFunc(w.inn.InnGuests, func(v BuildingVisit) bool { return v.Structure == s.Structure }) {
			w.clearInnOffers(s.Key, 0)
			continue
		}
		counted = append(counted, p)
	}
	slices.SortFunc(counted, func(a, b InnPasses) int { return cmp.Compare(a.Inn, b.Inn) })
	w.inn.InnPasses = counted
}

type innArrival struct {
	target, subject, carrier uint32
	owner                    uint32
	parcel, unitAlive        bool
	hasOwner                 bool
}

// R2-ENGINE-2365: every entry checks the packs before a quest changes state.
func (w *World) checkInnArrivalsAt(now uint32) {
	if len(w.inn.InnQuests) == 0 {
		return
	}
	var events []innArrival
	for _, site := range w.innVisitOrder() {
		for _, q := range w.inn.InnQuests {
			if q.Target == 0 || q.Target != site.Key || q.Target == q.Giver {
				continue
			}
			row, _ := innKindOf(q.Kind)
			if w.build.InnEscortStepHandover && q.State != innActive && row.escorted() {
				if q.State == innOffered {
					continue
				}
				unit, ok := w.Entity(EntityID(uint16(q.Subject)))
				if !ok || !unit.Alive() || !site.within(unit) {
					continue
				}
				if s, ok := w.scriptStructure(site.Structure, true); ok {
					if i := indexOfEntity(w.entities, unit.ID); i >= 0 {
						w.transferInnEscort(i, s.Owner)
					}
				}
				continue
			}
			if q.State != innActive {
				continue
			}
			event := innArrival{target: site.Key, subject: q.Subject, parcel: row.carried()}
			if event.parcel {
				event.carrier = w.takeInnParcels(site, uint16(q.Subject)|0x0e00)
				if event.carrier == 0 {
					continue
				}
			} else {
				unit, ok := w.Entity(EntityID(uint16(q.Subject)))
				if !ok || !site.within(unit) {
					continue
				}
				event.unitAlive = unit.Alive()
				if row.escorted() {
					if s, ok := w.scriptStructure(site.Structure, true); ok {
						event.owner, event.hasOwner = s.Owner, true
					}
				}
			}
			events = append(events, event)
		}
	}
	for _, event := range events {
		for i := range w.inn.InnQuests {
			w.arriveInnQuest(&w.inn.InnQuests[i], event, now)
		}
	}
}

// fail stores the failed state and drops the prizes of a finished quest.
func (q *InnQuest) fail() {
	q.State = innFailed
	q.Prizes, q.PrizeCounts, q.Ready, q.Enchant, q.Ally = nil, nil, false, 0, 0
}

func (w *World) arriveInnQuest(q *InnQuest, event innArrival, now uint32) {
	row, _ := innKindOf(q.Kind)
	if q.Target != event.target || q.Target == q.Giver || q.Subject != event.subject || row.carried() != event.parcel {
		return
	}
	// Another player's parcel fails a finished delivery too (R2-ENGINE-5078).
	if q.State != innActive && !(q.State == innFinished && row.carried() && event.carrier != q.Owner) {
		return
	}
	switch {
	case row.escorted() && !event.unitAlive:
		return
	case row.carried() && event.carrier != q.Owner, q.expired(now):
		q.fail()
		return
	}
	if row.escorted() && event.hasOwner {
		if i := indexOfEntity(w.entities, EntityID(uint16(q.Subject))); i >= 0 {
			w.transferInnEscort(i, event.owner)
		}
	}
	if q.timeRuns() {
		q.Arrived = now
	}
	q.State = innFinished
}

func (w *World) takeInnParcels(site InnSite, code uint16) uint32 {
	var last uint32
	for _, owner := range w.innPlayerOrder() {
		if !w.playerControlledSlot(owner) {
			continue
		}
		hero, ok := w.innHero(owner)
		if !ok || !site.within(hero) {
			continue
		}
		stacks, _ := w.CarriedStacks(hero.ID)
		i := slices.IndexFunc(stacks, func(s ItemStack) bool { return s.Code == code })
		if i >= 0 {
			w.TradeCarried(hero.ID, []int{i}, nil, w.Balance(owner))
			last = owner
		}
	}
	return last
}

func (s InnSite) within(e Entity) bool {
	return byte(cellOf(&e).chebyshevTo(cell{x: s.Col, y: s.Row})) <= 4
}

func (w *World) innPlayerOrder() []uint32 {
	var owners []uint32
	if players, ok := w.CurrentPlayers(); ok {
		for _, p := range players {
			owners = append(owners, p.Slot)
		}
	} else {
		for _, id := range w.mainHeroes {
			if e, ok := w.Entity(id); ok && !slices.Contains(owners, e.Owner) {
				owners = append(owners, e.Owner)
			}
		}
	}
	return owners
}

// innKillDeath is the kill tail's three events for the open quests
// (R2-ENGINE-3786, R2-ENGINE-3853). The unit's death finishes a kill or an
// intercept of it and counts toward a hunt of its key; the death of the last
// unit on its group's list finishes a group kill or raid of that group, of the
// last on its owner's list a rival quest. A fallen body is listed until its
// teardown.
// Each finishes only when the killer is a person of the player who holds the
// quest; an intercept or raid credited to anyone else is withdrawn. A kill by
// a creature, a summoned one too, is credited to nobody.
func (w *World) innKillDeath(e Entity) {
	if !w.visits || len(w.inn.InnQuests) == 0 && len(w.innMap.Sites) == 0 {
		return
	}
	if ev, ok := w.innKillEvent(e); ok {
		w.inn.InnKills = append(slices.Clone(w.inn.InnKills), ev)
	}
	if !w.game.innKillsWait {
		w.drainInnKills()
	}
}

func (w *World) innKillEvent(e Entity) (InnKill, bool) {
	var killer uint32
	if k := indexOfEntity(w.entities, e.KillCreditSource); e.HasKillCredit && k >= 0 && InPersistBand(w.entities[k].TypeID) {
		killer = w.entities[k].Owner
	}
	group := e.Group
	listed := func(o Entity) bool { return o.ID != e.ID && o.Owner == e.Owner && scriptListed(o) }
	lastOfGroup := w.groupFlagged(group) && !slices.ContainsFunc(w.entities, func(o Entity) bool { return o.Group == group && listed(o) })
	lastOfOwner := !slices.ContainsFunc(w.entities, listed)
	unitEvent := e.RetainedU148() == 0
	if !unitEvent && !lastOfGroup && !lastOfOwner {
		return InnKill{}, false
	}
	ev := InnKill{Killer: killer}
	if unitEvent {
		ev.HasUnit, ev.Unit, ev.Key = true, e.ID, w.innKey(e)
	}
	if lastOfGroup {
		ev.LastOfGroup, ev.Group, ev.Party = true, group, e.Owner
	}
	if lastOfOwner {
		ev.LastOfOwner, ev.Owner = true, e.Owner
	}
	return ev, true
}

func (w *World) drainInnKills() {
	if len(w.inn.InnKills) == 0 {
		return
	}
	kills := w.inn.InnKills
	w.inn.InnKills = nil
	for _, ev := range kills {
		w.inn.creditKill(ev)
	}
}

// creditKill counts one kill in the quests of r.
func (r *innRecords) creditKill(ev InnKill) {
	if len(r.InnQuests) == 0 {
		return
	}
	keep := make([]InnQuest, 0, len(r.InnQuests))
	for _, q := range r.InnQuests {
		hit := false
		row, _ := innKindOf(q.Kind)
		if q.State == innActive {
			switch row.hit {
			case hitUnit:
				hit = ev.HasUnit && q.Subject == uint32(ev.Unit)
			case hitKey:
				hit = ev.HasUnit && q.Subject == ev.Key && q.Owner == ev.Killer
			case hitGroup:
				hit = ev.LastOfGroup && q.Subject == ev.Group && q.Party == ev.Party
			case hitOwner:
				hit = ev.LastOfOwner && q.Subject == ev.Owner
			}
		}
		switch {
		case !hit:
		case q.Owner == ev.Killer:
			q.Progress = min(q.Progress+1, q.Count)
			if q.Progress >= q.Count {
				q.State = innFinished
			}
		case row.has(traitWithdraws):
			continue
		}
		keep = append(keep, q)
	}
	r.InnQuests = keep
}

// transferInnEscort hands the escort to owner by the one hand-over, at the
// take and at arrival (R2-ENGINE-4530); owner 0 keeps its owner.
func (w *World) transferInnEscort(i int, owner uint32) {
	if owner == 0 {
		return
	}
	w.handOver(i, owner)
}

func (w *World) innEscortDeath(e Entity) {
	if e.RetainedU148() != 0 {
		return
	}
	for i, q := range w.inn.InnQuests {
		held := q.State == innActive || q.State == innFinished && w.build.InnEscortLateDeath
		if row, _ := innKindOf(q.Kind); held && row.escorted() && q.Subject == uint32(e.ID) {
			w.inn.InnQuests[i].fail()
		}
	}
}
