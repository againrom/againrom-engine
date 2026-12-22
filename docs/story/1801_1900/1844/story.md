# A mod's mission offer waits on one of its global variables

## Result

A mod's tavern, shop, school or inn row can now name one of the mod's global variables, a comparison and a value.
The town offers the row only while the comparison holds, read each time the list is built.
When a won mission changes the global, the row leaves the list or comes back; a failing row cannot be taken.
A row without a condition is offered as before, and an older mod loads unchanged.
The map editor's hand-out form picks the global by name, the comparison by word and the value.

## Authority

- Owner: BACKLOG, the thirteen editor and mod items, item 5, both games.
- `DIV-5765`: an offer row's global condition; the originals have no globals.
- `DIV-5108`, `DIV-5421`: a mod's globals, their store, carry and save.

## Rules

1. When a row's global compares true with its value, the row is offered; when it fails, it is not and cannot be taken.
2. The value read is the campaign store's, else the declared initial, at the moment the list is built.
3. When a row names no global, it is offered exactly as before, in both games.
4. When the towns file is read and written, the condition round-trips; a bad condition is refused with file and line.
5. When a row names a global its mod does not declare, the launch refuses it naming the mod, file, line and row.
6. A SAV gains no field: the save of a town with a conditioned row equals the one without.
7. The hand-out form offers the mod's globals by name and the comparisons by word, each edit one undo step.
8. The Globals page counts a conditioned row as a user of its global.

## Code

| kind | its one builder | change |
|---|---|---|
| offer row | `pkg/town/inn.go` OfferRow | `Global` condition, compared by `Equal` |
| offer list | `pkg/game/innoffers.go` innState.admits | a row's global through `globals`; nil admits, as `won` |
| global condition test | `pkg/sim/script.go` ScriptCompare | the trigger comparison, exported and reused |
| campaign global value | `pkg/game/modglobals.go` modGlobalStore.valueOf | shared by `seatModGlobals` and `globalReader` |
| mod reader and writer | `pkg/mod/towns.go` offerTables | `global` key in all four tables |
| offer row check | `pkg/game/taverncatalog.go` offerRules.check | an undeclared global is refused |
| editor offer form | `pkg/game/mapeditorhandout.go` offerConditions, editHandout | global, comparison and value fields |
| global users | `pkg/game/mapeditormodglobals.go` globalUsers | offer rows named |

## Proof

| test | rules |
|---|---|
| `TestFirstGameOfferRowShowsWhileItsGlobalHolds` | 1, 2, 3, 5 |
| `TestSecondGameInnRowShowsWhileItsGlobalHolds` | 1, 3, 6 |
| `TestOfferRowGlobalReadsAndWritesBack`, `TestOfferRowGlobalRefusals` | 3, 4 |
| `TestOfferFormWritesTheGlobalConditionByName` | 7, 8 |

Release tests at the release: none; the plays run on fixture mods.

## Open debt

- A later mod cannot clear an earlier mod's condition on the same row; it can switch the row off.
- The Towns page shows the condition on inn rows only; tavern rows are edited on the Campaign graph.
