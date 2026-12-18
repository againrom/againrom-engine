# The mod Spells page shows spell damage as its formula

## Result

The Spells page of the mod window shows damage as the formula the game uses, not as one text.
Power is school skill plus Mind less 30, held to 0..255. The factor k is power / 30 + 1. A cast
rolls from the base least times k to the base most times k, each cut to a whole number.

The page has one field for each base column, read-only lines with a help for the fixed 30, 30 and 255,
and a line with the damage at the skill sums 30, 60, 100 and 130.
The fields write the existing damage pair of the spell row, so no new key is added.

A mod without edits plays as before. Both games follow it.

## Authority

- Owner: «урон это некая формула с параметрами; надо ее раскладывать и давать править параметры».
- Claims MAGIC-POWER-004 and MAGIC-CEIL-013: power is skill[school] + Mind - 30, floored at 0.
- Claim MAGIC-DMG-005: base is trunc(min * f), spread is trunc(max * f) - base, f is power/30 + 1.
- Claims R2-ENGINE-020 and R2-ENGINE-2230: the second game has the same power term and the same f.
- DIV-2221: power is held to 255 here, to 100 in the original. No new divergence row.
- The original fixes the 30 and the 30, so the mod file has no key for them. The per-power factor
  is the damage_factor table and the power table of the file, shown as a note and edited there.

## Rules

1. The page lists the least and the most base damage as two fields, each with a help and the game's number as hint.
2. A field typed alone writes the pair whole: the other column takes the game's number, kept in order.
3. The result line equals the damage a cast rolls at that power under the mod's columns, ratio and tables.
4. A spell with no damage pair shows the two fields and no formula lines.

## Code

| kind | its one builder | change |
|---|---|---|
| spell row writer | `setSpellRowField` | damage_min and damage_max replace the single damage text |
| page fields | `spellFields` | `spellDamageFields` adds the formula lines |
| cast damage | `sim.SpellDamagePair` | reused through `mapload.ModSpellDamage` and `sim.SpellPowerOf` |
| words | `pkg/words/text/{en,ru}/strings.toml` | field names and help |

## Proof

| test | rules |
|---|---|
| `TestModSpellDamageFollowsTheFormulaAtEachSkillSum` | 3, 4 |
| `TestWriteSpellsMakesTheWindowsEdit` | 1, 2 |

## Open debt

- The power and damage_factor tables have no page fields; they stay in the file.
