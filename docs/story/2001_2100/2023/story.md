# A town save never refuses over the party's state

## Result

A town save no longer stops when a hero's damaged history does not validate, when a hero's two
lists of the pack disagree, when two heroes hold one item with different counts, or when the
heroes' loads disagree on the auto-healing setting. The save is written from what the heroes carry
now and loads back. A hero who comes back from a mission in a state the loaded save cannot hold no
longer costs the other heroes the bytes that save kept for them. Saves that worked keep their bytes.

## Authority

- Owner ruling: every save point writes SAV; a field is written from the current state, then an
  evidence rule, then the loaded document, then a constructor value; a field with none is engine debt.
- DIV-6679 (amended): a history that does not validate is left out of the whole town save.
- DIV-6690 (amended): the retained record is kept per member. DIV-6692 pack views; DIV-6693 shared
  identity; DIV-6694 auto-healing percentage.

## Rules

1. When a member's native history does not validate or a source load contradicts it, the town save writes without it.
2. When a member's ordered stacks and carried items disagree, the town save writes the carried items as the pack.
3. When two places share an identity with different values, the later place takes a minted identity and both write.
4. When the members' loads disagree on the auto-healing percentage, the first member in party order decides.
5. When a returned member does not bind to the loaded document, only that member loses its retained record.

## Code

| kind | its one builder | change |
|---|---|---|
| current-state member | `pkg/game/originalcity_current.go` currentCityMember | replaces the load-only rule; history and pack added |
| town SAV document | `pkg/game/currentsave.go` ExportCurrentSave / currentCityDocument | town party made current once, before shop settle |
| town SAV Human | `pkg/game/currentsave.go` applyCurrentCityHuman | reads the history the rule kept; no second check |
| party pack reconcile | `pkg/mapload/actorload.go` reconcilePartyStacks | exported as CarriedPartyPack, unchanged |
| city object projection | `pkg/game/cityobjectprojection.go` newCityObjectProjection | a disagreeing shared place mints its identity |
| auto-healing percentage | `pkg/game/autohealing.go` carriedAutoHealing | first member decides; no error |
| retained city record | `pkg/game/missioncityreturn.go` retainMissionCity, captureMissionReturn | per-member set-aside flag |

## Proof

| test | rules |
|---|---|
| `TestCurrentCityStaleHumanLoadSaves` (items and pools after LOAD) | 1, 2, 3, 4 |
| `TestCitySaleMalformedCurrentPackWritesCarriedItems` | 2 |
| `TestTrainedCityMalformedCurrentInputIsAtomic`, `TestOriginalCityChangedStateWritesSAV` | 1, 2 |
| `TestCityObjectProjectionChecksAllSharedCurrentViewsBeforeRecords` | 3 |
| `TestReleaseMissionReturnSetsAsideOnlyTheMemberThatDoesNotBind` | 5 |
| `TestReleaseMissionCityReturnSkipsCheckReturnForAGraftedMemberWithNoLiveCarry` | 5 |

Release tests at the release: `TestReleaseMissionReturnSetsAsideOnlyTheMemberThatDoesNotBind`,
`TestReleaseSecondTownSaveLossControls`. Saves that wrote before keep their bytes: base-against-HEAD
comparison and refusal census in `review/story2023-town-save/notes.md`.

## Open debt

- The whole retained record is still set aside when no member binds, the roster does not restore
  from the document, or the return's world or party list differs from the live mission (DIV-6690).
- Corrupt installed data still stops the town save: an item row, operands or Spells row missing.
- Engine invariants still stop it: an empty or repeated party identity, 65535 runtime ids used, a
  purse past 32 bits, a siege member wearing armour, an open deal that disagrees with the packs.
