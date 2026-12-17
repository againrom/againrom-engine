# A map script measures distance on byte cells, as the original does

## Result

A map author can place the centre of a distance test anywhere, even past cell 255. A script test of how far a unit is
from a point now reads that point as the original does: each coordinate is cut to its low byte before the distance is
measured, so a centre at 512 counts as 0. Shipped maps keep every authored coordinate below 256, so no shipped mission
changes. Only a map or mod that writes a larger coordinate sees the difference, in both games.

## Authority

- Owner: epic 134 question 110, whether a script's centre coordinates are kept at full width or cut to one byte.
- R2-ENGINE-4150 (High for the helper): the distance routine masks both coordinates of each cell to a byte, then returns
  the larger of the two absolute differences, 0 to 255. Checks 3, 6, 7, 15 and 16 call it.
- TRIG-DIST-014: the same helper in the first game, Chebyshev. Its byte-width clause stayed open until R2-ENGINE-4150.
- Dropped from group E4 after checking main: question 70 (a rate-one diagonal step has stride 0 and the unit stays
  centred, built by story 1115 with MOVE-200, test stride1115) and question 129 (one occupant per layer in a cell
  record, deliberately not capped in a blast: DIV-055 stays open by an earlier owner-reviewed decision).

## Rules

1. When a script check measures a distance, every coordinate is taken as its low byte first, in both games.
2. The limit check, the nearest-unit check, the unit-to-unit check and the item-holder check all do the same.
3. The answer is still the larger of the two differences, 0 to 255, and a dead or absent unit still answers 255.
4. A coordinate below 256 behaves exactly as before.

## Code

| kind | its one builder | change |
|---|---|---|
| script distance | `pkg/sim/script.go` scriptDistance | masks all four coordinates to a byte; every distance check already calls it, the item check no longer masks at its call site |

## Proof

| test | rules |
|---|---|
| `TestScriptDistanceReadsEveryCoordinateAsAByte` | 1, 2, 4 |
| `TestACheckDistanceOfACentrePast255MeasuresItsLowByte` | 1, 3 |

Release tests at the release: none.

## Open debt

- A run of the original with a centre past 255 would turn the High reading of the helper into an observation. No
  shipped map reaches it (TRIG-CHECK-054, widest authored coordinate 130).
