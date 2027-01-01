package sim

// applyCommands is phase 1 of a tick: every command in cmds, in slice order,
// is applied to its entity. Step and StepHeld both run it, so one dispatch
// decides what a kind does. It returns the actors an explicit attack or cast
// claimed.
func (w *World) applyCommands(cmds []Command, obs *castObs) map[EntityID]bool {
	var commanded map[EntityID]bool
	claim := func(id EntityID) {
		if commanded == nil {
			commanded = make(map[EntityID]bool)
		}
		commanded[id] = true
	}
	// runs marks the commands a listed-unit order has already taken.
	var runs *orderRuns
	places := w.repeatedPlaces(cmds)
	// rearmed are the worn places a command of this advance has filled. The
	// thing a later command saw there is off. A saved object says so by its
	// number; a thing without one can look like the new one.
	var rearmed map[wornPlace]bool
	rearm := func(id EntityID, slot int) {
		if rearmed == nil {
			rearmed = map[wornPlace]bool{}
		}
		rearmed[wornPlace{id, slot}] = true
	}
	namesWorn := func(i int, c Command, slot int) bool {
		id := w.entities[i].ID
		return c.matchesWorn(w.equipment[i], slot, w.positions[id]...) &&
			(c.Item == 0 || !rearmed[wornPlace{id, slot}] || w.wornItem(i, slot).ObjectID != 0)
	}
	defer func() { w.attackIssued = false }()
	var pressed map[uint32]int
	// dropped is where the commands of a refused reply end.
	dropped := 0
	for k, c := range cmds {
		if k < dropped {
			continue
		}
		w.keepRoom()
		w.attackIssued = c.Kind == KindAttack && !w.game.orders.attackCutsLoadedTurn
		if runs == nil {
			runs = newOrderRuns(len(cmds))
		}
		if runs.consumed[k] || !commandKinds[c.Kind].Known || w.orderAtLeaving(c) {
			continue
		}
		if c.Kind == KindHandSet {
			i := indexOfEntity(w.entities, c.Entity)
			var held [handCount]ItemInstance
			if i >= 0 {
				copy(held[:], w.equipment[i][:])
			}
			w.applyHandSet(c)
			if a := HandSetAction(c.X); i >= 0 && (a == HandSetTake || a == HandSetSwap) {
				changed := false
				for hand := range held {
					now := &w.equipment[i][hand]
					if now.kit != held[hand].kit {
						rearm(c.Entity, hand+1)
					}
					changed = changed || now.kit != held[hand].kit || now.Code != held[hand].Code
				}
				if changed {
					w.holdHands(c.Entity)
				}
			}
			continue
		}
		if c.Kind == KindModSetting || c.Kind == KindHeroSetting {
			if w.MaySetLive(c) {
				w.setLive(c.Entity, c.X, c.Y)
			}
			continue
		}
		if c.Kind == KindModPress {
			answer := w.applyPress(c, pressed[c.Player])
			if pressed == nil {
				pressed = map[uint32]int{}
			}
			pressed[c.Player]++
			if obs != nil {
				obs.presses = append(obs.presses, answer)
			}
			continue
		}
		// Opcode 0x46 addresses a PLAYER, not an entity. Its dispatch therefore
		// stands before both the group arm and the entity lookup, beside those
		// two alternative command scopes rather than behind either one.
		if c.Kind == KindPlayerParameter {
			w.applyPlayerParameter(c.Player, PlayerParameter(c.X), c.Y)
			continue
		}
		if c.Kind == KindPlayerDropGold {
			w.applyPlayerDropGold(c.Player, c.Group, CellPoint{X: c.X, Y: c.Y})
			continue
		}
		if c.Kind == KindLeaveSession {
			w.markLeave(c.Player, c.Group)
			continue
		}
		if c.Kind == KindSessionReady {
			w.markReady(c.Player)
			continue
		}
		if c.Kind == KindAnswerDialogue {
			w.answerDialogue(c)
			continue
		}
		if c.Kind == KindReplyCondition {
			if !w.ConditionHolds(ScriptPair{Left: c.X, Right: c.Y, Cmp: int32(c.Spell & 0xff), Used: true}) {
				dropped = k + 1 + int(c.Item)
				if obs != nil {
					obs.refused = append(obs.refused, c)
				}
			}
			continue
		}
		if c.Kind == KindSetVariable {
			if w.answerCounts(c) {
				w.setRegisterAt(c.X, c.Y)
			}
			continue
		}
		if c.Kind == KindRunInstant {
			if w.answerCounts(c) {
				w.runScriptInstant(c.X, c.Player, obs)
			}
			continue
		}
		if c.Kind == KindSetRelation {
			if w.TakesDiplomacy() {
				w.relations.setBits(c.Player, uint32(c.X), byte(c.Group), byte(c.Y))
			}
			continue
		}
		if c.Kind == KindPassInnTime {
			w.passInnTime(c.X, uint64(uint32(c.Y)))
			continue
		}
		if c.Kind == KindDocumentRead {
			w.applyDocumentRead(c.X, c.Y)
			continue
		}
		switch c.Kind {
		case KindTradeCarried, KindWearCarried, KindOpenInn, KindChooseInn:
			w.applyPageCommand(c, obs)
			continue
		}
		// The listed-unit arms stand BEFORE the entity lookup, because such an
		// order is not one entity's: the units its commands list are resolved
		// together, at the position of the first, so a later order still
		// overwrites an earlier one exactly as two single orders do.
		if isGroupKind(c.Kind) {
			w.groupOrder(cmds, k, runs)
			continue
		}
		if w.resolveTargetOrder(cmds, k, runs, places[c.Entity]) {
			continue
		}
		i := indexOfEntity(w.entities, c.Entity)
		if i < 0 {
			continue
		}
		if c.Item != 0 && !c.findItemIn(w.carried[i], places[c.Entity]) {
			continue
		}
		e := &w.entities[i]
		switch c.Kind {
		case KindPickUpUnderfoot:
			w.applyUnderfoot(c, obs)
		case KindUseStructure:
			if w.beginStructureUse(i, StructureID(uint32(c.X))) {
				w.dropCastApproach(i)
				w.leaveSupport(i)
				w.storeOrder(i, c)
				claim(e.ID)
			}
		case KindMoveTo, KindPickUp:
			collect := c.Kind == KindPickUp && (c.Spell == pickupCollects || c.Spell == pickupCollectsOn || c.Spell == pickupWaits)
			if c.Kind == KindPickUp {
				if collect {
					if _, inside := w.cellIndex(c.X, c.Y); !inside {
						continue
					}
					if _, ok := w.collectTaker(c.Entity); !ok {
						continue
					}
				} else if !w.sackAt(c.X, c.Y) {
					// The order still puts its unit in a Group of its own; the
					// unit's action goes on (ITEM-250, R2-ENGINE-7566).
					if e.Alive() && !e.OffMap {
						w.regroupWithoutTarget([]int{i})
					}
					if !w.game.orders.silentNoSack {
						obs.recordSackPickup(SackPickupSettled{SackPickup{Taker: c.Entity, Order: c}, SackPickupAbsent})
					}
					continue
				}
			}
			// A unit that is not alive takes no order, and the order is dropped
			// HERE rather than skipped at the walk: a target set and then not
			// walked is residue on a unit that may hold none, so the world would
			// end the tick in a state its own byte form refuses. Ignored is the
			// same outcome an order for an absent entity gets, and for the same
			// reason — the sender does not know what the world still holds.
			//
			// AND IT IS NOT REFUSED FOR BUSYNESS OF ANY KIND. An approaching,
			// charging, relaxing or casting unit takes this order like any
			// other: the fight ends here and the destination is written here.
			// A unit whose book cast is winding up does not advance its body until
			// that cast releases (the mover stands down for it, below), so the
			// order is attached now and walked afterwards rather than dropped.
			// Stone holds it the same way (AI-513, R2-ENGINE-2310).
			if !e.Alive() {
				continue
			}
			w.cancelScroll(i)
			w.dropCastApproach(i)
			// A stored route must end at the order target (decodeRoutes), and
			// the walk below skips an actor in a cast or a transit: the stale
			// route is dropped here, only when the target changes.
			w.attachMoveOrder(i, c.X, c.Y, c.Kind == KindPickUp)
			if c.Kind == KindPickUp && c.Spell == pickupStoresIndex {
				w.storeInsertIndex(i, c.Player)
			}
			if collect && c.Spell == pickupWaits {
				w.clearOrder(i)
				w.awaitCollectPass(i, w.entities[i].PendingOrder)
			} else if collect {
				w.entities[i].PendingOrder.Collect = true
			}
			w.leaveSupport(i)
			w.storeOrder(i, c)
			// A MOVEMENT ORDER IN FORCE KEEPS THE AUTOMATIC CAST AWAY: the
			// sweep acts only at the moment a player's cast would act at once
			// (autoCastMoment), so no unit casts on the move (owner).
		case KindKill:
			// Nothing is done to a unit that is already dead — not the health,
			// which would deepen it, and not the order, which it does not hold.
			if e.Dead() {
				continue
			}
			before := *e
			e.setCurrentHealth(killHP)
			w.reportHealthLoss(before, i)
			w.clearFelled(i)
		case KindTerminalKill:
			if !e.OrdinaryTargetable() {
				continue
			}
			before := *e
			e.setCurrentHealth(decayBonesHP)
			w.reportHealthLoss(before, i)
			w.clearFelled(i)
		case KindDamage:
			// A non-positive amount is refused rather than applied, so subtracting
			// it cannot heal; a non-positive maximum is a unit with no health
			// system, which damage does not reach at all. Neither is an error: an
			// amount of zero is a resolved outcome and so is a blow on a unit
			// nothing can wound.
			if !e.OrdinaryTargetable() || c.X <= 0 || e.MaxHP <= 0 || c.Y != 0 && e.Alive() {
				continue
			}
			before := *e
			e.setCurrentHealth(e.HP - c.X)
			w.reportHealthLoss(before, i)
			w.clearFelled(i)
		case KindAttack, KindAttackStructure:
			// The same refusals a move order gets, and two more. A unit that is
			// not alive takes no order; an order for an entity the world does not
			// hold was already dropped at the lookup above; and a victim the
			// world does not hold is ignored for the reason the other two are —
			// the sender of an order does not know what the world still
			// contains. A self-target is the veto arm's below, in both games
			// (R2-ENGINE-2882).
			victim := EntityID(uint32(c.X))
			kind := AttackTargetUnit
			if c.Kind == KindAttackStructure {
				kind = AttackTargetStructure
			}
			selfTarget := kind == AttackTargetUnit && victim == c.Entity
			ti := indexOfEntity(w.entities, victim)
			if !e.Alive() || kind == AttackTargetUnit && (ti < 0 || terminalRegistryActor(&w.entities[ti])) {
				continue
			}
			if kind == AttackTargetStructure && indexOfStructure(w.structures, StructureID(victim)) < 0 {
				continue
			}
			// A GROUP'S ATTACK ORDER DOES NOT TAKE A STAFFLESS HEALER (DIV-1736).
			// The mage has nothing to strike with, and holding a victim would end
			// the idle healing the party counts on.
			if kind == AttackTargetUnit && w.stafflessHealer(i) && attackedTogether(cmds, k) {
				continue
			}
			// Stone, a cast and a scroll being read refuse no member: it holds
			// the order and acts on it once it can (AI-1111, R2-ENGINE-2881,
			// R2-ENGINE-3044).
			w.dropWaitingCast(i)
			busy := w.stoneCursed(i) || w.castHolds(i, waitCastAction)
			if !w.orderStateAt(i).scrollBegun() {
				w.cancelScroll(i)
			}
			w.dropCastApproach(i)
			// A reissue keeps the swing. The attack ends a walk but keeps
			// an admitted crossing and the group rate.
			// AI-CMD-054's ordinary target-cost veto faces the named actor
			// and acquires in place. It does not install a named engagement.
			// A self-target takes the same arm (AI-1111); facing itself, it
			// keeps its heading, as does a caster whose facing its cast has
			// admitted.
			if kind == AttackTargetUnit {
				if selfTarget || w.attackVeto(i, ti, true) {
					w.cancelStructureUse(e.ID)
					w.resetAttackMember(i)
					// Replace the previous primary action before acquiring.
					// clearOrder preserves an already admitted crossing.
					w.clearOrder(i)
					e.clearAttack()
					w.regroupAttackVeto(i)
					w.acquireInPlace(i)
					w.syncSavedActorCommand(i)
					w.syncSavedPost(i)
					if !busy {
						w.turnToActor(i, ti)
					}
					claim(e.ID)
					continue
				}
			}
			repeats := w.repeatsAttack(i, victim, kind)
			if w.attachAttack(i, victim, kind, true) {
				w.cancelStructureUse(w.entities[i].ID)
				w.regroupAttackAttach(i)
				// THE ORDER CARRIES THE ENGAGE STATE (1141). `AI-CMD-054`
				// reads the player's order `0x19` writing `actor+0x50 = 3`
				// at `L00014` for every member it sends at the target.
				// It is written here for the same reason the script's own
				// sub-command 10 writes it: the release above leaves a unit
				// at guard under a cleared group order, which is the one
				// population the per-actor guard arm decides — and that arm
				// would break this order off on the next tick, five cells
				// from the unit's post.
				w.resetAttackMember(i)
				w.publishEngagementOrder(i)
				if !repeats {
					w.storeOrder(i, c)
				}
				claim(e.ID)
			}
		case KindEquip:
			slot, displace := int(c.Y), int(c.Spell)
			if rule := w.equipmentDisplacement; rule != nil && c.Item != 0 && (slot == 2 || slot == 1 && displace == 0) {
				displace = rule(slot, w.carried[i][c.X].ItemInstance, w.equipment[i])
			}
			if w.equip(i, int(c.X), slot, displace) {
				rearm(c.Entity, slot)
				if !w.equipment[i][0].Empty() {
					w.spendStartingWeapon(c.Entity)
				}
				if slot == 1 || slot == 2 {
					w.holdHands(c.Entity)
				}
			}
			w.reclassAfterEquipment(i, false)
		case KindUnequip:
			if !namesWorn(i, c, int(c.X)) {
				continue
			}
			// The move itself is equip.go's own unequip, on equip's own
			// precedent (D-3): the refusal of an out-of-range or
			// already-empty slot is that function's, not a guard written
			// out again here.
			hand := (c.X == 1 || c.X == 2) && !bareHand(w.equipment[i][c.X-1])
			if c.Spell != 0 {
				w.addingAt(i, uint32(c.Y), func() { w.unequip(i, int(c.X)) })
			} else {
				w.unequip(i, int(c.X))
			}
			if hand && bareHand(w.equipment[i][c.X-1]) {
				w.holdHands(c.Entity)
			}
			w.reclassAfterEquipment(i, false)
		case KindAutocast:
			// The whole arm, on castSpell's own precedent below: a value
			// is stored and nothing is resolved. Setting it does NOT
			// reset the wait, so a spell put on repeat casts on the next
			// tick the caster can afford it rather than after a period
			// nobody asked for.
			w.entities[i].AutoSpells = w.AutoSpellsAfter(w.entities[i], c)
		case KindCast, KindCastAt:
			if w.orderManualCast(i, c) {
				w.leaveSupport(i)
				claim(c.Entity)
			}
		case KindDropCarried:
			// The move itself is drop.go's own function, on KindEquip's own
			// precedent (D-3): the element bounds refusal is that
			// function's, not a guard written out again here.
			w.dropFromContainer(i, c.ItemPlace(), c.X, c.Y, c.Group != 0)
		case KindRearrangeCarried:
			w.rearrangeCarried(i, int(c.X), int(c.Y), c.Group != 0)
		case KindDropWorn:
			if !namesWorn(i, c, int(c.Spell)) {
				continue
			}
			// drop.go's own function again, restated over an equipment
			// slot instead of a container element.
			w.dropFromEquipment(i, int(c.Spell), c.X, c.Y)
			w.reclassAfterEquipment(i, false)
		case KindReadBook:
			w.readBook(i, int(c.X))
		case KindUsePotion:
			w.usePotion(i, int(c.X))
		case KindUseScroll, KindUseScrollAt:
			if w.beginScroll(i, c.ItemPlace(), EntityID(uint32(c.X)), c.X, c.Y, c.Kind == KindUseScrollAt) {
				w.dropCastApproach(i)
				w.leaveSupport(i)
				w.storeOrder(i, c)
				claim(e.ID)
			}
		case KindReturnHero:
			w.returnHero(i, CellPoint{X: c.X, Y: c.Y})
		case KindLeaveBuilding:
			w.leaveBuilding(i)
		}
		if c.Item != 0 {
			places[c.Entity].after(cmds[k], w.carried[i])
		}
		// A kind this build does not define reaches no arm and is ignored,
		// exactly as an absent entity is. A default that errored would make the
		// stream's meaning depend on which build read it.
	}
	return commanded
}
