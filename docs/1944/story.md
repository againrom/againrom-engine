# One tavern NPC offers several missions in a chapter

## Result

A modder can teach one tavern character to offer more than one mission in a chapter. The mage traitor of the
town of chapter 30 gives mission 30, and a second row of the same character gives 36 or any of 32 to 39. The
character keeps one seat in the tavern and offers one row at a time. When the player takes the mission of the
current row, the character offers the talk of its next row. The map editor's graph and town pages add
"More missions" to a character and order its rows, and saving writes the towns file.

## Authority

- Owner: «В городе 30 маг предатель дает задание 30 (лекарство), при этом я не могу добавить второй диалог для маг
  предателя и выдать миссию 36».
- Owner: «Почему мы не можем научить ее давать еще и 32-39».
- Owner: the character moves to its next row once the current row's mission is taken, not won.
- REG-SCN-064: the scenario pairs one mission with one NPC record per chapter. DIV-6355 records the extension.

## Rules

1. When a mod's tavern rows give one NPC record two missions in a chapter, the tavern seats the record once.
2. When the record's first row mission is not won, taken or heard, the tavern offers that row's talk.
3. When that mission is taken, the tavern offers the next row's talk; with every row done the record leaves.
4. When the mod states no order, the rows of the scenario and every install campaign play as before.
5. When the editor's More field names a mission, the record gets its next row, and saving writes it with its order.
6. When a SAV is made in the town, loading it keeps which rows are done through the wins and taken quests.

## Code

| kind | its one builder | change |
|---|---|---|
| tavern row merge | `pkg/mod/towns.go` offerTables | the tavern key gains the optional `order` |
| tavern seating and offer | `pkg/game/town.go` offersHeard | one seat per record, the first open row |
| editor tavern row page | `pkg/game/mapeditorhandout.go` editHandoutPick | `order` and `more` fields |
| campaign graph box | `pkg/game/mapeditorhandout.go` rowPick | one box per row of a record |

## Proof

| test | rules |
|---|---|
| `TestTavernNPCOffersItsRowsOneAtATime` | 1, 2, 3 |
| `TestCampaignGraphAddsAnNPCsNextTavernRow` | 5 |
| `TestTownsReadTavernRows` | 4 |
| `TestReleaseTavernRosterOnAReloadedTownSave` | 6 |

Release tests at the release: `TestReleaseTavernRosterOnAReloadedTownSave`,
`TestReleaseInnRegistrationSAVAndNextAction`.

## Open debt

- A mission taken and then dropped from the quests without a win returns the record to that row; no SAV field holds
  the rows done, only the wins and taken quests it already records.
