# Second-game mission saves keep session words, cell events and footprints

## Result

A second-game mission loaded from its records alone and saved again keeps its session timer, diplomacy identity, flags,
turn counter and middle outcome word. Saved cell traps and teleports override the map's starting events, a cleared trap
included. Footprints, blocking planes, unresolved building references, embedded cell keys and bucket order survive.
Footprints then follow every move, so no left cell stays blocked. First-game saves and hashes stay byte-equal.

## Authority

- Owner: «вот вопросы, сперва проверить, затем доисследовать, затем внедрить».
- `R2-ENGINE-760`, `R2-ENGINE-761`, `R2-SESSION-312`: session timer, diplomacy owner, flags and counter.
- `R2-SESSION-019`, `R2-ENGINE-623`, `R2-ENGINE-628`, `R2-ENGINE-2131`: session layout and middle outcome word.
- `R2-ENGINE-759`, `R2-SESSION-310`: key-list P1/P2 overlay, embedded key and head-inserted bucket chains.
- `R2-SESSION-311`, `R2-ENGINE-676`, `R2-ENGINE-1212`, `R2-ENGINE-1221`, `R2-ENGINE-1532`: unresolved Building key.
- `R2-ENGINE-673`, `R2-ENGINE-758`, `R2-ENGINE-1213`..`1215`, `R2-ENGINE-1966`, `R2-ENGINE-2317`: footprints.
- `R2-SESSION-266`, `R2-ENGINE-1292`, `R2-ENGINE-1698`, `R2-ENGINE-1776`..`1779`: cell events.
- `DIV-5673`..`DIV-5678`: Medium/Unknown choices; `DIV-4171`, `DIV-4351`, `DIV-4352` closed.

## Rules

1. A mission keeps its loaded 48-byte session timer and advances start, stop, ticks and ms per turn.
2. A mission keeps a loaded diplomacy owner DWORD and emits a nonzero identity when fresh.
3. A mission preserves saved session flags 10356 and 10357.
4. A mission restores counter 10358..10361 separately from register 999 and increments it per turn.
5. A mission preserves the middle outcome DWORD at 10366.
6. A records-only load imports key-list P1 and P2 deltas even without world effects.
7. A records-only load keeps an unresolved nonzero Building reference at +0x0c and writes it back.
8. Ground (+0x2c) and air (+0x30) footprints survive, including footprint-only cells.
9. Dynamic bits 0x40 and 0x80 follow footprints, never occupants, and keep loaded planes until refreshed.
10. Saved cell events (+0x34..+0x39), zero included, override ALM events and drive teleport 0x17.
11. An unequal embedded cell key (+0x3a..+0x3b) survives load and save.
12. Entries inside a bucket keep head-insertion order with in-place overwrite.
13. First-game saves and simulation hashes stay byte-equal.
14. After a records load each move, refusal, redirect and removal leaves a unit only on cells it stands on or claims.
15. A cell entry takes its baseline before P1 gets 0x20; its deletion restores P1 and leaves P2.
16. A script event written after a records load creates its cell entry and its plane row with 0x20.

## Code

| kind | its one builder | change |
|---|---|---|
| SAV cell/session decode | `pkg/formats/sav/profile.go` `Profile`, `decodeCell`, `SessionState` | profile offsets |
| SAV mission write | `pkg/formats/sav/engine_form.go` `Profile.worldForm`, `terrainForm.write` | the same fields, chain order |
| World session import/tick | `pkg/sim/originalsession.go` `ImportOriginalSession`, `pkg/sim/script.go` `scriptPassObserved` | session extras, timer, counter |
| World cell records/planes | `pkg/sim/savedcellrecord.go`, `pkg/sim/savedcellplanes.go`, `pkg/sim/rom2missionsavebinary.go` | `syncFootprint` pass, `setActorCell`, entry data, R2M1 form |
| Mission import | `pkg/game/originalsave.go`, `originalcellrecords.go`, `originalcellplanes.go` | wire the fields |
| Mission save projection | `pkg/game/currentworldspatial.go`, `savstructureproject.go`, `savform.go` | `worldCellFootprints`, loaded planes |

## Proof

| test | rules |
|---|---|
| `TestSecondMissionSaveTimerPreservesAndAdvancesOnTurn`, `TestSecondMissionSaveDiplomacyOwnerRetainedAndFreshNonzero` | 1, 2 |
| `TestSecondMissionSaveSessionFlagsRoundTrip`, `TestSecondMissionSaveSessionCounterIndependentOfReg999` | 3, 4 |
| `TestSecondMissionSaveSessionOutcomeMidRoundTrips`, `TestSecondMissionSaveKeyListPlanesWithoutEffects` | 5, 6 |
| `TestSecondMissionSaveUnresolvedBuildingKeySurvives` | 7 |
| `TestSecondMissionSaveIndependentFootprintsAndFootprintOnlyCells` | 8 |
| `TestSecondMissionSaveDynamicBlockingBitsFollowFootprintsAndLoadedPlanes` | 9 |
| `TestSecondMissionSaveCellEventOperationOverridesALMIncludingZero`, `Power`, `SourceXY`, `DestinationXY` | 10 |
| `TestSecondMissionSaveUnequalEmbeddedKeySurvives`, `TestSecondMissionSaveBucketChainOrderFollowsHeadInsertion` | 11, 12 |
| `TestSecondMissionRecordsOnlyRoundTripAllRowsAndFirstGameUnchanged`, `TestEveryBuildPathAnswersTheRecordedGameProfile` | 13 |
| `TestSecondMissionSaveRedirectedStepsLeaveNoFootprint`, `TestSecondMissionSaveMidStepRecordsClearTheAbandonedCell` | 14 |
| `TestSavedFootprintsFollowWalkingWideAndFlyingUnits`, `TestSavedFootprintsFollowEveryPositionWriter` | 14, 15 |
| `TestSecondMissionSaveScriptEventAfterLoadGetsItsPlaneRow`, `TestSavedEventWriteCreatesItsCellEntry` | 16 |

Release tests at the release: `TestReleaseSecondMissionSave`, EN and RU records-only resaves of original mission saves.

## Open debt

- `DIV-5673`: use of the loaded timer frequency across turns is Medium.
- `DIV-5674`: the RU receiver and alternate +2 paths of Session+0xa4c are Medium.
- `DIV-5675`: runtime use of an unresolved Building reference at +0x0c is Unknown.
- `DIV-5676`: the original's interrupted-step paths are Medium; a dropped claim is cleared by the next pass.
- `DIV-5677`: full play-path survival of cell events and teleport power/source inertness are Medium.
- `DIV-5678`: reach of the Session+0xbe10 detector and effects of an unequal embedded key are Unknown.
