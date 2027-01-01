# A small button in each corner of the statistics card

## Result

A mod can put one small button in each corner of the statistics card below the character pane on a mission.
This works in both games.
Each corner keeps its own entries: a right click shows the next, and the hint names it.
A press does what the same mod's small button in the portrait corner does.
The buttons stay with the pack and book open but vanish with the card when the pane shows statistics.

## Authority

- Owner: The four corners of the statistics table below the portrait take one small button each.
- DIV-8035: the corners of the pane and of the statistics card show a mod's small button where the original has none.

## Rules

1. The four statistics places each show a 32 by 32 button inside the card, clear of the other corners and the portrait.
2. A tap on a corner presses only its own entry and sends no order to the map.
3. When several entries fit a corner, the first in mod order shows and a right click shows the next there alone.
4. The hint of a corner names its own entry, and after a right click names the next one.
5. With the pack strip open the four buttons still show and answer.
6. While the pane itself shows the statistics with a unit selected, the four places are empty and the portrait stays.
7. The four places give a 32 by 32 rectangle inside the card at the checked sizes from 640 by 480 to 1920 by 1080.
8. A corner fill returns one small button or None; a wrong fill names its place, and a tip on the entry is refused.
9. The portrait corner keeps its own button, hint, right click, shortcut and page opening.

## Code

| kind | its one builder | change |
|---|---|---|
| places that take one small button | `pkg/modui/page.go` IsCorner | The four statistics corner places join the portrait |
| places on the map | `pkg/ui/modmap.go` mapPlaces | Four rows for the corners of the statistics card |
| a corner of the map | `pkg/ui/modcorner.go` modCorner | One corner type for the character pane and the statistics card |
| entries of a corner | `pkg/modrt/pages.go` | The four places accepted and a tip on their entries refused |

## Proof

| test | rules |
|---|---|
| `TestTheStatisticsTakeASmallButtonInEachCorner` | 1, 2, 3, 4, 5, 6, 7 |
| `TestTheSmallButtonOfAScript` | 8 |
| `TestTheCornerOfThePaneTakesASmallButton` | 9 |

Release tests at the release: none.

## Open debt

none
