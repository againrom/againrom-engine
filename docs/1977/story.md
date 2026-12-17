# A hero keeps an armour's elemental damage after the armour comes off

## Result

When a hero takes off, or swaps for another non-weapon, an item whose effect gave the elemental damage
pair, and the weapon is unchanged, the pair stays and later blows still carry it. Until now the engine
rebuilt the pair from the items worn at that moment, so the element left with the armour. A weapon change
and a hero's first build keep the existing rebuild. Epic 134 question 53 (a stored item read against a
magic-volume budget) is already built (DIV-6375) and is not touched.

## Authority

- Epic 134 build group E3, question 49: the pair stays after the armour is removed.
- `R2-ENGINE-2975` (High / Medium): one slot holds the pair; an armour removal writes none of its bytes and
  the recompute keeps the slot. `ITEM-310`, `ITEM-323`: the same for both games; no routine re-walks worn
  items; a LOAD restores the triple.
- `R2-ENGINE-3588` (second game, High for its runs): the element stays after a helm is removed and SAVE and
  LOAD keep it; a sword changed for an axe gives kind 0.
- DIV-5067 narrowed: the weapon-change and class 11 or 12 sequences stay rebuilt.

## Rules

1. When a non-weapon item is taken off and the weapon slot is unchanged, the elemental pair and kind stay.
2. When a newly worn item has an elemental effect, that effect sets the pair, as before.
3. When the weapon slot changes or the hero is first built, the pair is rebuilt from the worn items, as before.
4. A skill raise with the worn items unchanged keeps the pair the hero holds.

## Code

| kind | its one builder | change |
|---|---|---|
| a hero's derived combat after an equip change | `mapload.ApplyRearmLoadout` through `data.Hero.Recompute` | the live pair joins the loadout as data (`mapload.KeepSecondaryDamage` decides, `mapload.ApplyKeptSecondaryDamage` applies) and wins under rules 1 and 4 |
| in-play equip reconcile | `mapWorld.rearm` in `pkg/game/world.go` | hands the previous worn items to the one `mapload.RearmWithLayers` as data, the `Previous` field of its existing `mapload.InitialEquipment` option; no second entry |

No other kind is touched: no save field, no command, no new decoder.

## Proof

| test | rules |
|---|---|
| `TestElementalArmourRemovalAndSkillRaiseKeepSecondaryDamage` | 1, 4 |
| `TestWeaponChangeRebuildsSecondaryDamage` | 2, 3 |

## Open debt

- DIV-5067 stays OPEN for the weapon-change order: a class below 10 weapon replaces the pair and a class 11
  or 12 weapon adds to it, and the weapon's own elemental bytes for a plain weapon are Unknown.
- Question 53 needs no build: the client's over-capacity flag has no consumer in the engine (DIV-6375).
