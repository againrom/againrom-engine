# Game profile columns one game sets are values both rows set

## Result

Five game profile columns only the second game set are now set by both game profile rows: trigger trace,
cell effect retime, session sack pass, session bless and the Diplomacy Settings silent column. The window no
longer tests the game itself, it reads the profile value. A mod or a first-game row can take each behaviour as
data. Both games behave as before.

## Authority

- Owner: architecture audit row 1 (arch-audit-977ce051); «Делай не спрашивай».

## Rules

1. Each column is named by its behaviour and is set in the rom1 row (off) and the rom2 row (on).
2. The Diplomacy Settings window carries the silent relation column (bit 4) when the profile says so.
3. Saves, hashed state and screens of both games are unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| game profile | `newGameProfile` in `pkg/sim/gameprofile.go` | rom1 sets the five columns off |
| silent column | `World.SilentDiplomacyColumn` | new profile value read by `diplomacyLayout` |

## Proof

| test | rules |
|---|---|
| `TestEveryBuildPathAnswersTheRecordedGameProfile` | 1, 3 |
| `TestReleaseFunctionKeysSaveLoadAndDiplomacy` | 2, 3 |

## Open debt

- The columns are still booleans; a data file row for them waits for the mod profile story.
