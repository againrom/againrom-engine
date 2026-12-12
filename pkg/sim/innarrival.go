package sim

import "slices"

func (w *World) innTime() uint32 { return uint32(w.tick * 1000 / 16) }

func (w *World) periodicBuildings() {
	w.ageInnOffers()
	w.checkInnArrivalsAt(w.innTime())
	w.outpostPass()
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
			if q.State != innActive || q.Target == 0 || q.Target != site.Key {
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
	if q.State != innActive || q.Target != event.target || q.Subject != event.subject || (q.Kind == innParcel) != event.parcel {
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

// innKillDeath counts a death toward the open kill and hunt quests of the
// player whose unit took the kill: a kill quest finishes on its named unit, a
// hunt on its count of units of its class (R2-ENGINE-3786, kinds 1 and 2).
func (w *World) innKillDeath(e Entity) {
	if !w.game.innDeliveries || !w.visits || !e.HasKillCredit || len(w.rom2.InnQuests) == 0 {
		return
	}
	k := indexOfEntity(w.entities, e.KillCreditSource)
	if k < 0 {
		return
	}
	killer := w.entities[k].Owner
	for i := range w.rom2.InnQuests {
		q := &w.rom2.InnQuests[i]
		if q.State != innActive || q.Owner != killer {
			continue
		}
		switch {
		case q.Kind == innKill && q.Subject == uint32(e.ID):
			q.Progress = q.Count
		case q.Kind == innHunt && q.Subject == uint32(e.Class):
			q.Progress = min(q.Progress+1, q.Count)
		default:
			continue
		}
		if q.Progress >= q.Count {
			q.State = innFinished
		}
	}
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
