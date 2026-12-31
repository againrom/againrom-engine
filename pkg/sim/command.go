package sim

// The typed way to build a Command.
//
// The kind decides which fields hold each operand. Orders on a carried
// item use X or the low word in Spell with the high word in PackHigh.
// Older recordings omit PackHigh and read as zero.
//
// EVERY CONSTRUCTOR HERE IS PURE FIELD ASSIGNMENT. None validates, clamps,
// defaults or reorders, and none may start: what a kind refuses is its arm's,
// decided inside the advance where an absent entity, an out-of-range slot and an
// unknown spell are already answers rather than errors. A constructor that
// changed a byte would move that decision to the caller's side of the queue and
// make a recorded stream mean something different from the one that produced it.
//
// The conversions are the arms' own, undone exactly where they are read. An
// entity id crossing in X is the same 32 bits under another name, so it is
// written as the arm reads it back and not widened, narrowed or checked on the
// way through.

// SpellID is a spell row id as a command carries one.
//
// It is int32 and not the uint16 a spell row is, because the field a spell
// rides in depends on the kind: KindCastAt carries it in Spell, which is
// uint16, while KindCast carries it in Y and KindAutocast in X, which are both
// int32. The autocast arm decides what an id too wide for a row MEANS - it
// clears the slot - so narrowing here would answer that question in the wrong
// place, and the narrowing that does happen happens exactly where the field is
// uint16 already.
type SpellID int32

// ItemSlot is an element of an entity's own container: the index a carried
// item is at. Books, potions and scrolls are named by one, and so is the item
// an equip order wears.
type ItemSlot int32

// EquipSlot is a worn place. The original places use 1..12.
type EquipSlot int32

// PlayerParameter is the sub-code of a player-parameter command: which setting
// the command addresses, not what it sets it to.
type PlayerParameter int32

// MoveTo orders the entity to walk to a cell.
func MoveTo(entity EntityID, at CellPoint) Command {
	return Command{Kind: KindMoveTo, Entity: entity, X: at.X, Y: at.Y}
}

func PickUp(entity EntityID, at CellPoint) Command {
	return Command{Kind: KindPickUp, Entity: entity, X: at.X, Y: at.Y}
}

// CollectPickUp is the collect key's pickup order: PickUp whose pending
// pickup searches again after its take.
func CollectPickUp(entity EntityID, at CellPoint) Command {
	return Command{Kind: KindPickUp, Entity: entity, X: at.X, Y: at.Y, Spell: pickupCollects}
}

// MapPickUp is the map click's pickup order: PickUp carrying the pack index
// the order stores as the taker's pack insert index, in Player.
func MapPickUp(entity EntityID, at CellPoint, packIndex uint32) Command {
	return Command{Kind: KindPickUp, Entity: entity, X: at.X, Y: at.Y, Spell: pickupStoresIndex, Player: packIndex}
}

// Kill is the debug kill: it leaves the historic shallow dead value behind.
func Kill(entity EntityID) Command {
	return Command{Kind: KindKill, Entity: entity}
}

// TerminalKill places the target at the first non-targetable health value,
// where Kill leaves a restorable body.
func TerminalKill(entity EntityID) Command {
	return Command{Kind: KindTerminalKill, Entity: entity}
}

// Damage subtracts an amount from the entity's health. The amount is a plain
// number and not an id: it is the one thing X carries that names nothing.
func Damage(entity EntityID, amount int32) Command {
	return Command{Kind: KindDamage, Entity: entity, X: amount}
}

// Finish is Damage that passes by an entity healed back to life before the
// command is applied.
func Finish(entity EntityID, amount int32) Command {
	return Command{Kind: KindDamage, Entity: entity, X: amount, Y: 1}
}

// Attack sets the attacker's victim. The victim rides in X as the same 32 bits
// under another name, which is what the arm converts back.
func Attack(attacker, victim EntityID) Command {
	return Command{Kind: KindAttack, Entity: attacker, X: int32(uint32(victim))}
}

// AttackStructure is Attack over a building handle. It takes a StructureID and
// not an EntityID, so the two handles cannot be exchanged by accident - the one
// confusion a literal could not report, since both are 32 bits in X.
func AttackStructure(attacker EntityID, structure StructureID) Command {
	return Command{Kind: KindAttackStructure, Entity: attacker, X: int32(uint32(structure))}
}

// Cast orders a unit-target spell: the victim in X, the spell in Y.
func Cast(caster, victim EntityID, spell SpellID) Command {
	return Command{Kind: KindCast, Entity: caster, X: int32(uint32(victim)), Y: int32(spell)}
}

