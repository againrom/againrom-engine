# The first game's divergence rows carry the answers of the newest research on healing, floors and kill value

## Result

Open divergence rows now state what the original does after the newest research on healing, floors and kill value.
A computer creature placed on a map with no item equipped now keeps all its mana as its heal reserve, as the
original does. Everything else plays as before. Each row keeps one narrower open question.

## Authority

- Claim SAV-1675: a new game's human Player takes 50 percent by default, the same value the engine starts at.
- Claim UNIT-239: a placed unit's floor at the spawner's derive is its maximum mana; an equipped unit is Medium.
- Claim AI-1316: the escort heal compares the cost with mana and tests no range.
- Claim HERO-268: equipping or removing an item on a Human leaves its kill value unchanged.
- Claim MAGIC-682: the school training call precedes the per-spell arm; reaching the apply is Unknown.
- DIV-5604: the owner follows the researched spell-item answers; its test pins the equip refresh, so it stays.

## Rules

1. A new game's local party starts at the 50 percent heal setting.
2. A placed first-game computer unit wearing nothing has its maximum mana as heal floor; an equipped one keeps 95.
3. A hero's kill value is still refreshed by an equip or removal until an owner decision changes the pinned test.

## Code

| kind | its one builder | change |
|---|---|---|
| divergence row | `docs/divergences/*.md` by subsystem | DIV-1303, 2600, 007, 5604 narrowed; DIV-6628 added |
| mana floor of a unit | `manaFloor` in `pkg/sim/autohealing.go` | a bare placed unit reads 100 percent, by a profile flag |
| knowledge pin | `knowledge` submodule | moved to k646 |

## Proof

| test | rules |
|---|---|
| `TestHumanKillValueStaysStoredUntilItemRefreshInBothGames` | 3 |
| `TestAutoHealing1191CommandPercentagesAndSourceFloor` | 1 |
| `TestEscortHealFloorWithoutAPercentage` | 2 |

Release tests at the release: none.

## Open debt

- The rows wait for a run of the original; no BACKLOG item.
