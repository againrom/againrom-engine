package sim

// A way names the transition, not the actor's current health. Several
// transitions can run at different points in one actor pass.
type leaveWay uint32

const (
	fallNow leaveWay = 1 << iota
	fallLoaded
	targetLost
	offMapKept
	offMapLoaded
	corpseTorn
	corpseExpiry
	recordRemoved
	recordDecayed
	corpseRaised
	heroReturns
	outpostReturns
	playerLeaves
	loadTerminal
	loadPlacement
	loadUnbound
	seatReplaced
	absentWalk
	classGone
	lastLeaveWay
	anyRemoval = recordRemoved | recordDecayed | corpseRaised | heroReturns | outpostReturns | playerLeaves | loadTerminal | loadPlacement | loadUnbound | classGone
)

type absenceRule uint8

const (
	actorRequired absenceRule = iota + 1
	absentAllowed
	// The reader accepts absence. The writer refuses it for living casters
	// without nativeTargetOrders, except queued scrolls. closeStep settles it.
	settledInSameStep
	identityKept
	outsideForm
	boundRequired
	currentRequired
	attachedRequired
	heroRequired
)

type leavePhase uint8

const (
	leaveStart leavePhase = iota
	leaveActor
	beforeRemoval
	collectHoldings
	retireRoots
	detachActor
	survivingOrder
	compactActors
	archiveActor
	afterCompaction
	survivor
	finishRemoval
	afterReturn
	prepareCreation
	phaseCount
)

type leaveEffect func(*World, *unitLeave)

type leaveRule struct {
	fields string
	reader absenceRule
	ways   leaveWay
	phase  leavePhase
	effect leaveEffect
}

type unitLeave struct {
	way             leaveWay
	i               int
	order           *SavedActorOrder
	references      bool
	creation        *actorCreationProfile
	constructors    []CurrentTerminalActor
	id              EntityID
	player          uint32
	step            NativeStride
	fresh           bool
	teardown        decayTeardown
	requested, gone []EntityID
	humanoids       []bool
	held            map[EntityID]DeadBody
	refused         bool
	positions       []Position
	settings        []LiveSetting
	dolls           []MissionDoll
}

type leavePlan [phaseCount][]leaveEffect

var leavePlans = make(map[leaveWay]*leavePlan)

// Compile the table once. Passive references cost nothing in play.
func init() {
	for way := leaveWay(1); way < lastLeaveWay; way <<= 1 {
		plan := new(leavePlan)
		for _, r := range unitLeaveRules {
			if r.ways&way != 0 {
				plan[r.phase] = append(plan[r.phase], r.effect)
			}
		}
		leavePlans[way] = plan
	}
}

func (x *unitLeave) apply(w *World, phase leavePhase) {
	leavePlans[x.way].run(w, x, phase)
}

func (plan *leavePlan) run(w *World, x *unitLeave, phase leavePhase) {
	for _, effect := range plan[phase] {
		effect(w, x)
	}
}

func keeps(fields string, reader absenceRule) leaveRule {
	return leaveRule{fields: fields, reader: reader}
}

