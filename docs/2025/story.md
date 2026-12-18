# A mod edits every mission's character adjustments on one page

## Result

The mod window's Character adjustments page lists every character adjustment of the mod's missions in one place:
each block shows its mission and character, the four statistics, the five skills, the gear
and the documents, and sets them.
A saved change lands in the mod's missions file, and the game's mod reader loads it. Adding, removing and
moving a block stays on the Missions page.

## Authority

- Owner: «Character adjustments at a mission start» (pipeline/OWNER-RULINGS.md); stories 1884 and 1885.
- Owner: «нужен механизм, который на старте миссии может ЛЮБОМУ npc ... поменять эти 3 блока».

## Rules

1. The page shows one block for every adjustment of every mission of the mod, by its mission key and place.
2. Each block shows and edits its character (hero too), four statistics, five skills, gear and documents.
3. An edit sets the chosen value in the mission file; a saved page write loads in the game's mod reader.
4. The page writes a read adjustment file back unchanged.
5. The page has its tab, help and empty words in English and Russian; it adds, removes and moves no block.

## Code

| kind | its one builder | change |
|---|---|---|
| page of rows | `pkg/game/mapeditormodadjustments.go` `adjustmentsRows` | one row in `mapinspectionworkspace.go` `workspaceScopeRows`; no second page builder |
| page read and edit | `pkg/game/mapeditormodrowtable.go` `rowTableFields`, `editRowTable` | the Missions page's adjust table builder and editor; `mapeditormodadjustments.go` `adjustmentsFields`, `editAdjustmentField` only pick each mission's adjust list by its key and call them; no second field list or edit |
| page scope and words | `pkg/ui/mapeditorworkspace.go` `ModAdjustmentsScope`, `modPageWords`, `modScopePages` | one scope, tab, help and empty word |
| page tools | `pkg/ui/mapeditorcommandpages.go` `modRowPages` | no read or write tool; `set_mod_field` scope `adjustments` sets `adjust.KEY.N.FIELD` |
| page tab word | `pkg/game/mapeditormodoverview.go` `modPageTab` | one row |
| words | `pkg/words/text/en/strings.toml`, `pkg/words/text/ru/strings.toml` | five page and field words |

## Proof

| test | rules |
|---|---|
| `TestAdjustmentsPageRoundTripsAMissionsFileUnchanged` | 1, 2, 4 |
| `TestAdjustmentsPageWritesTheChosenStrengthAndSword` | 2, 3 |
| `TestModPagesSayWhatTheyAreForBehindTheTitleMark`, `TestModRowPagesAreOneTable` | 1, 5 |

Release tests at the release: none.

## Open debt

- Adding, removing and moving an adjustment block stays on the Missions page.
