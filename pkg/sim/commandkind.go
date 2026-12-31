package sim

// CommandTarget names what Command.X addresses as an endpoint binding.
type CommandTarget uint8

const (
	CommandTargetNone CommandTarget = iota
	CommandTargetActor
	CommandTargetStructure
)

// CommandPlayer names when Command.Player carries a roster slot.
type CommandPlayer uint8

const (
	CommandPlayerNone CommandPlayer = iota
	CommandPlayerAlways
	CommandPlayerWhenSet
)

// CommandItemSlot names which field carries a pack index for item lookup.
type CommandItemSlot uint8

const (
	CommandItemNone CommandItemSlot = iota
	CommandItemX
	CommandItemSpell
)

type commandStore uint8

const (
	commandStoreNone commandStore = iota
	commandStoreAlways
	commandStoreUnlessCollect
)

// CommandClass holds the static classes of one command kind.
type CommandClass struct {
	Known        bool
	Pending      bool
	PlayerScoped bool
	Player       CommandPlayer
	// ActorOptional: an Entity of PressNoHero names no actor.
	ActorOptional     bool
	Target            CommandTarget
	Group             bool
	executeGroup      func(*World, []int, cell)
	ListedTarget      bool
	Page              bool
	store             commandStore
	CarriedItem       CommandItemSlot
	ChangesInventory  bool
	ChangesWorn       bool
	PickupPredecessor bool
}

// CommandClassOf returns the classes of kind; an unlisted kind returns zero.
func CommandClassOf(kind uint8) CommandClass { return commandKinds[kind] }

// ListsUnits reports a kind whose commands list one player order's units.
func (cl CommandClass) ListsUnits() bool { return cl.Group || cl.ListedTarget }

// TargetBinding reports whether c.X carries a bound target and whether it is a structure.
func (cl CommandClass) TargetBinding() (present, structure bool) {
	return cl.Target != CommandTargetNone, cl.Target == CommandTargetStructure
}

// NamesPlayer reports whether c.Player is a roster slot rather than another field.
func (cl CommandClass) NamesPlayer(c Command) bool {
	return cl.Player == CommandPlayerAlways || cl.Player == CommandPlayerWhenSet && c.Player != 0
}

// NamesActor reports whether c.Entity is an actor.
func (cl CommandClass) NamesActor(c Command) bool {
	return !cl.PlayerScoped && !(cl.ActorOptional && c.Entity == PressNoHero)
}

func (cl CommandClass) storesOrder(c Command) bool {
	return cl.store == commandStoreAlways || cl.store == commandStoreUnlessCollect && c.Spell != pickupCollectsOn
}

