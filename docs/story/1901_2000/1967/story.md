# Multiplayer Inn quests: target marks, ally figure and prize popup

## Result

In a multiplayer map the units an open Inn quest names now carry a mark, so the player can find the target. An ally
chosen as a reward is drawn as its own creature instead of a plain square, and its reward cell shows the creature's
picture and name. Hovering an item reward shows the item as the quest made it, with its magic. A unit named by an
intercept or raid quest now walks to the Inn once the quest is taken; before, none moved and no one came.

## Authority

- Owner: a tester report of six items, relayed; items 2 and 3 did not reproduce and item 6 was dropped.
- Owner: «На всех картах есть такие отряды, и если тестер говорит что никто не пришел, значит так и есть».
- DIV-6512: no claim read orders the flagged unit to the Inn; the engine sends it.
- DIV-6511: the quest target mark is the engine's own; no claim states the original's mark.
- DIV-6350: reward cells are shop cells and hover shows the item lines.

## Rules

1. When a quest is open, each living unit it names is marked: a unit, every member of a group, every unit of a key.
2. The view's target list is read from the world every frame, so a taken quest's unit joins it.
3. When an ally joins from the Inn, it is drawn from its own class art.
4. When the reward page lists an ally, its cell shows the unit's picture and its hover the unit's name.
5. When an item reward is hovered, the lines are those of the item the quest holds, effects included.
6. When an intercept or raid quest is taken, the unit or each living member it names is ordered to the Inn.
7. A finished kill keeps its done row when its target is dead or gone, named from the class stored at taking.
8. A raid names its members by their placed map group, so an ordered raid still finishes, fails or is withdrawn.
## Code

| kind | its one builder | change |
|---|---|---|
| unit mark | `pkg/ui/overlay.go` overlayPasses, `entityGlyphRects` | one pass of quest targets, own colour |
| item card | `pkg/game/iteminfo.go` itemInstanceInfoLines | reads the held prize, not the plain code |
| unit portrait | `pkg/game/portrait.go` classPortrait | ally reward cell, fitted to the cell |
| Inn reward cell | `pkg/game/innquestpage.go` rewardCell | ally case filled |
| creature template | `pkg/mapload/cheatfactory.go` cheatPlacement | server-keyed creature carries its class |
| move order | `pkg/sim/step.go` attachMoveOrder, `structureUseGoal` | taken intercept or raid sends its units |

## Proof

| test | rules |
|---|---|
| `TestReleaseSecondGameInnRewardCellsShowPrizesAndAllyAndTheAllyIsDrawn` | 3, 4, 5, 7 |
| `TestCheatActorUsesItsExactRowAndCompleteConstructor` (extended) | 3 |
| `TestReleaseSecondGameInnInterceptUnitSetsOutForTheInn` | 1, 2, 6, 8 |
| `TestSessionInnBlocksOfferAndSettleEveryKind` (extended) | 8 |

Release tests at the release: `TestReleaseSecondGameInnRewardCellsShowPrizesAndAllyAndTheAllyIsDrawn`,
`TestReleaseSecondGameInnInterceptUnitSetsOutForTheInn`.

## Open debt

- The original's quest target mark is unread (DIV-6511).
- What moves the flagged unit in the original is unread (DIV-6512).