// CastAt orders a point-target spell: the cell in X and Y, the spell in Spell.
func CastAt(caster EntityID, spell SpellID, at CellPoint) Command {
	return Command{Kind: KindCastAt, Entity: caster, X: at.X, Y: at.Y, Spell: uint16(spell)}
}

// Autocast makes spell the entity's only automatic one. Zero clears them all,
// and so does any id the arm finds too wide for a row.
func Autocast(entity EntityID, spell SpellID) Command {
	return Command{Kind: KindAutocast, Entity: entity, X: int32(spell)}
}

// What KindAutocast does with its spell, in Y. Zero, the only one.
const (
	autocastJoin  = 1
	autocastLeave = 2
)

// AutocastJoin adds a support spell after the entity's automatic ones. An attack
// stands alone: one that joins replaces them, and one that stood there goes.
func AutocastJoin(entity EntityID, spell SpellID) Command {
	return Command{Kind: KindAutocast, Entity: entity, X: int32(spell), Y: autocastJoin}
}

// AutocastLeave takes spell alone out of the entity's automatic ones.
func AutocastLeave(entity EntityID, spell SpellID) Command {
	return Command{Kind: KindAutocast, Entity: entity, X: int32(spell), Y: autocastLeave}
}

// Equip wears the container item at item in equipment slot slot.
func Equip(actor EntityID, item ItemSlot, slot EquipSlot) Command {
	return Command{Kind: KindEquip, Entity: actor, X: int32(item), Y: int32(slot)}
}

// EquipDisplacing is Equip with a second equipment slot emptied into the
// container in the same atomic command. Slot zero names no second slot, which
// is what Equip passes.
func EquipDisplacing(actor EntityID, item ItemSlot, slot, displaced EquipSlot) Command {
	return Command{Kind: KindEquip, Entity: actor, X: int32(item), Y: int32(slot), Spell: uint16(displaced)}
}

// ForItem is c, a command on a carried item, given for item: it acts on that
// item wherever the pack has it by then, and on nothing once it is gone.
func (c Command) ForItem(item ItemInstance) Command {
	c.Item = itemMark(item)
	return c
}

// Unequip moves what an equipment slot holds back into the container.
func Unequip(actor EntityID, slot EquipSlot) Command {
	return Command{Kind: KindUnequip, Entity: actor, X: int32(slot)}
}

// UnequipAt is Unequip into the pack place packIndex, the first cell the
// strip shows, in place of the pack's insert index.
func UnequipAt(actor EntityID, slot EquipSlot, packIndex uint32) Command {
	return Command{Kind: KindUnequip, Entity: actor, X: int32(slot), Y: int32(packIndex), Spell: 1}
}

func (c Command) withPackPlace(place ItemSlot) Command {
	c.Spell, c.PackHigh = uint16(place), uint16(uint32(place)>>16)
	return c
}

// DropCarried drops one unit of a container element on the ground.
func DropCarried(actor EntityID, item ItemSlot, at CellPoint) Command {
	return Command{Kind: KindDropCarried, Entity: actor, X: at.X, Y: at.Y}.withPackPlace(item)
}

// DropCarriedStack moves the whole selected element to the ground.
func DropCarriedStack(actor EntityID, item ItemSlot, at CellPoint) Command {
	return Command{Kind: KindDropCarried, Entity: actor, X: at.X, Y: at.Y, Group: 1}.withPackPlace(item)
}

// RearrangeCarried joins the first equal stack, or inserts a whole stack at target.
func RearrangeCarried(actor EntityID, source, target ItemSlot, whole bool) Command {
	return Command{Kind: KindRearrangeCarried, Entity: actor, X: int32(source), Y: int32(target), Group: uint32(boolFlag(whole))}
}

// DropWorn is DropCarried over an equipment slot instead of a container
// element. The equipment slot fits in Spell alone.
func DropWorn(actor EntityID, slot EquipSlot, at CellPoint) Command {
	return Command{Kind: KindDropWorn, Entity: actor, X: at.X, Y: at.Y, Spell: uint16(slot)}
}

// ReadBook consumes a carried book and teaches its spell to a living mage.
func ReadBook(actor EntityID, book ItemSlot) Command {
	return Command{Kind: KindReadBook, Entity: actor, X: int32(book)}
}

// UsePotion applies one carried potion to its owner.
func UsePotion(actor EntityID, potion ItemSlot) Command {
	return Command{Kind: KindUsePotion, Entity: actor, X: int32(potion)}
}

// UseScroll reads a carried scroll at a unit: the target in X, the carried
// index in Spell and PackHigh.
func UseScroll(actor EntityID, scroll ItemSlot, target EntityID) Command {
	return Command{Kind: KindUseScroll, Entity: actor, X: int32(uint32(target))}.withPackPlace(scroll)
}

