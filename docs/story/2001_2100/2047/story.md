# A mage starts his gesture when the cast begins, and the cast sounds once

## Result

A mage, a casting creature or a reader of a scroll now starts the casting gesture the moment the cast is accepted,
and the spell leaves during it. Before, the caster stood still through the whole preparation and made the gesture
only after the spell had left. The cast sound now comes once, at the moment of the gesture that the caster's figure
sets. Creatures used to give it twice. When the spell takes effect has not changed.

## Authority

- `MAGIC-CASTANIM-029`, `MAGIC-TELEPORT-371`, `MAGIC-695`, `ANIM-147`: the first game's admission message and its run.
- `ANIM-313`: a mage's weapon spell is such a cast, a fighter's is not; a message inside a live run is dropped.
- `ANIM-314`, `VIDEO-SFX-019`: the message itself makes no cast sound; the run's hook does, `ANIM-STATE-023`.
- `ANIM-135`: a turn or a move replaces a live run.
- `R2-ENGINE-543`, `R2-ENGINE-704`, `R2-ENGINE-705`, `R2-ENGINE-901`, `R2-ENGINE-4319`: the same for the second game.
- `DIV-501` closes; `DIV-6862` and `DIV-6863` open.

## Rules

1. When a book, scroll or mage's weapon cast is admitted, the caster's run starts in that tick.
2. When the caster must turn, end a step or wait for mana first, the run starts then, once, wherever the target goes.
3. The run is the figure's attack list, one picture per tick, whatever the charge; a figure without a list has none.
4. The cast sound comes once, on the picture the figure's data names; the release adds no sound.
5. A cast admitted inside the run of a cast or a blow has no gesture and no sound; that run and its missile go on.
6. When the caster turns, steps, strikes or dies, his run ends, and a sound not yet made is not made.
7. A save is taken at any tick of a run, also under a Stone Curse; after LOAD it goes on, a past sound stays past.
8. A second game's Teleport sounds where the cast began, a first game's at the caster.
9. A refused cast has no gesture and no sound; simulation steps, draws and hashes do not change.

## Code

| kind | its one builder | change |
|---|---|---|
| step report | `pkg/sim/step.go` Report | the casts admitted in the step |
| admitted cast | `pkg/sim/orderstate.go` CastWindUp | one reader for book, scroll and weapon casts |
| attack run and its hook | `pkg/game/world.go` advanceSwings | a cast's run and sound beside a blow's |
| cast run | `pkg/game/spellbolt.go` beginCastRun | class list as length; charge scaling and floor removed |
| delayed sounds | `pkg/game/spellsound.go` advanceSpellSoundCues | the caster's part removed |
| saved run | `pkg/game/actionvisual.go` SnapshotCastRun | the spell; an old row without it is silent |
| game difference | `pkg/game/gamefiles.go` | where a Teleport sounds |

## Proof

| test | rules |
|---|---|
| `TestTheManualSpellbookPathReleasesOneFireArrowAndStartsOneSwing` | 1 |
| `TestTeleportSoundOfEveryCastPath`, `TestACastReportsItsStartOnce` | 1, 2 |
| `TestABookCastPlaysTheCastersOwnAttackRun`, `TestACastRunIsTheClassAttackList` | 3 |
| `TestOneFireBallCommandProducesOneSoundLifecycle`, `TestAReleaseStartsNoRun` | 4 |
| `TestWeaponCastAnimationUsesAttackDelayOnceAtSpellRange` | 4 |
| `TestACastInsideALiveRunIsDropped` | 5 |
| `TestAStepEndsACastRun`, `TestBookAnimationSoundDropsWhenTheCasterDiesBeforeAttackDelay` | 6 |
| `TestALoadedCastRunKeepsItsPlace`, `TestResidueCarrierLossControls`, `TestStoneDrawUsesFacingAndCanonicalPosition` | 7 |
| `TestTeleportSoundCell`, `TestTheTeleportCasterProfilesAreGameData` | 8 |
| `TestARefusedCastAndAudioDisabledWorldStaySilent` | 2, 9 |

Release tests at the release: `TestReleaseSharedAudioDelivery`, `TestReleaseSecondGameHeroTeleportScrollSounds`.

## Open debt

- `DIV-6862`: where a second-game fighter's weapon spell sounds is unread; it sounds at the release, as before.
- `DIV-6863`: a strike loaded inside a live cast run replaces it, while the original drops the strike's message.
