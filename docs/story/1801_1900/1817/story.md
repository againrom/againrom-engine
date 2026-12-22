# A second-game map gets win and lose arms, zones and a map panel in the editor

## Result

On a second-game map the editor's script panel now adds a win arm and a lose arm for a unit's death, and
lists the arms the map already holds.

The draw tool writes a zone as a unit-in-rectangle check with the
drawn edges, and an edge edit moves it. The Map panel shows the map's name and the 512-byte description and
says what the game reads them for. The map check warns of a map that holds no action 4 node. A check 18 Protect
row also loses the map when its unit dies; its reason grows from 1 and its failure text is Unknown. Drop zones,
the mode word, the side count and the group and structure arms stay off.

## Authority

- Owner: «Делай паритет»: the second game's editor matches the first game's.
- `R2-ENGINE-1729` (High / Medium): action 4 raises the win counter; action 5 stores a failure reason, sent
  as defeat when above 0. `R2-ENGINE-1315` (High / Medium): check 5 is 0 once the unit's state is 16.
- `R2-ENGINE-1730`, `R2-ENGINE-2134` (High / Medium): check 2 tests four inclusive corner scalars; no
  other record holds an area.
- `R2-ENGINE-2111`, `R2-ENGINE-2142`, `R2-ENGINE-2143` (High / Medium): the 64-byte name and 512-byte
  description are read by the network announcement and the English map list.
- `R2-ENGINE-2133` (Medium): a map with no action 4 node sends no victory; defeat stays (`R2-ENGINE-625`).
- `R2-ENGINE-627`, `R2-ENGINE-629` (High / Medium): check 18 adds to the reason; its text is Unknown.

## Rules

1. When a win arm is added for a unit, the map gains action 4, check 5, a constant 0 and a trigger.
2. When a lose arm is added, action 5 stores reason 5 for any unit; an action 5 with reason 0 is no lose rule.
3. When the group or structure arm is asked for, the panel offers none and the table refuses it.
4. When a zone is drawn, one check 2 holds the unit and the edges, and the area reader returns the box.
5. When the drop key is used, the second game's map refuses it, and no drop row is listed.
6. When the Map panel opens, it shows the name, 512-byte description and player count, and no mode or side line.
7. When the map holds no action 4 node, the check warns; any such node removes the warning.
8. When the map is a first-game map, its arms, zone, panel and drop rows are as before.

## Code

| kind | its one builder | change |
|---|---|---|
| editor row of a format | `editRows` in `pkg/game/mapeditrow.go` | three seams, drop and panel flags |
| arm table, trigger wizard | `armTable` in `pkg/mapedit/arm.go` | two second-game rows, `HasArm` |
| objectives list | `scriptGoalRows` | rows filtered by the table |
| area author | `addBoxArea` | check 2 is a box on the second game |
| map panel | `panelLines` in `pkg/ui/mapeditormappanel.go` | lines off by facts, a reads line |
| map rule table | `mapRules` | the victory rule runs on the second game |

## Proof

| test | rules |
|---|---|
| `TestSecondGameArmsAreWrittenAsOneEditEach` | 1, 2, 3 |
| `TestSecondMapWinAndLoseArmsAreWrittenAndReadBack`, `TestSecondMapRefusesTheArmsItsTableLacks` | 1, 2, 3 |
| `TestSecondMapShowsNoDropZone` | 5 |
| `TestSecondMapZoneIsACheckTwoNodeWithTheDrawnEdges` | 4 |
| `TestSecondMapPanelStatesWhatTheMapHolds` | 6 |
| `TestSecondMapCheckWarnsOfAMapNothingWins` | 7 |
| `TestSecondMapPanelShowsTheWholeDescriptionBlock` | 6 |
| `TestSecondMapVictoryCountsEveryActionFourNode` | 7 |
| `TestSecondMapReasonZeroLoseIsNoLoseRule`, `TestSecondMapLoseArmTakesAnyUnit` | 2 |
| `TestMapPanelSecondGameNoWinAndNoLoseLines`, `TestMapPanelWinNodesAreNotAnEndlessMap` | 6 |
| `TestMapPanelPlayersLineWithoutSides` | 6 |
| `TestFirstMapKeepsItsArmsZoneAndPanel` | 8 |

Release tests at the release: none.

## Open debt

- Group and structure arms wait for a claim on what check 1 counts and what word 0x42 of a structure means.
- The zone's unit 10001 is the actor of identity 21 while Session +0x74 is 0 (`R2-ENGINE-107`, `R2-ENGINE-105`,
  Medium). The refusal when type-0 +0x84 is above 1 is a first-game rule kept, with no second-game claim.
- Second-game diplomacy words 2, 16 and 18 have no claim for sides; the side count stays off.
- Drop zones and the mode word wait for a claim that states their record; the review report names the questions.
