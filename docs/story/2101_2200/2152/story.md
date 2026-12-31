# Open a save after its mods change

## Result

A player in either game can open a town or mission save after mods are edited, switched off, removed or added.
The load window lists each loss. Property of a mod that is off stays in the save and returns with the mod.
A mission keeps its saved units and triggers on the current map.
A mission runs on the map it was saved on, also when a mod now replaces that map.
If the mission, its map or a creature of it is gone, the game names what is missing and does not open it.

## Authority

- DIV-1802 admits saves under changed mods.
- DIV-7880 keeps live settings by key.
- DIV-3142 opens a save on its own map under a mod that replaces it.
- DIV-7970 keeps the saved population and triggers.
- DIV-7971 keeps the property of an absent mod.
- DIV-7972 places a party whose town or main mission is gone.

## Rules

1. Admit edited, absent and added mods, and saves without a mark or with an unreadable one. Refuse another base game.
2. Restore items by mod and key, or by number where the save names none. List each distinct loss once.
3. Put displaced equipment in the pack and limit party skills to the current cap. Report the losses.
4. Match live settings, mod memory and trigger items by name. Keep values that fit. Report resets and losses.
5. Refuse a moved named class or a map of another size. Keep saved units, triggers and terrain changes.
6. Keep items, spells and values of an absent mod through every SAVE and list them as put away.
7. Return each kept thing once, to its holder and free slot, else to the first hero. List what the mod dropped.
8. Move a party out of a lost town, and a campaign off a lost main mission between missions. List both.
9. Name each global, document folder and report that an active mod no longer declares.
10. Name in the save a mod that holds dialogue files alone.
11. Take the spells, books and scrolls of an absent mod, and orders for them, from every unit. Refuse only one in use.
12. Name each holder as the town or the mission shows him. List the party first, and things in the order they lay.

## Code

| kind | its one builder | change |
|---|---|---|
| Mod mark | markDocumentForMods, admitModMark | Record dimensions, classes, trigger items and the kept part. Refuse another base game alone |
| Item identity | recordCodes | Translate the mission and its program |
| Item removal | World.RemoveLoadedItem | Use the saved object and holder |
| Spells of a mission | originalLoad.takeGoneSpells | Take them from units, party and those off the map |
| Map of a mission | originalSource.savedMap | Read the map the save was made on |
| Item return | keptPart.giveBack | Town and mission each supply their hands |
| Stores of a mod | admitted | One pass over globals, documents and reports |
| Load window | restoreOriginalMission | Join mission and packed rows |

## Proof

| test | rules |
|---|---|
| `TestMissionLoadsUnderEditedMods` | 1, 2, 3, 4, 5 |
| `TestASaveKeepsWhatAnOffModHolds` | 1, 6, 7, 8, 11, 12 |
| `TestLoadedSpellsGoAndComeBack` | 11 |
| `TestATownListNamesTheHolderAsTheTownDoes` | 12 |
| `TestASaveOpensOnTheMapItWasMadeOn` | 5 |
| `TestGlobalsCampaignChangedDeclaration` | 9 |
| `TestModFileState` | 10 |
| `TestChangedModsAdmitATownAndAMissionSave` | 1 |
| `TestATownSaveLoadsWithItsSkillsHeldToTheLoweredCap` | 3 |
| `TestATownSaveKeepsLiveChoicesByTheirKeys` | 4 |

Release tests at the release: `TestReleaseLoadPageListsEveryModMismatch`,
`TestReleaseSecondGameLoadPageListsModMismatches`.

## Open debt

- Slice 3 supplies missing creatures and buildings and ends missing spells in flight.
- Slice 4 asks before the first overwrite. Loading leaves the source alone.
- A material does not come back: its thing is told apart only by holder, slot and code, and three stores hold it.
  The return needs its own writer in each, with price and weight, which is more than this slice carries.
- A weapon keeps the enchantment of an absent spell. It strikes plainly until the mod is on.
- Lowered skills, trigger operands, quick cells and spells of a waiting guest do not return.
- An item reserved for an action or lacking a removable holder still blocks load.
