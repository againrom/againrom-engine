# A mission save with no fog starting state still loads

## Result

An original mission save whose fog record holds the run list but no starting-state value now loads. The first
run is unexplored, the second explored, and the two alternate, as in the original. Before, the engine refused
such a save. The other answers of the two research landings need no build: the engine already does them, they
rest on the server, or they have no High or Medium rule the engine contradicts.

## Authority

- Epic 134 batch from the answers of two landed research experiments, knowledge tag k643.
- `R2-ENGINE-4601` (High for the EN block, RU by the masked table): the fog getter default for `FirstState` is 0.
- `R2-ENGINE-4602` (High / Medium): the speed default is the running speed. Not built; see DIV-6589.

## Rules

1. When a mission save has fog runs and no `FirstState` leaf, the first run is in state 0.
2. When `FirstState` is present but not an integer, the save is still refused.
3. When the fog runs do not cover the grid, or a run is negative, the save is still refused.

## Code

| kind | its one builder | change |
|---|---|---|
| fog plane from a save's runs | `originalFogPlane` in `pkg/game/savapplication.go` and `(*File).Fog` in `pkg/formats/sav/fog.go` | an absent `FirstState` reads as 0 in the two existing readers; no new decoder |

## Proof

| test | rules |
|---|---|
| `TestStateLeafReadRawFog` | 1, 2 |
| `TestApplicationOriginalFogDefaultsMissingFirstState` | 1 |
| `TestApplication1170RejectsMalformedOriginalRunsBeforeAllocation` | 3 |

Release tests at the release: none.

## Open debt

- DIV-6589: a save with no `GameOptions/Speed` keeps the running speed in the original; the reader has no running speed.
- Server-only rules (map rotation, warnings, arena reset, hero return) have no engine server path.
- Unknown or Medium answers without a rule: see the table in the review notes.
