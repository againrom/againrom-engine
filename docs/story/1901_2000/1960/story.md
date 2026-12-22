# The second game's saves and units follow the owner's answers

## Result

A second-game unit whose route fails may re-pick a target the preference table would have
vetoed, as the original does; the first game keeps its veto. A character that is in a
running second-game session cannot enter the same map twice, and a crash never blocks it.
A save whose first marker word differs, or whose selection is one scalar, now loads. Its
mission hero shows the stored character name, and an empty tower list still rebuilds.

## Authority

- Owner: «as in the original» (Q69, the re-pick after a failed route).
- Owner: «a lock only for the session, cleared when the server starts» (character lock).
- Owner: «keep the rebuild» (Q74, building casters).
- Claims: `R2-ENGINE-4423`, `R2-SESSION-776`, `R2-ENGINE-2565` amended by `R2-ENGINE-4201`,
  `R2-SESSION-774`, `R2-ENGINE-4202`, `R2-ENGINE-3087`, `R2-SESSION-660`, `R2-SESSION-661`,
  `R2-ENGINE-2564`.
- DIV-6422, DIV-6385, DIV-4718, DIV-6382, DIV-6383, DIV-4304.

## Rules

1. When a second-game route fails, its re-pick may pick a vetoed candidate; the first game still vetoes it.
2. While a second-game character is in a running session, the same character file cannot enter again.
3. A second-game save with another first trailer marker word still reads both marker words and its trailer.
4. A second-game selection given as one scalar or a dword array reads as words: low byte, low words.
5. A saved selection entry that names no actor or structure is dropped; other entries keep their form.
6. A second-game mission's loaded hero shows the store's character name when the store states one.
7. A second-game save with an empty tower list still builds its towers from the map's tower records.

## Code

| kind | its one builder | change |
|---|---|---|
| failed-route re-pick | `pkg/sim/reacquire.go` `reacquisitionVictim` | `emptyRouteRules` rows carry `vetoes`; the second game's row skips the preference veto |
| character session entry | `pkg/game/mapsession.go` `newMapSession` | the second game's character row holds a memory lock, released by `mapSession.advance` at any answer that leaves the map |
| document marker pair | `pkg/formats/sav/archive_document.go` `parseArchiveDocumentFor` | `Profile.markerPair` reads and writes both marker dwords in one reader |
| selection leaf | `pkg/formats/sav/stateleaf.go` `StateWordWords` | int array gives each dword's low word, int scalar one low-byte word |
| mission application | `pkg/game/originalfilesource.go` `originalSelectionState` | second game reads the word-array forms; other kinds stay refused |
| selection resave | `pkg/game/savapplication.go` `heldSelection` | saved entries that match no object are dropped in the second game |
| hero name on native LOAD | `pkg/game/originalrestore.go` `originalCharacterName` | REG Character/Name overwrites the mission hero's name when present |
| caster list rebuild | `pkg/game/originalfilesource.go` `originalFileSources` | none: kept, now recorded as the owner-accepted difference |

## Proof

| test | rules |
|---|---|
| `TestReacquisitionSecondGameSkipsPreferenceVeto` | 1 |
| `TestMapSessionRefusals` | 2 |
| `TestArchiveDocument1115NoWorldAndAbsentMarkerArm` | 3 |
| `TestStateWordWordsReadsScalarAndArray` | 4 |
| `TestSecondMissionFileStateReads` | 4, 5 |
| `TestSecondMissionFileWithTheWholeStoreLoads` | 6 |
| `TestSecondMissionFileLoadCarriesTheWorldHero` | 6 |
| `TestApplicationSelectionDropsAnIdNothingCarries` | 5 |
| `TestBuildingCasterEmptyFileListRebuildsFromTheMap` | 7 |

Release tests at the release: `TestReleaseSecondOriginalTownLoadRoundTrip`,
`TestReleaseSecondOriginalMissionFileKeepsTheCompanion`.

## Open debt

- DIV-4304: a store without Character/Name keeps the document's name; routing by head mission; order.
- DIV-6422: four unread re-pick callees and the support-list and buff-chain sites stay Unknown.
- DIV-6385: the original's lock file that survives a crash and its log text stay different.

