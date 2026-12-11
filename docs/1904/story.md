# A new second-game character file keeps its skill experience; invisibility survives a swing at an ownerless victim

## Result

In the second game a character created for multiplayer is now written with the trained skills' experience and the
header flag the original writes, so the file carries the hero's skill levels from the start. In the second game an
invisible unit that swings at an ownerless unit or building stays invisible, and one that walks up to a building
stays invisible until its swing at an owned building. Forty-one more recorded differences are narrowed and one closed.

## Authority

- Owner: «Запусти свежий проход» and «Implement in big batches»; knowledge k607.
- `R2-ENGINE-3730` (High; Medium for the experience values): DIV-5241 built and narrowed.
- `R2-ENGINE-3769`, `R2-ENGINE-2211` (High; Medium that a Building order reaches the swing): DIV-5582 built.
- `R2-ENGINE-3727` (High): DIV-4977 closed, the engine matching.
- `R2-ENGINE-3726`, `R2-ENGINE-3766` (Medium for the count-0 draw): DIV-4568 narrowed; the planner result matches.
- The other rows, skipped rows and fail-on-base lines: `review/story1904-div-left-answers/RESULT.md`.

## Rules

1. When a second-game character is accepted, its file holds A +0x2d 1 and the experience of each generated skill level.
2. When a second-game swing starts at an ownerless unit or structure, the attacker's invisibility keeps running.
3. When a second-game swing starts at an owned victim, the attacker's invisibility ends on the next update.
4. When a second-game unit walks to a structure it attacks, its invisibility keeps running.
5. In the first game a swing at a unit victim ends the attacker's invisibility on the next update, as before.

## Code

| kind | its one builder | change |
|---|---|---|
| character file record | `pkg/game/characterstore.go:168` `secondCharacterRecord` | A +0x2d and E skill experience |
| generated hero | `pkg/game/chargen.go:608` `generatorParty` | unchanged; read by `generatedSkillXP` |
| blow rules | `pkg/sim/combat.go:1083` `secondGameBlow` | `swingHiding` row of `swingHidingRules` |
| swing start | `pkg/sim/combat.go:655` `advanceAttack` | asks the rule's `swing` body |
| invisibility end | `pkg/sim/effect.go:68` `endHidingNextUpdate` | unchanged |
| structure approach | `pkg/sim/structurecombat.go:32` `approachStructure` | keeps invisibility under the rule |
| divergence row | `docs/divergences/*.md`, `docs/DIVERGENCES-CLOSED.md` | 43 rows narrowed, 1 closed; 5 area files split under the ceiling |

## Proof

| test | rules |
|---|---|
| `TestNewSecondCharacterKeepsItsChoicesAtEntry`, `TestNewCharacterIsGeneratedStoredAndListed` | 1 |
| `TestSecondGameSwingEndsInvisibilityOnlyAtAnOwnedVictim` | 2, 3, 4 |
| `TestSwingStartEndsInvisibilityOnTheNextUpdate`, `TestInvisibleAttackerKeepsItWhileApproaching` | 3, 5 |

Release tests at the release: none.

## Open debt

- The RU strike's refusal of a non-mage Human against a flier waits for an owner decision (DIV-4768).
- The original's other character write sites wait for session hooks (DIV-5258).
- The map build's Self mark waits for the owner lookup by name and owner +0x2c (DIV-4446).
