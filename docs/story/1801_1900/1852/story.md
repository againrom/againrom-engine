# The town save keeps unlocked and hired mercenaries as the original does

## Result

In the first game, each won mission adds its mercenary unlocks to the end of the campaign's list, in the order
the mission states them, even when a type is already on the list. A town save writes that list in its order and
a load reads it back unchanged. The tavern still offers a type once, however often the list names it.

Hired mercenaries stay real party members in their own groups, one group per hired type in hire order. A town
save written by the original, or by another install, loads with each mercenary's saved identity number and type
word, and the next save writes them unchanged.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG items 6 and 7 of the k561, k562 and k564 divergence candidates.
- `SAV-1471`: completion drains the record's EnableMercenary onto the list's tail with no duplicate test.
- `SAV-CAMPPROG-071`: campaign row 5 is the list in stored order. `MERC-SHELF-002`: the shelf asks membership.
- `SAV-1474`, `PARTY-040`, `SAV-617`: a hire is a Human or Unit with its row's word, one group per type.
- `SAV-GRPLOAD-560`, `SAV-TOKEN-034`: LOAD rebuilds groups in file order with saved ids and words.
- `SAV-1371`, `SAV-1372`, DIV-1419: a loaded Item or Effect id is marked before a new id is taken.
- DIV-886 and DIV-907 close; DIV-5834, DIV-5835 and DIV-5836 hold the remainders.

## Rules

1. A completed mission appends its unlock types to the permanent list's tail, a listed type again.
2. The completed record's own unlock list empties.
3. The town save writes and reads the permanent list in stored order, repeats kept.
4. The tavern admits a type when the list holds it; a repeat changes no offer.
5. A hire of several types saves one group per type in hire order, each actor with its row's word.
6. A town load keeps each actor's saved runtime id; a new member takes the lowest id no loaded Token holds.
7. A loaded hired Human keeps his saved type word.

## Code

| kind | its one builder | change |
|---|---|---|
| permanent list append | `pkg/game/town.go` appendMercenaries | new; one list, no duplicate test |
| mission-completion drain | `pkg/game/campaignprogress.go` complete; `town.go` applyMercenaryUnlocks | both append through it |
| campaign record row 5 writer and reader | `nativeCampaignProjection`, `campaignProgress.projection`, `campaignProgressFromSAV` | list in stored order |
| tavern hire | `pkg/game/hire.go` hireMembers | unchanged |
| actor and group SAV writer | `pkg/game/currentsave.go` cityBaseDocument, `writeCityGroups` | one runtime-id minter, `mintCityRuntimeIDHolding`, fed by `townRuntimeIDs` (saved ids kept, loaded Item and Effect ids held) |
| actor and group SAV reader | `pkg/game/originalparty.go` restoredMember, `cityGroupsFromLoaded` | hired Human keeps the saved word |

## Proof

| test | rules |
|---|---|
| `TestCompletedRecordAppendsARepeatAndTheTownSAVKeepsTheOrder` | 1, 2, 3, 4 |
| `TestTwoHiredTypesSaveAsTwoGroupsAndLoadWithTheirSavedIDsAndWords` | 5, 6, 7 |
| `TestHiresAfterLoadTakeRuntimeIDsNoLoadedTokenHolds` | 6 |
| `TestCityRosterSaveTwelveAndThirteenTotalMembers`, `TestCityGroupsWithoutALoadedTownPutEachHireInItsOwnGroup` | 5 |

Release tests at the release: `TestReleaseOriginalResaveReloadsTheSameTown`, `TestReleaseOriginalCityResaveSiegeUnit`,
`TestReleaseNativeTownSaveHiredMercenaryEmitsNativeSAVAndRoundTrips`, `TestReleaseNativeCityKnownHumanHireFields`,
`TestReleaseNativeTownSaveHiredMercenaryFlagOnlyFileStillLoads`, `TestReleaseNativeTownSaveTavernOffersSurviveReload`,
`TestReleaseSaveDialog1173NewGameMission30RepairsPermanentMercenaryList`, `TestReleaseGeneratedCityConversion1166`,
`TestReleaseCitySAVWritesOneGroupPerHiredTypeSiegeIncluded`.

## Open debt

- DIV-5834: the town-return reset and the next record's refill (`SAV-1471` Medium).
- DIV-5835: the RU type-10 word and the unwitnessed hire types (`SAV-1474` Medium).
- DIV-5836: an engine save with a hire flag and no hire actor is rebuilt from the pool count.
