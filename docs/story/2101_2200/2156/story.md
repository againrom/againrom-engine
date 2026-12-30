# Moving towns, changing their squares and adding companion talks in the second game

## Result

A mod can rename a town, describe it on the world map in two languages and move it.
A town can show its own flag and use a different square, inn and shop, edited from the base dump.
An innkeeper can wait for Iglez or Dina, tell a talk once, and give jobs in turn or for a term.
The first victory pays the gold the player saw in the offer, even after loading a town save.
A mod is told at launch which of its keys do nothing in this game, where they stand and what to write.

## Authority

- Owner: towns, taverns and companions in mods of the second game stand on the list of mod work he began.
- R2-ENGINE-434 gives the map text sections for destinations. Town 1 has no stock text.
- R2-ENGINE-431 gives nearest selection. R2-ENGINE-430 limits flags to idle selection.
- R2-SESSION-032 and R2-SESSION-033 cover the location record and its lookup by kind and ID on load.
- DIV-4186 places the first join of Iglez at the end of his talk in Kaarg.
- R2-ENGINE-751 and R2-ENGINE-752 cover what an inn talk gives and that a plain talk returns at each entry.
- DIV-5434 covers conditions on inn offers. DIV-7123 covers taking a job in a dialogue.
- R2-ENGINE-968 gives each inn talk a seat. R2-SESSION-174 keeps a taken job. DIV-6355 and DIV-6058 extend both.
- R2-ENGINE-241 gives town 1 a school tip without a room. R2-ENGINE-234 gives Kaarg no school click.
- R2-ENGINE-422 opens the first record when no town is available.
- DIV-7126 covers missions added to the second campaign.

## Rules

1. An inn talk can require Iglez or Dina in the party or in the registry of met characters.
2. A condition controls the talk. The campaign still decides when a companion joins.
3. An added job quotes its payment in the mod dialogue and pays once on victory, including after a load.
4. An existing town takes a map name and description. Each missing text keeps its own fallback.
5. The game refuses a new destination, a change to fixed fields or an undrawable name at its source.
6. Both games apply a common name to town 1 and require an order for conflicting edits.
7. The Towns page saves the texts and can still switch off an inn talk.
8. The base dump gives three reusable town tables. An unmodified game keeps its save bytes.
9. A bank town keeps mission payments without chapter labels. Its actions leaf survives a cold load unchanged.
10. The Towns page edits a point, PNG and room description and refuses a bad file. Both games dump the descriptions.
11. The nearest point selects the town. Travel ends and starts there. Its PNG replaces only a visible flag.
12. A destination needs a square, inn, shop and gates. A save keeps the stock point. A load shows the mod point.
13. A script page in the school brings a warning where no town has a school, and none where one has.
14. An inn talk whose speaker has a figure brings a warning, because the seat shows the NPC of the talk.
15. A report room that no town has brings a warning in either game.
16. A map without roads into missions warns once per mission of a road, text screen or scroll. "none" is silent.
17. A campaign that fixes companion joins offers no new row. An old row shows the words of the launch refusal.
18. A once talk of an inn row is marked heard by its topic and NPC when it opens. That talk alone is gone for good.
19. `mission` on an inn row gives its topic and kind 3, by a mission row's key or a number. The numbered row is the key.
20. An inn row with `topic` or another kind beside `mission`, or one mission named twice for one NPC, is refused.
21. Both editor pages show and write these keys. A mission with a new number keeps its word in the file.
22. An `order` makes the talks of one NPC in an inn take turns. The next job shows once the first is taken.
23. `lasts` ends an offer and takes its job off the map with that main mission. Without it a taken job stays.
24. One order twice in an inn and stage is refused, as is `lasts` without one stage or on a main mission.

## Code

| kind | its one builder | change |
|---|---|---|
| inn rows | `layerOffers`, `offerTables`, `NumberOffers` | Resolve companion and mission keys. Take the tavern's keys. |
| campaign | `townData` of `pkg/game/campaignservice.go`, `NewTown` | Give bank towns the catalog and mission payments. |
| turns, terms | `seatOnce`, `jobRows` | Serve the tavern and the inn. |
| town layer | `pkg/game/townlayer.go` layerTownBook | Check destination fields before the shared merge. |
| map, rooms | `worldMapEntryBuilder.placePoint`, `worldMapState.marker`, `checkTownCatalog` | Read the merged point, marker and art. |
| Towns page | `pkg/game/mapeditormodtowns.go` townFieldRows | Expose text, coordinates, picture and description. |
| town file | `baseTownLayer`, `WriteTownData` and `ResolveTownFiles` | Dump JSON. Read a PNG or JSON, a draft first. |
| mod warnings | `pkg/game/moddata.go` SetModData | Add the keys without an effect to the one report. |

## Proof

| test | rules |
|---|---|
| `TestDestinationTownLayers` | 2, 4, 5, 6 |
| `TestTownLayerRefusals` | 5 |
| `TestSecondGameModEditsAnInnTalk`, `TestInnTownsPageEditsTalkAndSwitchesOff` | 4, 7, 10 |
| `TestBaseDumpOfTheSecondGame` | 8 |
| `TestReleaseSecondInnTalkPlaysOnceAndGivesAMissionByKey` | 3, 18, 19 |
| `TestReleaseSecondKaargMod` | 1, 2, 3, 4, 8, 9, 18 |
| `TestReleaseSecondTownBaseDumpListsItsThreeTowns`, `TestBaseDumpLayersOverTheShippedCatalogUnchanged` | 8, 10 |
| `TestDestinationTownPlace`, `TestReleaseSecondKaargPlace` | 5, 11, 12 |
| `TestIdleKeysAreSaidOnce` | 13, 14, 15, 16 |
| `TestModCompanionsPageOfACampaignThatFixesJoins` | 17 |
| `TestAnInnRowNamesItsMissionByKeyAndPlaysOnce` | 19, 20, 21 |
| `TestInnJobsTakeTurnsAndLastATerm`, `TestReleaseSecondInnJobsTakeTurnsAndTheFirstLeavesTheMap` | 21, 22, 23, 24 |

Release tests at the release: `TestReleaseSecondKaargMod`, `TestReleaseSecondKaargPlace`,
`TestReleaseSecondInnTalkPlaysOnceAndGivesAMissionByKey`,
`TestReleaseSecondInnJobsTakeTurnsAndTheFirstLeavesTheMap`,
`TestReleaseSecondTownBaseDumpListsItsThreeTowns`.

## Open debt

none
