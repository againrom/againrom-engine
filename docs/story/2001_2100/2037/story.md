# Spell range on guard duty and the last attacker

## Result

In the second game, a mage standing ground can pick an enemy within the selected spell's range.
If the mage lacks mana, the weapon determines how far the mage can reach.
Mission saves carry the autocast choice in the unit's own command.
A blow from a fighter without a player clears the previous attacker's claim to the kill.

## Authority

- DIV-5139 applies the first game's rule where evidence for the second leaves a gap.
- AI-641, AI-801, AI-869 and UNIT-225 cover first-game misses and the limits of the store census.
- R2-ENGINE-2967 and R2-ENGINE-3572 separate the attacker store from the two directions of hostility.
- R2-ENGINE-4025 and R2-ENGINE-4830 identify the definition gate and the null store beyond it.
- R2-ENGINE-772 identifies the kill credit reader.
- R2-ENGINE-1142 and R2-ENGINE-2995 identify the selected spell byte and the observed writers.
- R2-ENGINE-4874 identifies Ctrl+A and the per-unit message. DIV-2949 governs mixed selections.
- R2-ENGINE-2996 gives the scoring mage's range at Medium confidence.

## Rules

1. In ROM2 an ownerless attacker clears only the credit source. A missing definition preserves credit and relations.
2. With two players, a normal swing can turn both hostile and replace the last attacker even at zero damage.
3. Ctrl+A sets or clears autocast for the selected local casters that know the spell.
4. ROM2 mission records restore the selection and save its current value, including a cleared selection.
5. In ROM2 a mage with enough mana uses the selected book spell's range for Guard and Stand Ground.
6. With no payable selection or no mage bit, the scorer uses weapon reach. ROM1 group scoring keeps weapon reach.
7. Stand Ground rejects a target beyond that range. Guard still ranks it with a distance penalty.

## Code

| kind | its one builder | change |
|---|---|---|
| hit reaction | `World.flipOnResolvedBlow` | check `sourceHasDefinition` under the second game's blow rule |
| kill credit | `World.resolveDamageAttribution` | use `Entity.clearKillCredit` for the null source |
| autocast choice | `Viewer.toggleAutocast` through `sim.Autocast` and `World.applyCommands` | reuse `Entity.AutoSpell` |
| Unit command input | `sav.readUnitCommand` through `admitOriginalActorRegistry` | read +0x78 from the 184-byte block |
| Unit command output | `secondCommands` through `sav.CommandKeep.write` | overlay the live byte outside the creature slots |
| attack range | `World.attackRange` via `attackReachRules` and `World.attackSpell` | check the mage bit, book and `bookAffords` |
| group target score | `World.candidateCost` | use that range for the member's preference row and distance |

## Proof

| test | rules |
|---|---|
| `TestEverySwingWritesTheLastAttacker`, `TestAttributionClearAndRetainWritersAreShapeSpecific` | 1, 2 |
| `TestQuietSessionBlowSkipsTheHookForAComputerAttackerOnAPlayer` | 2 |
| `TestCtrlATogglesAutocastForTheWholeSelection` | 3 |
| `TestSecondCommandSavesTheSelectedBookSpell`, `TestSecondUnitAndPlayerRecordsOnlyRoundTrip` | 4 |
| `TestGroupScoresUseTheSelectedBookRange` | 5, 6, 7 |

Release tests at the release include `TestReleaseSecondMissionNamedSaveContinuation`
and `TestReleaseSecondGameLoadedSpellBehavesAsBeforeSave`.

## Open debt

- DIV-5139 needs original miss and absorption paths through the gate and a play source of an ownerless attacker.
- DIV-5373 needs evidence for computer units in the client table. No automatic selection writer was inferred.
- DIV-4779 keeps the candidate's preference column on weapon reach pending evidence for the other range calls.
- DIV-6763 through DIV-6772 unused.
