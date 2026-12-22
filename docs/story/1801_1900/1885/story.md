# Missions page edits a row's character adjustments

## Result

On the mod window's Missions page, the chosen mission row lists its character adjustments below its party,
as main's adjust rows build them: one block for the hero or a character key, with editable lines for the four
statistics, the five skill slots, pack items and worn items. This story adds moving a block up or down with the
window's card keys, makes the adjust list part of the editor's workspace copy so one undo step restores it, and
routes campaign and replacing rows through the same adjust control route.

## Authority

- Owner: «On W's Missions page, the chosen row shows its adjustments below its party, as the party is shown.»

## Rules

1. The Missions page shows each adjustment block of the chosen row below its party with its fields and controls.
2. Add adjustment adds a block, and Remove removes one cleanly.
3. Up and Down move an adjustment block one place; the card keys move the block of the focused field.
4. A workspace copy keeps its own adjust list, so undoing an edit restores the list as it was.
5. Campaign and replacing rows route adjust keys through the same control route as party keys.
6. English and Russian help texts exist for the adjust block's Up, Down, Remove and Add controls.

## Code

| kind | its one builder | change |
|---|---|---|
| adjust value parser and row model | `pkg/mod/adjust.go` `Number`, `AdjustValue.String`, `ParseAdjustValue` (main's) | none |
| Missions page adjust fields | `pkg/game/mapeditormodfields.go` `adjustFields`, `catalogChoices`, `catalogKey`, `firstFreeKey` (main's) | Up and Down action fields per block |
| Missions page adjust controls | `pkg/game/mapeditormodcontrols.go` `editAdjust`, `rowTableKey` (main's) | `up` and `down` swap neighbouring blocks |
| workspace copy | `pkg/game/mapinspectionworkspace.go` `cloneWorkspace` | clone the adjust list |
| campaign and replacing rows | `pkg/game/mapeditorcampaign.go` | route `rowTableKey` keys to `editModControl` |
| window card keys | `pkg/ui/mapeditormod.go` `modKey` | `cardup` and `carddown` act on adjust blocks |
| editor words | `pkg/words/text/{en,ru}/strings.toml` | `editor.mod.help.adjust.{up,down,remove,add}` |

## Proof

| test | rules |
|---|---|
| `TestModPageEditsRowAdjustmentsAndUndoes` | 1, 2, 4, 5, 6 |
| `TestModPageAdjustRoutesThroughWriteMissionAndWindowKeys` | 1, 3, 5 |

Release tests at the release: none.

## Open debt

- none
