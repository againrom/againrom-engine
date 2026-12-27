# Fighters learn from misses and wounds

## Result

A mod can give fighters experience for a miss or a wound they survive in either game.
The player sets each share separately in the starter.
The author can check which mod supplies the rule and see how much experience each decision gives.
Without the rule, combat and saves stay unchanged.

## Authority

- Owner: «сложные кастомные правила игры пишутся скриптами». Extend the script interface in both games.
- Owner: «если это не усложнит игру, а лишь расширит апи, я согласен». Keep ordinary play and the editor unchanged.
- `DIV-7850` covers the event. `DIV-7851` and `DIV-7852` cover the two experience awards.

## Rules

1. A human player's permanent fighter can train against a hostile computer enemy if both survive the weapon and spell.
2. A miss uses the primary roll. A wound uses health lost before the spell. A secondary wound replaces a miss.
3. Scale raw experience down to whole points before Mind, limits and reward checks. Use no extra draw.
4. Zero or a pass keeps ordinary play. A bad answer, failed call or exhausted budget does too.
5. The first 32 eligible blows per tick get 256 steps each. A repeat at the same line reports once.
6. Both games accept API 2. API 1 mods keep their original rules.
7. Check and launch reject broken declarations and unordered providers. Only the last ordered provider answers.
8. Network play and mission saves compare starter shares, the selected script and every import.
9. Check names the active provider and overrides. The trace shows each decision and actual experience gained.
10. A material edit cannot hide a change of script when resuming a mission.
11. API 2 accepts named functions at the top level. Check and launch reject nested functions and lambdas.

## Code

| kind | its one builder | change |
|---|---|---|
| mod admission | `mod.Fit`, `modrt.Load`, `mod.ResolveSettings` | admit both versions and mark all event providers |
| script | `loader.execFile`, `eventSpec`, `provider.bind` | checked modules, frozen inputs and a bounded call |
| mod match | `SetEntry.IncludeScripts`, `hashFile` | bind the executed files in load order to both comparisons |
| precedence | `mod.Merge` | one handler per event |
| rules | `rules.Rules`, `rules.Calls.Ask` | pass the decision to each world and count calls per step |
| fighter | `World.liveMainHero`, `skillMage` | use existing party membership and class |
| experience | `World.resolveBlow`, `xpRaw`, `World.awardSkill` | share the roll and award to the held weapon |
| launch and Check | `launch.Table`, `game.ModCheckLines` | trace switch and provider list |

## Proof

| test | rules |
|---|---|
| `TestTrainingSharesTheBlowAndItsDraws` | 1, 2, 3, 4, 9 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 4, 5, 6, 7, 8, 9 |
| `TestPracticeFightStaysEqualThroughSaveAndLoad` | 1, 3, 6, 8, 9 |
| `TestTrainingDigestIncludesExecutedFiles` | 8 |
| `TestMaterialSaveKeepsTrainingEntry` | 8, 10 |
| `TestTrainingRejectsCapturesBeforeFreeze` | 7, 11 |
| `TestTheExampleModRaisesTheSkillCapToItsDefaultAndToAGivenValue` | 6 |
| `TestLaunchTableFlagsCarryTheRows` | 9 |

Release tests at the release: `TestReleaseCurrentSkillClassOrdinaryBit`,
`TestReleaseModBodyLeavesWorldAndSaveUnchanged`.

## Open debt

- none
