package sim

import "slices"

func (w *World) innTime() uint32 { return uint32(w.tick * 1000 / 16) }

func (w *World) periodicBuildings() {
	w.ageInnOffers()
	w.checkInnArrivalsAt(w.innTime())
	w.checkInnPosts()
	w.outpostPass()
}

// checkInnPosts is each Inn's periodic check of the quests that name it
// (R2-ENGINE-3852). An intercept fails when its unit stands within the Inn's
// radius, a raid when a member of its group does. A summons quest counts its
// player's living units of its class within the radius; at its threshold it
// finishes with h x h / 5, or h x h >> 3 for ghosts, h the 16-bit sum of
// their maximum health, and sets each counted unit's health to -50.
func (w *World) checkInnPosts() {
	if !w.game.innDeliveries || !w.visits || len(w.rom2.InnQuests) == 0 {
		return
	}
	for _, site := range w.innMap.Sites {
		for n := range w.rom2.InnQuests {
			q := &w.rom2.InnQuests[n]
			if q.State != innActive || q.Target != site.Key || q.Target != q.Giver {
				continue
			}
			near := func(i int) bool { e := w.entities[i]; return e.Alive() && !e.OffMap && site.within(e) }
			switch q.Kind {
			case innIntercept:
				if i := indexOfEntity(w.entities, EntityID(q.Subject)); i >= 0 && near(i) {
					q.State = innFailed
				}
			case innRaid:
				if slices.ContainsFunc(w.innMembers(q.Party, q.Subject), near) {
					q.State = innFailed
				}
			case innZombies, innSkeletons, innGhosts:
				row := innSummons[slices.IndexFunc(innSummons[:], func(r innSummonsRow) bool { return r.kind == q.Kind })]
				var counted []int
				var h uint16
				for i, e := range w.entities {
					if e.Owner == q.Owner && e.Class == row.class && near(i) {
						counted = append(counted, i)
						h += uint16(e.MaxHP)
					}
				}
				if len(counted) < int(q.Count) {
					continue
				}
				square := int32(uint32(h) * uint32(h))
				q.Reward = square >> 3
				if row.fifth {
					q.Reward = square / 5
				}
				q.State = innFinished
				for _, i := range counted {
					w.setUnitProperty(i, propertyHealth, -50)
				}
			}
		}
	}
}

func (w *World) clearInnOffers(giver, owner uint32) {
	w.rom2.InnQuests = slices.DeleteFunc(w.rom2.InnQuests, func(q InnQuest) bool {
		return q.State == innOffered && q.Giver == giver && (owner == 0 || q.Owner == owner)
	})
}

func (w *World) ageInnOffers() {
	if !w.game.innDeliveries || len(w.rom2.InnQuests) == 0 {
		return
	}
	for _, s := range w.innMap.Sites {
		expired := false
		for i := range w.rom2.InnQuests {
			q := &w.rom2.InnQuests[i]
			if q.Giver == s.Key && q.State == innOffered {
				q.OfferPasses = min(q.OfferPasses+1, 121)
				expired = q.OfferPasses == 121
			}
		}
		if !expired {
			continue
		}
		occupied := false
		for _, v := range w.rom2.InnGuests {
			if v.Structure == s.Structure {
				occupied = true
				break
			}
		}
		if !occupied {
			w.clearInnOffers(s.Key, 0)
		}
	}
}

type innArrival struct {
	target, subject, carrier uint32
	parcel, unitAlive        bool
}

// R2-ENGINE-2365: each registered entry checks the packs before the queue
// changes quest state. A later check can therefore consume another unit.
func (w *World) checkInnArrivalsAt(now uint32) {
	if !w.game.innDeliveries || len(w.rom2.InnQuests) == 0 {
		return
	}
	var events []innArrival
	for _, site := range w.innMap.Sites {
		for _, q := range w.rom2.InnQuests {
			if q.State != innActive || q.Target == 0 || q.Target != site.Key || q.Target == q.Giver {
				continue
			}
			event := innArrival{target: site.Key, subject: q.Subject, parcel: q.Kind == innParcel}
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
			}
			events = append(events, event)
		}
	}
	for _, event := range events {
		for i := range w.rom2.InnQuests {
			w.rom2.InnQuests[i].arrive(event, now)
		}
	}
}

func (q *InnQuest) arrive(event innArrival, now uint32) {
	if q.State != innActive || q.Target != event.target || q.Target == q.Giver || q.Subject != event.subject || (q.Kind == innParcel) != event.parcel {
		return
	}
	switch q.Kind {
	case innEscort:
		if !event.unitAlive {
			return
		}
	case innParcel:
		if event.carrier != q.Owner {
			q.State = innFailed
			return
		}
	case innMessage:
		if now >= q.Start+(q.Duration*1000>>4) {
			q.State = innFailed
			return
		}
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
			w.TradeCarried(hero.ID, []int{i}, nil, w.Purse(owner))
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
// intercept of it and counts toward a hunt of its class; the death of its
// group's last living member finishes a group kill or raid of that group; the
// death of its owner's last living unit finishes a rival quest on that owner.
// Each finishes only when the killer's player holds the quest; an intercept or
// raid credited to anyone else is withdrawn.
func (w *World) innKillDeath(e Entity) {
	if !w.game.innDeliveries || !w.visits || len(w.rom2.InnQuests) == 0 {
		return
	}
	var killer uint32
	if k := indexOfEntity(w.entities, e.KillCreditSource); e.HasKillCredit && k >= 0 {
		killer = w.entities[k].Owner
	}
	group := effectiveGroup(&e)
	lastOfGroup := (slices.Contains(w.innMap.GroupTargets, group) || slices.Contains(w.innMap.Raiders, group)) && len(w.innMembers(e.Owner, group)) == 0
	lastOfOwner := !slices.ContainsFunc(w.entities, func(o Entity) bool { return o.Owner == e.Owner && o.Alive() })
	unitEvent := e.RetainedU148() == 0
	keep := w.rom2.InnQuests[:0]
	for _, q := range w.rom2.InnQuests {
		hit := false
		if q.State == innActive {
			switch q.Kind {
			case innKill, innIntercept:
				hit = unitEvent && q.Subject == uint32(e.ID)
			case innHunt:
				hit = unitEvent && q.Subject == uint32(e.Class) && q.Owner == killer
			case innGroupKill, innRaid:
				hit = lastOfGroup && q.Subject == group && q.Party == e.Owner
			case innRival:
				hit = lastOfOwner && q.Subject == e.Owner
			}
		}
		switch {
		case !hit:
		case q.Owner == killer:
			q.Progress = min(q.Progress+1, q.Count)
			if q.Progress >= q.Count {
				q.State = innFinished
			}
		case q.Kind == innIntercept || q.Kind == innRaid:
			continue
		}
		keep = append(keep, q)
	}
	w.rom2.InnQuests = keep
}

func (w *World) innEscortDeath(e Entity) {
	if !w.game.innDeliveries || e.RetainedU148() != 0 {
		return
	}
	for i, q := range w.rom2.InnQuests {
		if q.State == innActive && q.Kind == innEscort && q.Subject == uint32(e.ID) {
			w.rom2.InnQuests[i].State = innFailed
		}
	}
}
