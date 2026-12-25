# A session map's Inn draws its kind's full Inn screen with the quest cards along the bottom

## Result

In a second-game session, entering a map Inn now shows the full Inn screen of that Inn's kind, as the town
Inn of that kind draws it: its room, its innkeeper and animations, the left panels and the hero portrait.
Before, the session Inn showed a plain text list. The right panel is the original's wooden button panel with
Get, About quest and Exit, the quests stand as cards along the bottom, a selected card's text sits on the
upper left board in the small card letters, and the hire tip of the town Inn no longer opens over the page.

## Authority

- Owner: «графика должна быть в тавернах. основной экран там полностью как в обычной игре (в зависимости от
  типа таверны), а задания просто карточками внизу»; the owner's pictures of the original's Inn page.
- R2-ENGINE-246: the generic Inn's ButtonsArea at (480,0), RUOver and the three plaque rectangles.
- R2-ENGINE-353, R2-ENGINE-258: the Kaarg and druid Inn pages share that right child.
- R2-ENGINE-3787: the page by building kind. DIV-5310: what the session Inn builds; DIV-4440: the Sleep strip.

## Rules

1. A session map Inn of the generic, Kaarg or druid kind draws that town Inn's full page, not a list.
2. Its right panel is the original's button panel with Get, About quest and Exit on three plaques.
3. The town Inn keeps its Sleep, Hire, Talk and Exit strip; a campaign map's Inn keeps its list.
4. The session Inn page opens no room tip.
5. The quests stand as cards along the bottom; GIVEN is centred on the marked card.
6. A selected card's line stands on the upper left board in the card font, each line spread over its width.
7. A selected kill quest on a monster class draws that class's portrait in the lower-left oval.

## Code

| kind | its one builder | change |
|---|---|---|
| Inn screen | `pkg/game/secondtown.go:423` page over town JSON `rom2-town1..3.json` | panel and plaques as data; `townhost.go:43` draws it |
| Inn page buttons | `pkg/game/inn.go:535` innButtonVerbs | `leave` names Exit on the third plaque |
| room tip | `pkg/game/tips.go:118` roomTipRow | none on the session Inn page |
| quest card | `pkg/game/innquestpage.go:282` questPage, `roompageview.go:174` placeNotePerson | card font, offset (16,52) |
| quest line text | `pkg/ui/messageline.go:344` questLines of the QUESTS panel | `DrawQuestText` for the card board |

## Proof

| test | rules |
|---|---|
| `TestReleaseSecondGameInnPageIsItsKindsInnScreen` (new, EN and RU) | 1, 2, 4, 5, 7 |
| `TestSessionSecondInnShowsNoCampaignSpeaker` (extended) | 2, 4, 6 |
| `TestSessionInnPageListsQuestCardsAndExitTakesTheGivenOne` | 2, 5 |
| `TestSecondInnButtonsAreSleepFirstInTheShopsLayout`, `TestRom2TownDescriptionShape` | 3 |
| `TestMapInnQuestsSurviveMissionSaveAndPayOnce` (the campaign map Inn's list) | 3 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`, `TestReleaseSecondInnHire*`,
`TestTavernInterior*`. Frames and the comparison: review folder story1910-mp-inn-graphics, RESULT.md.

## Open debt

- The card line's wrap and glyph size differ from the original by a few pixels: DIV-5310.
- The Kaarg and druid session Inns have no owner picture; their right panel follows the shared right child.
- A target of a human class leaves the oval bare; what the original draws there is unread: DIV-5310.
