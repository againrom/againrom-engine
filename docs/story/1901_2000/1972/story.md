# A label over a unit names each player's hero and the units his Inn quests name

## Result

On a multiplayer map of the second game every player's hero carries a two-line label over its health bar: its name
over its clan, in blue, seen by both players. A unit that a held Inn quest names carries GOAL over QUESTS, pink for
a unit to kill or a unit that counts for a hunt, blue for a unit to escort; each player sees the labels of his own
quests only. The label stands one row over the health bar, so it rises with a taller unit, and goes when the quest
is done, failed or given up.

## Authority

- Owner: «единый механизм подписи над юнитом (и малые и большие) ... выводится две строчки, name | clan ... на игроке
  показываем всегда, синим цветом его name | clan ... на тех кто является целью мы подписываем GOAL как name и QUESTS
  как clan»; owner pictures of the original in the review directory (quest goal, escort goal, kill tier labels).
- Main text rows 345 `Goal` and 346 `quests`, read in the EN root's `main.res` between Given and Region.
- DIV-6200: the original's character name field holds the name, a vertical bar and the clan.
- DIV-6538: the label's inks, place and which units carry it come from the owner's pictures; no claim decodes them.
- `R2-ENGINE-3785` quest kinds; `R2-ENGINE-537` block 6 and `R2-ENGINE-2368` the escort's unit.

## Rules

1. On a second-game multiplayer map every human player's living hero shows its shown name over its clan in blue.
2. A name holding a vertical bar shows the text before it as the name and the text after it as the clan.
3. A living unit that an open Inn kill or hunt quest of the local player names shows GOAL over QUESTS in pink.
4. A living unit that an open Inn escort quest of the local player names shows GOAL over QUESTS in blue.
5. A hero keeps his own label; a unit no open quest of the local player names shows none.
6. A quest done, failed or given up takes its labels away.
7. A label's lowest row stands one empty row over its unit's health bar, centred on it, for small and large units.
8. A label has no shadow and keeps its size at any zoom; a damage figure draws over it.

## Code

| kind | its one builder | change |
|---|---|---|
| over-unit text picture | `composeOverUnit` in `pkg/ui/unitlabel.go` | centred lines with an optional shadow; the damage figure's `composeNumeral` now calls it |
| over-unit placement | `numeralPlacements` in `pkg/ui/numeral.go` | places the unit labels first, from `unitLabelPlacements` |
| unit label | `Viewer.SetUnitLabels` in `pkg/ui/unitlabel.go` | two slots, name and clan, and an ink |
| which units carry a label | `mapWorld.unitLabels` in `pkg/game/unitlabels.go` | heroes from the party, targets from `InnTargets`; set on each push |
| map entry | `sessionEntry` in `pkg/game/missionentry.go` | `heroLabels` from the game's `sessionHeroLabels` (second game); clear for the campaign |
| Inn quest card | `InnCardOf` in `pkg/sim/innkinds.go` | `Escorted` for a unit led to another Inn |

## Proof

| test | rules |
|---|---|
| `TestSessionUnitLabelsNameTheHeroAndTheLocalQuestTargets` | 1, 2, 3, 4, 5, 6 |
| `TestUnitLabelSlotsSitOverTheHealthBarOfSmallAndLargeUnits` | 7, 8 |
| the existing damage figure tests in `pkg/ui` (`TestAFigureIsDrawnTwiceAShadowUnderAFace` and the placement tests) | 8 |

Release tests at the release: `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP`.

## Open debt

- The rows read `Goal` and `quests`; the label is drawn in capitals (GOAL over QUESTS) by owner direction from the
  pictures. Where the original capitalises: Unknown.
- New Character asks no clan (DIV-6200), so an engine-made hero's second line is empty.
- Rows 347 to 350 (Region, Customer, each over quests) are not drawn; what the original labels with them: Unknown.
- No two-engine test of the labels; both engines build them from the same party and their own slot.
