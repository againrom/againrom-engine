# The second game's fog, session blows and group wake follow the movement and targeting landings

## Result

The second game now lights a party body's sight the moment it lands on a new cell, not at the next
refresh. In the Russian edition a monster's blow on a player's unit in a one-map session leaves no attacker memory
and no change of hostility. Any player's unit, not only the first player's, wakes a sleeping monster group nearby.
A walk to a cell off the map ends. The other answers of the two landings were already in the engine, and each open
part is a divergence row.

## Authority

- Owner: «открытых вопросов по второй игре, который нас отдаляет от фиделити»: one batch per research landing.
- Claims: R2-ENGINE-4396 and 4398 for fog; R2-ENGINE-4426 for the hit hook; R2-ENGINE-4425 and 2998 for the wake.
- Already built, checked at engine head: R2-ENGINE-4390, 4391, 4392, 4393, 4394, 4395, 4399, 4415 to 4424.
- DIV-074: the owner's visibility model, so R2-ENGINE-4417 (Medium) is not built; DIV-6419 is the CONFLICT row.

## Rules

1. When a second-game party body stands at the centre of a cell it did not light last, its sight lights that tick.
2. When a second-game party body is between two cells, it lights nothing before the refresh.
3. When a Russian-edition computer unit's blow or area record hits a player's unit in a session, no hit hook runs.
4. When another build or another pair strikes, or the map is not a one-map session, the hit hook runs as before.
5. When a unit of any player slot stands within two coarse cells of a computer group, the group is active.
6. When a second-game walk goal lies past the map edge, the walk ends instead of going on.

## Code

| kind | its one builder | change |
|---|---|---|
| fog stamp | `stampMoved` in `pkg/game/fog.go` | second-game rule `fogStampAtCentre` as profile data |
| blow hook | `flipOnBlow` in `pkg/sim/world.go` | `QuietSessionBlows` on `base.Profile` and `BuildRules` |
| group activity | `rom2ActivityMask` in `pkg/sim/rom2activity.go` | the owner test reads the participant words |
| unit walk | `walkToCell` and `Step` in `pkg/sim` | none; the give-up is pinned |

## Proof

| test | rules |
|---|---|
| `TestSecondGameFogLightsEachCellABodyLandsOn` | 1, 2 |
| `TestQuietSessionBlowSkipsTheHookForAComputerAttackerOnAPlayer`, `TestCorpseRulesBelongToTheSecondGameBuilds` | 3, 4 |
| `TestSecondGameActivityKeepsForceProximityAndDamageBranches` | 5 |
| `TestSecondGuardBlowAndTargetSurviveAColdLoad/off-map goal` | 6 |

Release tests at the release: none.

## Open debt

- DIV-6417 to DIV-6424: each names the part its claim leaves Unknown or Medium; DIV-6419 is the owner conflict.
- DIV-5634 and DIV-3093 carry the notice and cost-table answers; DIV-4182 carries the fog edit.