// Fields use World paths. Repeated paths have distinct points of release.
// Within each phase the effects run in declaration order.
var unitLeaveRules = []leaveRule{
	{"inn.InnQuests[].Subject", absentAllowed, playerLeaves | seatReplaced, leaveStart, leaveContracts},
	{"originalDead[].OriginalDeadActor.ID", identityKept, corpseRaised, leaveStart, consumeRaisedBody},
	{"reuse[].id", identityKept, corpseRaised, prepareCreation, chooseRaisedIdentity},
	{"currentTerminalActors[].ID", identityKept, loadTerminal, finishRemoval, replaceTerminalRows},
	{"bookCasts[].Target scrollCasts[].Target entities[].PendingOrder.Target", settledInSameStep, playerLeaves, leaveActor, aimAtLastCell},
	{"entities[].OffMap", actorRequired, playerLeaves, leaveActor, leavePlayerActor},
	{"actorTraversal[]", actorRequired, offMapKept | offMapLoaded, leaveActor, unlinkLeavingActor},
	{"cellRecords[].Ground.Entity cellRecords[].Air.Entity", absentAllowed, offMapKept, leaveActor, removePresence},
	{"savedMotion.Motions[].Entity", currentRequired, offMapKept, leaveActor, endPresenceMotion},

	{"entities[].Stride", actorRequired, fallNow, leaveActor, rememberFallStep},
	{"structureUses[].Entity entities[].Retreat routes entities[].Transit", actorRequired, fallNow | fallLoaded, leaveActor, stopFallMovement},
	{"entities[].PendingOrder.Target", settledInSameStep, fallNow | fallLoaded, leaveActor, endFallOrders},
	{"bookCasts[].Caster scrollCasts[].Caster", actorRequired, fallNow | fallLoaded, leaveActor, endFallCasting},
	{"entities[].ActorState entities[].EscortTarget", absentAllowed, fallNow | fallLoaded, leaveActor, endFallPatrol},
	{"entities[].Stride", actorRequired, fallNow, leaveActor, keepFallStep},
	{"bookCasts[].Target", settledInSameStep, targetLost, leaveActor, loseCastTarget},
	// loseCastTarget also tests these operands. The writer does not require them.
	keeps("bookCasts[].Flight.Target casts[].Target casts[].Source", absentAllowed),
	{"savedCellRecords[].FootGround.Entity savedCellRecords[].FootAir.Entity", absentAllowed, corpseTorn, leaveActor, releaseBodyCells},
	{"savedGroups.Groups[].Members[].Entity", boundRequired, corpseTorn, leaveActor, leaveBodyGroup},
	{"entities[].deadRank", identityKept, corpseTorn, leaveActor, rankBody},
	{"attached[].Target", absentAllowed, corpseExpiry, leaveActor, expireLeavingBody},

	{"bookCasts[].Target scrollCasts[].Target entities[].PendingOrder.Target", settledInSameStep, classGone, leaveActor, endCastsAtGone},
	{"entities[].HeldOrder.Target entities[].EscortTarget casts[].Target casts[].Source deliveries[].Target", absentAllowed, classGone, leaveActor, endOrdersAtGone},

	{"inn.InnGuests[].Entity", absentAllowed, playerLeaves | classGone, beforeRemoval, leaveInnGuests},
	{"shops[].Guests[]", absentAllowed, playerLeaves | classGone, beforeRemoval, leaveShopGuests},
	{"attached[].Target", absentAllowed, recordDecayed, beforeRemoval, expireLeavingBodies},
	{"positions{key}", actorRequired, heroReturns, beforeRemoval, rememberHero},
	{"carried equipment", actorRequired, anyRemoval, collectHoldings, holdLeavingItems},
	{"savedObjects.Items[].Owner.Entity savedObjects.Containers[].Owner.Entity savedObjects.ItemRoots[].Owner.Entity savedObjects.BookRoots[].Entity", boundRequired, anyRemoval, retireRoots, retireLeavingItems},
	{"savedCellRecords[].FootGround.Entity savedCellRecords[].FootAir.Entity", absentAllowed, anyRemoval, detachActor, releaseLeavingStep},
	{"actorTraversal[]", actorRequired, anyRemoval, detachActor, unlinkLeavingActor},
	{"savedWorldEffects.Projectiles[].Target", attachedRequired, anyRemoval, detachActor, detachLeavingShots},
	{"savedMotion.Motions[].Entity", currentRequired, anyRemoval, detachActor, endLeavingMotion},
	{"savedCellRecords[].Ground.Entity savedCellRecords[].Air.Entity", absentAllowed, anyRemoval, detachActor, detachLeavingSlots},
	{"savedGroups.Groups[].Members[].Entity", boundRequired, anyRemoval, detachActor, detachLeavingMember},
	{"savedCommands[].Entity savedCommands[].Refs[].Entity", absentAllowed, anyRemoval, detachActor, retireLeavingCommand},
	{"savedGroups.Orders[].Entity", actorRequired, anyRemoval, detachActor, retireLeavingOrders},
	{"savedGroups.Orders[].Strike.Attacker savedGroups.Orders[].FallenTarget", absentAllowed, anyRemoval, survivingOrder, forgetOrderTargets},
	{"savedGroups.Orders[].EscortTarget", boundRequired, anyRemoval, survivingOrder, forgetOrderEscorts},
	{"entities[].ID routes", actorRequired, anyRemoval, compactActors, compactLeavingActors},
	{"entityIDFloor originalDead[].OriginalDeadActor.ID currentTerminalActors[].ID", identityKept, anyRemoval, archiveActor, retireLeavingIdentity},
	{"removedNativeBases[].ID deadBodies[].ID", identityKept, anyRemoval, archiveActor, keepLeavingBody},
	{"positions{key}", actorRequired, anyRemoval, archiveActor, retireLeavingPositions},
	{"savedDiaries[].Owner.Actor", absentAllowed, anyRemoval, afterCompaction, retireLeavingDiaries},
	{"liveSettings[].Actor", heroRequired, anyRemoval, afterCompaction, retireLeavingSettings},
	{"missionDolls[].Unit", absentAllowed, anyRemoval, afterCompaction, retireLeavingDolls},
	{"movers[].Entity", actorRequired, anyRemoval, afterCompaction, retireLeavingMovers},
	{"structureUses[].Entity", actorRequired, anyRemoval, afterCompaction, retireLeavingUses},
	{"bookCasts[].Caster", actorRequired, anyRemoval, afterCompaction, retireLeavingBooks},
	{"scrollCasts[].Caster", actorRequired, anyRemoval, afterCompaction, retireLeavingScrolls},
	{"scrollCasts[].Caster", actorRequired, absentWalk, leaveStart, retireLeavingScrolls},
	{"handSets[].actor", actorRequired, anyRemoval &^ heroReturns, afterCompaction, retireLeavingHands},
	{"entities[].PendingAttackTarget entities[].AttackTarget", boundRequired, anyRemoval, survivor, forgetLeavingVictim},
	{"entities[].KillCreditSource", actorRequired, anyRemoval, survivor, forgetLeavingCredit},
	{"entities[].Pursuit.Victim", actorRequired, anyRemoval, survivor, forgetLeavingSearch},
	{"attached[].Target", absentAllowed, recordDecayed, finishRemoval, expireLeavingBodies},
	{"reuse[].id", identityKept, playerLeaves, finishRemoval, poolLeavingPlayers},
	{"diary.persons{key}", outsideForm, anyRemoval &^ (heroReturns | outpostReturns), finishRemoval, forgetLeavingPersons},
	{"reuse[].id", identityKept, heroReturns | outpostReturns, finishRemoval, unpoolReturningActor},
	{"deadBodies[].ID", identityKept, loadPlacement | loadUnbound | classGone, finishRemoval, discardPlacementBodies},
	{"positions{key}", actorRequired, heroReturns, afterReturn, restoreLeavingHero},

	keeps("entities[].HeldOrder.Target", absentAllowed),
	keeps("entities[].summonKey", identityKept),
	keeps("scrollCasts[].Target", settledInSameStep),
	keeps("deliveries[].aim.Target", outsideForm),
	keeps("deliveries[].Caster deliveries[].Target", absentAllowed),
	keeps("deliveries[].Current.Policy.Caster", absentAllowed),
	keeps("effects[].Caster", absentAllowed),
	keeps("attached[].Caster", absentAllowed),
	keeps("inn.InnKills[].Unit", identityKept),
	keeps("savedSpellGraph.Nodes[].Target savedSpellGraph.Nodes[].Caster", absentAllowed),
	keeps("struck[].Actor struck[].StruckVictim.Target", outsideForm),
	keeps("heldSpells{key}", outsideForm),
	keeps("mainHeroes[] leadHeroes[]", outsideForm),
	keeps("visitors[]", outsideForm),
	keeps("innMap.Escorts[] innMap.Targets[]", outsideForm),
	keeps("innMap.Intercepts[]", outsideForm),
	keeps("sackDocuments.Holder", outsideForm),
	keeps("script.checks[].Unit script.checks[].Unit2", identityKept),
	keeps("script.instants[].Unit script.instants[].Unit2", identityKept),
	keeps("script.leftOut[].Unit script.leftOut[].Unit2", identityKept),
	keeps("outposts[].Members[].ID outposts[].Members[].Body.ID", identityKept),
	keeps("outposts[].Members[].Body.HeldOrder.Target outposts[].Members[].Body.KillCreditSource", identityKept),
	keeps("outposts[].Members[].Body.AttackTarget outposts[].Members[].Body.PendingAttackTarget", identityKept),
	keeps("outposts[].Members[].Body.PendingOrder.Target outposts[].Members[].Body.Pursuit.Victim", identityKept),
	keeps("outposts[].Members[].Body.EscortTarget outposts[].Members[].Body.summonKey", identityKept),
	keeps("deadBodies[].Body.ID deadBodies[].Body.HeldOrder.Target", identityKept),
	keeps("deadBodies[].Body.KillCreditSource deadBodies[].Body.AttackTarget", identityKept),
	keeps("deadBodies[].Body.PendingAttackTarget deadBodies[].Body.PendingOrder.Target", identityKept),
	keeps("deadBodies[].Body.Pursuit.Victim deadBodies[].Body.EscortTarget", identityKept),
	keeps("deadBodies[].Body.summonKey", identityKept),
	keeps("spellCreatures[].Actor.ID spellCreatures[].Actor.HeldOrder.Target", outsideForm),
	keeps("spellCreatures[].Actor.KillCreditSource spellCreatures[].Actor.AttackTarget", outsideForm),
	keeps("spellCreatures[].Actor.PendingAttackTarget spellCreatures[].Actor.PendingOrder.Target", outsideForm),
	keeps("spellCreatures[].Actor.Pursuit.Victim spellCreatures[].Actor.EscortTarget", outsideForm),
	keeps("spellCreatures[].Actor.summonKey", outsideForm),
	keeps("damageObservation.events[].Target damageObservation.texts[].Target", outsideForm),
	keeps("scripted.facts.list[].attacker scripted.facts.list[].target scripted.facts.running.attacker scripted.facts.running.target", outsideForm),
	keeps("scripted.facts.used[].unit scripted.facts.gear[].id", outsideForm),
	keeps("scripted.orders[].unit scripted.orders[].target", outsideForm),
	keeps("scripted.leaving[]", outsideForm),
	keeps("castObservation.collect.priority castObservation.collect.detours{key}", outsideForm),
	keeps("castObservation.casts[].Caster castObservation.casts[].Target", outsideForm),
	keeps("castObservation.casts[].Victims[].ID castObservation.castStarts[].Caster", outsideForm),
	keeps("castObservation.areaWaits[] castObservation.scriptCasts[].Victims[].ID", outsideForm),
	keeps("castObservation.scriptCasts[].Target castObservation.damages[].Target", outsideForm),
	keeps("castObservation.texts[].Target castObservation.relocations[].Caster", outsideForm),
	keeps("castObservation.createdActors[].ID castObservation.fallen[]", outsideForm),
	keeps("castObservation.held[] castObservation.flightStarts[].Shooter", outsideForm),
	keeps("castObservation.projectileMarks[].Target castObservation.itemGrants[].Holder", outsideForm),
	keeps("castObservation.scriptEquipment[].Unit castObservation.visits[].Entity", outsideForm),
	keeps("castObservation.sackPickups[].SackPickup.Taker castObservation.sackPickups[].SackPickup.Holders[].Holder", outsideForm),
	keeps("castObservation.sackPickups[].SackPickup.Order.Entity castObservation.refused[].Entity", outsideForm),
	keeps("castObservation.fan[].ID", outsideForm),
	keeps("weaponTurn.orders[] weaponTurn.choices{key}", outsideForm),
	keeps("weaponTurn.choices{value}.enemy weaponTurn.choices{value}.deferred", outsideForm),
	keeps("turnSteps{key}", outsideForm),
	keeps("blowMarksRead{key}", outsideForm),
	keeps("engageDrew[]", outsideForm),
	keeps("burst.raised burst.kills[].caster", outsideForm),
	keeps("burst.kills[].victim", outsideForm),
	keeps("walk.unit walk.linked[]", outsideForm),
	keeps("walk.collectors[] walk.orderAt{key}", outsideForm),
	keeps("walk.mage", outsideForm),
	keeps("innMap.Levels", outsideForm),
	keeps("entities[].MapUnitID entities[].SourceBinding.RuntimeID entities[].SourceBinding.Identity entities[].BodyReferences", identityKept),
}
