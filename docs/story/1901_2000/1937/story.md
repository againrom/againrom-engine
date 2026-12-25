# The Inn page reads its board from its row by one path

## Result

Nothing changes for a player: every Inn page of both games looks, sounds and acts as before, and the game state is the
same. In the code the quest board, the hidden room tip, the page a map visit shows and the award captions are values
of one Inn row's board, read through one reader. An Inn with a board in another game or a mod is a row with a board
value; no code asks whether a board is present.

## Authority

- Owner: «Все пять по очереди»; this is the second of the five, on audit `pipeline/reviews/arch-audit-b5a71502.md`
  row 2 (K-039): `questPage()` asked in seven places, `noRoomTip` and `visitPage` session-only flags, caption ids
  351, 352, 356 and 357 literal in the one row.

## Rules

1. When an Inn row's board names cards, a map visit's page seats them on the quest grid under the map-quests plaques.
2. When that page lists a reward, the plaque captions and the grid width are the board's values.
3. When About quest is pressed on a page that lists cards, it requests Talk; Exit sends the card Get marked.
4. When the board says so, the room tip is hidden and a map visit shows the page, not the delivery list.
5. When code other than the one reader reads a row's board, the archtest guard fails.

## Code

| kind | its one builder | change |
|---|---|---|
| Inn row | `pkg/game/inn.go:125` hostInnProfiles, row `innProfile` | `board *innBoard` became the value `board innBoard`; `noRoomTip`, `visitPage` moved into it |
| board | `pkg/game/inn.go:47` innBoard, `sessionBoard` :54 | cards, noRoomTip, visitPage, awardCaption, awardColumns; captions named slots (`innquestpage.go:28`) |
| board reader | `pkg/game/inn.go:59` pageBoard | the row's board on a map visit's page, the zero board elsewhere |
| readers | `questPage` (innquestpage.go:36), `pageRoom` :51, `questListButton` :70, `roomTipRow` (tips.go:119), `AtTownSquare` (townhost.go:45) | read a board value, never its presence |
| page actions | `TownSquareButton` (inn.go:686), `takeMarkedQuest` (innquestpage.go:224) | About reads the page's seat count; Exit reads the mark, which only Get on a card sets |

The board holds a map, so the zero board cannot be compared: presence is not askable. `rewardPage` and the two
description conditions `map-quests` and `town-inn` read `questPage`, the board's `cards` value.

## Proof

| test | rules |
|---|---|
| `TestInnRowGivenABoardShowsItsPageCaptionsAndActions` (new): a row given its own board in the test, swapped captions, two reward cells | 1, 2, 3 |
| `TestInnRowAsDataBuildsTheBoardPage` (board value form) | 1, 2 |
| `TestCheckInnPageNamesEachPlantedShape`, cases "the page builder reads the row's board", "the one board reader" | 5 |
| existing Inn, tavern, tip, quest and town tests in `pkg/game` (unchanged) | 1, 2, 3, 4 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`, `TestReleaseSecondInnPatrons`,
`TestReleaseSecondGameInnTakenQuestShowsItsTextOnTheMap`, `TestReleaseSecondInnHireSeatAbout`,
`TestReleaseMultiplayer*`, `TestReleaseSecondTownInnHireSaveAndFire`, `TestReleaseSecondCampaignActorInnIdentity`,
`TestReleaseTavernTipPanel*`, `TestReleaseInnRegistrationSAVAndNextAction`,
`TestReleaseTavernInterior1121InstalledAppFramesSoundsAndNative`.

## Open debt

- The two description conditions `map-quests` and `town-inn` are the description's names for a page with and without
  cards; they read the board's `cards` value, not a game or a row.
- The card layout, card text and quest actions stay keyed to the quest kinds table and the page art.
- The caption slots 351, 352, 356 and 357 are named constants, not text keys; text keys wait for the mod window's
  text form.