// UseScrollAt reads a carried scroll at a cell.
func UseScrollAt(actor EntityID, scroll ItemSlot, at CellPoint) Command {
	return Command{Kind: KindUseScrollAt, Entity: actor, X: at.X, Y: at.Y}.withPackPlace(scroll)
}

// UseStructure sends the actor to use a building.
func UseStructure(actor EntityID, structure StructureID) Command {
	return Command{Kind: KindUseStructure, Entity: actor, X: int32(uint32(structure))}
}

// The group orders. Every one of them names ONE member and carries the tag
// that correlates it with the rest inside a single advance: a group order is a
// set of commands sharing a tag, so a caller builds one per member and gives
// them all the same tag. The tag is the queue's, not the world's - nothing
// stores it.

// GroupMoveTo walks the tagged group to a cell as a formation.
func GroupMoveTo(entity EntityID, at CellPoint, tag uint32) Command {
	return Command{Kind: KindGroupMoveTo, Entity: entity, X: at.X, Y: at.Y, Group: tag}
}

// GroupSwarmTo is GroupMoveTo under the Swarm order byte.
func GroupSwarmTo(entity EntityID, at CellPoint, tag uint32) Command {
	return Command{Kind: KindGroupSwarmTo, Entity: entity, X: at.X, Y: at.Y, Group: tag}
}

// GroupPatrolTo sets the tagged group patrolling between where each member
// stands and a cell.
func GroupPatrolTo(entity EntityID, at CellPoint, tag uint32) Command {
	return Command{Kind: KindGroupPatrolTo, Entity: entity, X: at.X, Y: at.Y, Group: tag}
}

// GroupStance puts the tagged group under a standing order. The order is
// OrderGuard or OrderStandGround; the arm reaches no other value, and this is
// the one group kind whose X is not a cell.
func GroupStance(entity EntityID, order int32, tag uint32) Command {
	return Command{Kind: KindGroupStance, Entity: entity, X: order, Group: tag}
}

// GroupDefend puts the tagged group on a protected actor, whose id rides in X
// where the other group kinds carry a cell.
func GroupDefend(entity EntityID, protect EntityID, tag uint32) Command {
	return Command{Kind: KindGroupDefend, Entity: entity, X: int32(uint32(protect)), Group: tag}
}

// GroupRetreat installs explicit Retreat on one member of the addressed
// player's selection. Player is a roster slot and not an entity id, which is
// why it is the only group order that reads that field.
func GroupRetreat(entity EntityID, player uint32, tag uint32) Command {
	return Command{Kind: KindGroupRetreat, Entity: entity, Player: player, Group: tag}
}

// SetPlayerParameter addresses a ROSTER SLOT rather than an entity: it is
// applied before entity lookup, so the player it names need not own an actor.
// The selector and the value are both int32-wide and adjacent, which is exactly
// the pair a literal could swap without a word from the compiler.
func SetPlayerParameter(player uint32, parameter PlayerParameter, value int32) Command {
	return Command{Kind: KindPlayerParameter, Player: player, X: int32(parameter), Y: value}
}

// DropGold asks the addressed player to put amount gold on the ground at a
// cell. The constructor assigns fields only; the application arm decides what
// is admitted.
func DropGold(player uint32, amount uint32, at CellPoint) Command {
	return Command{Kind: KindPlayerDropGold, Player: player, X: at.X, Y: at.Y, Group: amount}
}

// SetVariable asks the world to write value into script variable register,
// the write a script's set-variable instant makes. The constructor assigns
// fields only; a register the program does not have is ignored by the arm.
func SetVariable(register, value int32) Command {
	return Command{Kind: KindSetVariable, X: register, Y: value}
}

func LeaveBuilding(visitor EntityID) Command {
	return Command{Kind: KindLeaveBuilding, Entity: visitor}
}

// LeaveSession takes player out of a network session's map.
func LeaveSession(player, wait uint32) Command {
	return Command{Kind: KindLeaveSession, Player: player, Group: wait}
}

// SessionReady is player's word that he is ready for the runes of teamplay.
func SessionReady(player uint32) Command {
	return Command{Kind: KindSessionReady, Player: player}
}

func ReturnHero(hero EntityID, at CellPoint) Command {
	return Command{Kind: KindReturnHero, Entity: hero, X: at.X, Y: at.Y}
}

// DocumentRead tells the world of the documents screen's close: entry 0 is
// the close of register's screen, any other an entry the player saw. The
// constructor assigns fields only.
func DocumentRead(register, entry int32) Command {
	return Command{Kind: KindDocumentRead, X: register, Y: entry}
}

// RunInstant asks the world to run compiled instant k of its script, the
// action a trigger runs when it fires. The constructor assigns fields only;
// an instant the program does not have is ignored by the arm.
func RunInstant(k int32) Command {
	return Command{Kind: KindRunInstant, X: k}
}

