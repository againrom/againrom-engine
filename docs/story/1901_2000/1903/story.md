# A first-game curse provokes its victim, P offers one hero, and a Summon Group's saved cell is zero

## Result

In the first game a hostile spell that lands on a unit without taking health, such as Curse or Slow, now makes the
victim remember where the caster stood and turns both sides hostile, as a damaging spell does; a defensive spell
does not. In the second game the collect key offers only the first selected hero; when that hero finds no sack in
reach, nobody goes, even if another selected hero could reach one. A second-game Summon's group is saved with an
empty commanded cell, as the original's record holds. Twenty more recorded differences are narrowed and three closed.

## Authority

- Owner: «Запусти свежий проход» and «Implement in big batches»; knowledge k606.
- `MAGIC-643` (High / Medium), `AI-650` (amended), `AI-1276`: DIV-1247 built for the first game and narrowed.
- `R2-ENGINE-3605` (High for the sender, Medium for the walk order): DIV-4488 and DIV-4882 narrowed.
- `R2-ENGINE-3611` (High in EN, Medium in RU): DIV-4907 built and closed.
- `SESSION-126`, `R2-ENGINE-3647`, `R2-ENGINE-3650` (Medium for the outcome): DIV-5246, DIV-5097, DIV-4622 closed.
- The other rows, skipped rows and fail-on-base lines: `review/story1903-div-fresh-answers/RESULT.md`.

## Rules

1. When a first-game non-Defensive point spell lands, its victim remembers the caster and both sides turn hostile.
2. When a first-game Defensive point spell lands, no blow hook runs for it.
3. When P is pressed in a second-game mission, only the first member the collect test admits is offered.
4. When that member's search finds no sack, nobody's order changes.
5. When a second-game Summon builds its Group, the Group's commanded cell is 0 and its gate 1.

## Code

| kind | its one builder | change |
|---|---|---|
| point tail | `pkg/sim/itemattribution.go:50` `pointAttribution` | runs the blow hook under `pointTailHook` |
| blow hook | `pkg/sim/world.go:2904` `flipOnBlow` | unchanged; the point tail calls it |
| game rules | `pkg/sim/gameprofile.go:377` `newGameProfile` | the first game's `pointTailHook` |
| collect key press | `pkg/game/world.go:3823` `grab` | offers one admitted member |
| collect member test | `pkg/sim/sackpickup.go:111` `collectTaker` | read through `SackCollector` |
| Group words | `pkg/sim/groupwords.go:152` `setGroupWords` | `rowGuardSetter` writes the commanded cell 0 |
| divergence row | `docs/divergences/*.md`, `docs/DIVERGENCES-CLOSED.md` | 23 rows narrowed, 4 closed |

## Proof

| test | rules |
|---|---|
| `TestFirstGamePointSpellWithoutDamageRunsTheBlowHook` | 1, 2 |
| `TestSecondGameCollectKeyOffersOnlyTheFirstAdmittedMember` | 3, 4 |
| `TestSecondSummonGroupTakesTheGuardSetter` | 5 |

Release tests at the release: none.

## Open debt

- A first-game Building swing start and invisibility wait for structure owners in the first-game World (DIV-5582).
- The second game's point tail and the token-body callees stay unread (DIV-1247).
- A cast released at a deleted target stays Unknown (DIV-3269).
