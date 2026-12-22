# A support mage heals the wounded it can reach, rests its blessings, and outposts wait for a free cell

## Result

A mage on automatic support now heals the first wounded companion it can reach, instead of picking one
too far away and healing nobody. After a blessing is begun on a unit, the mage leaves that unit without
another blessing or haste for 20 ticks and turns to the next one. A monster that comes back to an outpost
on a session or a second-game map no longer appears on some distant free cell when its own cell is taken:
it stays away and tries again on a later pass.

## Authority

- Owner (chat): «Автолечение союзника ИИ-магом ... В оригинале маг выбирает раненого в пределах
  досягаемости.» «Пауза баффов после Bless. В оригинале маг не накладывает Bless и Haste на цель 20 тиков
  после Bless.» «Вернувшийся член аванпоста. Если рядом нет свободной клетки, мы ищем по всей карте, а вроде
  бы нужно сдаваться».
- `R2-ENGINE-1793`: the support walk keeps candidates within Heal's reach; `R2-ENGINE-1200`, `R2-ENGINE-349`:
  Bless and Haste pass a unit whose last prepared cast is Bless within 20 ticks; `R2-ENGINE-1143`: the
  one cast preparer writes that mark on its target.
- `R2-ENGINE-531`, `R2-ENGINE-1818`: the positioning search fails and the member is not registered.
- Replaces rule 3 of story 1791 (nearest free cell). DIV-3006, DIV-3009, DIV-5184, DIV-5301 narrowed;
  DIV-6118 opened. Evidence and the open questions: `review/story1897-ai-mage-outpost/RESULT.md`.

## Rules

1. When the support level heals a companion, it is the first wounded candidate within Heal's reach.
2. When a Bless was prepared at a unit at most 20 ticks ago, the Average level casts neither Bless nor Haste at it.
3. When a world with such a mark is saved and loaded, the pause holds to the same tick.
4. When an Outpost member's search finds no free cell, the member does not come back on that pass.
5. When the cell frees and the Group is empty, the member comes back on its own cell.

## Code

| kind | its one builder | change |
|---|---|---|
| heal target picker | `pkg/sim/autocastsetting.go` `firstHurt` | reach test chosen by the pick rule's `patient` |
| cast reach test | `pkg/sim/spell.go` `withinCastReach` (`reachChoice`), `castReachOf` | reach of a rule taken out of `attackRange` |
| buff picker | `pkg/sim/autocastsetting.go` `supportPicks`, `autoCastTiers` | tier data `blessPaused` |
| cast preparation | `pkg/sim/spell.go` `queueBookCast` | writes the target's Bless mark (`notePreparedCast`) |
| byte form section | `pkg/sim/formwrapper.go` `formWrappers`, `blessmarkbinary.go` | form 152 `BLM1`, live marks only |
| Outpost return placement | `pkg/sim/outpost.go` `recreateOutpostMember` | `secondPlacement` alone, no nearest free cell |

## Proof

| test | rules |
|---|---|
| `TestAutoCastHealsInReachAndPausesAfterBless` | 1, 2, 3 |
| `TestOutpostMemberWithNoCellStaysAway` | 4, 5 |
| `TestSessionOutpostsReturnAMemberOnlyOnceItsCellIsFree` | 4, 5 |
| `TestTheCanonicalWorldsFieldSetsArePinned`, `TestTheByteFormAndItsDigestAreTheOnesAlreadyPinned` | 3 |

Release tests at the release: none.

## Open debt

- The protections' Bless check, the melee mage's slots, the book of a mana creature without the mage bit,
  and the Outpost's spread and bones delay in the first game wait for research (RESULT.md questions).
