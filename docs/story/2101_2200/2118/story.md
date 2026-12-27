# A party mage can follow a script when choosing a spell

## Result

A mod can train a mage in a weaker school or leave mana for healing in either game.
The player can still assign a spell and order an attack on a particular enemy.
The mage uses the book at the current position. In the first game no area spell a script picks hits his own side.

## Authority

- Owner: «сложные кастомные правила игры пишутся скриптами». Use the common script interface in both games.
- Owner: «если это не усложнит игру, а лишь расширит апи, я согласен». Keep ordinary play and the editor unchanged.
- `DIV-7886` covers the decision, `DIV-7887` its targets and `DIV-7888` the limits.

## Rules

1. Rotate by tick over living human party mages in ascending map number order. A busy mage loses the turn.
2. Manual orders, assigned casts and healing at rest come first. Under an ordered attack the rule comes first.
3. Offer affordable automatic book rows in number order. Keep sight, allegiance, reach and the ordered victim.
4. Offer at most 20 targets per row, nearest first. Keep the ordinary patient. A downed enemy shows 0 or less.
5. Leave out targets the area check refuses, ordered ones too. An unlisted pair is reported and spends nothing.
6. A pass keeps the same draws and world hash. An empty list skips the call.
7. One call a tick, 24576 steps and 16384 visits of units and cells. Report a repeated failure once.
8. Both games accept the two examples. The starter reserve applies only to attacks the script asks for.
9. A saved fight resumes with the same decisions and world hash under the same mod.

## Code

| kind | its one builder | change |
|---|---|---|
| script | `eventSpec`, `scriptLimits.check`, `provider.bind` | frozen rows and targets, pair answer, refusal and trace |
| decision | `rules.Calls.Ask`, `ruleUnit` | separate allowance and shared unit fields |
| party turn | `World.walkUnits`, `World.liveMainHeroes` | pick the mage for this walk |
| book | `World.bookCastRow`, `World.castBeginRefusal` | offer payable rows with eligible targets |
| target | `World.chooseAutoTarget`, `World.summonsNow`, `World.autoChoiceSees` | collect ranked choices with shared sight |
| support | `World.visitSupport`, `World.trySupport` | collect from the same levels and patient selection |
| area | `World.unsafeArea`, `World.positiveAreaScore`, `World.cellLayerOccupants` | drop unsafe targets, read the bodies on a cell from one list per decision |
| cast | `World.stepAutoCast`, `World.startUnbidden` | try the rule before support using the ordinary order |

## Proof

| test | rules |
|---|---|
| `TestCastRuleSharesAutomaticChoices` | 1, 2, 3, 4, 5, 7 |
| `TestCastRuleSparesFriendsAndHealsFirst` | 2, 5, 7 |
| `TestPassingCastRuleKeepsDrawsAndHash` | 1, 6 |
| `TestCastRuleFightStaysEqualThroughSaveAndLoad` | 3, 7, 8, 9 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 7 |
| `TestTheCanonicalWorldsFieldSetsArePinned` | 6 |
| `TestAutoCastHealsInReachAndPausesAfterBless` | 4 |
| `TestSelectedAreaScoreKeepsTheAttackTarget` | 3, 5 |

Release tests at the release: `TestReleaseModBodyLeavesWorldAndSaveUnchanged`,
`TestReleaseAutoCastLevelsSurviveSAVEAndColdLOAD`.

## Open debt

- none
