# Each game states its sight, shroud edge and heal patients as values

## Result

Nothing changes for a player: fog, shroud, automatic healing, the Self mark, map pickups and cast recovery act as
before in both games, and the game state is the same. In the code each of these differences is a value that both
game rows set, read by the one routine that decides it. A third profile or a mod states whose bodies its fog
shows, its shroud edge or its heal patients by naming a value; no flag of one game selects code.

## Authority

- Owner: «Все пять по очереди»; this is the third of the five, on audit `pipeline/reviews/arch-audit-b5a71502.md`
  row 3 (K-352, K-448, method step 7): `relationSight`, `ShroudGradient` and `noHealArmReach` set by the second row
  only, and the unchanged one-row columns. Standing rule: the first game is a reduced second game.

## Rules

1. When a profile names a fog owner rule, the fog stamp admits other owners by that value's rule alone.
2. When a profile names a heal arm rule, the reach condition and the listed patient order follow it alone.
3. When a profile names a Self mark, pickup index or recovery byte rule, its routine follows that value alone.
4. When a game's files name a shroud edge, the shroud pass shades each quad by that value.
5. Every behaviour of both games stays as before; the hashed state does not change.
6. When code reads a converted column other than as its rule table's index, the archtest guard fails.

## Code

| kind | its one builder | change |
|---|---|---|
| game profile | `pkg/sim/gameprofile.go:388` newGameProfile, rows rom1 and rom2 | both rows set fogOwners, healArm, selfMark, pickupIndex, castRecovery |
| fog stamp owner gate | `pkg/sim/sight.go:449` fogRevealed, `fogOwnerRules` :464 | `relationSight` bool became `fogOwnOnly` / `fogOwnersByRelation` |
| heal arm takers | `pkg/sim/spell.go:2523` healArmRules, `healArmTakers` :2539 | `noHealArmReach` became `healArmHumanUnits` / `healArmNoUnit` |
| Self loop | `pkg/sim/selfmark.go:11` MarkSelfDiplomacy, `selfMarks` :30 | `selfMark` bool became `selfMarkNone` / `selfMarkComputerUnits` |
| pickup index write | `pkg/sim/sackpickup.go:54` pickupIndexWrites, read at `step.go:647` | `pickupKeepsIndex` became `pickupIndexStored` / `pickupIndexKept` |
| recovery byte | `pkg/sim/spell.go` castRecoveryBytes, castRecoveryRules | the rom1 row now sets `castRecoveryClamped` |
| mission screen | `pkg/ui/missionscreen.go:31` ShroudEdge, read by `shroudUniforms` (shroud.go:150) | `ShroudGradient` became `ShroudEdgeRamp` / `ShroudEdgeGradient`, set in both game files rows |

`healArmRules` is read by the automatic heal patient choice (`autoCastTargetWithin`), `inCombat`, `supportAllowed`,
`unsafeUnorderedArea` and the saved Group AI's stand-ground and swarm orders.

## Proof

| test | rules |
|---|---|
| `TestEachProfileColumnTakesTheOtherGamesValue` (new) | 1, 2, 3 |
| `TestProfileColumnsAreReadAsTableIndices` (new, archtest) | 6 |
| `TestShroudPassDrawsTheSpanRampThroughTheTable`, `TestMissionScreenIsEachGamesData` (field spelling only) | 4, 5 |
| existing fog, sight, autocast, heal, outpost, pickup and recovery tests in `pkg/sim` (two set `healArm` by its new spelling) | 1, 2, 3, 5 |

Release tests at the release: `TestReleaseFogStampAfterColdLoad`, `TestReleaseSecondGameMinimapMarks`,
`TestReleaseAutoHealing1191MenuNativeAndOriginalSave`, `TestReleaseGroupAttackKeepsAStafflessMageHealing`,
`TestReleaseMission90CastleMeetsViewTop`, `TestReleaseMultiplayerRouteFirstGame`,
`TestReleaseMultiplayerRouteSecondGame`, `TestReleaseAPickupWhoseSackWentCompletesAfterColdLoad`.

## Open debt

- `spellRow.armRows` and `durationWraps` stay second-row flags: each is read at several arm and duration sites and
  tests build rows by them; a value form waits for the spell row audit row "Second-game magic rows".
- `characterSounds` and the Diplomacy columns are data, not code choices: an empty sound set and the
  `firstGameDiplomacyColumns` fallback for a nil list; the fallback moves into the first game's row with the menu rows.
- `castPayTime` was already a value both rows set. Other one-row booleans of the profile stay outside this story.
