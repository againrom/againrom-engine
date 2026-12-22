# The second game's map editor makes shop stock and checks owners, stock and the border band

## Result

In the second game's map editor a modder selects a Shop, presses K and gets its stock entry. The entry opens in
its window with the four categories, takes edits, saves with the map and reads back after a reload. The map
check now names a unit or structure whose owner is not on the map, a unit or structure in the border band and a
stock entry that no Shop uses, each as a warning that says what the game does with it. A new unit is refused in
the band.

## Authority

- Owner: «Делай паритет», the second game's editor follows the first game's.
- `R2-ENGINE-2110`: a Shop's stock is the first type-11b entry whose first word is the Shop's id.
- `R2-ENGINE-1325`, `R2-ENGINE-1288`: a unit of an unresolved owner is skipped with a log line; a structure stays.
- `R2-ENGINE-2092` to `R2-ENGINE-2096`, `R2-ASSET-259`: the band, the clamp and the original reader's refusal.
- `DIV-5522`, `DIV-5523`: the band refusal at add, and the band structure as a warning.

## Rules

1. K on a selected second-game Shop makes one stock entry named by the Shop's id; a second entry is refused.
2. K on a unit of a second-game map is refused; a first-game unit still makes its stock.
3. The stock entry lists its Shop id as read-only and four categories of five numbers, and saves and reads back.
4. Deleting a Shop deletes its stock entry; an entry bound to no Shop stays in the file and is reported.
5. The map check reports an unresolved unit owner as a warning naming the unit, not an error.
6. The map check reports an unresolved structure owner as a warning that the game keeps the structure.
7. The map check tests a unit in the band at the cell the game moves it to and warns naming both cells.
8. The map check warns of a structure the reader refuses (x + width >= W - 8; EN claim); eight rules stay off.
9. A unit is refused on a band cell of a second-game map by Add, Move, Clone and the selection's move.
10. Deleting a structure cuts the type-11b entry only of the Shop it is bound to, by the id K writes.
11. K on a second-game map asks for a Shop and reports a Shop stock in the row's words, in both languages.

## Code

| kind | its one builder | change |
|---|---|---|
| editor row of a format | `editRows` in `mapeditrow.go` | stock owner, outcomes, stock links, seam as data |
| stock record and window | `mapedit.AddStock` and the record window | a Shop row beside the unit row |
| map rule table | `mapRules`, `ruleTable` | five rules admitted; outcome per row |
| add placement check | `cellAdmissions` rows | a unit row for the second game |

## Proof

| test | rules |
|---|---|
| `TestSecondShopGetsAStockEntryThatSavesAndReadsBack` | 1, 3, 4 |
| `TestSecondStockOfAMissingStructureChangesNothing` | 1 |
| `TestSecondShopStockIsMadeEditedAndReadBackAfterSave` | 1, 2, 3, 4 |
| `TestSecondMapCheckAdmitsFiveRulesWithTheGamesOutcome` | 4, 5, 6, 7, 8 |
| `TestSecondUnitAddIsRefusedInTheBand` | 9 |
| `TestSecondUnitIsRefusedInTheBandOnEveryRoute` | 9 |
| `TestSecondStructureBorderWarnsAtTheFarEdgeAsTheReaderRefuses` | 8 |
| `TestSecondStructureDeleteKeepsAStockEntryNoShopUses` | 4, 10 |
| `TestSecondShopDeleteCutsItsStockWhenTheIdentityIsHigh` | 10 |
| `TestSecondHostGivesTheShopWordsForK`, `TestStockKeyAsksForTheOwnerTheHostNames` | 11 |

Release tests at the release: none.

## Open debt

- A structure delete still cuts type-11a and 11c entries by id for every kind: R2-ASSET-258 gives the class
  predicates only as `L2.07284`, `L2.07286`, `L2.07287`, with no map to structure kinds (Medium).
- The add_stock command still takes a unit index; a Shop is reached by K only.
- The mission load withdraws a unit in the band where the game moves it; the report states the game's outcome.
