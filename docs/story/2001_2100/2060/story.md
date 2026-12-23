# Any spell works on a weapon

## Result

A map maker can put any spell of the game on a weapon and it works. A bow with Blizzard or Meteor Storm calls the
storm down where each shot lands, also on the shot that kills. Prismatic Spray fires from the one who strikes.
Control Spirit raises the one the weapon kills, on its owner's side; the mission still counts that death, and a
player's own hero does not rise. The map editor says beside each spell when it is cast, or that it helps the one
struck or does nothing.

## Authority

- Owner: Control Spirit is cast on the enemy at his death; Blizzard and Meteor Storm go off on every blow.
- Owner: the storm may hurt the wielder; no protection for him; the main use is a bow or crossbow.
- `DIV-7024`: the difference from the original, whose rule is `MAGIC-475` and `R2-ENGINE-1829`.

## Rules

1. When a blow or shot with Prismatic Spray lands, the wielder fires the whole spray at the struck unit.
2. When a blow or shot with Blizzard or Meteor Storm lands, a whole storm starts at the struck unit's cell.
3. Two landed blows give two storms, and each runs to its end.
4. The killing blow casts the spells of rules 1 and 2 as well; a miss does not.
5. When a blow or shot with Control Spirit kills, the killed one rises at once on the wielder's side.
6. The kill pays experience and drops loot once, before the body rises; a body that cannot rise stays a body.
7. A blow with Control Spirit that does not kill is an ordinary blow, and a mage with such a weapon strikes.
8. Every other spell on a weapon works as in the original.
9. The spell list of a weapon in the editor says when a spell works otherwise than on a wounding blow.
10. The item card says that Control Spirit is cast on the one the weapon kills.
11. SAVE and LOAD keep a running storm, a spray in flight, the raised ghost and the weapons.
12. The raised one is a new unit in both games, and the mission counts the killed one as dead.
13. The killed one gives his death cry once, at his place, in the step of the blow.
14. A player's own hero does not rise: he falls as from any blow, with the defeat or the network return.

## Code

| kind | its one builder | change |
|---|---|---|
| weapon spell landing | `pkg/sim/spell.go` weaponSpellApply | the spray and Control Spirit land here too |
| spell arm | `pkg/sim/spellarms.go` spellArm | the blows that cast the spell, as data |
| raise of a body | `pkg/sim/controlspirit.go` raiseCorpse | shared by the book cast and the killing blow, which gives a new id |
| death cry | `pkg/ui/sound.go` stepSound | fed by the step's report of the fallen |
| spell choice of a recipe | `pkg/game/mapinspectionchoices.go` castSpellChoices | states the use on a weapon |
| item card | `pkg/game/iteminfo.go` castWeaponInfoLines | one line for Control Spirit |

## Proof

| test | rules |
|---|---|
| `TestAWeaponSpellLandsOnTheBlowsItsArmNames` | 1, 2, 3, 4, 5, 6, 7, 12, 13, 14 |
| `TestWeaponSpellApplyFiresPrismaticSprayForTheRider` | 1 |
| `TestTheFightersRiderStopsWhenThePhysicalBlowCrossesMinusTen` | 8 |
| `TestReleaseWeaponSpellsOfAModPlaySaveAndLoad` | 1, 2, 5, 9, 10, 11, 13 |

Release tests at the release: `TestReleaseWeaponSpellsOfAModPlaySaveAndLoad`.

## Open debt

- none
