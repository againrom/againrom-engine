# A kit choice for the companions of the test-play party window

## Result

In the first game's test-play party window, the gear row of each companion is now a choice. A card of Danath, Naira,
Fergard or Reniesta offers the starting kit, the monastery kit, the prisoner kit and the best gear. Brian and Rood
Glaen offer their own kit and the best gear. A kit is the equipment of one row of the game's character table, and it
replaces everything the companion wears. The choice is kept between runs, and a mission file may name the same values.

## Authority

- Owner: «Да, делаем»; a kit per role, as the original holds it in the Humans rows `_2` and `_3`.
- Claims: SESS-HERO-014, HERO-JOIN-120, 122, 125, 128.
- DIV-6447 to DIV-6451 hold the owner's choices.

## Rules

1. A card of one of the four hero families cycles the installed kits, then best, and offers no own kit.
2. When a character has one row, the gear box cycles own and best.
3. When a kit is chosen, the companion wears the ten cells of that row and nothing of what he wore.
4. When the choice is best, the gear is what it was before.
5. When an old profile holds a ticked gear box, the box reads as best.
6. When a mission file names a gear value, the mission opens with that kit; own is refused for a family character.

## Code

| kind | its one builder | change |
|---|---|---|
| party window row | `mod.GuestRows` in `pkg/mod/guestrows.go` | the gear row holds values |
| party window box | `testPartySpec` in `pkg/ui/editortestparty.go` | the box shows and cycles a value |
| companion build | `guestMember` in `pkg/game/modmission.go` | the kit cells enter as the row's cells |

## Proof

| test | rules |
|---|---|
| `TestPartyChoiceRowCyclesAndReadsOldTick` | 1, 2, 5 |
| `TestGuestKitRowName` | 1, 2, 3 |
| `TestPartyMemberKeysAreChecked`, `TestReleaseBestGearThroughTheGuestParty` | 4, 6 |

Release tests at the release: `TestReleaseBestGearFighter`, `TestReleaseBestGearMage` (rule 4).

## Open debt

- Rule 3 has no install-bound test: the kit cells are unproved against the shipped table (no install here).
