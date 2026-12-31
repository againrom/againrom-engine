# Moving towns, changing their squares and adding companion talks in the second game

## Result

A mod can move a town, name and describe it in two languages, and give it its own flag, square, inn and shop.
An innkeeper can wait for Iglez or Dina, tell a talk once, and give jobs in turn or for a term.
A talk of the mod can bring Iglez or Dina or be refused, and a mod can cancel their own comings.
The first victory pays the gold of the offer, even after loading a town save.
A mod is told at launch which of its keys do nothing in this game and what to write.

## Authority

- Owner: towns, taverns and companions in mods of the second game are mod work he began.
- R2-ENGINE-434 gives the map texts of destinations. Town 1 has none.
- R2-ENGINE-431 selects the nearest. R2-ENGINE-430 limits flags to idle selection.
- R2-SESSION-032 and R2-SESSION-033 cover the location record and its lookup on load.
- DIV-4186 places the first join of Iglez at the end of his talk. DIV-8019 lets a mod replace or cancel it.
- R2-ENGINE-751 and R2-ENGINE-752 cover what an inn talk gives and its return at each entry.
- DIV-5434 covers conditions on inn offers, DIV-7123 a job taken in a dialogue.
- R2-ENGINE-968 gives each inn talk a seat. R2-SESSION-174 keeps a taken job. DIV-6355 and DIV-6058 extend both.
- R2-ENGINE-241 and R2-ENGINE-234 leave town 1 and Kaarg without a school.
- R2-ENGINE-422 opens the first record when no town is.
- DIV-7126 covers missions added to the second campaign.

## Rules

1. An inn talk can require Iglez or Dina in the party or in the registry of met characters.
2. A condition controls the talk alone. Without a mod's join the campaign's own comings stand.
3. An added job quotes its payment in the mod dialogue and pays once, including after a load.
4. An existing town takes a map name and description. A missing text keeps its fallback.
5. The game refuses a new destination, a changed fixed field or an undrawable name.
6. Both games apply a common name to town 1 and require an order for conflicting edits.
7. The Towns page saves the texts and can switch off an inn talk.
8. The base dump gives three town tables. An unmodified game keeps its save bytes.
9. A bank town keeps mission payments without chapter labels, also over a cold load.
10. The Towns page edits a point, PNG and room description and refuses a bad file.
11. The nearest point selects the town, where travel ends. Its PNG replaces only a visible flag.
12. A destination needs a square, inn, shop and gates. A save keeps the stock point.
13. A script page in the school brings a warning where no town has a school.
14. An inn talk whose speaker has a figure brings a warning: the seat shows the NPC.
15. A report room that no town has brings a warning.
16. A map without roads into missions warns once per mission of a road, text screen or scroll.
17. The Characters page adds, edits and cancels joins at the inn, in the words of the launch refusal.
18. A once talk of an inn row is marked heard by its topic and NPC when it opens.
19. `mission` on an inn row gives its topic and kind 3, by a mission row's key or a number. The numbered row is the key.
20. `topic` or another kind beside `mission`, or one mission twice for one NPC, is refused.
21. Both editor pages write these keys. A mission with a new number keeps its word.
22. An `order` makes the talks of one NPC take turns. The next shows once the first is taken.
23. `lasts` ends an offer and takes its job off the map with that main mission.
24. One order twice in an inn and stage is refused, as is `lasts` without one stage or on a main mission.
25. A join at an inn talk takes the place of the campaign's coming of its pair, or is one more. `off` cancels one.
26. The companion comes at the talk's end or its `take` reply, once. A refusal brings nobody.
27. A join of a stranger, a missing stage or talk, or the other game's building is refused at its line.

## Code

| kind | its one builder | change |
|---|---|---|
| inn rows | `layerOffers`, `offerTables`, `NumberOffers` | Resolve companion and mission keys. Take the tavern's keys. |
| campaign | `townData`, `NewTown` | Give bank towns the catalog and mission payments. |
| joins | `MergeCompanions`, `townInstall.joins` | Layer the mods' joins over the campaign's own comings. |
| turns, terms | `seatOnce`, `jobRows` | Serve the tavern and the inn. |
| town layer, map, rooms | `layerTownBook`, `placePoint`, `marker`, `checkTownCatalog` | Check destination fields before the shared merge. Read the merged point, marker and art. |
| Towns page | `townFieldRows` | Expose text, point, picture and description. |
| town file | `baseTownLayer`, `ResolveTownFiles` | Dump JSON. Read a PNG or JSON. |
| mod warnings | `SetModData` | Add the keys without an effect to the one report. |

## Proof

| test | rules |
|---|---|
| `TestDestinationTownLayers`, `TestTownLayerRefusals` | 2, 4, 5, 6 |
| `TestSecondGameModEditsAnInnTalk`, `TestInnTownsPageEditsTalkAndSwitchesOff` | 4, 7, 10 |
| `TestBaseDumpOfTheSecondGame` | 8 |
| `TestReleaseSecondInnTalkPlaysOnceAndGivesAMissionByKey` | 3, 18, 19 |
| `TestReleaseSecondKaargMod` | 1, 2, 3, 4, 8, 9, 18 |
| `TestReleaseSecondTownBaseDumpListsItsThreeTowns`, `TestBaseDumpLayersOverTheShippedCatalogUnchanged` | 8, 10 |
| `TestDestinationTownPlace`, `TestReleaseSecondKaargPlace` | 5, 11, 12 |
| `TestIdleKeysAreSaidOnce` | 13, 14, 15, 16 |
| `TestModCompanionsPageAtTheInn` | 17 |
| `TestInnTalkBringsACompanionInPlaceOfHisOwnComings`, `TestReleaseSecondIglezJoinsOnlyWhenAsked` | 2, 25, 26, 27 |
| `TestAnInnRowNamesItsMissionByKeyAndPlaysOnce` | 19, 20, 21 |
| `TestInnJobsTakeTurnsAndLastATerm`, `TestReleaseSecondInnJobsTakeTurnsAndTheFirstLeavesTheMap` | 21, 22, 23, 24 |

Release tests at the release: `TestReleaseSecondKaargMod`, `TestReleaseSecondKaargPlace`,
`TestReleaseSecondIglezJoinsOnlyWhenAsked`,
`TestReleaseSecondInnTalkPlaysOnceAndGivesAMissionByKey`,
`TestReleaseSecondInnJobsTakeTurnsAndTheFirstLeavesTheMap`,
`TestReleaseSecondTownBaseDumpListsItsThreeTowns`.

## Open debt

none
