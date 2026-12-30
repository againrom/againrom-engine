# Continue a mission after editing its mods

## Result

A player in either game can load a mission after its mods change files, versions, settings or order.
The saved units and triggers continue on the current map with terrain changes made during play.
The load window lists lost items and reset values.
If the map changes size or a named class moves, the game explains why it cannot continue.

## Authority

- DIV-1802 admits edits of the same mods.
- DIV-7880 keeps live settings by key.
- DIV-7970 keeps the saved population and triggers.

## Rules

1. Town and mission accept edits of the same mods. A new order requires identifiable items.
2. Restore items by mod and key. Remove lost items from their holders and list each distinct loss once.
3. Put displaced equipment in the pack and limit party skills to the current cap. Report the losses.
4. Match live settings, mod memory and trigger items by name. Keep values that fit. Report resets and losses.
5. Refuse a moved named class or a map of another size. Keep saved units, triggers and terrain changes.

## Code

| kind | its one builder | change |
|---|---|---|
| Mod mark | markDocumentForMods | Record dimensions and the mod classes and trigger items in use |
| Admission | townAdmits | Admit the same mods in a mission |
| Item identity | recordCodes | Translate the mission and its program |
| Item removal | World.RemoveLoadedItem | Use the saved object and holder |
| Wear positions | applyModPositions | Return displaced equipment |
| Load window | restoreOriginalMission | Join mission and packed rows |

## Proof

| test | rules |
|---|---|
| `TestMissionLoadsUnderEditedMods` | 1, 2, 3, 4, 5 |
| `TestRemoveLoadedItem` | 2 |
| `TestChangedModsAdmitAMissionSaveAndRefuseAnotherSet` | 1 |
| `TestATownSaveLoadsUnderAnotherLoadOrder` | 1 |
| `TestATownSaveLoadsWithItsSkillsHeldToTheLoweredCap` | 3 |
| `TestATownSaveKeepsLiveChoicesByTheirKeys` | 4 |

Release tests at the release: `TestReleaseModSkillCapRaisesAHeroPastTheOriginalCapAndTheSaveCarriesIt`,
`TestReleaseLoadPageListsEveryModMismatch`, `TestReleaseSecondGameLoadPageListsModMismatches`.

## Open debt

- Slice 2 admits added and disabled mods and restores property kept out of play.
- Slice 3 supplies missing creatures and buildings and ends missing spells in flight.
- Slice 4 asks before the first overwrite. Loading leaves the source alone.
- Older marks lack map dimensions, class names and the live field table. Under changed mods, LOAD restores
  live settings to defaults and drops pending setting commands with one notice. Named memory still loads by
  key.
- An item reserved for an action or lacking a removable holder still blocks load.
