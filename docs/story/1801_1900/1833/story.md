# Deliveries between map inns

## Result

A map inn can give the party a parcel or ask for an escort to another inn. The parcel carrier or the escorted unit
can reach the destination from four cells away. The visiting party member can collect the reward back at the giving
inn. A saved mission keeps the offer, the progress and the payment.

## Authority

- R2-ENGINE-536, R2-ENGINE-537, R2-ENGINE-2341 and R2-ENGINE-2371 describe the map gates and the three delivery kinds.
- R2-ENGINE-2365 through R2-ENGINE-2369 describe the RU checks, cleanup, failure and choice of reward.
- R2-ENGINE-2342 and R2-ENGINE-2343 give gold and training. R2-ENGINE-943 identifies the item generator calls.
- R2-ENGINE-2370 and R2-ENGINE-2372 bound resource and original save evidence. TAVERN-046 through TAVERN-049 cover ROM1.

## Rules

1. With at least two inns, draw until the target differs from the giver. Then a nonzero parcel word admits the offer.
2. Within four cells, each eligible hero with a matching parcel gives one. The last matching player decides the result.
3. An uncached unit lookup uses the low 16 bits. Arrival matches the full subject key and the destination.
4. A stored timed message compares the wrapped unsigned deadline at arrival. Equality fails.
5. The special failure request selects the visitor's active entry at the giver. Cleaning offers leaves the bag intact.
6. Only a visitor of the giver can collect. Gold, one item or training consumes the finished entry and its choices.
7. The room draws quest and reward captions from the installed sections with the room font.
8. Saving and loading between stages preserves the entry and prevents duplicate payment.
9. The inn keeps Sleep, its campaign seats and their entry state. Each delivery row selects its own request.
10. A flagged unit of the giver's owner can be offered while no registered escort entry names it, in any state.
11. A dead escort's offer lapses on acceptance. Only a living escort can complete the delivery at its position.
12. A matching kill on the checked path fails active escort work when the victim's retained U148 is zero.

## Code

| kind | its one builder | change |
|---|---|---|
| inn map input | `alm.Map.listRecords` | Decode the final 11a row per inn and bind the placed units. |
| inn options and seats | `innOffers`, `innSeats`, `innPageRows` | Append delivery choices after the campaign seats, keeping each request index. |
| quest entry | `rom2ScriptState` | Carry giver, owner, destination, subject and state. |
| periodic quest check | `checkInnArrivalsAt` | Dispatch by subject and apply queued results to active entries. |
| reward | `ChooseInn` | Credit the mission purse, trade into the visitor's bag or use the skill writer. |
| resource line and room list | `installText`, `composeTownList` | Read the matching section and draw the caption with the installed face. |
| mission save | `CurrentROM2Policy` | Extend the existing Actions record in the current SAV producer. |

## Proof

| test | rules |
|---|---|
| `TestInnItemTakesTheLastMatchingMapRow`, `TestInnQuestOfferUsesMapAndVisitor`, `TestInnQuestDisabledParcelDrawsUntilAnotherInn` | 1 |
| `TestInnQuestParcelConsumesOneFromEachHumanAndLastDecides` | 2 |
| `TestInnQuestStoredMessageUsesLowWordAndFullEventKey`, `TestInnQuestMessageComparesWrappedDeadlineOnlyOnArrival` | 3, 4 |
| `TestInnQuestEscortPositionAndConditionalDeath`, `TestInnQuestDeadEscortOfferLapses`, `TestInnQuestSourceKillGuard` | 11, 12 |
| `TestInnQuestCleanupKeepsTheParcelAndOtherOwner`, `TestInnQuestVacantInnClearsOnlyItsOffers` | 5 |
| `TestInnQuestRewardUsesTheVisitingUnitOnce` | 6 |
| `TestMapInnTextReadsTheQuestAndRewardSections`, `TestTownListDrawsRussianRowsWithTheRoomFont` | 7 |
| `TestMapInnQuestsSurviveMissionSaveAndPayOnce`, `TestSessionSecondInnListsTheSinglePlayerOffers` | 6, 7, 8, 9 |
| `TestInnQuestSurvivesTheCurrentSAVPolicy`, `TestMapInnPreservesFirstGameSAVAndHash` | 8 |
| `TestInnQuestRegisteredEscortExcludesEveryState` | 10 |

Release tests at the release: none added.

## Open debt

- DIV-5648 awaits the fresh message duration formula. The timed cycle starts from an offer with a supplied duration.
- DIV-5663 through DIV-5666 cover registry order, the clock and reset, escort ownership and cleanup triggers.
- DIV-5667 and DIV-5668 cover the complete prize population and the original presentation, including the final notice.
- DIV-5669 awaits an original SAV witness. The headless cycles use the current producer and a synthetic mission.