// AnswerDialogue is player's reply in the interactive dialogue d, which the
// commands of the reply (OfAnswer) follow.
func AnswerDialogue(player uint32, d RaisedDialogue) Command {
	return Command{Kind: KindAnswerDialogue, Player: player, X: d.Event, Group: d.Raised}
}

func ShowDialoguePage(player uint32, d RaisedDialogue, page uint16) Command {
	c := AnswerDialogue(player, d)
	c.Spell = page
	return c
}

// ReplyCondition is condition p of player's reply on page of the dialogue event.
// It stands before the reply's next following commands.
func ReplyCondition(player uint32, p ScriptPair, event int32, page, following int) Command {
	return Command{Kind: KindReplyCondition, Player: player, X: p.Left, Y: p.Right,
		Group: uint32(event), Spell: uint16((page-1)<<8) | uint16(p.Cmp), Item: uint32(following)}
}

// ReplyAsked is the dialogue event and page a ReplyCondition names.
func (c Command) ReplyAsked() (event int32, page int) { return int32(c.Group), int(c.Spell>>8) + 1 }

// PassDialogue says that player cannot show the interactive dialogue d.
func PassDialogue(player uint32, d RaisedDialogue) Command {
	c := AnswerDialogue(player, d)
	c.Y = 1
	return c
}

// OfAnswer is c, a RunInstant or a SetVariable, as a command of player's reply
// in d: it counts only where his answer does. Spell carries the low half of the
// event.
func OfAnswer(c Command, player uint32, d RaisedDialogue) Command {
	c.Player, c.Group, c.Spell = player, d.Raised, uint16(d.Event)
	return c
}

// SetRelation asks the world to write the bits mask names in the relation of
// Player from toward Player to, taking them from bits. The constructor
// assigns fields only; a Player the relation does not hold is ignored by the
// arm.
func SetRelation(from, to uint32, mask, bits byte) Command {
	return Command{Kind: KindSetRelation, Player: from, X: int32(to), Y: int32(bits), Group: uint32(mask)}
}

// PickUpUnderfoot is the pickup key: entity takes the sack on its own cell.
// The constructor assigns fields only; the arm decides what is taken.
func PickUpUnderfoot(entity EntityID) Command {
	return Command{Kind: KindPickUpUnderfoot, Entity: entity}
}

// TradeCarried is one Shop deal on hero's pack and purse; ticket names its
// lists for the world's DealSource.
func TradeCarried(hero EntityID, ticket uint32) Command {
	return Command{Kind: KindTradeCarried, Entity: hero, Group: ticket}
}

// WearCarried is one Shop deal's body changes on hero; ticket names its lists
// for the world's DealSource.
func WearCarried(hero EntityID, ticket uint32) Command {
	return Command{Kind: KindWearCarried, Entity: hero, Group: ticket}
}

// PassInnTime is ms milliseconds of real time on the deliveries' limits, passed
// before tick since.
func PassInnTime(ms int32, since uint64) Command {
	return Command{Kind: KindPassInnTime, X: ms, Y: int32(uint32(since))}
}

// OpenInn is the Inn's entry for visit at the given privilege.
func OpenInn(v BuildingVisit, privilege byte) Command {
	return Command{Kind: KindOpenInn, Entity: v.Entity, X: int32(uint32(v.Structure)), Y: int32(v.Town), Spell: uint16(v.Class), Group: uint32(privilege)}
}

// ChooseInn is the visitor's request at the Inn visit names.
func ChooseInn(v BuildingVisit, request uint32) Command {
	return Command{Kind: KindChooseInn, Entity: v.Entity, X: int32(uint32(v.Structure)), Y: int32(v.Town), Spell: uint16(v.Class), Group: request}
}

func SetModSetting(player uint32, field, value int32) Command {
	return Command{Kind: KindModSetting, Player: player, X: field, Y: value}
}

func SetHeroSetting(player uint32, hero EntityID, field, value int32) Command {
	return Command{Kind: KindHeroSetting, Player: player, Entity: hero, X: field, Y: value}
}

// PressPage runs a function of a mod's page for player; hero is the one the
// page stands for or PressNoHero, and text a rules.PressOrder.
func PressPage(player uint32, hero EntityID, text string) Command {
	return Command{Kind: KindModPress, Player: player, Entity: hero, Text: text}
}

// HandSetOrder manages hero's hand set 1 or 2; hand, 0 the weapon and 1 the
// shield, is read by the two cycling actions.
func HandSetOrder(player uint32, hero EntityID, action HandSetAction, set, hand int) Command {
	return Command{Kind: KindHandSet, Player: player, Entity: hero, X: int32(action), Y: int32(set), Spell: uint16(hand)}
}