var commandKinds = [256]CommandClass{
	KindMoveTo: {
		Known: true, Pending: true, PickupPredecessor: true,
	},
	KindKill: {
		Known: true, Pending: true,
	},
	KindDamage: {
		Known: true, Pending: true,
	},
	KindGroupMoveTo: {
		Known: true, Pending: true, Group: true, PickupPredecessor: true,
		executeGroup: func(w *World, members []int, at cell) {
			w.commandMarch(members, orderMove, at)
		},
	},
	KindAttack: {
		Known: true, Pending: true, Target: CommandTargetActor, ListedTarget: true,
		store: commandStoreAlways, PickupPredecessor: true,
	},
	KindEquip: {
		Known: true, Pending: true, CarriedItem: CommandItemX,
		ChangesInventory: true, ChangesWorn: true,
	},
	KindCast: {
		Known: true, Pending: true, Target: CommandTargetActor, ListedTarget: true,
		store: commandStoreAlways, PickupPredecessor: true,
	},
	KindGroupStance: {
		Known: true, Pending: true, Group: true, PickupPredecessor: true,
		executeGroup: func(w *World, members []int, at cell) {
			if w.stanceAdmitted(at.x) {
				w.cancelGroupCasts(members)
				w.commandStance(members, at.x)
			}
		},
	},
	KindGroupPatrolTo: {
		Known: true, Pending: true, Group: true, PickupPredecessor: true,
		executeGroup: func(w *World, members []int, at cell) {
			w.cancelGroupCasts(members)
			w.commandPatrol(members, at)
		},
	},
	KindGroupSwarmTo: {
		Known: true, Pending: true, Group: true, PickupPredecessor: true,
		executeGroup: func(w *World, members []int, at cell) {
			w.commandMarch(members, orderSwarm2, at)
		},
	},
	KindUnequip: {
		Known: true, Pending: true, ChangesInventory: true, ChangesWorn: true,
	},
	KindAutocast: {
		Known: true, Pending: true,
	},
	KindCastAt: {
		Known: true, Pending: true, store: commandStoreAlways, PickupPredecessor: true,
	},
	KindDropCarried: {
		Known: true, Pending: true, CarriedItem: CommandItemSpell, ChangesInventory: true,
	},
	KindDropWorn: {
		Known: true, Pending: true, ChangesInventory: true, ChangesWorn: true,
	},
	KindReadBook: {
		Known: true, Pending: true, CarriedItem: CommandItemX, ChangesInventory: true,
	},
	KindTerminalKill: {
		Known: true, Pending: true,
	},
	KindAttackStructure: {
		Known: true, Pending: true, Target: CommandTargetStructure, ListedTarget: true,
		store: commandStoreAlways, PickupPredecessor: true,
	},
	KindGroupDefend: {
		Known: true, Pending: true, Target: CommandTargetActor, Group: true, PickupPredecessor: true,
		executeGroup: func(w *World, members []int, at cell) {
			w.commandDefend(members, EntityID(uint32(at.x)))
		},
	},
	KindGroupRetreat: {
		Known: true, Pending: true, Player: CommandPlayerAlways, Group: true, PickupPredecessor: true,
		executeGroup: func(w *World, members []int, at cell) {
			w.commandRetreat(members)
		},
	},
	KindUsePotion: {
		Known: true, Pending: true, CarriedItem: CommandItemX, ChangesInventory: true,
	},
	KindUseScroll: {
		Known: true, Pending: true, Target: CommandTargetActor, ListedTarget: true,
		store: commandStoreAlways, CarriedItem: CommandItemSpell,
		ChangesInventory: true, PickupPredecessor: true,
	},
	KindUseScrollAt: {
		Known: true, Pending: true, store: commandStoreAlways, CarriedItem: CommandItemSpell,
		ChangesInventory: true, PickupPredecessor: true,
	},
	KindUseStructure: {
		Known: true, Pending: true, Target: CommandTargetStructure, store: commandStoreAlways,
	},
	KindPickUp: {
		Known: true, Pending: true, store: commandStoreUnlessCollect,
		ChangesInventory: true, PickupPredecessor: true,
	},
	KindRearrangeCarried: {
		Known: true, Pending: true, CarriedItem: CommandItemX, ChangesInventory: true,
	},
	KindPickUpUnderfoot: {
		Known: true, Pending: true, Page: true,
	},
	KindPlayerDropGold: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerAlways,
	},
	KindHandSet:     {Known: true, Pending: true, Player: CommandPlayerAlways, ChangesInventory: true, ChangesWorn: true},
	KindModSetting:  {Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerAlways},
	KindHeroSetting: {Known: true, Pending: true, Player: CommandPlayerAlways},
	KindModPress:    {Known: true, Pending: true, Player: CommandPlayerAlways, ActorOptional: true},
	KindPlayerParameter: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerAlways,
	},
	KindSetVariable: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerWhenSet,
	},
	KindRunInstant: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerWhenSet,
	},
	KindReturnHero: {
		Known: true,
	},
	KindLeaveBuilding: {
		Known: true,
	},
	KindSetRelation: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerAlways,
	},
	KindDocumentRead: {
		Known: true, Pending: true, PlayerScoped: true,
	},
	KindTradeCarried: {
		Known: true, Page: true,
	},
	KindWearCarried: {
		Known: true, Page: true, ChangesWorn: true,
	},
	KindOpenInn: {
		Known: true, Page: true,
	},
	KindChooseInn: {
		Known: true, Page: true,
	},
	KindLeaveSession: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerAlways,
	},
	KindPassInnTime: {
		Known: true, Pending: true, PlayerScoped: true,
	},
	KindSessionReady: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerAlways,
	},
	KindAnswerDialogue: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerAlways,
	},
	KindReplyCondition: {
		Known: true, Pending: true, PlayerScoped: true, Player: CommandPlayerAlways,
	},
}
