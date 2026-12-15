# Order one unit from a trigger

## Result

Map makers can give one unit an order in either game. They can choose a placed unit or a hero.
The unit leaves its group and acts alone. Stop clears the order until another order or the unit's own AI acts.

## Authority

- DIV-6358 records the owner's request for «Приказ отряду» and «Стоять» in both games.

## Rules

1. In either game a trigger can send one hero to a cell without sending the rest of the party.
2. Stop ends the walk before arrival and leaves the unit idle.
3. Order a unit sits beside the removal action and offers heroes, the group commands and Stop.
4. The editor and MCP write the same action. Reopening the extended map keeps the unit and order.
5. Adding the action to a plain map requires conversion. A map with the action cannot fold back.

## Code

| kind | its one builder | change |
|---|---|---|
| trigger actions | `pkg/scriptprofile/ops.go` unitOrderRow | Both tables derive the unit commands from their group variants and add Stop. |
| order execution | `pkg/sim/script.go` cmdGroupOrder | A singleton command group takes the order. Stop uses standScriptedUnit with a cleared destination. |
| editor row and pickers | `pkg/ui/mapeditorwizard.go` opItems, wizardChoices and itemCommands | Show the recipient first and the target when needed. |
| extended script | `pkg/scriptprofile/extendedops.go` ExtendedOps, `pkg/formats/alm/scriptrecord.go` EncodeScriptRecord and DecodeScriptRecord | Both formats keep the node in section 7 and its trigger in record 100. |
| MCP action | `pkg/ui/mapeditorcommands.go` commandWizardRow | The command selects the wizard layout for a.unitorder. |

## Proof

| test | rules |
|---|---|
| `TestUnitOrderModMovesAndStopsOneHero` | 1, 2 |
| `TestUnitOrderEditorAndMCPRoundTrip` | 3, 4 |
| `TestEveryExtendedOperationIsRefusedAtTheEditThatWritesIt` | 5 |

Release tests at the release: `TestReleaseTriggerWizardFrames`, `TestReleaseTriggerWizardMapPlaysTheTrigger`,
`TestReleaseSecondMapTriggerCopyAndWizardKeepTheScriptTally`, `TestReleaseScriptStandGroundStopsAGroupOnTheMove`,
`TestReleaseScriptWindowScenarioContinuesFromSAVColdLOAD`, `TestReleaseSecondGameAuthoredNewTriggersHaveNoGaps`.

## Open debt

none
