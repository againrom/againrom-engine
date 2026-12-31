# Open a save after its mods change

## Result

A player in either game can open a town or mission save after mods are edited, switched off, removed or added.
The load window lists each loss. Property of a mod that is off stays in the save and returns with the mod.
A mission keeps its saved units, triggers and map. Its creatures and buildings of a mod that is off leave
the map and come back when the mod is on in the same mission.

## Authority

- DIV-1802 admits saves under changed mods.
- DIV-7880 keeps live settings by key.
- DIV-3142 opens a save on its own map under a mod that replaces it.
- DIV-7970 keeps the saved population and triggers.
- DIV-7971 keeps the property of an absent mod.
- DIV-7972 places a party whose town or main mission is gone.
- DIV-7973 takes creatures, buildings and spells at work of an absent mod off the map.

## Rules

1. Admit edited, absent and added mods, and saves without a readable mark. Refuse another base game.
2. Restore items by mod and key, or by number where the save names none. List each distinct loss once.
3. Put displaced equipment in the pack and limit party skills to the current cap. Report both.
4. Match live settings, mod memory and trigger items by name. Keep values that fit and report the rest.
5. Refuse a map of another size. Keep saved units, triggers and terrain changes.
6. Keep items, spells and values of an absent mod through every SAVE and list them as put away.
7. Return a kept thing once, to its holder and free slot, else to the first hero. Without room it waits.
8. Move a party out of a lost town, and a campaign off a lost main mission between missions. List both.
9. Name each global, document folder and report that an active mod no longer declares.
10. Name in the save a mod that holds dialogue files alone.
11. Take spells, books and scrolls of an absent mod, and orders for them, from every unit.
12. Name holders as the town or mission shows them, the party first, and things in the order they lay.
13. Give a named creature or building the class number its mod and key have now, all over the save.
14. Take units and buildings of a gone class off the map before the first frame. Name them. It is no death.
15. Bring a creature back once, in the same mission, to its cell or the nearest free one.
16. Bring a building back once, on its own cells, with its health and shop. While they are taken it waits.
17. End a spell in flight, at work or under way without its last blow. The caster stands.
18. Drop what a mission's units and ground held when it is over or begun anew. A member's thing stays.
19. Leave a thing of a guest who waits in another mission put away until the town.
20. Leave out and name a kept row that does not read. The save opens.
21. Keep the own material of a thing that stands as its base, and give it back once to what is left of it.
22. Take a hired creature no mod brings out of the party in a town. The first hero gets its things.
23. Give each book the mana cost and reach its spells have now. Warn of a goal that asks for a thing that left.

## Code

| kind | its one builder | change |
|---|---|---|
| Mod mark | markDocumentForMods, admitModMark | Dimensions, classes, trigger items and the kept part |
| Item identity | recordCodes | Translate the mission and its program |
| Kept part | keptPart.giveBack | Town and mission each supply their hands |
| Stores of a mod | admitted | One pass over globals, documents and reports |
| Class numbers | visitMissionClasses, moveClasses | Change what the one visitor visits |
| Gone units, buildings | originalLoad.takeGoneClasses | Take them by World.TakeLoadedUnits and its pair |
| Their return | returnUnits, returnBuildings | A unit from its row, a building from its record |
| Spells at work | originalLoad.endGoneSpells | Lend a bare row to the readers, then end them |

## Proof

| test | rules |
|---|---|
| `TestMissionLoadsUnderEditedMods` | 1, 2, 3, 4, 5, 14 |
| `TestASaveKeepsWhatAnOffModHolds` | 1, 6, 7, 8, 11, 13, 14, 15, 16, 18, 19, 20, 21, 22 |
| `TestWhatNoModBringsLeavesTheLoadedWorld` | 14, 15, 16, 17, 23 |
| `TestLoadedSpellsGoAndComeBack` | 11 |
| `TestReleaseModFormulaTablesReachTheCastTheBookAndTheSave` | 23 |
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

- A party member of a gone class leaves the party and comes back as a unit of the player outside it.
- No test covers a gone party member, the goal notice, an action that holds a gone thing, or a shop's goods.
- A creature hired in a town returns by its hire, without the health and things it had.
- Slice 4 asks before the first overwrite. Loading leaves the source alone.
- Lowered skills, trigger operands, quick cells and spells of a waiting guest do not return.
- A weapon keeps the enchantment of an absent spell and strikes plainly.
