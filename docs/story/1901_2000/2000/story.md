# A unit's pack scroll is remembered while another unit's pack is shown

## Result

On the map, each unit keeps the place its own pack strip was last scrolled to, also while the strip shows another
unit. A pickup order for a unit whose pack is not shown now carries that unit's own place, 0 until its pack was
scrolled. A sack picked up by that unit goes into its pack there, as in the original, instead of at the front. Saves
and the second game do not change.

## Authority

- Owner: «нарежь на истории» (divergence plan); card s-dc-338; row DIV-338.
- `ITEM-246` (High / Medium inference): the pickup order's slot is the low word of the selected unit's own pack
  scroll base, 0 until that pack is scrolled.
- `ITEM-PICK-016`, `ITEM-CMD-007` (High): the order writes that slot into the pack's `+0x1c` before the walk.
- `ITEM-248` (High): each unit merges into an equal stack, else goes before the element at that slot.
- SAV: the pending pickup's slot is the pack's insert index, already written by the one SAV producer (story 1926).
  The SAV record has no further field to fill, and no save is refused.

## Rules

1. Each unit has its own pack scroll; showing another unit's pack does not reset it.
2. Showing a unit's pack again shows the scroll it was left at.
3. A map pickup order carries the pack scroll of the ordered unit, shown or not; 0 for a unit never scrolled.
4. Pack insert, SAV and the second game are unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| pack scroll | `pkg/ui/inventory.go` SetInventorySubject, PackScrollBase | one parked scroll per unit |
| pickup order | `pkg/game/world.go` orderPickup, `pkg/sim/sackpickup.go` OrderMapPickup | unchanged |
| pack insert | `pkg/sim/actorload.go` addCarried, storeInsertIndex | unchanged |
| SAV pending pickup | `pkg/game/savcurrentitems.go` Inventory1C | unchanged |

## Proof

| test | rules |
|---|---|
| `TestPackScrollBaseSurvivesASubjectSwitch` | 1, 2, 3 |
| `TestAMapPickupStoresThePackIndexBeforeTheWalk` (existing) | 3, 4 |

Release tests at the release: none.

## Open debt

- `DIV-338`: an actor without a present pack load still appends; the pack scroll is client state and is not saved.
