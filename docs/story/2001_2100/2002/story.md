# The first game's divergence rows carry the answers of the latest magic experiment

## Result

Five open divergence rows now state what the original does after the latest research: the body teardown that
removes a shield and a weapon, the cell word of a script-created caster, a poisoned unit that falls, the corpse
Control Spirit picks, and the mage with a short spell weapon. The game plays as before. Each row keeps one narrower
open question.

## Authority

- Claim MOVE-309: the teardown removes a non-zero shield and weapon without passing the cell or its claim.
- Claim UNIT-236: a script cast actor holds zero at offsets 0x1c and 0x3c after construction.
- Claim MAGIC-464: poison keeps lowering a fallen unit's health; the terminal action follows the death countdown.
- Claim MAGIC-539: Control Spirit matches a corpse by the packed cell word only, with no health test.
- Claims AI-462 and AI-673: a player mage of reach below 2 starts no attack from the executor's row 6.
- Claim AI-678: such a mage's engage loads no attack, so an attack order waits for a longer weapon (DIV-3722).
- Claims AI-1310 and AI-1311: no divergence row names them, no engine change.

## Rules

1. A body's footprint is recomputed at teardown by position, unchanged by shield or weapon removal.
2. A script-created actor has no cell-word state the engine could differ on; nothing is added.
3. A first-game staffless mage holds a player's attack order and begins it once a staff is worn.

## Code

| kind | its one builder | change |
|---|---|---|
| divergence row | `docs/divergences/*.md` by subsystem | DIV-2029, 5042, 5144, 5375, 3722 narrowed; no row added |
| knowledge pin | `knowledge` submodule | moved to k645 |

## Proof

| test | rules |
|---|---|
| `TestTeardownRecomputesTheFootprintOfAMoverAtRest` | 1 |
| `TestReleaseTeardownRecomputesTheLayeredCellUnderABody` | 1, 2 |
| `TestAStafflessMageHoldsAnAttackOrderUntilAStaffIsWorn` | 3 |

Release tests at the release: none.

## Open debt

- The rows wait for a run of the original; no BACKLOG item.
