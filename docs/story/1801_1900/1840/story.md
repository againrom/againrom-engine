# A second-game mission save stores its shops as shops, and every save keeps each item's last byte

## Result

A mission save of the second game now stores each shop building as a shop with the original's own limit word.
Saving a loaded game again keeps the last stored byte of every item, in towns and in missions, and in missions
also the other stored item word. The remaining save questions were compared with the claims and need no change
or have no answer yet. First-game saves are unchanged.

## Authority

- Owner: «вот вопросы, сперва проверить, затем доисследовать, затем внедрить».
- Shop: `R2-ENGINE-512`, `R2-ENGINE-2455`, `R2-ENGINE-2456`.
- Item: `R2-ENGINE-210`, `R2-ENGINE-2458`, `R2-SESSION-314`.
- Equal or unanswered: `R2-SESSION-503`, `R2-ENGINE-2457`, `R2-ENGINE-2459`, `R2-ENGINE-2460`,
  `R2-ENGINE-2462`, `SAV-1409`, `SAV-1427`.
- Divergences: `DIV-5713`, `DIV-4305`, `DIV-4391`, `DIV-4337`, `DIV-794` narrowed or annotated;
  `DIV-5727`..`DIV-5734` unused and returned.

## Rules

1. A mission SAVE writes a map-built structure of a Shop kind as a Shop whose own word is 10000000.
2. A file's Shop keeps its word and a file's Outpost its class; a map-built Outpost stays a Building.
3. A Building record of a Shop kind from an earlier save LOADs, and the next SAVE writes a Shop.
4. Each piece keeps the byte at +0x47 a LOAD read, through moves and a town SAVE; a new piece holds 0.
5. A mission keeps that byte and the +0xe word of every worn, carried and ground piece.
6. A World with no loaded item bytes keeps the byte form it had; a malformed row refuses.

## Code

| kind | its one builder | change |
|---|---|---|
| map structure class | `pkg/sim/buildingvisit.go` `BuiltClass` | one resolver for Inn and Shop |
| record form | `pkg/formats/sav/profile.go` `secondForm` | profile row `shop` |
| mission keeps | `pkg/game/savform.go` `secondFormKeeps` | `Shops` |
| item bytes | `pkg/sim/item.go` `LoadedWord` | holds +0x47 beside +0xe |
| item record read | `pkg/formats/sav/party.go` `readLoaded` | party, actor holdings, Sacks |
| item record write | `pkg/game/secondkeptrecords.go` `secondItemWords` | writes `F47` |
| World form | `pkg/sim/rom2missionsavebinary.go` section | item rows, `loadeditembinary.go` |

## Proof

| test | rules |
|---|---|
| `TestSecondMissionWritesAMapShopAsAShop` | 1 |
| `TestSecondMissionWritesEveryShopKindAsAShop` | 1 |
| `TestSecondMissionRecordsKeepEverySavedRow` | 2, 3, 5 |
| `TestSecondTownPiecesKeepTheirLastByte` | 4 |
| `TestLoadedItemBytesTravelInTheWorldForm` | 5, 6 |

Moved tests: `TestReadersDoNotMutateTheWorld` and `TestWorldExportedMethodSetIsPinned` name `BuiltClass`.

Release tests: `TestReleaseSecondMission*`, `TestReleaseSecondNewGame*`, `TestReleaseSecondSavePages*`.

## Open debt

- `DIV-5713`: the fields of a map-built Outpost. `DIV-4305`: the +0x47 a new piece's factory leaves.
- A research question: the order and kind bytes of town store sections against the originals.
- Owner-accepted, no debt: DIV-5713.
