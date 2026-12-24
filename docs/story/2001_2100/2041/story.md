# The first mission by the world map, and a briefing scroll before the passage

## Result

A mod can open its first mission, the one New Game starts, by the world map: the
destination cross shows at the mission's point, then the mission opens. A mission
row can also ask for a briefing scroll: the map shows first with the mission's
flag and a scroll holding the briefing, and pressing Continue plays the passage.
Existing mods and the installed campaign play as before.

## Authority

- Owner: «запускать карту 10 с картой мира, то есть с рисованием крестика»;
  «брифинг надо сделать опцией ... briefing: none | scroll».

## Rules

1. A row for the first mission with passage map shows the cross at its point, then opens it.
2. briefing-screen scroll shows the map, the mission flag, the mission's own card open at the top with the briefing, and the card Continue.
3. Continue, or Enter, removes the scroll; the road, else the cross, plays; the mission opens.
4. passage none with scroll: the mission opens at once after Continue.
5. briefing-screen defaults to none; another value is refused when the mod loads.
6. passage brief is unchanged and ignores briefing-screen; on New Game it shows nothing.
7. On New Game the opening movie plays first, then the passage, which ends in the one mission built for the generated hero.
8. The first mission without passage opens at once, after Continue when its row asks for the scroll.
9. The editor's World map page offers both keys on a mission a win or New Game opens, each choice one undo step.
10. Test path plays the game's own scroll, Continue, then the road or the cross.
11. No SAV is offered while that passage shows; Esc never leaves for the town.

## Code

| kind | its one builder | change |
|---|---|---|
| mission row parser | `pkg/mod/missions.go` row reader | key briefing-screen beside passage |
| passage decision | `passageOf` | no won mission gives the cross; scroll flag |
| world-map passage screen | `beginWorldMapTravel` | scroll phase; `beginOpening` for New Game |
| world-map mission flag | the Available flag drawing | drawn at the mission's point |
| scroll frame and text | `drawWorldMapCard` | the task cards' own, one card open (`CardOnly`) |
| Continue button | the town card, titled with the existing Continue word | hit by `WorldMapCardAt` |
| editor's choices and preview | `passageFields`, `worldMapPreview` | first mission too; scroll by `holdPassage` |
| New Game start | `prepareFreshGame` | prepared mission entered on arrival |

## Proof

| test | rules |
|---|---|
| `TestMissionPassageScroll` | 1, 2, 4, 5, 6 |
| `TestWorldMapScrollEndsOnContinue` | 3, 4, 7, 11 |
| `TestWorldMapPageOpensTheFirstMissionByScrollAndCross` | 1, 2, 3, 8, 9, 10 |

Release tests at the release: none.

## Open debt

- none
