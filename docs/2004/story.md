# The first game's divergence rows carry the answers of the newest research on casting, scrolls and sound

## Result

The first game plays as before. The newest research confirms three behaviours and leaves two differences, each one
narrowed row. A commanded Heal at a full-health target is admitted and pays mana, a scroll with no spell effect is
consumed without a cast or a message, and the cast sound hook reads the drawn class. The cast segment count and the
scroll Teleport presentation tick differ and stay open.

## Authority

- Claim MAGIC-694: the cast admission has no health operand; its only refusal is mana.
- Claim ITEM-329: item-cast on a scroll with no effect or a first effect not of kind 41 calls nothing.
- Claim MAGIC-693: the cast-animation sound hook reads the AttackDelay of the drawable's current class record.
- Claim MAGIC-692: the segment count is the fine-unit raw-point to footprint-centre distance over 200 or 384.
- Claim MAGIC-695: a scroll Teleport is admitted on the admission tick without mana.
- Claims SAV-1680, HERO-271, AI-1322, SAV-1679 match or change nothing in the engine.

## Rules

1. A commanded Heal at a full-health target is admitted and pays mana (DIV-1655 narrowed).
2. A scroll whose effect list is empty or whose first effect is not kind 41 is consumed with no cast (DIV-5606).
3. The cast sound hook reads the class the swing hook reads (DIV-1654 closed).
4. Segment count and scroll Teleport timing keep the engine's values (DIV-2847, DIV-3331 narrowed).

## Code

| kind | its one builder | change |
|---|---|---|
| divergence row | `docs/divergences/*.md` by subsystem | DIV-1655, 5606, 2847, 3331 narrowed; DIV-1654 closed |
| knowledge pin | `knowledge` submodule | moved to k647 |

## Proof

| test | rules |
|---|---|
| `TestReleaseManualHealAtFullHealthHeroIsCast` | 1 |
| `TestItemCastEmptyOrNonSpellFirstEffectDropsItemWithoutCastingInBothGames` | 2 |
| `TestTeleportAnimationSoundReadsTheLiveCaster` | 3 |
| `TestReleaseTeleportBookAndScrollDrawAtDestination` | 4 |

Release tests at the release: none.

## Open debt

- Rows DIV-2847 and DIV-3331 wait for a run of the original; no BACKLOG item.
