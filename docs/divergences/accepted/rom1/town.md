# Divergences: town

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7966 | town shop / castable scroll | - | `SHOP-524` (High for the commands, Medium for the display) arms a cast and leaves the scroll with the server. Entering a room or changing hero cancels the aim and can show one fewer scroll until the next unit refresh or LOAD. Going straight to the next mission can carry the aim onto its map | The scroll stays visible in the pack. Using it in the shop arms no cast | DEVIATION | Avoid a false loss in the pack and an unintended cast on the next map | Review whether the shop should carry aim into a mission | OPEN |
| DIV-7967 | mission end / item held on entry to town | - | `TOWN-1015` (High for the routines, Medium in play) usually returns the item to the pack on selection clear or entry to the first room. With a command armed, the player can deliberately release a held potion or wearable item on the figure in the first room to drink or equip it. The order can act on another holder's item at that place. Clearing a multiple selection can crash the game | A cancelled drag leaves the item with its holder in its pack or worn slot. No drag reaches the first room | DEVIATION | Avoid an order that takes another holder's item and the crash on selection clear | Review deliberate use on the first room figure with the correct holder | OPEN |
