# The trigger wizard casts a spell at a point or a unit in both games

## Result

A map author can make a trigger cast a spell from a chosen point at a point or at a unit in both games.
The trigger wizard lists both casts under Spells, with the starting point, the target, the spell and the power.
In the second game the spell is now chosen from the spell list, as in the first, and the starting point is named.
The cast at a point says that power 0 casts at power 99.

## Authority

- Owner: «чтобы в событии в действиях была возможность кастовать на точку или на отряд. Начало каста тоже можно
  выбрать. И силу каста»; «отряд» means one unit («Один юнит»).
- Claims TRIG-CAST-033 and R2-ENGINE-1741: action 21 casts from (p0, p1) at (p2, p3) with spell p4 and power p5,
  0 meaning 99. TRIG-CAST-033 and R2-ENGINE-1742: action 24 casts from a cell at a unit with spell and power.
- No DIV: both actions are the originals' own; no extended operation is added.

## Rules

1. The wizard's actions list, under Spells, offers the cast at a point and the cast at a unit in both games.
2. Each cast has four fields: From point, the target (At point or Unit), Spell, Power; each can be edited.
3. The spell slot of actions 21 and 24 reads as a spell in both games, so the wizard and the node fields list spells.
4. The cast at a point carries the hint that power 0 casts at power 99; the cast at a unit carries none.

## Code

| kind | its one builder | change |
|---|---|---|
| wizard preset | `pkg/scriptprofile/ops.go` `castCellPreset`, `castUnitPreset` | one preset each, used by both games' rows 21 and 24 |
| slot kind | `pkg/scriptprofile/slotkind.go` `SlotKind` | `castSpell` names the spell slot for both vocabularies |
| player words | `pkg/words/text/ru/strings.toml` | the cast at a unit reads «из точки в юнита» |

## Proof

| test | rules |
|---|---|
| `TestWizardOffersBothCastsInBothGames` | 1, 2, 3, 4 |
| `TestWizardPresetsJoinOperationRows` | 1 |

Release tests at the release: none.

## Open debt

- The engine casts action 24 at power 99 when its power is 0 (`scriptCastPower`); neither original does
  (TRIG-CAST-033, R2-ENGINE-1742). It waits for an owner ruling: fix the cast or record a DIV.
