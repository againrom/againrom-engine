# A session map's Inn shows its quest cards: Get, About quest, Exit

## Result

In a second-game session, a map Inn opens the Inn page of its town kind with no campaign speaker or dialogue,
and its offers stand as quest cards along the bottom. A selected card shows its line and its target's
portrait; About quest opens a box with Ok saying what the quest kind asks. Get marks the card GIVEN, a second
Get removes the mark and Get on another card moves it. Leaving with a GIVEN card takes the quest, the accepted
line appears, and a QUESTS panel at the map's upper left lists each open quest by its card line.

## Authority

- Owner: «в мультике есть квесты, они берутся в таверне ... никаких разговоров нет с кампанией»; the
  observations and pictures of the original's Inn page (review folder mp-inn-owner), disclosed in DIV-5310.
- R2-ENGINE-536, R2-ENGINE-537, R2-ENGINE-2341: the generator, its blocks and one open quest per player and Inn.
- R2-ENGINE-3785: the offer kind of each block. R2-ENGINE-3787: the Inn page by building kind.
- R2-ENGINE-3731, R2-ENGINE-1912, R2-ENGINE-2366: Get toggles the mark or the give-up flag; Exit sends the
  offer key or the give-up value.
- DIV-5310: what is built and what remains (completion, rewards, notices, the QUESTS panel, the shop ceiling).

## Rules

1. A session map's Inn page shows no campaign speaker, Sleep, Hire or Talk; its buttons are Get, About quest, Exit.
2. The page's art and sound are its building kind's town Inn: generic, Kaarg or druid.
3. The offers come from the generator's blocks 1, 2, 6 and 10 in order, one draw each, none while a quest is held.
4. Cards stand four to a row along the bottom; no card is selected at entry.
5. Get marks a card GIVEN, a second Get removes it, Get on another card moves it.
6. Exit with a GIVEN card takes that offer by its key; the quest stays open for the map.
7. On the held quest's card Get removes GIVEN, and Exit then gives the quest up.
8. A town Inn keeps Sleep, Hire, Talk and Exit in the shop's four-button layout.
9. About quest opens a box with the kind's description and one Ok; Ok, Enter and Escape close it, the page stays.
10. While the player holds open quests, the map's QUESTS panel lists each by its card line; with none it is gone.

## Code

| kind | its one builder | change |
|---|---|---|
| Inn page | `pkg/game/secondtown.go:423` page over `roompageview.go:16` buildRoomPage | quest branch `innquestpage.go:213` as data |
| page buttons and seats | `pkg/game/innquestpage.go:53` pageRoom over the town JSON | `if` conditions, `quest-seats` grid |
| card list | `pkg/game/inn.go:68` innPageSeats | quest seats `innquestpage.go:35` |
| page actions | `pkg/game/inn.go` innAction | Get and About quest `innquestpage.go:74` |
| popup box | `pkg/ui/widgetnotice.go:27` dialogRun, text window `dialog.go:495` | town box `townbox.go:28` |
| map quest panel | `pkg/ui/messageline.go:241` messagePresent | panel `messageline.go:324` as a Dialog value |
| offer generator | `pkg/sim/innquest.go:112` OpenInn | blocks 1 and 2, keyed offers; `InnTaken` |
| session state record | `pkg/game/missionshop.go:85` missionShopVisit | GIVEN and give-up marks; request at close `innquestpage.go:114` |

## Proof

| test | rules |
|---|---|
| `TestSessionInnPageListsQuestCardsAndExitTakesTheGivenOne` | 1, 4, 5, 6, 9, 10 |
| `TestSessionSecondInnShowsNoCampaignSpeaker` | 1, 2, 4 |
| `TestMapInnQuestsSurviveMissionSaveAndPayOnce` | 3, 6 |
| `TestSecondInnButtonsAreSleepFirstInTheShopsLayout`, `TestSecondInnSleepButtonAndCardProfiles` | 8 |
| `TestMapInnPreservesFirstGameSAVAndHash` | 3 |
| `TestInnQuestCleanupKeepsTheParcelAndOtherOwner` (the give-up request only) | 7 |

Release tests at the release: `TestReleaseSecondInnHire*`, `TestTavernInterior*` (the town Inn's buttons).

## Open debt

- Completion, rewards and notices: BACKLOG item 2. The panel's kind icon and the box's line rule: DIV-5310.
- Generator blocks 3, 4, 5, 7, 8 and 9 and the class, level and distance gates: DIV-5310.
