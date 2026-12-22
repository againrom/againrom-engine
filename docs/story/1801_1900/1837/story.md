# A second-game town save keeps what the file holds and a town load takes the original catalogue rules

## Result

A town save of the second game's original, loaded and saved again, keeps its pack index and weight, item words,
kill total, preference bytes, selection, client cells and place points. A town load rebuilds its list of places
through the original's catalogue, so a save with a repeated or unknown place opens. A campaign that asks for the
restored list of places goes on after a victory. First-game saves are unchanged.

## Authority

- Owner: «вот вопросы, сперва проверить, затем доисследовать, затем внедрить».
- Header: `R2-ENGINE-723`, `R2-SESSION-017`.
- Bag and items: `R2-SESSION-165`, `R2-ENGINE-402`, `R2-ENGINE-2338`, `R2-SESSION-314`, `R2-ENGINE-403`.
- Player: `R2-ENGINE-772`, `R2-SESSION-164`, `R2-SESSION-285`, `R2-SESSION-322`.
- Tail: `R2-SESSION-032`, `R2-SESSION-033`, `R2-SESSION-034`, `R2-SESSION-036`, `R2-SESSION-575`,
  `R2-SESSION-576`, `R2-SESSION-595`, `R2-SESSION-598`, `R2-ENGINE-418`, `R2-ENGINE-419`.
- Divergences: `DIV-2633`, `DIV-4305`, `DIV-4306` narrowed; `DIV-5699`..`DIV-5712` unused and returned.

## Rules

1. A second-game file takes its blob by its length and its tail by its end; a negative version refuses.
2. A quiet town LOAD and SAVE keep the bag index, bag weight, preference bytes and client cells.
3. A bag operation adds or takes the piece's weight from the stored total.
4. The kill total keeps its excess over the grades and rises by one per counted kill.
5. A loaded town selection, an empty one or a companion's included, is written back.
6. A place is written at its catalogue point; a current place not in the list writes ordinal 0.
7. A LOAD resolves places by kind and ID in the catalogue, skips a miss, keeps a repeat once, then takes the ordinal.
8. Any catalogue place may stand in the list with any other; no raw length bound applies.
9. A won mission with a nonzero bank 775 restores the 43 places before its own departure.
10. Each item keeps its own word, a zero included: moved and split items keep it, a merge keeps the destination's.
11. A bought unit holds 0 or the joined unit's word; a sold one takes its word to the shop for the visit.

## Code

| kind | its one builder | change |
|---|---|---|
| SAV container | `pkg/formats/sav/container.go` `Open` | profile row `localHeader` |
| town import | `pkg/game/currentsecondcampaign.go` `secondFileSession` | catalogue list, kept record fields |
| kept fields | `pkg/game/currentsecondcampaign.go` `secondTailKept` | `Cells`, `Records` (`secondkeptrecords.go`) |
| item word | `pkg/sim/item.go` `LoadedWord` | `Piece.Word` read, `secondItemWords` written |
| catalogue | `pkg/game/worldmaps/rom2.json` `WorldMapDescription.Catalog` | read by LOAD, SAVE and restoration |
| record producer | `pkg/game/savform.go` `secondFormHolders` | kept sources |
| campaign tail | `pkg/game/savform.go` `secondCampaignTail` | points, cells, ordinal 0 |
| departure | `pkg/game/secondcampaign.go` `completeBank` | `restoreAvailable` |

## Proof

| test | rules |
|---|---|
| `TestOpenTakesTheSecondGamesHeaderFieldsApart` | 1 |
| `TestSecondTownQuietSaveKeepsTheLoadedFields` | 2, 4, 5, 6 |
| `TestSecondTownEqualPiecesKeepTheirWords` | 10 |
| `TestSecondTownBagUnitsKeepTheirWords` | 10 |
| `TestSecondShopUnitsTakeTheirWords` | 11 |
| `TestSecondBagOperationMovesTheStoredWeight` | 3 |
| `TestSecondKillTotalStaysIndependentOfTheGrades` | 4 |
| `TestSecondTownSaveKeepsTheCompanionSelection` | 5 |
| `TestSecondTailWithNoCurrentMatchWritesOrdinalZero` | 6 |
| `TestSecondTownTailWritesTheLoadedWords` | 6 |
| `TestSecondTownLoadResolvesPlacesThroughTheCatalogue` | 7, 8 |
| `TestSecondDepartureRestoresTheAvailableList` | 9 |

Moved tests:
- `TestSecondTownTailWritesTheLoadedWords`, `TestCampaignRecordRoutesWriteTheBaseBytes` (second mission file),
  `TestTownStateAndArtRecord` (`bank/*/sav`): place points come from the catalogue.
- `TestSecondDepartureBankDigests`, `TestSecondCampaignLeaveBankAlgebraAndUnknownBoundary`,
  `TestSecondCampaignUnclaimedVictoryRetainsPanel`, `TestCurrentSecondLaterAdmissionIsAtomic`,
  `TestSecondCampaignThirdTown`, `TestCurrentSecondLaterMissionRefusesMalformedAvailabilityAtomically`:
  bank 775 is admitted.
- `TestItemNameSurfacesKeepTheirText`, `TestPartyItemCrossingsRecord`: their digests print the new field;
  the two `pkg/secondshop` stack records leave it out.
- `TestReleaseSecondTownSaveLossControls` (stage) and the later-mission loss controls (restoration): admitted states.

Release tests: `TestReleaseSecondTown*`, `TestReleaseSecondLater*`.

## Open debt

- `DIV-2633`: the original's response to an ordinal past the list.
- `DIV-4306`: the pair list's writers and the current writers of the client cells.
