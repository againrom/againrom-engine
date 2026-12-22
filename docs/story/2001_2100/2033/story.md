# A map pickup keeps its pack place for a unit without a load record

## Result

In the first game, a unit that has no pack load record now puts a sack it picks up from the map at the pack
place its order named, like every other unit, instead of at the end of its pack. The place travels with the
pending pickup, so a save made during the walk continues the same way. A save from an older build loads as
before and its pending pickup appends. The second game does not change.

## Authority

- Owner: «Эпик фиделити и различия делаем друг за другом»; plan w-plan-div-close, row DIV-338.
- `ITEM-PICK-016`, `ITEM-CMD-007` (High): the map pickup order writes its destination slot as the pack insert
  index before the walk.
- DIV-3336 is not built here: story 1969 already admits and pays a turning cast on facing; the row's one missing
  fact, a client mana test before a one-shot cast order, is not read by `AI-446`, `MAGIC-340`, `MOVE-107` or
  `MAGIC-TELEPORT-370`.
- DIV-2896 is not built here: the engine already marks from instants and from checks other than a group count
  (`AI-452`); whether the binder marks through an unbuilt record is not read.

## Rules

1. A first-game map pickup by a unit without a load record records the order's slot on its pending pickup.
2. While that pickup is pending, an item that merges into no equal stack goes before the element at that slot.
3. The SAV writes the slot with the pending pickup; a save cut during the walk continues identically.
4. A pending pickup from an older SAV carries no slot and appends.
5. A unit with a load record, and the second game, are unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| map pickup index write | `pkg/sim/sackpickup.go` pickupIndexWrites, `pkg/sim/actorload.go` storeInsertIndex | absent load records the slot; called after the order attaches |
| pack insert place | `pkg/sim/actorload.go` carryInsertIndex | one helper for addCarried and addCarriedUnmerged; pending slot as data |
| pending order | `pkg/sim/pendingorder.go` PendingOrder, pendingOrderFault | Slot, Slotted; a slot only on a pickup |
| pending order SAV form | `pkg/sim/pendingorderbinary.go` appendPendingOrders, unmarshalPendingOrders | state bit 0x20, slot in the row's word |

## Proof

| test | rules |
|---|---|
| `TestAMapPickupCarriesItsSlotWithoutALoad` | 1, 2, 3, 4 |
| `TestAMapPickupStoresThePackIndexBeforeTheWalk` (existing) | 5 |
| `TestSackPickupRowsStateThePickedUpLine` (existing, lines now in pack order) | 2 |
| `TestSackPickupRecord` (existing, record rewritten: the pending pickup's slot and digests) | 1, 3 |
| `TestTheCanonicalWorldsFieldSetsArePinned` (existing) | 3 |

Release tests at the release: none.

## Open debt

- `DIV-338`: the slot of a unit without a load record lasts only while its pickup is pending; the pack scroll is
  client state and is not saved.
